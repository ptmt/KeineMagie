package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const coachImageMaxBytes = 4 << 20
const coachImageRetention = 24 * time.Hour

type coachImage struct {
	Data    string    `json:"data"`
	Expires time.Time `json:"expires"`
}

func coachDecode(w http.ResponseWriter, r *http.Request, in *coachInput) bool {
	defer r.Body.Close()
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6<<20))
	d.DisallowUnknownFields()
	if d.Decode(in) != nil || d.Decode(new(any)) != io.EOF {
		coachFailure(w, 400, "invalid", "invalid coach body")
		return false
	}
	return true
}

func normalizeCoachImage(encoded string) (string, error) {
	invalid := errors.New("invalid photo: use JPEG or PNG up to 4 MiB and 16 megapixels")
	if len(encoded) > base64.StdEncoding.EncodedLen(coachImageMaxBytes) {
		return "", invalid
	}
	raw, e := base64.StdEncoding.Strict().DecodeString(encoded)
	if e != nil || len(raw) > coachImageMaxBytes {
		return "", invalid
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return "", invalid
	}
	src, _, e := image.Decode(bytes.NewReader(raw))
	if e != nil {
		return "", invalid
	}
	orientation := coachImageOrientation(raw, format)
	ow, oh := cfg.Width, cfg.Height
	if orientation >= 5 {
		ow, oh = oh, ow
	}
	w, h := ow, oh
	if w > 1024 || h > 1024 {
		if w >= h {
			h = h * 1024 / w
			w = 1024
		} else {
			w = w * 1024 / h
			h = 1024
		}
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := x*ow/w, y*oh/h
			switch orientation {
			case 2:
				sx = cfg.Width - 1 - sx
			case 3:
				sx, sy = cfg.Width-1-sx, cfg.Height-1-sy
			case 4:
				sy = cfg.Height - 1 - sy
			case 5:
				sx, sy = sy, sx
			case 6:
				sx, sy = sy, cfg.Height-1-sx
			case 7:
				sx, sy = cfg.Width-1-sy, cfg.Height-1-sx
			case 8:
				sx, sy = cfg.Width-1-sy, sx
			}
			out.Set(x, y, src.At(sx, sy))
		}
	}
	var b bytes.Buffer
	if jpeg.Encode(&b, out, &jpeg.Options{Quality: 80}) != nil || b.Len() > 512<<10 {
		return "", invalid
	}
	// Re-encoding pixels excludes EXIF, GPS, comments and original filenames.
	return base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

func sweepCoachImages(d *coachData, now time.Time) bool {
	changed := false
	for i := range d.Turns {
		v := &d.Turns[i]
		if v.Image != nil && !now.Before(v.Image.Expires) {
			v.Image = nil
			changed = true
		}
	}
	return changed
}

// Read only bounded IFD0 orientation; never retain any metadata or follow offsets outside this segment.
func coachTIFFOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(b[2:4]) != 42 {
		return 1
	}
	offset := uint64(order.Uint32(b[4:8]))
	if offset+2 > uint64(len(b)) {
		return 1
	}
	count := int(order.Uint16(b[offset : offset+2]))
	offset += 2
	for i := 0; i < count; i++ {
		if offset+12 > uint64(len(b)) {
			return 1
		}
		v := b[offset : offset+12]
		offset += 12
		if order.Uint16(v[:2]) == 0x112 && order.Uint16(v[2:4]) == 3 && order.Uint32(v[4:8]) == 1 {
			n := int(order.Uint16(v[8:10]))
			if n >= 1 && n <= 8 {
				return n
			}
			return 1
		}
	}
	return 1
}
func coachImageOrientation(b []byte, format string) int {
	if format == "jpeg" {
		for i := 2; i+4 <= len(b); {
			if b[i] != 0xff {
				break
			}
			marker := b[i+1]
			if marker == 0xda || marker == 0xd9 {
				break
			}
			n := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
			if n < 2 || i+2+n > len(b) {
				break
			}
			v := b[i+4 : i+2+n]
			if marker == 0xe1 && len(v) >= 6 && string(v[:6]) == "Exif\x00\x00" {
				return coachTIFFOrientation(v[6:])
			}
			i += n + 2
		}
	} else if format == "png" {
		for i := 8; i+12 <= len(b); {
			n := uint64(binary.BigEndian.Uint32(b[i : i+4]))
			if n > uint64(len(b)-i-12) {
				break
			}
			if string(b[i+4:i+8]) == "eXIf" {
				return coachTIFFOrientation(b[i+8 : i+8+int(n)])
			}
			i += 12 + int(n)
		}
	}
	return 1
}

// The cursor bounds directory work as well as foreign transactions per request.
// The requesting owner's retention is always completed synchronously first.
type coachImageSweep struct {
	mu        sync.Mutex
	directory *os.File
}

var coachImageSweepInit sync.Mutex

func (cfg *serverConfig) sweepPrivateCoachImages(owner string) error {
	if e := cfg.coachStore(owner).transaction(false, func(*coachData) error { return nil }); e != nil {
		return e
	}
	coachImageSweepInit.Lock()
	if cfg.coachImageSweep == nil {
		cfg.coachImageSweep = &coachImageSweep{}
	}
	sweep := cfg.coachImageSweep
	coachImageSweepInit.Unlock()
	if !sweep.mu.TryLock() {
		return nil
	}
	defer sweep.mu.Unlock()
	root := filepath.Join(filepath.Dir(cfg.historyPath), "coach")
	if sweep.directory == nil {
		directory, e := os.Open(root)
		if e != nil {
			return nil
		} // Foreign maintenance is best effort.
		sweep.directory = directory
	}
	// Sidecars count towards the budget too. Advance even when a foreign lock
	// is busy, and revisit it on the next directory pass.
	for range 4 {
		entries, e := sweep.directory.ReadDir(1)
		if e != nil {
			sweep.directory.Close()
			sweep.directory = nil
			break
		}
		entry := entries[0]
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") || entry.Name() == sessionHash(owner)+".json" {
			continue
		}
		store := coachStore{lock: &historyStore{path: filepath.Join(root, entry.Name())}}
		_ = store.transactionLocked(store.lock.tryLocked, false, func(*coachData) error { return nil })
		break // At most one foreign conversation per request.
	}
	return nil
}

// Keep this non-reversible association after expiry/deletion. Reopening a draft
// with a fresh client ID cannot repeat an uncertain or completed inference.
// Called under an owner write lock for images; aliases receive ordinary receipts.
func coachImageReceipt(d *coachData, in coachInput) (bool, error) {
	duplicate, e := coachReceiptExists(d, in)
	if e != nil || duplicate || in.Image == "" {
		return duplicate, e
	}
	digest := learningDigest([]string{in.Text, in.normalizedImage})
	for _, v := range d.Turns {
		if v.ImageDigest == digest {
			if len(d.Receipts) >= 10000 {
				return false, errCoachConflict
			}
			coachRecord(d, in)
			return true, nil
		}
	}
	return false, nil
}

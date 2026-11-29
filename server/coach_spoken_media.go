package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Keep original container bytes. Decode only to measure and validate a bounded
// audio stream. Network/playlist protocols are forbidden and output is capped.
func (cfg *serverConfig) spokenInspectMedia(ctx context.Context, owner string, b []byte) (string, float64, error) {
	if mime, seconds, e := spokenInspect(b); e == nil {
		return mime, seconds, nil
	}
	invalid := errors.New("unsupported or corrupt recording")
	if len(b) < 16 || len(b) > spokenMaxBytes || !filepath.IsAbs(cfg.spokenDecoder) {
		return "", 0, invalid
	}
	mime := ""
	switch {
	case bytes.Equal(b[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}):
		mime = "audio/webm"
	case string(b[4:8]) == "ftyp":
		mime = "audio/mp4"
	default:
		return "", 0, invalid
	}
	format := "matroska"
	if mime == "audio/mp4" {
		format = "mov"
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	// Only anonymous stdin or the one inherited seekable media descriptor is
	// exposed. The packaged decoder cannot open paths or network protocols.
	input := []string{"-protocol_whitelist", "pipe", "-f", format, "-i", "pipe:0"}
	var media *os.File
	if mime == "audio/mp4" {
		// Ordinary M4A may put moov after mdat and needs seeking. Unlink BEFORE
		// writing any audio: even a process kill cannot leave private bytes at a
		// filesystem name. Empty files from a pre-unlink crash hold no audio.
		root := filepath.Dir(cfg.spokenAudioPath(owner, "validator"))
		if e := os.MkdirAll(root, 0700); e != nil {
			return "", 0, e
		}
		var e error
		media, e = os.CreateTemp(root, ".validate-empty-")
		if e != nil {
			return "", 0, e
		}
		defer media.Close()
		if e = os.Remove(media.Name()); e != nil {
			return "", 0, e
		}
		if _, e = media.Write(b); e != nil {
			return "", 0, e
		}
		if _, e = media.Seek(0, io.SeekStart); e != nil {
			return "", 0, e
		}
		input = []string{"-protocol_whitelist", "fd", "-f", format, "-fd", "3", "-i", "fd:"}
	}
	args := []string{"-v", "error", "-xerror", "-nostdin", "-threads", "1"}
	args = append(args, input...)
	args = append(args, "-map", "0:a:0", "-vn", "-t", "30.1", "-ac", "1", "-ar", "16000", "-f", "s16le", "pipe:1")
	cmd := exec.CommandContext(ctx, cfg.spokenDecoder, args...)
	cmd.Env = []string{"HOME=/nonexistent", "LANG=C", "LC_ALL=C"}
	if media != nil {
		cmd.ExtraFiles = []*os.File{media}
	} else {
		cmd.Stdin = bytes.NewReader(b)
	}
	output := &spokenBoundedWriter{limit: 32_000 * 31}
	diagnostic := &spokenBoundedWriter{limit: 4096}
	cmd.Stdout = output
	cmd.Stderr = diagnostic
	cmd.WaitDelay = time.Second
	if e := cmd.Run(); e != nil || ctx.Err() != nil || output.Len() < 3200 || output.Len() > 32_000*spokenMaxSeconds || strings.TrimSpace(diagnostic.String()) != "" {
		return "", 0, invalid
	}
	return mime, float64(output.Len()) / 32000, nil
}

type spokenBoundedWriter struct {
	bytes.Buffer
	limit int
}

func (w *spokenBoundedWriter) Write(b []byte) (int, error) {
	if len(b) > w.limit-w.Len() {
		return 0, io.ErrShortBuffer
	}
	return w.Buffer.Write(b)
}
func spokenExtension(mime string) string {
	switch mime {
	case "audio/webm":
		return "webm"
	case "audio/mp4":
		return "m4a"
	default:
		return "wav"
	}
}

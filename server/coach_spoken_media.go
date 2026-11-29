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
	root := filepath.Dir(cfg.spokenAudioPath(owner, "validator"))
	if e := os.MkdirAll(root, 0700); e != nil {
		return "", 0, e
	}
	f, e := os.CreateTemp(root, ".validate-")
	if e != nil {
		return "", 0, e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(b); e != nil {
		return "", 0, e
	}
	if e = f.Close(); e != nil {
		return "", 0, e
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cfg.spokenDecoder, "-v", "error", "-xerror", "-protocol_whitelist", "file,pipe", "-i", f.Name(), "-map", "0:a:0", "-vn", "-t", "30.1", "-ac", "1", "-ar", "16000", "-f", "s16le", "pipe:1")
	output := &spokenBoundedWriter{limit: 32_000 * 31}
	diagnostic := &spokenBoundedWriter{limit: 4096}
	cmd.Stdout = output
	cmd.Stderr = diagnostic
	cmd.WaitDelay = time.Second
	if e = cmd.Run(); e != nil || ctx.Err() != nil || output.Len() < 3200 || output.Len() > 32_000*spokenMaxSeconds || strings.TrimSpace(diagnostic.String()) != "" {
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

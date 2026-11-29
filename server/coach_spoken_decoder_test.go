package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSpokenDecoderIsPipeOnlyAndScrubsEnvironment(t *testing.T) {
	t.Setenv("KM003_SYNTHETIC_SECRET", "not-a-real-secret")
	root := t.TempDir()
	decoder := filepath.Join(root, "decoder")
	// Instrument only the child boundary; actual codec/container proof is separate.
	script := `#!/bin/sh
[ -z "$KM003_SYNTHETIC_SECRET" ] || exit 2
[ "$HOME" = "/nonexistent" ] || exit 3
case " $* " in *" -protocol_whitelist pipe "*) ;; *) exit 4;; esac
case " $* " in *" -i pipe:0 "*) ;; *) exit 5;; esac
case " $* " in *" -f matroska "*) ;; *) exit 6;; esac
/usr/bin/head -c 3200 /dev/zero
`
	if err := os.WriteFile(decoder, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := serverConfig{historyPath: filepath.Join(root, "must-not-create", "history.json"), spokenDecoder: decoder}
	media := append([]byte{0x1a, 0x45, 0xdf, 0xa3}, make([]byte, 20)...)
	mime, seconds, err := cfg.spokenInspectMedia(context.Background(), "synthetic-owner", media)
	if err != nil || mime != "audio/webm" || seconds != .1 {
		t.Fatalf("isolated child failed: %q %v %v", mime, seconds, err)
	}
	if _, err := os.Stat(filepath.Join(root, "must-not-create")); !os.IsNotExist(err) {
		t.Fatal("validator spooled private media to filesystem")
	}
}

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The response is simulated; the other integration tests use real ffprobe.
func TestMobileRejectsBitmapSubtitleWithoutOutput(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "in.mkv")
	output := filepath.Join(d, "out.mp4")
	if err := os.WriteFile(input, []byte("fixture placeholder"), 0600); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(d, "ffprobe")
	response := `#!/bin/sh
printf '%s\n' '{"streams":[{"index":1,"codec_type":"audio","tags":{"language":"eng"}},{"index":2,"codec_type":"subtitle","codec_name":"hdmv_pgs_subtitle","tags":{"language":"eng"},"disposition":{"forced":1}}]}'
`
	if err := os.WriteFile(probe, []byte(response), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := runProfile(context.Background(), input, output, "cpu", "/dev/dri/renderD128", "mobile")
	if err == nil || !strings.Contains(err.Error(), "cannot safely convert") {
		t.Fatalf("expected explicit rejection, got %v", err)
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatalf("unexpected output: %v", err)
	}
}

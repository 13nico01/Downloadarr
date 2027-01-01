package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHardwareDecodeRealFFmpegFailsOnMissingDevice(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "source.mkv")
	output := filepath.Join(d, "out.mp4")
	fixture := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=64x64:duration=1", "-c:v", "ffv1", "-threads:v", "1", input)
	if b, err := fixture.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, b)
	}
	cmd := exec.Command("go", "run", ".", "-input", input, "-output", output, "-encoder", "vaapi", "-decoder", "vaapi", "-device", "/nonexistent/downloadarr-gpu")
	b, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(b), "ffmpeg failed") {
		t.Fatalf("expected ffmpeg error: %v: %s", err, b)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("output exists: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(d, ".downloadarr-*.mp4"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("staging remains: %v %v", matches, err)
	}
}

func TestFFmpegVAAPIFormatRejectsSoftwareFrames(t *testing.T) {
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=64x64:duration=1", "-vf", "format=vaapi", "-f", "null", "-")
	if b, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("software frames unexpectedly accepted: %s", b)
	}
}

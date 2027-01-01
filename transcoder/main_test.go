package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnavailableGPUFailsWithoutOutput(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "source.mkv")
	output := filepath.Join(d, "output.mp4")
	if err := os.WriteFile(input, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", ".", "-input", input, "-output", output, "-encoder", "vaapi", "-device", "/nonexistent/downloadarr-gpu")
	b, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(b), "ffmpeg failed") {
		t.Fatalf("expected GPU initialization failure, got %v: %s", err, b)
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatalf("output should not exist: %v", err)
	}
}

func TestRejectExistingOutput(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "source.mkv")
	output := filepath.Join(d, "output.mp4")
	if err := os.WriteFile(input, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	err := run(context.Background(), input, output)
	if err == nil || !strings.Contains(err.Error(), "output already exists") {
		t.Fatalf("expected existing output error, got %v", err)
	}
	b, err := os.ReadFile(output)
	if err != nil || string(b) != "existing" {
		t.Fatalf("output changed: %q, %v", b, err)
	}
	b, err = os.ReadFile(input)
	if err != nil || string(b) != "source" {
		t.Fatalf("input changed: %q, %v", b, err)
	}
}

func TestRealTranscode(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "source.mkv")
	output := filepath.Join(d, "output.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=25:duration=3", "-f", "lavfi", "-i", "sine=frequency=440:duration=3", "-c:v", "ffv1", "-threads:v", "1", "-c:a", "pcm_s16le", input)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, b)
	}
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(before)
	if err := run(context.Background(), input, output); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(input)
	if err != nil || sha256.Sum256(after) != digest {
		t.Fatalf("source changed: %v", err)
	}
	out, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("source=%d bytes output=%d bytes", len(before), out.Size())
	if out.Size() >= int64(len(before)) {
		t.Fatal("fixture did not compress")
	}
	probe := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name,codec_type:format=format_name", "-of", "json", output)
	b, err := probe.CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v: %s", err, b)
	}
	var p struct {
		Streams []struct {
			CodecName string `json:"codec_name"`
			CodecType string `json:"codec_type"`
		} `json:"streams"`
		Format struct {
			Name string `json:"format_name"`
		} `json:"format"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Format.Name, "mp4") || len(p.Streams) != 2 || p.Streams[0].CodecName != "h264" || p.Streams[1].CodecName != "aac" {
		t.Fatalf("unexpected probe: %s", b)
	}
	if b, err := exec.Command("ffmpeg", "-v", "error", "-i", output, "-f", "null", "-").CombinedOutput(); err != nil {
		t.Fatalf("decode: %v: %s", err, b)
	}
}

func TestFailureLeavesNoOutputOrStaging(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "invalid.mkv")
	output := filepath.Join(d, "output.mp4")
	if err := os.WriteFile(input, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), input, output); err == nil {
		t.Fatal("invalid input accepted")
	}
	entries, err := os.ReadDir(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "invalid.mkv" {
		t.Fatalf("unexpected files: %v", entries)
	}
}

func TestNoOverwriteInputAndDanglingSymlink(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "source.mp4")
	if err := os.WriteFile(input, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{input, filepath.Join(d, "link.mp4")} {
		if out != input {
			if err := os.Symlink(filepath.Join(d, "missing"), out); err != nil {
				t.Fatal(err)
			}
		}
		if err := run(context.Background(), input, out); err == nil {
			t.Fatalf("accepted %s", out)
		}
	}
	b, err := os.ReadFile(input)
	if err != nil || string(b) != "source" {
		t.Fatalf("source changed: %q %v", b, err)
	}
}

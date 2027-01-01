package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMobileFallbackReal(t *testing.T) {
	d := t.TempDir()
	sub := filepath.Join(d, "full.srt")
	input := filepath.Join(d, "in.mkv")
	output := filepath.Join(d, "out.mp4")
	if e := os.WriteFile(sub, []byte("1\n00:00:00,000 --> 00:00:00,800\nFull dialogue\n"), 0600); e != nil {
		t.Fatal(e)
	}
	c := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=128x96:rate=5:duration=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-f", "lavfi", "-i", "sine=frequency=880:duration=1", "-i", sub, "-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-c:v", "ffv1", "-threads:v", "1", "-c:a", "pcm_s16le", "-c:s", "srt", "-metadata:s:a:0", "language=fra", "-metadata:s:a:1", "language=jpn", "-disposition:a:0", "0", "-disposition:a:1", "default", "-metadata:s:s:0", "language=eng", input)
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("fixture: %v %s", e, b)
	}
	if e := runProfile(context.Background(), input, output, "cpu", "/dev/dri/renderD128", "mobile"); e != nil {
		t.Fatal(e)
	}
	b, e := exec.Command("ffprobe", "-v", "error", "-show_streams", "-of", "json", output).Output()
	if e != nil {
		t.Fatal(e)
	}
	var p struct {
		Streams []struct {
			Codec       string            `json:"codec_name"`
			Tags        map[string]string `json:"tags"`
			Disposition map[string]int    `json:"disposition"`
		} `json:"streams"`
	}
	if e = json.Unmarshal(b, &p); e != nil {
		t.Fatal(e)
	}
	if len(p.Streams) != 3 || p.Streams[1].Tags["language"] != "jpn" || p.Streams[2].Codec != "mov_text" || p.Streams[2].Disposition["default"] != 1 || p.Streams[2].Disposition["forced"] != 0 {
		t.Fatalf("streams: %s", b)
	}
	b, e = exec.Command("ffmpeg", "-v", "error", "-i", output, "-map", "0:s:0", "-f", "srt", "-").Output()
	if e != nil || !strings.Contains(string(b), "Full dialogue") {
		t.Fatalf("subtitle: %v %s", e, b)
	}
}

func TestMobileMissingLanguagesReal(t *testing.T) {
	d := t.TempDir()
	input := filepath.Join(d, "in.mkv")
	output := filepath.Join(d, "out.mp4")
	c := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=128x96:rate=5:duration=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:v", "ffv1", "-threads:v", "1", "-c:a", "pcm_s16le", input)
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("fixture: %v %s", e, b)
	}
	if e := runProfile(context.Background(), input, output, "cpu", "/dev/dri/renderD128", "mobile"); e != nil {
		t.Fatal(e)
	}
	b, e := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_type", "-of", "json", output).Output()
	if e != nil {
		t.Fatal(e)
	}
	var p struct {
		Streams []struct {
			Type string `json:"codec_type"`
		} `json:"streams"`
	}
	if e = json.Unmarshal(b, &p); e != nil {
		t.Fatal(e)
	}
	if len(p.Streams) != 2 || p.Streams[1].Type != "audio" {
		t.Fatalf("streams: %s", b)
	}
}

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMobileEnglishForcedReal(t *testing.T) {
	d := t.TempDir()
	sub := filepath.Join(d, "sub.srt")
	input := filepath.Join(d, "in.mkv")
	output := filepath.Join(d, "out.mp4")
	if err := os.WriteFile(sub, []byte("1\n00:00:00,000 --> 00:00:00,800\nForced text\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=128x96:rate=5:duration=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-f", "lavfi", "-i", "sine=frequency=880:duration=1", "-i", sub, "-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-c:v", "ffv1", "-threads:v", "1", "-c:a", "pcm_s16le", "-c:s", "srt", "-metadata:s:a:0", "language=jpn", "-metadata:s:a:1", "language=eng", "-metadata:s:s:0", "language=eng", "-disposition:s:0", "forced", input)
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("fixture: %v %s", e, b)
	}
	c = exec.Command("go", "run", ".", "-input", input, "-output", output, "-profile", "mobile")
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("mobile: %v %s", e, b)
	}
	b, e := exec.Command("ffprobe", "-v", "error", "-show_streams", "-of", "json", output).Output()
	if e != nil {
		t.Fatal(e)
	}
	var p struct {
		Streams []struct {
			Codec       string            `json:"codec_name"`
			Type        string            `json:"codec_type"`
			Tags        map[string]string `json:"tags"`
			Disposition map[string]int    `json:"disposition"`
		} `json:"streams"`
	}
	if e = json.Unmarshal(b, &p); e != nil {
		t.Fatal(e)
	}
	if len(p.Streams) != 3 || p.Streams[1].Tags["language"] != "eng" || p.Streams[2].Codec != "mov_text" || p.Streams[2].Disposition["forced"] != 1 || p.Streams[2].Disposition["default"] != 1 {
		t.Fatalf("unexpected streams: %s", b)
	}
	b, e = exec.Command("ffmpeg", "-v", "error", "-i", output, "-map", "0:s:0", "-f", "srt", "-").Output()
	if e != nil || !strings.Contains(string(b), "Forced text") {
		t.Fatalf("subtitle: %v %s", e, b)
	}
}

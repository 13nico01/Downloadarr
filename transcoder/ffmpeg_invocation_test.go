package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHardwareDecodeInvokesFFmpegWithoutFallback(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "transcoder")
	if b, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, b)
	}
	input := filepath.Join(d, "source.mkv")
	if err := os.WriteFile(input, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(d, "ffmpeg")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$ARGS_FILE\"\nprintf 'decode failed deliberately\\n' >&2\nexit 42\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		extra        []string
		want, absent []string
	}{
		{"hardware", []string{"-decoder", "vaapi"}, []string{"-hwaccel\nvaapi\n", "-hwaccel_output_format\nvaapi\n", "-vf\nformat=vaapi\n", "-xerror\n"}, []string{"hwupload", "format=nv12"}},
		{"default", nil, []string{"-vf\nformat=nv12,hwupload\n"}, []string{"-hwaccel\n", "-xerror\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			argsFile := filepath.Join(d, tc.name+".args")
			output := filepath.Join(d, tc.name+".mp4")
			args := append([]string{"-input", input, "-output", output, "-encoder", "vaapi", "-device", "/dev/dri/test"}, tc.extra...)
			cmd := exec.Command(bin, args...)
			cmd.Env = append(os.Environ(), "PATH="+d+string(os.PathListSeparator)+os.Getenv("PATH"), "ARGS_FILE="+argsFile)
			b, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(b), "decode failed deliberately") || !strings.Contains(string(b), "ffmpeg failed") {
				t.Fatalf("error not propagated: %v: %s", err, b)
			}
			data, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatal(err)
			}
			got := string(data)
			for _, s := range tc.want {
				if !strings.Contains(got, s) {
					t.Errorf("missing %q: %s", s, got)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(got, s) {
					t.Errorf("unexpected %q: %s", s, got)
				}
			}
			if strings.Count(got, "-nostdin\n") != 1 || !strings.Contains(got, "-vaapi_device\n/dev/dri/test\n") || !strings.Contains(got, "-c:v\nh264_vaapi\n") {
				t.Errorf("unexpected invocation(s): %s", got)
			}
			if strings.Index(got, "-hwaccel\n") > strings.Index(got, "-i\n") {
				t.Errorf("hwaccel must precede input: %s", got)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Errorf("output exists: %v", err)
			}
			matches, err := filepath.Glob(filepath.Join(d, ".downloadarr-*.mp4"))
			if err != nil || len(matches) != 0 {
				t.Errorf("staging remains: %v %v", matches, err)
			}
		})
	}
}

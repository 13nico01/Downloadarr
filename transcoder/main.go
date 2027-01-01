package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func run(ctx context.Context, input, output string) error {
	if input == "" || output == "" {
		return errors.New("both -input and -output are required")
	}
	if strings.ToLower(filepath.Ext(output)) != ".mp4" {
		return errors.New("output must have .mp4 extension")
	}
	if _, err := os.Lstat(output); err == nil {
		return errors.New("output already exists")
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check output: %w", err)
	}
	info, err := os.Stat(input)
	if err != nil {
		return fmt.Errorf("input: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("input must be a regular file")
	}
	// The staging file is created in the destination directory, enabling an atomic,
	// no-replace hard-link publication on the same filesystem.
	tmp, err := os.CreateTemp(filepath.Dir(output), ".downloadarr-*.mp4")
	if err != nil {
		return fmt.Errorf("create staging file: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close staging file: %w", err)
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "1", "-filter_threads", "1", "-filter_complex_threads", "1", "-y", "-i", input, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn", "-c:v", "libx264", "-threads:v", "1", "-preset", "medium", "-crf", "23", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", "-f", "mp4", name)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg failed: %w", err)
	}
	if err := os.Link(name, output); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("output already exists")
		}
		return fmt.Errorf("publish output: %w", err)
	}
	return nil
}

func main() {
	input := flag.String("input", "", "input media file (read-only)")
	output := flag.String("output", "", "new MP4 output file")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *input, *output); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

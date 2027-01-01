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
	return runEncoder(ctx, input, output, "cpu", "/dev/dri/renderD128")
}

func runEncoder(ctx context.Context, input, output, encoder, device string) error {
	return runProfile(ctx, input, output, encoder, device, "legacy")
}

func runProfile(ctx context.Context, input, output, encoder, device, profile string) error {
	return runProfileDecoder(ctx, input, output, encoder, device, profile, "cpu")
}

func runProfileDecoder(ctx context.Context, input, output, encoder, device, profile, decoder string) error {
	if profile != "legacy" && profile != "mobile" {
		return errors.New("profile must be legacy or mobile")
	}
	if encoder != "cpu" && encoder != "vaapi" {
		return errors.New("encoder must be cpu or vaapi")
	}
	if decoder != "cpu" && decoder != "vaapi" {
		return errors.New("decoder must be cpu or vaapi")
	}
	if decoder == "vaapi" && encoder != "vaapi" {
		return errors.New("VAAPI decoding requires VAAPI encoding")
	}
	if encoder == "vaapi" && !filepath.IsAbs(device) {
		return errors.New("VAAPI device must be an absolute path")
	}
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
	var selection mobileSelection
	if profile == "mobile" {
		selection, err = selectMobile(ctx, input)
		if err != nil {
			return err
		}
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
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "1", "-filter_threads", "1", "-filter_complex_threads", "1", "-y"}
	if encoder == "vaapi" {
		args = append(args, "-vaapi_device", device)
	}
	if decoder == "vaapi" {
		args = append(args, "-xerror", "-hwaccel", "vaapi", "-hwaccel_device", device, "-hwaccel_output_format", "vaapi")
	}
	args = append(args, "-i", input, "-map", "0:v:0")
	if profile == "mobile" {
		if selection.audio >= 0 {
			args = append(args, "-map", fmt.Sprintf("0:%d", selection.audio))
		}
		if selection.subtitle >= 0 {
			args = append(args, "-map", fmt.Sprintf("0:%d", selection.subtitle), "-c:s", "mov_text", "-disposition:s:0", selection.disposition)
		}
	} else {
		args = append(args, "-map", "0:a:0?", "-sn")
	}
	args = append(args, "-dn")
	if encoder == "vaapi" {
		filter := "format=nv12,hwupload"
		if decoder == "vaapi" {
			// Reject software frames rather than silently uploading them after fallback.
			filter = "format=vaapi"
		}
		args = append(args, "-vf", filter, "-c:v", "h264_vaapi", "-low_power", "1", "-b:v", "1600k")
	} else {
		args = append(args, "-c:v", "libx264", "-threads:v", "1", "-preset", "medium", "-crf", "23")
	}
	args = append(args, "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", "-f", "mp4", name)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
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
	encoder := flag.String("encoder", "cpu", "video encoder: cpu or vaapi")
	decoder := flag.String("decoder", "cpu", "video decoder: cpu or vaapi (experimental; requires VAAPI encoder)")
	device := flag.String("device", "/dev/dri/renderD128", "VAAPI render device")
	profile := flag.String("profile", "legacy", "stream selection: legacy or mobile (experimental)")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runProfileDecoder(ctx, *input, *output, *encoder, *device, *profile, *decoder); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

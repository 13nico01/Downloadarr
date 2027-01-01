package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestHardwareDecodeCLIValidation(t *testing.T) {
	for _, tc := range []struct{ decoder, encoder, want string }{
		{"bogus", "vaapi", "decoder must be cpu or vaapi"},
		{"vaapi", "cpu", "VAAPI decoding requires VAAPI encoding"},
	} {
		t.Run(tc.decoder+"-"+tc.encoder, func(t *testing.T) {
			cmd := exec.Command("go", "run", ".", "-decoder", tc.decoder, "-encoder", tc.encoder)
			b, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(b), tc.want) {
				t.Fatalf("got %v: %s; want %s", err, b, tc.want)
			}
		})
	}
}

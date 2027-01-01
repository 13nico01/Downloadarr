package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type probeStream struct {
	Index       int               `json:"index"`
	Type        string            `json:"codec_type"`
	Codec       string            `json:"codec_name"`
	Tags        map[string]string `json:"tags"`
	Disposition map[string]int    `json:"disposition"`
}
type mobileSelection struct {
	audio, subtitle int
	disposition     string
}

func english(s probeStream) bool {
	l := strings.ToLower(strings.TrimSpace(s.Tags["language"]))
	return l == "eng" || l == "en"
}
func auxiliary(s probeStream) bool {
	title := strings.ToLower(s.Tags["title"])
	return s.Disposition["comment"] == 1 || s.Disposition["visual_impaired"] == 1 || strings.Contains(title, "commentary") || strings.Contains(title, "audio description") || strings.Contains(title, "descriptive audio")
}
func selectMobile(ctx context.Context, input string) (mobileSelection, error) {
	result := mobileSelection{audio: -1, subtitle: -1}
	b, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_streams", "-of", "json", input).Output()
	if err != nil {
		return result, fmt.Errorf("ffprobe failed: %w", err)
	}
	var p struct {
		Streams []probeStream `json:"streams"`
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return result, fmt.Errorf("ffprobe JSON: %w", err)
	}
	fmt.Fprintln(os.Stderr, "mobile: only the first video, selected audio and selected subtitle are retained; all other streams are omitted")
	var audio []probeStream
	for _, s := range p.Streams {
		if s.Type == "audio" {
			audio = append(audio, s)
		}
	}
	var chosen *probeStream
	// Prefer a default main track within the requested language.
	for i := range audio {
		s := &audio[i]
		if english(*s) && !auxiliary(*s) && (chosen == nil || s.Disposition["default"] == 1 && chosen.Disposition["default"] != 1) {
			chosen = s
		}
	}
	isEnglish := chosen != nil
	if chosen == nil {
		for i := range audio {
			s := &audio[i]
			if !auxiliary(*s) && (chosen == nil || s.Disposition["default"] == 1 && chosen.Disposition["default"] != 1) {
				chosen = s
			}
		}
	}
	if chosen == nil && len(audio) > 0 {
		chosen = &audio[0]
		fmt.Fprintln(os.Stderr, "warning: only auxiliary or unidentified audio available; using first track")
	}
	if chosen != nil {
		result.audio = chosen.Index
	} else {
		fmt.Fprintln(os.Stderr, "warning: no audio track")
	}
	if !isEnglish {
		fmt.Fprintln(os.Stderr, "warning: no identified English main audio; using default/first non-auxiliary track (original language cannot be verified)")
	}
	var sub *probeStream
	for i := range p.Streams {
		s := &p.Streams[i]
		if s.Type != "subtitle" || !english(*s) {
			continue
		}
		forced := s.Disposition["forced"] == 1
		if forced != isEnglish {
			continue
		}
		if sub == nil || s.Disposition["default"] == 1 && sub.Disposition["default"] != 1 {
			sub = s
		}
	}
	if sub == nil {
		if isEnglish {
			fmt.Fprintln(os.Stderr, "warning: no English subtitle marked forced; no subtitles selected")
		} else {
			fmt.Fprintln(os.Stderr, "warning: no non-forced English subtitle; no subtitles selected")
		}
		return result, nil
	}
	switch sub.Codec {
	case "subrip", "srt", "ass", "ssa", "mov_text", "webvtt", "text":
	default:
		return result, fmt.Errorf("selected English subtitle codec %q cannot safely convert to MP4 text; no output created", sub.Codec)
	}
	if sub.Codec == "ass" || sub.Codec == "ssa" {
		fmt.Fprintln(os.Stderr, "warning: ASS/SSA styling, positioning and effects may be lost converting to mov_text")
	}
	result.subtitle = sub.Index
	result.disposition = "default"
	if isEnglish {
		result.disposition = "default+forced"
	}
	fmt.Fprintf(os.Stderr, "mobile: audio stream %d, subtitle stream %d (%s); other tracks omitted\n", result.audio, result.subtitle, sub.Codec)
	return result, nil
}

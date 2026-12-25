package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/heinhtetzaw346/f2s-cli/internal/torrent"
)

func TestSanitizeText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "hello world", "hello world"},
		{"csi clear", "before\x1b[2Jafter", "beforeafter"},
		{"csi color", "\x1b[31mred\x1b[0m", "red"},
		{"osc title", "\x1b]0;title\x07ok", "ok"},
		{"osc st", "\x1b]0;title\x1b\\ok", "ok"},
		{"newlines", "a\nb\rc\td", "a b c d"},
		{"controls", "a\x00b\x07c\x7fd", "abcd"},
		{"bidi override", "abc\u202edef", "abcdef"},
		{"bidi isolate", "abc\u2066def", "abcdef"},
		{"invalid utf8", "a\xffb", "ab"},
		{"lone escape", "abc\x1b", "abc"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeText(tc.in); got != tc.want {
				t.Errorf("SanitizeText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestFormatStatusSanitizesFileName(t *testing.T) {
	got := FormatStatus(torrent.Stats{
		File:       "evil\x1b[2Jname.mkv",
		Downloaded: 1,
		Total:      2,
		Percent:    50,
	})
	if strings.ContainsAny(got, "\x1b\r\n") {
		t.Errorf("FormatStatus output contains control characters: %q", got)
	}
	if !strings.Contains(got, "evilname.mkv") {
		t.Errorf("FormatStatus output = %q, want sanitized filename", got)
	}
}

func TestFormatStatusShowsNoUpload(t *testing.T) {
	got := FormatStatus(torrent.Stats{File: "clip.mp4", NoUpload: true})
	if !strings.Contains(got, "no-upload") {
		t.Errorf("FormatStatus output = %q, want no-upload marker", got)
	}
	if strings.Contains(FormatStatus(torrent.Stats{File: "clip.mp4"}), "no-upload") {
		t.Error("no-upload marker shown when NoUpload is false")
	}
}

func TestPickerSanitizesItems(t *testing.T) {
	var out bytes.Buffer
	p := Picker{
		In:       strings.NewReader("1\n"),
		Out:      &out,
		LookPath: noFzf,
	}
	idx, err := p.Pick(context.Background(), []string{"bad\x1b[2Jtitle"})
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if idx != 0 {
		t.Errorf("idx = %d, want 0", idx)
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("picker output contains escape sequence: %q", out.String())
	}
	if !strings.Contains(out.String(), "badtitle") {
		t.Errorf("picker output = %q, want sanitized title", out.String())
	}
}

func TestPromptLineTooLong(t *testing.T) {
	long := strings.Repeat("a", maxInputLineBytes+1)
	if _, err := PromptLine(strings.NewReader(long), &bytes.Buffer{}, "> "); err == nil {
		t.Error("expected error for overlong input line")
	}
}

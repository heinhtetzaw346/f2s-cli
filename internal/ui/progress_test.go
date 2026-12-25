package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/heinhtetzaw346/f2s-cli/internal/torrent"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.0 KiB"},
		{1024 * 1024, "1.0 MiB"},
		{3 * 1024 * 1024 * 1024, "3.0 GiB"},
	}
	for _, tc := range tests {
		if got := FormatBytes(tc.n); got != tc.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestFormatStatus(t *testing.T) {
	st := torrent.Stats{
		File:             "episode 01.mkv",
		Downloaded:       5 * 1024 * 1024,
		Total:            10 * 1024 * 1024,
		Percent:          50,
		DownloadRate:     1024 * 1024,
		ActivePeers:      4,
		TotalPeers:       10,
		ConnectedSeeders: 2,
		BufferedAhead:    2 * 1024 * 1024,
	}
	got := FormatStatus(st)
	for _, want := range []string{
		"episode 01.mkv",
		"50.0%",
		"5.0 MiB/10.0 MiB",
		"1.0 MiB/s",
		"peers 4/10",
		"seeds 2",
		"buf 2.0 MiB",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("FormatStatus() = %q, missing %q", got, want)
		}
	}

	st.BufferedAhead = 0
	if strings.Contains(FormatStatus(st), "buf") {
		t.Error("buffer should be omitted when zero")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("short", 10); got != "short" {
		t.Errorf("truncate short = %q", got)
	}
	long := "abcdefghijklmnopqrstuvwxyz"
	got := truncate(long, 10)
	if len(got) != 10 || !strings.HasPrefix(got, "...") {
		t.Errorf("truncate long = %q, want ... prefix and length 10", got)
	}
}

func TestProgressWritesAndStops(t *testing.T) {
	var buf bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st := torrent.Stats{File: "clip.mp4", Downloaded: 10, Total: 20, Percent: 50}
	p := StartProgress(ctx, &buf, time.Hour, func() torrent.Stats { return st })
	p.Stop()

	out := buf.String()
	if !strings.Contains(out, "clip.mp4") {
		t.Errorf("progress output = %q, missing file name", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("progress output should end with newline: %q", out)
	}
	// Double Stop must be safe.
	p.Stop()
}

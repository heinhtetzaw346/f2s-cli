package torrent

import (
	"bytes"
	"io"
	"testing"
)

type memReadSeekCloser struct {
	*bytes.Reader
}

func (memReadSeekCloser) Close() error { return nil }

func TestIsVideoPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"episode.mkv", true},
		{"dir/Episode.MP4", true},
		{"show.ts", true},
		{"readme.txt", false},
		{"subs/english.ass", false},
		{"noext", false},
	}
	for _, tc := range tests {
		if got := isVideoPath(tc.path); got != tc.want {
			t.Errorf("isVideoPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestPickLargestVideo(t *testing.T) {
	files := []File{
		{Index: 0, Path: "readme.txt", Length: 10000},
		{Index: 1, Path: "episode 1.mkv", Length: 500},
		{Index: 2, Path: "extras/teaser.mp4", Length: 800},
		{Index: 3, Path: "subs/en.ass", Length: 2000},
	}
	got, err := pickLargestVideo(files)
	if err != nil {
		t.Fatalf("pickLargestVideo: %v", err)
	}
	if got.Index != 2 || got.Path != "extras/teaser.mp4" {
		t.Errorf("got %+v, want index 2 extras/teaser.mp4", got)
	}
}

func TestPickLargestVideoErrors(t *testing.T) {
	if _, err := pickLargestVideo(nil); err == nil {
		t.Error("expected error for empty file list")
	}
	if _, err := pickLargestVideo([]File{{Path: "readme.txt", Length: 10}}); err == nil {
		t.Error("expected error when no video files exist")
	}
}

func TestTrackingReaderTracksReadsAndSeeks(t *testing.T) {
	sess := &Session{}
	r := &trackingReader{
		ReadSeekCloser: memReadSeekCloser{bytes.NewReader([]byte("0123456789"))},
		session:        sess,
	}

	buf := make([]byte, 4)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "0123" {
		t.Errorf("read = %q, want 0123", buf)
	}
	if got := sess.playhead.Load(); got != 4 {
		t.Errorf("playhead = %d, want 4", got)
	}

	pos, err := r.Seek(8, io.SeekStart)
	if err != nil {
		t.Fatalf("seek: %v", err)
	}
	if pos != 8 {
		t.Errorf("seek pos = %d, want 8", pos)
	}
	n, err := r.Read(buf)
	if err != nil && err != io.EOF {
		t.Fatalf("read after seek: %v", err)
	}
	if string(buf[:n]) != "89" {
		t.Errorf("read after seek = %q, want 89", buf[:n])
	}
	if got := sess.playhead.Load(); got != 10 {
		t.Errorf("playhead after seek read = %d, want 10", got)
	}
}

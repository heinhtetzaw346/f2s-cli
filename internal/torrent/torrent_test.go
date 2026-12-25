package torrent

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestBuildClientConfig(t *testing.T) {
	cfg := buildClientConfig(Config{
		DataDir:    "/tmp/spool",
		Seed:       true,
		NoUpload:   true,
		ListenPort: 12345,
	})
	if cfg.DataDir != "/tmp/spool" {
		t.Errorf("DataDir = %q", cfg.DataDir)
	}
	if !cfg.Seed {
		t.Error("Seed = false, want true")
	}
	if !cfg.NoUpload {
		t.Error("NoUpload = false, want true")
	}
	if cfg.ListenPort != 12345 {
		t.Errorf("ListenPort = %d, want 12345", cfg.ListenPort)
	}
	if !cfg.NoDefaultPortForwarding {
		t.Error("NoDefaultPortForwarding = false, want true")
	}
	if !cfg.DisableWebtorrent {
		t.Error("DisableWebtorrent = false, want true")
	}
	if !cfg.DisableWebseeds {
		t.Error("DisableWebseeds = false, want true")
	}
	if cfg.Slogger == nil {
		t.Error("Slogger is nil, want configured logger")
	}
}

func TestBuildClientConfigDefaultsToEphemeralPort(t *testing.T) {
	cfg := buildClientConfig(Config{DataDir: "/tmp/spool"})
	if cfg.ListenPort != 0 {
		t.Errorf("ListenPort = %d, want 0 (ephemeral)", cfg.ListenPort)
	}
}

func TestIsPublicIP(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		{"8.8.8.8", true},
		{"1.1.1.1", true},
		{"2606:4700:4700::1111", true},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.169.254", false},
		{"100.64.0.1", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"255.255.255.255", false},
		{"::1", false},
		{"fe80::1", false},
		{"fc00::1", false},
	}
	for _, tc := range tests {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("bad test IP %q", tc.ip)
		}
		if got := isPublicIP(ip); got != tc.want {
			t.Errorf("isPublicIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
	if isPublicIP(nil) {
		t.Error("isPublicIP(nil) = true, want false")
	}
}

func TestValidateTorrentURL(t *testing.T) {
	ctx := context.Background()

	if _, err := validateTorrentURL(ctx, "https://1.1.1.1/file.torrent", false); err != nil {
		t.Errorf("public IP URL rejected: %v", err)
	}
	if _, err := validateTorrentURL(ctx, "http://127.0.0.1:8080/file.torrent", true); err != nil {
		t.Errorf("private URL rejected with allowPrivate=true: %v", err)
	}
	for _, raw := range []string{
		"ftp://1.1.1.1/file.torrent",
		"file:///etc/passwd",
		"https://user:pass@1.1.1.1/file.torrent",
		"https:///file.torrent",
	} {
		if _, err := validateTorrentURL(ctx, raw, true); err == nil {
			t.Errorf("validateTorrentURL(%q, true) succeeded, want error", raw)
		}
	}
	if _, err := validateTorrentURL(ctx, "http://127.0.0.1:8080/file.torrent", false); err == nil {
		t.Error("loopback URL accepted with allowPrivate=false")
	}
	if _, err := validateTorrentURL(ctx, "http://169.254.169.254/latest/meta-data/", false); err == nil {
		t.Error("link-local URL accepted with allowPrivate=false")
	}
}

func TestFetchMetaInfoRejectsPrivateURL(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, err := fetchMetaInfo(context.Background(), srv.URL+"/x.torrent", false)
	if err == nil || !strings.Contains(err.Error(), "not public") {
		t.Errorf("err = %v, want non-public rejection", err)
	}
	if hit {
		t.Error("private server was contacted with allowPrivate=false")
	}

	_, err = fetchMetaInfo(context.Background(), srv.URL+"/x.torrent", true)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("err = %v, want 404 from allowPrivate fetch", err)
	}
	if !hit {
		t.Error("expected server to be contacted with allowPrivate=true")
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

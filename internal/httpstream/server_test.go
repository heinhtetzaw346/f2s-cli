package httpstream

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

type memReader struct {
	*bytes.Reader
}

func (memReader) Close() error { return nil }

func TestServeStreamRange(t *testing.T) {
	content := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	srv, err := Start(context.Background(), Config{
		Name: "video.mp4",
		Open: func(context.Context) (io.ReadSeekCloser, error) {
			return memReader{bytes.NewReader(content)}, nil
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Range", "bytes=10-19")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusPartialContent)
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges = %q, want bytes", got)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(body) != string(content[10:20]) {
		t.Errorf("body = %q, want %q", body, content[10:20])
	}
}

func TestServeStreamFull(t *testing.T) {
	content := []byte("hello stream")
	srv, err := Start(context.Background(), Config{
		Name: "video.mkv",
		Open: func(context.Context) (io.ReadSeekCloser, error) {
			return memReader{bytes.NewReader(content)}, nil
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(body, content) {
		t.Errorf("body = %q, want %q", body, content)
	}
}

func TestServeStats(t *testing.T) {
	srv, err := Start(context.Background(), Config{
		Name: "video.mp4",
		Open: func(context.Context) (io.ReadSeekCloser, error) {
			return memReader{bytes.NewReader(nil)}, nil
		},
		Stats: func() any {
			return map[string]any{"percent": 50.0, "active_peers": 3}
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	if srv.StatsURL == "" {
		t.Fatal("StatsURL is empty")
	}
	resp, err := http.Get(srv.StatsURL)
	if err != nil {
		t.Fatalf("Get stats: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var got map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if got["percent"] != 50.0 || got["active_peers"] != 3.0 {
		t.Errorf("stats = %v", got)
	}
}

func TestStreamRequiresToken(t *testing.T) {
	srv, err := Start(context.Background(), Config{
		Name: "video.mp4",
		Open: func(context.Context) (io.ReadSeekCloser, error) {
			return memReader{bytes.NewReader([]byte("data"))}, nil
		},
		Stats: func() any { return map[string]any{"ok": true} },
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	parsed, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	origin := "http://" + parsed.URL.Host
	for _, path := range []string{"/stream", "/stats"} {
		resp, err := http.Get(origin + path)
		if err != nil {
			t.Fatalf("Get %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("unauthenticated %s status = %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestServeStreamMethodNotAllowed(t *testing.T) {
	srv, err := Start(context.Background(), Config{
		Name: "video.mp4",
		Open: func(context.Context) (io.ReadSeekCloser, error) {
			return memReader{bytes.NewReader(nil)}, nil
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusMethodNotAllowed)
	}
}

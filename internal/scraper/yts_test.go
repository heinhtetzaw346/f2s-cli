package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleYTS = `{
  "status": "ok",
  "status_message": "Query was successful",
  "data": {
    "movie_count": 1,
    "limit": 50,
    "page_number": 1,
    "movies": [
      {
        "id": 59406,
        "url": "https://yts.pw/movies/matrix-generation-2024",
        "title": "Matrix: Generation",
        "title_long": "Matrix: Generation (2024)",
        "year": 2024,
        "torrents": [
          {
            "hash": "937C8886C8FD31240898B0DE40DE9E104A926F7E",
            "quality": "720p",
            "type": "web",
            "seeds": 5,
            "peers": 6,
            "size": "487.87 MB",
            "size_bytes": 511568773,
            "url": "https://yts.pw/torrent/download/937C8886C8FD31240898B0DE40DE9E104A926F7E"
          },
          {
            "hash": "47C3A66A7D04065607F97AAB5CBFA651C136D90A",
            "quality": "1080p",
            "type": "web",
            "seeds": 11,
            "peers": 4,
            "size": "904.25 MB",
            "size_bytes": 948174848,
            "url": "https://yts.pw/torrent/download/47C3A66A7D04065607F97AAB5CBFA651C136D90A"
          }
        ]
      }
    ]
  }
}`

func TestYTSSearch(t *testing.T) {
	var gotPath, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		if ua := r.Header.Get("User-Agent"); ua != "f2s-test" {
			t.Errorf("User-Agent = %q, want f2s-test", ua)
		}
		_, _ = w.Write([]byte(sampleYTS))
	}))
	defer server.Close()

	y := &YTS{
		BaseURL:   server.URL,
		Client:    server.Client(),
		UserAgent: "f2s-test",
	}
	entries, err := y.Search(context.Background(), "matrix")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if gotPath != "/api/v2/list_movies.json" {
		t.Errorf("path = %q, want /api/v2/list_movies.json", gotPath)
	}
	for _, want := range []string{"query_term=matrix", "limit=50", "sort_by=seeds", "order_by=desc"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query = %q, missing %q", gotQuery, want)
		}
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}

	e := entries[0]
	if e.Title != "Matrix: Generation (2024) [720p web]" {
		t.Errorf("Title = %q", e.Title)
	}
	if e.Quality != "720p" || e.Season != 1 || e.Episode != 0 {
		t.Errorf("Quality/Season/Episode = %q/%d/%d", e.Quality, e.Season, e.Episode)
	}
	if e.Source != "yts" || !e.Trusted {
		t.Errorf("Source=%q Trusted=%v", e.Source, e.Trusted)
	}
	if e.Seeders != 5 || e.Leechers != 6 {
		t.Errorf("Seeders/Leechers = %d/%d", e.Seeders, e.Leechers)
	}
	if e.Size != "487.87 MB" {
		t.Errorf("Size = %q", e.Size)
	}
	if !strings.HasPrefix(e.Magnet, "magnet:?xt=urn:btih:937C8886C8FD31240898B0DE40DE9E104A926F7E") {
		t.Errorf("Magnet = %q", e.Magnet)
	}
	if e.TorrentURL != "https://yts.pw/torrent/download/937C8886C8FD31240898B0DE40DE9E104A926F7E" {
		t.Errorf("TorrentURL = %q", e.TorrentURL)
	}

	filtered := Filter(entries, FilterOptions{Quality: "1080"})
	if len(filtered) != 1 || filtered[0].Quality != "1080p" {
		t.Errorf("filtered = %+v, want only 1080p", filtered)
	}
}

func TestYTSErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"error","status_message":"Query was unsuccessful","data":{"movie_count":0,"movies":[]}}`))
	}))
	defer server.Close()

	y := &YTS{BaseURL: server.URL + "/api/v2", Client: server.Client()}
	if _, err := y.Search(context.Background(), "matrix"); err == nil || !strings.Contains(err.Error(), "Query was unsuccessful") {
		t.Errorf("err = %v, want YTS error message", err)
	}
}

func TestYTSEmptyQuery(t *testing.T) {
	y := NewYTS()
	if _, err := y.Search(context.Background(), "  "); err == nil {
		t.Error("expected error for empty query")
	}
}

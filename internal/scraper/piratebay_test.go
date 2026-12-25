package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleApibay = `[
  {
    "id": "59191690",
    "name": "Ubuntu 22.04 LTS &amp; Friends",
    "info_hash": "2C6B6858D61DA9543D4231A71DB4B1C9264B0685",
    "leechers": "11",
    "seeders": "34",
    "size": "3654957056",
    "num_files": "1",
    "username": "rjaa",
    "added": "1652877231",
    "status": "vip",
    "category": "303",
    "imdb": ""
  },
  {
    "id": "76519964",
    "name": "Movie Title 2023 1080p BluRay",
    "info_hash": "4A3F5E08BCEF825718EDA30637230585E3330599",
    "leechers": "2",
    "seeders": "61",
    "size": "6203355136",
    "status": "trusted",
    "category": "207"
  }
]`

func TestPirateBaySearch(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/q.php" {
			t.Errorf("path = %q, want /q.php", r.URL.Path)
		}
		gotQuery = r.URL.RawQuery
		if ua := r.Header.Get("User-Agent"); ua != "f2s-test" {
			t.Errorf("User-Agent = %q, want f2s-test", ua)
		}
		_, _ = w.Write([]byte(sampleApibay))
	}))
	defer server.Close()

	p := &PirateBay{
		BaseURL:   server.URL,
		Client:    server.Client(),
		UserAgent: "f2s-test",
	}
	entries, err := p.Search(context.Background(), "ubuntu")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	for _, want := range []string{"q=ubuntu", "cat=0"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query = %q, missing %q", gotQuery, want)
		}
	}

	e := entries[0]
	if e.Title != "Ubuntu 22.04 LTS & Friends" {
		t.Errorf("Title = %q", e.Title)
	}
	if e.Source != "piratebay" {
		t.Errorf("Source = %q, want piratebay", e.Source)
	}
	if e.Seeders != 34 || e.Leechers != 11 {
		t.Errorf("Seeders/Leechers = %d/%d", e.Seeders, e.Leechers)
	}
	if e.Size != "3.4 GiB" {
		t.Errorf("Size = %q, want 3.4 GiB", e.Size)
	}
	if !e.Trusted {
		t.Error("vip item should be trusted")
	}
	if !strings.HasPrefix(e.Magnet, "magnet:?xt=urn:btih:2C6B6858") {
		t.Errorf("Magnet = %q", e.Magnet)
	}

	e = entries[1]
	if e.Quality != "1080p" {
		t.Errorf("Quality = %q, want 1080p", e.Quality)
	}
	if !e.Trusted {
		t.Error("trusted item should be trusted")
	}
}

func TestPirateBayNoResultsSentinel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"0","name":"No results returned","info_hash":"0000000000000000000000000000000000000000","leechers":"0","seeders":"0","size":"0","status":"member","category":"0"}]`))
	}))
	defer server.Close()

	p := &PirateBay{BaseURL: server.URL, Client: server.Client()}
	entries, err := p.Search(context.Background(), "nothing")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %+v, want none", entries)
	}
}

func TestPirateBayEmptyQuery(t *testing.T) {
	p := NewPirateBay()
	if _, err := p.Search(context.Background(), "  "); err == nil {
		t.Error("expected error for empty query")
	}
}

func TestHumanSize(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{0, ""},
		{512, "512 B"},
		{1024, "1.0 KiB"},
		{1024 * 1024 * 1024, "1.0 GiB"},
	}
	for _, tc := range tests {
		if got := humanSize(tc.n); got != tc.want {
			t.Errorf("humanSize(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

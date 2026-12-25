package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleRSS = `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:nyaa="https://nyaa.si/xmlns/nyaa">
  <channel>
    <title>Nyaa - Search results</title>
    <item>
      <title>[SubsPlease] One Piece - 1122 (1080p) [HEVC].mkv</title>
      <link>https://nyaa.si/download/1001.torrent</link>
      <guid isPermaLink="true">https://nyaa.si/view/1001</guid>
      <pubDate>Mon, 01 Jan 2024 00:00:00 +0000</pubDate>
      <nyaa:seeders>120</nyaa:seeders>
      <nyaa:leechers>15</nyaa:leechers>
      <nyaa:infoHash>0123456789abcdef0123456789abcdef01234567</nyaa:infoHash>
      <nyaa:category>Anime - English-translated</nyaa:category>
      <nyaa:size>1.4 GiB</nyaa:size>
      <nyaa:trusted>Yes</nyaa:trusted>
    </item>
    <item>
      <title>[OtherGroup] One Piece S02E05 [720p]</title>
      <link>https://nyaa.si/download/1002.torrent</link>
      <nyaa:seeders>40</nyaa:seeders>
      <nyaa:leechers>2</nyaa:leechers>
      <nyaa:infoHash>abcdef0123456789abcdef0123456789abcdef01</nyaa:infoHash>
      <nyaa:category>Anime - English-translated</nyaa:category>
      <nyaa:size>500 MiB</nyaa:size>
      <nyaa:trusted>No</nyaa:trusted>
    </item>
  </channel>
</rss>`

func TestParseRSS(t *testing.T) {
	entries, err := ParseRSS(strings.NewReader(sampleRSS))
	if err != nil {
		t.Fatalf("ParseRSS: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}

	e := entries[0]
	if e.Title != "[SubsPlease] One Piece - 1122 (1080p) [HEVC].mkv" {
		t.Errorf("Title = %q", e.Title)
	}
	if e.Fansub != "SubsPlease" {
		t.Errorf("Fansub = %q, want SubsPlease", e.Fansub)
	}
	if e.Quality != "1080p" {
		t.Errorf("Quality = %q, want 1080p", e.Quality)
	}
	if e.Season != 1 || e.Episode != 1122 {
		t.Errorf("Season/Episode = %d/%d, want 1/1122", e.Season, e.Episode)
	}
	if e.Seeders != 120 || e.Leechers != 15 {
		t.Errorf("Seeders/Leechers = %d/%d", e.Seeders, e.Leechers)
	}
	if !e.Trusted {
		t.Error("Trusted = false, want true")
	}
	if e.Size != "1.4 GiB" {
		t.Errorf("Size = %q", e.Size)
	}
	if !strings.HasPrefix(e.Magnet, "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567") {
		t.Errorf("Magnet = %q", e.Magnet)
	}
	if e.TorrentURL != "https://nyaa.si/download/1001.torrent" {
		t.Errorf("TorrentURL = %q", e.TorrentURL)
	}

	e = entries[1]
	if e.Fansub != "OtherGroup" || e.Quality != "720p" || e.Season != 2 || e.Episode != 5 {
		t.Errorf("parsed second entry = %+v", e)
	}
	if e.Trusted {
		t.Error("second entry should not be trusted")
	}
}

func TestParseTitleVariants(t *testing.T) {
	tests := []struct {
		title   string
		fansub  string
		quality string
		season  int
		episode int
	}{
		{"[Group] Show - 12v2 [1080p]", "Group", "1080p", 1, 12},
		{"[Group] Show Season 3 - 04 [720p]", "Group", "720p", 3, 4},
		{"[Group] Show S02E05 [1080p]", "Group", "1080p", 2, 5},
		{"[Group] Show Episode 7 (480p)", "Group", "480p", 1, 7},
		{"Movie Title (2160p)", "", "2160p", 1, 0},
		{"no metadata here", "", "", 1, 0},
	}
	for _, tc := range tests {
		e := Entry{Title: tc.title}
		parseTitle(&e)
		if e.Fansub != tc.fansub || e.Quality != tc.quality || e.Season != tc.season || e.Episode != tc.episode {
			t.Errorf("parseTitle(%q) = fansub %q quality %q S%dE%d; want %q %q S%dE%d",
				tc.title, e.Fansub, e.Quality, e.Season, e.Episode,
				tc.fansub, tc.quality, tc.season, tc.episode)
		}
	}
}

func TestFilter(t *testing.T) {
	entries := []Entry{
		{Title: "a", Quality: "720p", Season: 1, Episode: 5, Seeders: 10},
		{Title: "b", Quality: "1080p", Season: 1, Episode: 5, Seeders: 50},
		{Title: "c", Quality: "1080p", Season: 2, Episode: 1, Seeders: 100, Trusted: true},
		{Title: "d", Quality: "1080p", Season: 1, Episode: 6, Seeders: 100},
	}

	got := Filter(entries, FilterOptions{})
	if len(got) != 4 {
		t.Fatalf("unfiltered len = %d, want 4", len(got))
	}
	if got[0].Title != "c" || got[1].Title != "d" {
		t.Errorf("sort order = %q, %q", got[0].Title, got[1].Title)
	}

	got = Filter(entries, FilterOptions{Quality: "1080", Season: 1, Episode: 5})
	if len(got) != 1 || got[0].Title != "b" {
		t.Errorf("filtered = %+v, want only b", got)
	}

	got = Filter(entries, FilterOptions{Quality: "1080p", Season: 2})
	if len(got) != 1 || got[0].Title != "c" {
		t.Errorf("season filter = %+v, want only c", got)
	}

	if got := Filter(entries, FilterOptions{Quality: "480p"}); len(got) != 0 {
		t.Errorf("unexpected quality matches: %+v", got)
	}
}

func TestNyaaSearch(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		if ua := r.Header.Get("User-Agent"); ua != "f2s-test" {
			t.Errorf("User-Agent = %q, want f2s-test", ua)
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleRSS))
	}))
	defer server.Close()

	n := &Nyaa{
		BaseURL:   server.URL + "/",
		Client:    server.Client(),
		UserAgent: "f2s-test",
	}
	entries, err := n.Search(context.Background(), "one piece")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("len(entries) = %d, want 2", len(entries))
	}
	for _, want := range []string{"page=rss", "q=one+piece", "c=1_0", "s=seeders", "o=desc"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query = %q, missing %q", gotQuery, want)
		}
	}
}

func TestNyaaSearchEmptyQuery(t *testing.T) {
	n := NewNyaa()
	if _, err := n.Search(context.Background(), "  "); err == nil {
		t.Error("expected error for empty query")
	}
}

func TestIsValidInfoHash(t *testing.T) {
	tests := []struct {
		hash string
		want bool
	}{
		{strings.Repeat("a", 40), true},
		{strings.Repeat("A", 40), true},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("A", 32), true},
		{strings.Repeat("g", 40), false},
		{"abc", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := isValidInfoHash(tc.hash); got != tc.want {
			t.Errorf("isValidInfoHash(%q) = %v, want %v", tc.hash, got, tc.want)
		}
	}
	if got := magnetFor("not-a-hash", "title"); got != "" {
		t.Errorf("magnetFor invalid hash = %q, want empty", got)
	}
}

func TestParseRSSDropsInvalidInfoHash(t *testing.T) {
	rss := `<rss xmlns:nyaa="https://nyaa.si/xmlns/nyaa"><channel><item>
		<title>[Group] Show - 01 [1080p]</title>
		<link>https://nyaa.si/download/1.torrent</link>
		<nyaa:infoHash>bad-hash</nyaa:infoHash>
		<nyaa:seeders>5</nyaa:seeders>
	</item></channel></rss>`
	entries, err := ParseRSS(strings.NewReader(rss))
	if err != nil {
		t.Fatalf("ParseRSS: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, want 1", len(entries))
	}
	if entries[0].InfoHash != "" || entries[0].Magnet != "" {
		t.Errorf("invalid hash retained: InfoHash=%q Magnet=%q", entries[0].InfoHash, entries[0].Magnet)
	}
}

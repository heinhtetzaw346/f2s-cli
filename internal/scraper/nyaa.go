package scraper

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultNyaaBaseURL is the Nyaa homepage used for RSS searches.
const DefaultNyaaBaseURL = "https://nyaa.si/"

const maxRSSBytes = 8 << 20

// Nyaa searches Nyaa.si through its RSS feed.
type Nyaa struct {
	BaseURL   string
	Client    *http.Client
	UserAgent string
}

// NewNyaa returns a Nyaa searcher with sensible defaults.
func NewNyaa() *Nyaa {
	return &Nyaa{
		BaseURL:   DefaultNyaaBaseURL,
		Client:    &http.Client{Timeout: 20 * time.Second},
		UserAgent: "f2s-cli/0.1",
	}
}

func init() {
	Register("nyaa", func() Source { return NewNyaa() })
}

// Name implements Source.
func (n *Nyaa) Name() string { return "nyaa" }

// Search queries Nyaa's anime category and returns parsed entries.
func (n *Nyaa) Search(ctx context.Context, query string) ([]Entry, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("scraper: empty query")
	}

	base := n.BaseURL
	if base == "" {
		base = DefaultNyaaBaseURL
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("scraper: parse base URL %q: %w", base, err)
	}

	q := u.Query()
	q.Set("page", "rss")
	q.Set("q", query)
	q.Set("c", "1_0") // Anime
	q.Set("f", "0")
	q.Set("s", "seeders")
	q.Set("o", "desc")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("scraper: build request: %w", err)
	}
	if n.UserAgent != "" {
		req.Header.Set("User-Agent", n.UserAgent)
	}

	client := n.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("scraper: search Nyaa: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scraper: search Nyaa: unexpected status %s", resp.Status)
	}

	entries, err := ParseRSS(io.LimitReader(resp.Body, maxRSSBytes))
	if err != nil {
		return nil, err
	}
	return entries, nil
}

type rssFeed struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title    string `xml:"title"`
	Link     string `xml:"link"`
	Seeders  string `xml:"seeders"`
	Leechers string `xml:"leechers"`
	InfoHash string `xml:"infoHash"`
	Size     string `xml:"size"`
	Category string `xml:"category"`
	Trusted  string `xml:"trusted"`
}

// ParseRSS parses a Nyaa RSS feed into entries.
func ParseRSS(r io.Reader) ([]Entry, error) {
	var feed rssFeed
	if err := xml.NewDecoder(r).Decode(&feed); err != nil {
		return nil, fmt.Errorf("scraper: parse RSS: %w", err)
	}

	entries := make([]Entry, 0, len(feed.Channel.Items))
	for _, it := range feed.Channel.Items {
		title := strings.TrimSpace(it.Title)
		infoHash := strings.TrimSpace(it.InfoHash)
		if !isValidInfoHash(infoHash) {
			infoHash = ""
		}
		e := Entry{
			Title:      title,
			Magnet:     magnetFor(infoHash, title),
			TorrentURL: strings.TrimSpace(it.Link),
			InfoHash:   infoHash,
			Size:       strings.TrimSpace(it.Size),
			Category:   strings.TrimSpace(it.Category),
			Source:     "nyaa",
			Seeders:    atoi(strings.TrimSpace(it.Seeders)),
			Leechers:   atoi(strings.TrimSpace(it.Leechers)),
			Trusted:    strings.EqualFold(strings.TrimSpace(it.Trusted), "yes"),
		}
		if e.Title == "" && e.Magnet == "" && e.TorrentURL == "" {
			continue
		}
		parseTitle(&e)
		entries = append(entries, e)
	}
	return entries, nil
}

func magnetFor(infoHash, title string) string {
	if infoHash == "" || !isValidInfoHash(infoHash) {
		return ""
	}
	m := "magnet:?xt=urn:btih:" + infoHash
	if title != "" {
		m += "&dn=" + url.QueryEscape(title)
	}
	return m
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

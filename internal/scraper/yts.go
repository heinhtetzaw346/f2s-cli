package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultYTSBaseURL is the YTS API origin. The API notice points clients at
// this endpoint; override YTS.BaseURL if it moves again.
const DefaultYTSBaseURL = "https://movies-api.accel.li"

const (
	ytsMoviesPath      = "/api/v2/list_movies.json"
	maxYTSResponseSize = 8 << 20
)

// YTS searches YTS/YIFY movie torrents through the YTS API v2.
type YTS struct {
	BaseURL   string
	Client    *http.Client
	UserAgent string
}

// NewYTS returns a YTS searcher with default settings.
func NewYTS() *YTS {
	return &YTS{
		BaseURL:   DefaultYTSBaseURL,
		Client:    &http.Client{Timeout: 20 * time.Second},
		UserAgent: "f2s-cli/0.1",
	}
}

func init() {
	Register("yts", func() Source { return NewYTS() })
}

// Name implements Source.
func (y *YTS) Name() string { return "yts" }

type ytsResponse struct {
	Status        string `json:"status"`
	StatusMessage string `json:"status_message"`
	Data          struct {
		MovieCount int        `json:"movie_count"`
		Movies     []ytsMovie `json:"movies"`
	} `json:"data"`
}

type ytsMovie struct {
	ID        int          `json:"id"`
	Title     string       `json:"title"`
	TitleLong string       `json:"title_long"`
	Year      int          `json:"year"`
	Torrents  []ytsTorrent `json:"torrents"`
}

type ytsTorrent struct {
	Hash      string `json:"hash"`
	Quality   string `json:"quality"`
	Type      string `json:"type"`
	Seeds     int    `json:"seeds"`
	Peers     int    `json:"peers"`
	Size      string `json:"size"`
	SizeBytes int64  `json:"size_bytes"`
	URL       string `json:"url"`
}

// Search queries YTS for movies and expands each available torrent quality
// into its own Entry.
func (y *YTS) Search(ctx context.Context, query string) ([]Entry, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("scraper: empty query")
	}

	base := y.BaseURL
	if base == "" {
		base = DefaultYTSBaseURL
	}
	base = strings.TrimRight(base, "/")
	if !strings.HasSuffix(base, "/api/v2") {
		base += "/api/v2"
	}
	u, err := url.Parse(base + "/list_movies.json")
	if err != nil {
		return nil, fmt.Errorf("scraper: parse YTS base URL %q: %w", y.BaseURL, err)
	}
	q := u.Query()
	q.Set("query_term", query)
	q.Set("limit", "50")
	q.Set("sort_by", "seeds")
	q.Set("order_by", "desc")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("scraper: build request: %w", err)
	}
	if y.UserAgent != "" {
		req.Header.Set("User-Agent", y.UserAgent)
	}

	client := y.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("scraper: search YTS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scraper: search YTS: unexpected status %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxYTSResponseSize))
	if err != nil {
		return nil, fmt.Errorf("scraper: read YTS response: %w", err)
	}

	var parsed ytsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("scraper: parse YTS JSON: %w", err)
	}
	if parsed.Status != "" && !strings.EqualFold(parsed.Status, "ok") {
		msg := strings.TrimSpace(parsed.StatusMessage)
		if msg == "" {
			msg = parsed.Status
		}
		return nil, fmt.Errorf("scraper: YTS error: %s", msg)
	}

	var entries []Entry
	for _, movie := range parsed.Data.Movies {
		baseTitle := strings.TrimSpace(movie.TitleLong)
		if baseTitle == "" {
			baseTitle = strings.TrimSpace(movie.Title)
			if movie.Year > 0 {
				baseTitle = fmt.Sprintf("%s (%d)", baseTitle, movie.Year)
			}
		}

		for _, t := range movie.Torrents {
			hash := strings.TrimSpace(t.Hash)
			if hash == "" || strings.Trim(hash, "0") == "" || !isValidInfoHash(hash) {
				continue
			}
			quality := strings.ToLower(strings.TrimSpace(t.Quality))
			title := baseTitle
			if quality != "" {
				title += " [" + quality
				if typ := strings.TrimSpace(t.Type); typ != "" {
					title += " " + typ
				}
				title += "]"
			}

			size := strings.TrimSpace(t.Size)
			if size == "" {
				size = humanSize(t.SizeBytes)
			}

			entries = append(entries, Entry{
				Title:      title,
				Magnet:     magnetFor(hash, title),
				TorrentURL: strings.TrimSpace(t.URL),
				InfoHash:   hash,
				Size:       size,
				Category:   "Movies",
				Source:     "yts",
				Seeders:    t.Seeds,
				Leechers:   t.Peers,
				Trusted:    true,
				Quality:    quality,
				Season:     1,
			})
		}
	}
	return entries, nil
}

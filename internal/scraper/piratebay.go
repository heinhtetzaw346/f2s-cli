package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultApibayBaseURL is the default The Pirate Bay JSON API endpoint.
const DefaultApibayBaseURL = "https://apibay.org"

const maxPirateBayBytes = 8 << 20

// PirateBay searches The Pirate Bay through the apibay.org JSON API.
type PirateBay struct {
	BaseURL   string
	Client    *http.Client
	UserAgent string
}

// NewPirateBay returns a Pirate Bay searcher with default settings.
func NewPirateBay() *PirateBay {
	return &PirateBay{
		BaseURL:   DefaultApibayBaseURL,
		Client:    &http.Client{Timeout: 20 * time.Second},
		UserAgent: "f2s-cli/0.1",
	}
}

func init() {
	Register("piratebay", func() Source { return NewPirateBay() })
}

// Name implements Source.
func (p *PirateBay) Name() string { return "piratebay" }

type apibayItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	InfoHash string `json:"info_hash"`
	Leechers string `json:"leechers"`
	Seeders  string `json:"seeders"`
	Size     string `json:"size"`
	Status   string `json:"status"`
	Category string `json:"category"`
	Added    string `json:"added"`
}

// Search queries apibay.org across all categories.
func (p *PirateBay) Search(ctx context.Context, query string) ([]Entry, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("scraper: empty query")
	}

	base := p.BaseURL
	if base == "" {
		base = DefaultApibayBaseURL
	}
	u, err := url.Parse(strings.TrimRight(base, "/") + "/q.php")
	if err != nil {
		return nil, fmt.Errorf("scraper: parse Pirate Bay base URL %q: %w", base, err)
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("cat", "0")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("scraper: build request: %w", err)
	}
	if p.UserAgent != "" {
		req.Header.Set("User-Agent", p.UserAgent)
	}

	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("scraper: search Pirate Bay: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scraper: search Pirate Bay: unexpected status %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPirateBayBytes))
	if err != nil {
		return nil, fmt.Errorf("scraper: read Pirate Bay response: %w", err)
	}

	var items []apibayItem
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("scraper: parse Pirate Bay JSON: %w", err)
	}

	entries := make([]Entry, 0, len(items))
	for _, it := range items {
		// apibay returns a sentinel row when there are no results.
		if it.ID == "0" || strings.EqualFold(it.Name, "No results returned") {
			continue
		}
		infoHash := strings.TrimSpace(it.InfoHash)
		if infoHash == "" || strings.Trim(infoHash, "0") == "" || !isValidInfoHash(infoHash) {
			continue
		}

		title := strings.TrimSpace(html.UnescapeString(it.Name))
		sizeBytes, _ := strconv.ParseInt(strings.TrimSpace(it.Size), 10, 64)
		e := Entry{
			Title:    title,
			Magnet:   magnetFor(infoHash, title),
			InfoHash: infoHash,
			Size:     humanSize(sizeBytes),
			Category: strings.TrimSpace(it.Category),
			Source:   "piratebay",
			Seeders:  atoi(strings.TrimSpace(it.Seeders)),
			Leechers: atoi(strings.TrimSpace(it.Leechers)),
			Trusted:  strings.EqualFold(it.Status, "trusted") || strings.EqualFold(it.Status, "vip"),
		}
		parseTitle(&e)
		entries = append(entries, e)
	}
	return entries, nil
}

func humanSize(n int64) string {
	if n <= 0 {
		return ""
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := [...]string{"B", "KiB", "MiB", "GiB", "TiB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

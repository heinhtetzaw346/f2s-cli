// Package scraper searches indexers (Nyaa RSS first) and resolves direct
// magnet/torrent sources.
package scraper

import (
	"encoding/base32"
	"encoding/hex"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Entry is a single search result from an indexer.
type Entry struct {
	Title      string
	Magnet     string
	TorrentURL string
	InfoHash   string
	Size       string
	Category   string
	Source     string
	Seeders    int
	Leechers   int
	Trusted    bool

	// Metadata parsed from Title.
	Fansub  string
	Quality string
	Season  int // defaults to 1 when not indicated
	Episode int // 0 when unknown
}

// FilterOptions narrows search results.
type FilterOptions struct {
	Quality string
	Season  int
	Episode int
}

var (
	qualityRe        = regexp.MustCompile(`(?i)\b(\d{3,4}p)\b`)
	seasonEpisodeRe  = regexp.MustCompile(`(?i)\bS(\d{1,2})E(\d{1,3})\b`)
	seasonRe         = regexp.MustCompile(`(?i)\bS(\d{1,2})\b`)
	seasonWordRe     = regexp.MustCompile(`(?i)\bseason\s*(\d{1,2})\b`)
	episodeBracketRe = regexp.MustCompile(`\s-\s(\d{1,4})(?:v\d)?(?:\s|\[|\(|$)`)
	episodeWordRe    = regexp.MustCompile(`(?i)\b(?:episode|ep)\.?\s*(\d{1,4})\b`)
)

// isValidInfoHash accepts BitTorrent v1 hex hashes (40 chars), v2 hex hashes
// (64 chars), and v1 base32 hashes (32 chars).
func isValidInfoHash(hash string) bool {
	switch len(hash) {
	case 40, 64:
		_, err := hex.DecodeString(hash)
		return err == nil
	case 32:
		_, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(hash))
		return err == nil
	default:
		return false
	}
}

// NormalizeQuality lowercases a quality hint and adds the trailing "p" when
// the user passed just a number (for example "1080" -> "1080p").
func NormalizeQuality(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return ""
	}
	if _, err := strconv.Atoi(q); err == nil {
		q += "p"
	}
	return q
}

// Filter applies quality/season/episode filters and sorts by seeders
// (descending), preferring trusted releases on ties.
func Filter(entries []Entry, opts FilterOptions) []Entry {
	wantQuality := NormalizeQuality(opts.Quality)

	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if wantQuality != "" && strings.ToLower(e.Quality) != wantQuality {
			continue
		}
		if opts.Season > 0 && e.Season != opts.Season {
			continue
		}
		if opts.Episode > 0 && e.Episode != opts.Episode {
			continue
		}
		out = append(out, e)
	}

	sortEntries(out)
	return out
}

func sortEntries(entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Seeders != entries[j].Seeders {
			return entries[i].Seeders > entries[j].Seeders
		}
		if entries[i].Trusted != entries[j].Trusted {
			return entries[i].Trusted
		}
		return entries[i].Title < entries[j].Title
	})
}

func parseTitle(e *Entry) {
	e.Fansub = parseFansub(e.Title)
	e.Quality = parseQuality(e.Title)
	e.Season, e.Episode = parseSeasonEpisode(e.Title)
}

func parseFansub(title string) string {
	t := strings.TrimSpace(title)
	if !strings.HasPrefix(t, "[") {
		return ""
	}
	end := strings.Index(t, "]")
	if end <= 1 {
		return ""
	}
	return strings.TrimSpace(t[1:end])
}

func parseQuality(title string) string {
	m := qualityRe.FindStringSubmatch(title)
	if len(m) < 2 {
		return ""
	}
	return strings.ToLower(m[1])
}

func parseSeasonEpisode(title string) (season, episode int) {
	season = 1

	if m := seasonEpisodeRe.FindStringSubmatch(title); len(m) == 3 {
		s, _ := strconv.Atoi(m[1])
		ep, _ := strconv.Atoi(m[2])
		if s > 0 {
			season = s
		}
		episode = ep
		return season, episode
	}

	if m := seasonWordRe.FindStringSubmatch(title); len(m) == 2 {
		if s, err := strconv.Atoi(m[1]); err == nil && s > 0 {
			season = s
		}
	} else if m := seasonRe.FindStringSubmatch(title); len(m) == 2 {
		if s, err := strconv.Atoi(m[1]); err == nil && s > 0 {
			season = s
		}
	}

	for _, re := range []*regexp.Regexp{episodeBracketRe, episodeWordRe} {
		if m := re.FindStringSubmatch(title); len(m) == 2 {
			if ep, err := strconv.Atoi(m[1]); err == nil && ep >= 0 {
				episode = ep
				break
			}
		}
	}
	return season, episode
}

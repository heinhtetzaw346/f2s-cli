package scraper

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Source is a searchable torrent indexer. New indexers implement this
// interface and register themselves in an init function (see nyaa.go and
// piratebay.go for examples).
type Source interface {
	// Name is the identifier used with --source.
	Name() string
	// Search returns matches for query. Entry.Source may be left empty;
	// SearchAll fills it in with Name().
	Search(ctx context.Context, query string) ([]Entry, error)
}

// Factory constructs a Source.
type Factory func() Source

var (
	registryMu sync.RWMutex
	registry   = map[string]Factory{}
)

// Register adds a source factory under name. It panics on duplicate or
// invalid registrations, which are programming errors at init time.
func Register(name string, factory Factory) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		panic("scraper: Register with empty name")
	}
	if factory == nil {
		panic("scraper: Register nil factory for " + name)
	}

	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := registry[name]; exists {
		panic("scraper: duplicate source " + name)
	}
	registry[name] = factory
}

// Names returns the registered source names in sorted order.
func Names() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()

	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// NewSource looks up and instantiates a registered source by name.
func NewSource(name string) (Source, error) {
	name = strings.ToLower(strings.TrimSpace(name))

	registryMu.RLock()
	factory, ok := registry[name]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown source %q (available: %s)", name, strings.Join(Names(), ", "))
	}
	return factory(), nil
}

// Resolve parses a comma-separated list of source names into instances. An
// empty list defaults to "nyaa". Duplicate names are ignored.
func Resolve(list string) ([]Source, error) {
	if strings.TrimSpace(list) == "" {
		list = "nyaa"
	}

	seen := make(map[string]bool)
	var sources []Source
	for _, raw := range strings.Split(list, ",") {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true

		src, err := NewSource(name)
		if err != nil {
			return nil, err
		}
		sources = append(sources, src)
	}
	if len(sources) == 0 {
		return nil, errors.New("scraper: no sources selected")
	}
	return sources, nil
}

// SearchAll queries all sources concurrently, tags entries with their source,
// deduplicates by info hash (falling back to magnet or title), and sorts by
// seeders. Per-source failures are returned as errors without discarding
// results from the other sources.
func SearchAll(ctx context.Context, sources []Source, query string) ([]Entry, []error) {
	type result struct {
		source  Source
		entries []Entry
		err     error
	}

	ch := make(chan result, len(sources))
	for _, src := range sources {
		go func(src Source) {
			entries, err := src.Search(ctx, query)
			ch <- result{source: src, entries: entries, err: err}
		}(src)
	}

	var (
		all  []Entry
		errs []error
	)
	for range sources {
		r := <-ch
		if r.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r.source.Name(), r.err))
			continue
		}
		for _, e := range r.entries {
			e.Source = r.source.Name()
			all = append(all, e)
		}
	}

	all = dedupeEntries(all)
	sortEntries(all)
	return all, errs
}

func dedupeEntries(entries []Entry) []Entry {
	index := make(map[string]int, len(entries))
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		key := strings.ToLower(e.InfoHash)
		if key == "" {
			key = strings.ToLower(e.Magnet)
		}
		if key == "" {
			key = strings.ToLower(e.Title)
		}
		if i, ok := index[key]; ok {
			if betterEntry(e, out[i]) {
				out[i] = e
			}
			continue
		}
		index[key] = len(out)
		out = append(out, e)
	}
	return out
}

func betterEntry(a, b Entry) bool {
	if a.Seeders != b.Seeders {
		return a.Seeders > b.Seeders
	}
	return a.Trusted && !b.Trusted
}

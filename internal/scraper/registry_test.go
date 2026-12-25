package scraper

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeSource struct {
	name    string
	entries []Entry
	err     error
}

func (f fakeSource) Name() string { return f.name }
func (f fakeSource) Search(context.Context, string) ([]Entry, error) {
	return f.entries, f.err
}

func TestRegistryContainsBuiltins(t *testing.T) {
	names := Names()
	for _, want := range []string{"nyaa", "piratebay", "yts"} {
		found := false
		for _, got := range names {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Names() = %v, missing %q", names, want)
		}
	}
}

func TestResolve(t *testing.T) {
	sources, err := Resolve("")
	if err != nil {
		t.Fatalf("Resolve empty: %v", err)
	}
	if len(sources) != 1 || sources[0].Name() != "nyaa" {
		t.Errorf("default sources = %v, want [nyaa]", sourceNames(sources))
	}

	sources, err = Resolve("nyaa, piratebay, Nyaa")
	if err != nil {
		t.Fatalf("Resolve list: %v", err)
	}
	if got := strings.Join(sourceNames(sources), ","); got != "nyaa,piratebay" {
		t.Errorf("resolved = %q, want nyaa,piratebay", got)
	}

	if _, err := Resolve("nyaa,doesnotexist"); err == nil || !strings.Contains(err.Error(), "unknown source") {
		t.Errorf("expected unknown-source error, got %v", err)
	}
	if _, err := Resolve(","); err == nil {
		t.Error("expected error for empty source list entries")
	}
}

func sourceNames(sources []Source) []string {
	names := make([]string, len(sources))
	for i, src := range sources {
		names[i] = src.Name()
	}
	return names
}

func TestSearchAllAggregatesDedupesAndTags(t *testing.T) {
	srcA := fakeSource{
		name: "a",
		entries: []Entry{
			{Title: "shared", InfoHash: "ABC", Seeders: 10},
			{Title: "only-a", InfoHash: "DEF", Seeders: 5},
		},
	}
	srcB := fakeSource{
		name: "b",
		entries: []Entry{
			{Title: "shared-better", InfoHash: "abc", Seeders: 50, Trusted: true},
			{Title: "only-b", Magnet: "magnet:?xt=urn:btih:999", Seeders: 20},
		},
	}
	srcC := fakeSource{name: "c", err: errors.New("boom")}

	entries, errs := SearchAll(context.Background(), []Source{srcA, srcB, srcC}, "q")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "c: boom") {
		t.Errorf("errs = %v, want one c: boom", errs)
	}
	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want 3: %+v", len(entries), entries)
	}
	if entries[0].Title != "shared-better" || entries[0].Source != "b" {
		t.Errorf("first entry = %+v, want shared-better from b", entries[0])
	}
	if entries[1].Title != "only-b" || entries[1].Source != "b" {
		t.Errorf("second entry = %+v, want only-b from b", entries[1])
	}
	if entries[2].Title != "only-a" || entries[2].Source != "a" {
		t.Errorf("third entry = %+v, want only-a from a", entries[2])
	}
}

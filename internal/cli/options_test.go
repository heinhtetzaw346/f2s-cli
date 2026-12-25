package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseDefaults(t *testing.T) {
	opts, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse(nil): %v", err)
	}
	if opts.Mode != ModeInteractive {
		t.Errorf("Mode = %v, want ModeInteractive", opts.Mode)
	}
	if opts.Player != PlayerMPV {
		t.Errorf("Player = %q, want %q", opts.Player, PlayerMPV)
	}
	if opts.Sources != "" {
		t.Errorf("Sources = %q, want empty (resolved from config/default later)", opts.Sources)
	}
}

func TestParseDirect(t *testing.T) {
	const magnet = "magnet:?xt=urn:btih:0123456789abcdef"
	opts, err := Parse([]string{magnet})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Mode != ModeDirect || opts.Source != magnet {
		t.Errorf("got Mode=%v Source=%q", opts.Mode, opts.Source)
	}
}

func TestParseAllFlags(t *testing.T) {
	opts, err := Parse([]string{
		"-d", "--keep", "--seed", "--no-upload", "--vlc",
		"-q", "1080p", "-s", "2", "-e=7",
		"--source", "nyaa,piratebay",
		"--resolver", "https://example.com/resolve",
		"magnet:?xt=urn:btih:0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := Options{
		Mode:         ModeDirect,
		Source:       "magnet:?xt=urn:btih:0123456789abcdef",
		DownloadOnly: true,
		Player:       PlayerVLC,
		Quality:      "1080p",
		Season:       2,
		Episode:      7,
		Keep:         true,
		Seed:         true,
		NoUpload:     true,
		NoUploadSet:  true,
		Sources:      "nyaa,piratebay",
		Resolver:     "https://example.com/resolve",
	}
	if !reflect.DeepEqual(opts, want) {
		t.Errorf("opts = %+v\nwant   %+v", opts, want)
	}
}

func TestParseInterspersedFlags(t *testing.T) {
	opts, err := Parse([]string{"search", "one", "piece", "--quality", "720p", "-s", "1"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Mode != ModeSearch {
		t.Errorf("Mode = %v, want ModeSearch", opts.Mode)
	}
	if opts.Query != "one piece" {
		t.Errorf("Query = %q, want %q", opts.Query, "one piece")
	}
	if opts.Quality != "720p" || opts.Season != 1 {
		t.Errorf("Quality=%q Season=%d", opts.Quality, opts.Season)
	}
}

func TestParsePlayerFlagValidation(t *testing.T) {
	opts, err := Parse([]string{"--player", "mpv", "magnet:x"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Player != PlayerMPV {
		t.Errorf("Player = %q", opts.Player)
	}

	if _, err := Parse([]string{"--player", "mplayer", "magnet:x"}); err == nil {
		t.Error("expected error for unknown player")
	}
}

func TestParseFlagTerminator(t *testing.T) {
	opts, err := Parse([]string{"--", "-weird-source"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Mode != ModeDirect || opts.Source != "-weird-source" {
		t.Errorf("got Mode=%v Source=%q", opts.Mode, opts.Source)
	}

	if _, err := Parse([]string{"--", "--vlc"}); err != nil {
		t.Errorf("-- should stop flag parsing: %v", err)
	}

	opts, err = Parse([]string{"--", "search", "--not-a-flag"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Mode != ModeSearch || opts.Query != "--not-a-flag" {
		t.Errorf("got Mode=%v Query=%q", opts.Mode, opts.Query)
	}
}

func TestParseHelpAndVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"help", []string{"--help", "extra", "args"}},
		{"short help", []string{"-h", "--player", "bogus"}},
		{"version", []string{"--version", "extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := Parse(tc.args)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tc.args, err)
			}
			if !opts.Help && !opts.Version {
				t.Errorf("expected Help or Version to be set: %+v", opts)
			}
		})
	}
}

func TestParseNoUploadExplicitFalse(t *testing.T) {
	opts, err := Parse([]string{"--no-upload=false"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.NoUpload {
		t.Error("NoUpload = true, want false")
	}
	if !opts.NoUploadSet {
		t.Error("NoUploadSet = false, want true")
	}
}

func TestParseListSources(t *testing.T) {
	opts, err := Parse([]string{"--list-sources", "ignored"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !opts.ListSources {
		t.Error("ListSources = false, want true")
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{"unknown flag", []string{"--bogus"}, "unknown flag"},
		{"missing value", []string{"-q"}, "needs a value"},
		{"missing value long", []string{"--season"}, "needs a value"},
		{"missing source", []string{"--source"}, "needs a value"},
		{"empty source", []string{"--source="}, "non-empty value"},
		{"bad season", []string{"-s", "0"}, "positive integer"},
		{"bad episode", []string{"-e", "abc"}, "positive integer"},
		{"search no query", []string{"search"}, "needs a query"},
		{"search blank query", []string{"search", "   "}, "needs a query"},
		{"extra args", []string{"magnet:x", "extra"}, "unexpected extra arguments"},
		{"bad bool", []string{"--vlc=maybe"}, "invalid value"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.args)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want error containing %q", tc.args, tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error = %q, want substring %q", err, tc.wantSub)
			}
		})
	}
}

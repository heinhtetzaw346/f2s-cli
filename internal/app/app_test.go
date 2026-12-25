package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"f2s-cli/internal/scraper"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code = Run(context.Background(), args, &out, &errBuf, "test-version")
	return code, out.String(), errBuf.String()
}

func TestRunHelp(t *testing.T) {
	code, stdout, stderr := run(t, "--help")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d (stderr: %s)", code, ExitOK, stderr)
	}
	if !strings.Contains(stdout, "Usage:") || !strings.Contains(stdout, "f2s") {
		t.Errorf("help output missing usage: %q", stdout)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
}

func TestRunVersion(t *testing.T) {
	code, stdout, stderr := run(t, "--version")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d", code, ExitOK)
	}
	if stdout != "f2s test-version\n" {
		t.Errorf("stdout = %q", stdout)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
}

func TestRunUsageError(t *testing.T) {
	code, stdout, stderr := run(t, "--bogus")
	if code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
	if stdout != "" {
		t.Errorf("unexpected stdout: %q", stdout)
	}
	if !strings.Contains(stderr, "unknown flag --bogus") || !strings.Contains(stderr, "f2s --help") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunResolverUnimplemented(t *testing.T) {
	code, _, stderr := run(t, "--resolver", "https://example.com/resolve", "/nonexistent/f2s-test.torrent")
	if code != ExitError {
		t.Errorf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "not implemented yet") {
		t.Errorf("stderr = %q, want not-implemented message", stderr)
	}
}

func TestFormatEntry(t *testing.T) {
	e := scraper.Entry{
		Title:   "[Group] Show S02E05 [1080p]",
		Quality: "1080p",
		Season:  2,
		Episode: 5,
		Seeders: 42,
		Size:    "1.2 GiB",
		Trusted: true,
	}
	got := formatEntry(e)
	for _, want := range []string{
		"[Group] Show S02E05 [1080p]",
		"1080p",
		"S02E05",
		"seeders 42",
		"1.2 GiB",
		"trusted",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("formatEntry() = %q, missing %q", got, want)
		}
	}
}

func TestRunDirectInvalidSource(t *testing.T) {
	for _, args := range [][]string{
		{"/nonexistent/f2s-test.torrent"},
		{"-d", "/nonexistent/f2s-test.torrent"},
		{"--vlc", "/nonexistent/f2s-test.torrent"},
		{"--seed", "/nonexistent/f2s-test.torrent"},
	} {
		code, _, stderr := run(t, args...)
		if code != ExitError {
			t.Errorf("args %q: code = %d, want %d", args, code, ExitError)
		}
		if !strings.Contains(stderr, "not a magnet") {
			t.Errorf("args %q: stderr = %q, want missing-source error", args, stderr)
		}
		if strings.Contains(stderr, "kept data") {
			t.Errorf("args %q: unexpected kept-data message: %q", args, stderr)
		}
	}
}

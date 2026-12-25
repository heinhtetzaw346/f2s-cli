package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/heinhtetzaw346/f2s-cli/internal/cli"
	"github.com/heinhtetzaw346/f2s-cli/internal/scraper"
)

func TestMain(m *testing.M) {
	// Keep app tests isolated from any real ~/.config/f2s/config.
	dir, err := os.MkdirTemp("", "f2s-test-config-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func writeTestConfig(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfgDir := filepath.Join(dir, "f2s")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config"), []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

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
		Source:  "nyaa",
	}
	got := formatEntry(e)
	for _, want := range []string{
		"[nyaa]",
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

func TestRunListSources(t *testing.T) {
	code, stdout, stderr := run(t, "--list-sources")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d (stderr: %s)", code, ExitOK, stderr)
	}
	for _, want := range []string{"nyaa", "piratebay", "yts"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, missing %q", stdout, want)
		}
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
}

func TestApplyConfigSources(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	opts := cli.Options{}
	if err := applyConfig(&opts); err != nil {
		t.Fatalf("applyConfig default: %v", err)
	}
	if opts.Sources != "nyaa" {
		t.Errorf("default Sources = %q, want nyaa", opts.Sources)
	}

	writeTestConfig(t, "source = piratebay, yts\n")
	opts = cli.Options{}
	if err := applyConfig(&opts); err != nil {
		t.Fatalf("applyConfig file: %v", err)
	}
	if opts.Sources != "piratebay, yts" {
		t.Errorf("config Sources = %q, want piratebay, yts", opts.Sources)
	}

	// CLI flag wins over config.
	opts = cli.Options{Sources: "nyaa"}
	if err := applyConfig(&opts); err != nil {
		t.Fatalf("applyConfig flag: %v", err)
	}
	if opts.Sources != "nyaa" {
		t.Errorf("flag Sources = %q, want nyaa", opts.Sources)
	}
}

func TestApplyConfigNoUpload(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	opts := cli.Options{}
	if err := applyConfig(&opts); err != nil {
		t.Fatalf("applyConfig default: %v", err)
	}
	if opts.NoUpload {
		t.Error("default NoUpload = true, want false")
	}

	writeTestConfig(t, "no_upload = true\n")
	opts = cli.Options{}
	if err := applyConfig(&opts); err != nil {
		t.Fatalf("applyConfig file: %v", err)
	}
	if !opts.NoUpload {
		t.Error("config NoUpload = false, want true")
	}

	// Explicit --no-upload=false overrides config.
	opts = cli.Options{NoUpload: false, NoUploadSet: true}
	if err := applyConfig(&opts); err != nil {
		t.Fatalf("applyConfig flag: %v", err)
	}
	if opts.NoUpload {
		t.Error("flag NoUpload = true, want false")
	}
}

func TestRunSeedNoUploadConflict(t *testing.T) {
	code, _, stderr := run(t, "--seed", "--no-upload", "/nonexistent/f2s-test.torrent")
	if code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(stderr, "cannot be used with --no-upload") {
		t.Errorf("stderr = %q, want conflict message", stderr)
	}
}

func TestRunConfigError(t *testing.T) {
	writeTestConfig(t, "not a valid line\n")
	code, _, stderr := run(t, "search", "matrix")
	if code != ExitError {
		t.Errorf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "expected key = value") {
		t.Errorf("stderr = %q, want config parse error", stderr)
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

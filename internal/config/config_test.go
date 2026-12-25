package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Sources != "nyaa" {
		t.Errorf("Default().Sources = %q, want nyaa", cfg.Sources)
	}
}

func TestLoadReaderSource(t *testing.T) {
	cfg, err := LoadReader(strings.NewReader("# f2s config\n\nsource = nyaa, piratebay, yts\n"))
	if err != nil {
		t.Fatalf("LoadReader: %v", err)
	}
	if cfg.Sources != "nyaa, piratebay, yts" {
		t.Errorf("Sources = %q", cfg.Sources)
	}
}

func TestLoadReaderNoUpload(t *testing.T) {
	cfg, err := LoadReader(strings.NewReader("source = nyaa\nno_upload = true\n"))
	if err != nil {
		t.Fatalf("LoadReader: %v", err)
	}
	if !cfg.NoUpload {
		t.Error("NoUpload = false, want true")
	}
	cfg, err = LoadReader(strings.NewReader("no_upload = false\n"))
	if err != nil {
		t.Fatalf("LoadReader: %v", err)
	}
	if cfg.NoUpload {
		t.Error("NoUpload = true, want false")
	}
}

func TestLoadReaderAliasAndQuotes(t *testing.T) {
	cfg, err := LoadReader(strings.NewReader("sources = \"yts, piratebay\"\n"))
	if err != nil {
		t.Fatalf("LoadReader: %v", err)
	}
	if cfg.Sources != "yts, piratebay" {
		t.Errorf("Sources = %q", cfg.Sources)
	}
}

func TestLoadReaderErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantSub string
	}{
		{"missing equals", "source nyaa\n", "expected key = value"},
		{"unknown key", "player = mpv\n", "unknown key"},
		{"empty source", "source =\n", "needs a value"},
		{"empty no_upload", "no_upload =\n", "needs a value"},
		{"invalid no_upload", "no_upload = maybe\n", "invalid value"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadReader(strings.NewReader(tc.content))
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("err = %v, want substring %q", err, tc.wantSub)
			}
			if !strings.Contains(err.Error(), ":1:") {
				t.Errorf("err = %v, want line number", err)
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestLoadReaderReadError(t *testing.T) {
	if _, err := LoadReader(failingReader{}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v, want read error", err)
	}
}

func TestDefaultPathWithXDG(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	want := filepath.Join(xdg, "f2s", "config")
	if path != want {
		t.Errorf("DefaultPath = %q, want %q", path, want)
	}
}

func TestLoadDefault(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	// No file yet -> default.
	cfg, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault: %v", err)
	}
	if cfg.Sources != "nyaa" {
		t.Errorf("Sources = %q, want nyaa", cfg.Sources)
	}

	if err := os.MkdirAll(filepath.Join(xdg, "f2s"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(xdg, "f2s", "config")
	if err := os.WriteFile(path, []byte("source = piratebay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault: %v", err)
	}
	if cfg.Sources != "piratebay" {
		t.Errorf("Sources = %q, want piratebay", cfg.Sources)
	}
}

func TestLoadDefaultParseError(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if err := os.MkdirAll(filepath.Join(xdg, "f2s"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(xdg, "f2s", "config")
	if err := os.WriteFile(path, []byte("bad line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDefault(); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("err = %v, want parse error with path %q", err, path)
	}
}

func TestDefaultPathErrorWithoutHome(t *testing.T) {
	// os.UserConfigDir requires HOME/XDG_CONFIG_HOME on Unix.
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if _, err := DefaultPath(); err == nil {
		t.Skip("os.UserConfigDir did not fail without HOME")
	}
}

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Sources != "nyaa" {
		t.Errorf("Default().Sources = %q, want nyaa", cfg.Sources)
	}
}

func TestLoadFileSource(t *testing.T) {
	path := writeConfig(t, "# f2s config\n\nsource = nyaa, piratebay, yts\n")
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.Sources != "nyaa, piratebay, yts" {
		t.Errorf("Sources = %q", cfg.Sources)
	}
}

func TestLoadFileAliasAndQuotes(t *testing.T) {
	path := writeConfig(t, "sources = \"yts, piratebay\"\n")
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.Sources != "yts, piratebay" {
		t.Errorf("Sources = %q", cfg.Sources)
	}
}

func TestLoadFileMissingUsesDefault(t *testing.T) {
	cfg, err := LoadFile(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("LoadFile missing: %v", err)
	}
	if cfg.Sources != "nyaa" {
		t.Errorf("Sources = %q, want nyaa", cfg.Sources)
	}
}

func TestLoadFileErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantSub string
	}{
		{"missing equals", "source nyaa\n", "expected key = value"},
		{"unknown key", "player = mpv\n", "unknown key"},
		{"empty source", "source =\n", "needs a value"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfig(t, tc.content)
			_, err := LoadFile(path)
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("err = %v, want substring %q", err, tc.wantSub)
			}
			if !strings.Contains(err.Error(), ":1:") {
				t.Errorf("err = %v, want line number", err)
			}
		})
	}
}

func TestLoadFileReadError(t *testing.T) {
	// A directory can be opened but not scanned as a config file.
	_, err := LoadFile(t.TempDir())
	if err == nil {
		t.Error("expected error when path is a directory")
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

func TestDefaultPathErrorWithoutHome(t *testing.T) {
	// os.UserConfigDir requires HOME/XDG_CONFIG_HOME on Unix.
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if _, err := DefaultPath(); err == nil {
		t.Skip("os.UserConfigDir did not fail without HOME")
	}
}

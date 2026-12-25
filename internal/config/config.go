// Package config loads f2s user configuration from
// $XDG_CONFIG_HOME/f2s/config (default ~/.config/f2s/config).
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultSources is the source list used when neither the CLI nor the config
// file specifies one.
const DefaultSources = "nyaa"

// Config holds user-configurable defaults.
type Config struct {
	// Sources is a comma-separated list of scraper source names.
	Sources string
}

// Default returns the built-in defaults.
func Default() Config {
	return Config{Sources: DefaultSources}
}

// DefaultPath returns the per-user config file path, normally
// ~/.config/f2s/config.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: locate config dir: %w", err)
	}
	return filepath.Join(dir, "f2s", "config"), nil
}

// LoadDefault loads the config from DefaultPath. A missing file is not an
// error and yields Default().
func LoadDefault() (Config, error) {
	path, err := DefaultPath()
	if err != nil {
		return Default(), err
	}
	return LoadFile(path)
}

// LoadFile loads config from path. Format is one "key = value" per line;
// blank lines and lines starting with # or ; are ignored.
func LoadFile(path string) (Config, error) {
	cfg := Default()

	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("config: open %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return cfg, fmt.Errorf("config: %s:%d: expected key = value", path, lineNo)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = trimQuotes(strings.TrimSpace(value))

		switch key {
		case "source", "sources":
			if value == "" {
				return cfg, fmt.Errorf("config: %s:%d: %s needs a value", path, lineNo, key)
			}
			cfg.Sources = value
		default:
			return cfg, fmt.Errorf("config: %s:%d: unknown key %q", path, lineNo, key)
		}
	}
	if err := scanner.Err(); err != nil {
		return cfg, fmt.Errorf("config: read %s: %w", path, err)
	}
	return cfg, nil
}

func trimQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}

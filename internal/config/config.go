// Package config loads f2s user configuration from
// $XDG_CONFIG_HOME/f2s/config (default ~/.config/f2s/config).
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultSources is the source list used when neither the CLI nor the config
// file specifies one.
const DefaultSources = "nyaa"

// Config holds user-configurable defaults.
type Config struct {
	// Sources is a comma-separated list of scraper source names.
	Sources string
	// NoUpload disables uploading chunks to peers.
	NoUpload bool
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
	f, err := os.Open(path) // #nosec G304 -- path is fixed under os.UserConfigDir()/f2s/config.
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("config: open %s: %w", path, err)
	}
	defer f.Close()
	return parseConfig(f, path)
}

// LoadReader loads config from r. Format is one "key = value" per line; blank
// lines and lines starting with # or ; are ignored.
func LoadReader(r io.Reader) (Config, error) {
	return parseConfig(r, "input")
}

func parseConfig(r io.Reader, source string) (Config, error) {
	cfg := Default()

	scanner := bufio.NewScanner(r)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return cfg, fmt.Errorf("config: %s:%d: expected key = value", source, lineNo)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = trimQuotes(strings.TrimSpace(value))

		switch key {
		case "source", "sources":
			if value == "" {
				return cfg, fmt.Errorf("config: %s:%d: %s needs a value", source, lineNo, key)
			}
			cfg.Sources = value
		case "no_upload":
			if value == "" {
				return cfg, fmt.Errorf("config: %s:%d: %s needs a value", source, lineNo, key)
			}
			b, err := strconv.ParseBool(value)
			if err != nil {
				return cfg, fmt.Errorf("config: %s:%d: invalid value %q for %s: want true or false", source, lineNo, value, key)
			}
			cfg.NoUpload = b
		default:
			return cfg, fmt.Errorf("config: %s:%d: unknown key %q", source, lineNo, key)
		}
	}
	if err := scanner.Err(); err != nil {
		return cfg, fmt.Errorf("config: read %s: %w", source, err)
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

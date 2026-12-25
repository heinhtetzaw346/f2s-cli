// Package cli parses the f2s command line into Options.
package cli

import (
	"fmt"
	"strconv"
	"strings"
)

// Mode selects the top-level action.
type Mode int

const (
	// ModeInteractive searches, lets the user pick, and plays.
	ModeInteractive Mode = iota
	// ModeSearch searches the indexer for a query and lets the user pick.
	ModeSearch
	// ModeDirect plays or downloads a magnet link, .torrent URL, or local file.
	ModeDirect
)

// Supported player names.
const (
	PlayerMPV = "mpv"
	PlayerVLC = "vlc"
)

// Options is the parsed command line.
type Options struct {
	Mode         Mode
	Source       string // ModeDirect: magnet link, .torrent URL, or path
	Query        string // ModeSearch: search query
	DownloadOnly bool
	Player       string
	Quality      string
	Season       int // 0 means unset
	Episode      int // 0 means unset
	Keep         bool
	Seed         bool
	NoUpload     bool
	NoUploadSet  bool // true when --no-upload was passed explicitly
	Sources      string
	ListSources  bool
	Resolver     string
	Help         bool
	Version      bool
}

// Parse parses command-line arguments (without the program name).
// Flags may appear before or after positional arguments; "--" ends flag
// parsing.
func Parse(args []string) (Options, error) {
	opts := Options{Player: PlayerMPV}

	var positional []string
	flagsDone := false

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if flagsDone || arg == "-" || !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		if arg == "--" {
			flagsDone = true
			continue
		}

		// Support --name=value and -n=value, plus separate values.
		name, value, hasValue := arg, "", false
		if eq := strings.IndexByte(arg, '='); eq >= 0 {
			name, value, hasValue = arg[:eq], arg[eq+1:], true
		}

		needValue := func() (string, error) {
			if hasValue {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag %s needs a value", name)
			}
			i++
			return args[i], nil
		}

		boolValue := func() (bool, error) {
			if !hasValue {
				return true, nil
			}
			v, err := strconv.ParseBool(value)
			if err != nil {
				return false, fmt.Errorf("invalid value %q for %s", value, name)
			}
			return v, nil
		}

		switch name {
		case "-h", "--help":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.Help = v
		case "--version":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.Version = v
		case "-d":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.DownloadOnly = v
		case "--keep":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.Keep = v
		case "--seed":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.Seed = v
		case "--no-upload":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.NoUpload = v
			opts.NoUploadSet = true
		case "--vlc":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			if v {
				opts.Player = PlayerVLC
			}
		case "--player":
			v, err := needValue()
			if err != nil {
				return opts, err
			}
			opts.Player = v
		case "-q", "--quality":
			v, err := needValue()
			if err != nil {
				return opts, err
			}
			opts.Quality = v
		case "-s", "--season":
			v, err := needValue()
			if err != nil {
				return opts, err
			}
			n, err := positiveInt(name, v)
			if err != nil {
				return opts, err
			}
			opts.Season = n
		case "-e", "--episode":
			v, err := needValue()
			if err != nil {
				return opts, err
			}
			n, err := positiveInt(name, v)
			if err != nil {
				return opts, err
			}
			opts.Episode = n
		case "--source":
			v, err := needValue()
			if err != nil {
				return opts, err
			}
			if strings.TrimSpace(v) == "" {
				return opts, fmt.Errorf("flag %s needs a non-empty value", name)
			}
			opts.Sources = v
		case "--list-sources":
			v, err := boolValue()
			if err != nil {
				return opts, err
			}
			opts.ListSources = v
		case "--resolver":
			v, err := needValue()
			if err != nil {
				return opts, err
			}
			opts.Resolver = v
		default:
			return opts, fmt.Errorf("unknown flag %s", name)
		}
	}

	if opts.Help || opts.Version || opts.ListSources {
		return opts, nil
	}

	switch opts.Player {
	case PlayerMPV, PlayerVLC:
	default:
		return opts, fmt.Errorf("invalid player %q: want %q or %q",
			opts.Player, PlayerMPV, PlayerVLC)
	}

	switch {
	case len(positional) == 0:
		opts.Mode = ModeInteractive
	case positional[0] == "search":
		query := strings.TrimSpace(strings.Join(positional[1:], " "))
		if query == "" {
			return opts, fmt.Errorf("search needs a query")
		}
		opts.Mode = ModeSearch
		opts.Query = query
	default:
		if len(positional) > 1 {
			return opts, fmt.Errorf("unexpected extra arguments: %s",
				strings.Join(positional[1:], " "))
		}
		opts.Mode = ModeDirect
		opts.Source = positional[0]
	}

	return opts, nil
}

func positiveInt(flagName, raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("invalid value %q for %s: want a positive integer", raw, flagName)
	}
	return n, nil
}

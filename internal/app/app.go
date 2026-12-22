// Package app is the top-level orchestrator. It parses the CLI, wires the
// torrent, HTTP streaming, scraper, player, and UI packages together, and
// returns a process exit code.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"f2s-cli/internal/cli"
)

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Run executes f2s with the given arguments (without the program name) and
// writes output to stdout/stderr. It returns the process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	opts, err := cli.Parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "f2s: %v\n", err)
		fmt.Fprintln(stderr, "Run 'f2s --help' for usage.")
		return ExitUsage
	}

	if opts.Help {
		fmt.Fprint(stdout, cli.Usage())
		return ExitOK
	}
	if opts.Version {
		fmt.Fprintf(stdout, "f2s %s\n", version)
		return ExitOK
	}

	if err := dispatch(ctx, opts, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "f2s: %v\n", err)
		return ExitError
	}
	return ExitOK
}

// dispatch routes parsed options to the stage that implements each mode.
func dispatch(ctx context.Context, opts cli.Options, stdout, stderr io.Writer) error {
	switch opts.Mode {
	case cli.ModeDirect:
		return notImplemented("direct playback", "stage 1")
	case cli.ModeSearch:
		return notImplemented("search", "stage 3")
	case cli.ModeInteractive:
		return notImplemented("interactive mode", "stage 3")
	default:
		return fmt.Errorf("unhandled mode %d", opts.Mode)
	}
}

func notImplemented(feature, stage string) error {
	return errors.New(feature + " is not implemented yet (" + stage + ")")
}

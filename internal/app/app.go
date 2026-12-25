// Package app is the top-level orchestrator. It parses the CLI, wires the
// torrent, HTTP streaming, scraper, player, and UI packages together, and
// returns a process exit code.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"f2s-cli/internal/cli"
	"f2s-cli/internal/httpstream"
	"f2s-cli/internal/player"
	"f2s-cli/internal/torrent"
	"f2s-cli/internal/ui"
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
		if errors.Is(err, context.Canceled) {
			return ExitOK
		}
		fmt.Fprintf(stderr, "f2s: %v\n", err)
		return ExitError
	}
	return ExitOK
}

// dispatch routes parsed options to the stage that implements each mode.
func dispatch(ctx context.Context, opts cli.Options, stdout, stderr io.Writer) error {
	switch opts.Mode {
	case cli.ModeDirect:
		return runDirect(ctx, opts, stderr)
	case cli.ModeSearch:
		return notImplemented("search", "stage 3")
	case cli.ModeInteractive:
		return notImplemented("interactive mode", "stage 3")
	default:
		return fmt.Errorf("unhandled mode %d", opts.Mode)
	}
}

func runDirect(ctx context.Context, opts cli.Options, stderr io.Writer) error {
	if opts.Resolver != "" {
		return notImplemented("--resolver", "stage 4")
	}

	spoolDir, err := os.MkdirTemp("", "f2s-")
	if err != nil {
		return fmt.Errorf("create spool dir: %w", err)
	}
	keepData := opts.Keep || opts.DownloadOnly
	opened := false
	defer func() {
		if keepData && opened {
			fmt.Fprintf(stderr, "f2s: kept data in %s\n", spoolDir)
			return
		}
		_ = os.RemoveAll(spoolDir)
	}()

	sess, err := torrent.Open(ctx, torrent.Config{
		DataDir: spoolDir,
		Seed:    opts.Seed,
	}, opts.Source)
	if err != nil {
		return err
	}
	opened = true
	defer sess.Close()

	file := sess.File()

	if opts.DownloadOnly {
		progress := ui.StartProgress(ctx, stderr, 0, sess.Stats)
		err := sess.Download(ctx)
		progress.Stop()
		if err != nil {
			return err
		}
		fmt.Fprintf(stderr, "f2s: downloaded %s\n", file.Path)
		if opts.Seed {
			return seed(ctx, stderr, sess)
		}
		return nil
	}

	fmt.Fprintf(stderr, "f2s: streaming %s (%s)\n", file.Path, ui.FormatBytes(file.Length))

	srv, err := httpstream.Start(ctx, httpstream.Config{
		Name:  filepath.Base(file.Path),
		Open:  sess.OpenReader,
		Stats: func() any { return sess.Stats() },
	})
	if err != nil {
		return err
	}

	progress := ui.StartProgress(ctx, stderr, 0, sess.Stats)
	err = player.Run(ctx, player.Options{
		Player: opts.Player,
		URL:    srv.URL,
	})
	progress.Stop()
	_ = srv.Close()
	if err != nil {
		return err
	}
	if opts.Seed {
		return seed(ctx, stderr, sess)
	}
	return nil
}

func seed(ctx context.Context, stderr io.Writer, sess *torrent.Session) error {
	fmt.Fprintln(stderr, "f2s: seeding — press Ctrl-C to stop")
	progress := ui.StartProgress(ctx, stderr, 0, sess.Stats)
	defer progress.Stop()
	<-ctx.Done()
	return nil
}

func notImplemented(feature, stage string) error {
	return errors.New(feature + " is not implemented yet (" + stage + ")")
}

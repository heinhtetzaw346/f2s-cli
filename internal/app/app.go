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
	"strings"

	"github.com/heinhtetzaw346/f2s-cli/internal/cli"
	"github.com/heinhtetzaw346/f2s-cli/internal/config"
	"github.com/heinhtetzaw346/f2s-cli/internal/httpstream"
	"github.com/heinhtetzaw346/f2s-cli/internal/player"
	"github.com/heinhtetzaw346/f2s-cli/internal/scraper"
	"github.com/heinhtetzaw346/f2s-cli/internal/torrent"
	"github.com/heinhtetzaw346/f2s-cli/internal/ui"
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
		fmt.Fprintf(stderr, "f2s: %s\n", ui.SanitizeText(err.Error()))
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
	if opts.ListSources {
		for _, name := range scraper.Names() {
			fmt.Fprintln(stdout, name)
		}
		return ExitOK
	}

	if err := applyConfig(&opts); err != nil {
		fmt.Fprintf(stderr, "f2s: %s\n", ui.SanitizeText(err.Error()))
		return ExitError
	}
	if opts.Seed && opts.NoUpload {
		fmt.Fprintln(stderr, "f2s: --seed cannot be used with --no-upload")
		return ExitUsage
	}

	if err := dispatch(ctx, opts, stdout, stderr); err != nil {
		if errors.Is(err, context.Canceled) {
			return ExitOK
		}
		fmt.Fprintf(stderr, "f2s: %s\n", ui.SanitizeText(err.Error()))
		return ExitError
	}
	return ExitOK
}

// applyConfig fills unset options from the user config, then built-in
// defaults. Precedence: CLI flags > config file > defaults.
func applyConfig(opts *cli.Options) error {
	cfg, err := config.LoadDefault()
	if err != nil {
		return err
	}
	if opts.Sources == "" {
		opts.Sources = cfg.Sources
	}
	if opts.Sources == "" {
		opts.Sources = config.DefaultSources
	}
	if !opts.NoUploadSet {
		opts.NoUpload = cfg.NoUpload
	}
	return nil
}

// dispatch routes parsed options to the matching flow.
func dispatch(ctx context.Context, opts cli.Options, stdout, stderr io.Writer) error {
	if opts.Resolver != "" {
		return notImplemented("--resolver", "stage 4")
	}

	switch opts.Mode {
	case cli.ModeDirect:
		return playSource(ctx, opts, stderr, opts.Source, true)
	case cli.ModeSearch:
		return searchAndPlay(ctx, opts, stdout, stderr, opts.Query)
	case cli.ModeInteractive:
		return runInteractive(ctx, opts, stdout, stderr)
	default:
		return fmt.Errorf("unhandled mode %d", opts.Mode)
	}
}

func runInteractive(ctx context.Context, opts cli.Options, stdout, stderr io.Writer) error {
	query, err := ui.PromptLine(os.Stdin, stderr, "Search: ")
	if err != nil {
		return err
	}
	return searchAndPlay(ctx, opts, stdout, stderr, query)
}

func searchAndPlay(ctx context.Context, opts cli.Options, stdout, stderr io.Writer, query string) error {
	sources, err := scraper.Resolve(opts.Sources)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "f2s: searching %s...\n", sourceList(sources))

	entries, sourceErrs := scraper.SearchAll(ctx, sources, query)
	for _, e := range sourceErrs {
		fmt.Fprintf(stderr, "f2s: warning: %s\n", ui.SanitizeText(e.Error()))
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(entries) == 0 {
		if len(sourceErrs) > 0 {
			return errors.Join(sourceErrs...)
		}
		return fmt.Errorf("no results for %q", query)
	}

	entries = scraper.Filter(entries, scraper.FilterOptions{
		Quality: opts.Quality,
		Season:  opts.Season,
		Episode: opts.Episode,
	})
	if len(entries) == 0 {
		return fmt.Errorf("no results for %q match the current filters", query)
	}

	labels := make([]string, len(entries))
	for i, e := range entries {
		labels[i] = formatEntry(e)
	}

	picker := ui.Picker{In: os.Stdin, Out: stdout, Err: stderr}
	idx, err := picker.Pick(ctx, labels)
	if err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return nil
		}
		return err
	}

	selected := entries[idx]
	// Prefer the .torrent URL when available: metadata resolves instantly over
	// HTTP instead of waiting on DHT, and tracker lists come with the file.
	source := selected.TorrentURL
	if source == "" {
		source = selected.Magnet
	}
	if source == "" {
		return fmt.Errorf("result %q has no magnet link or torrent URL", selected.Title)
	}

	fmt.Fprintf(stderr, "f2s: selected %s\n", ui.SanitizeText(selected.Title))
	return playSource(ctx, opts, stderr, source, false)
}

func sourceList(sources []scraper.Source) string {
	names := make([]string, len(sources))
	for i, src := range sources {
		names[i] = src.Name()
	}
	return strings.Join(names, ", ")
}

func formatEntry(e scraper.Entry) string {
	var tags []string
	if e.Quality != "" {
		tags = append(tags, e.Quality)
	}
	if e.Episode > 0 {
		if e.Season > 1 {
			tags = append(tags, fmt.Sprintf("S%02dE%02d", e.Season, e.Episode))
		} else {
			tags = append(tags, fmt.Sprintf("E%02d", e.Episode))
		}
	}
	tags = append(tags, fmt.Sprintf("seeders %d", e.Seeders))
	if e.Size != "" {
		tags = append(tags, e.Size)
	}
	if e.Trusted {
		tags = append(tags, "trusted")
	}
	label := fmt.Sprintf("%s  [%s]", e.Title, strings.Join(tags, " | "))
	if e.Source != "" {
		label = "[" + e.Source + "] " + label
	}
	return ui.SanitizeText(label)
}

func playSource(ctx context.Context, opts cli.Options, stderr io.Writer, source string, allowPrivateURLs bool) error {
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

	fmt.Fprintln(stderr, "f2s: resolving torrent metadata...")
	sess, err := torrent.Open(ctx, torrent.Config{
		DataDir:          spoolDir,
		Seed:             opts.Seed,
		NoUpload:         opts.NoUpload,
		AllowPrivateURLs: allowPrivateURLs,
	}, source)
	if err != nil {
		return err
	}
	opened = true
	defer sess.Close()

	file := sess.File()
	modeSuffix := ""
	if opts.NoUpload {
		modeSuffix = " [no-upload]"
	}

	if opts.DownloadOnly {
		progress := ui.StartProgress(ctx, stderr, 0, sess.Stats)
		err := sess.Download(ctx)
		progress.Stop()
		if err != nil {
			return err
		}
		fmt.Fprintf(stderr, "f2s: downloaded %s%s\n", ui.SanitizeText(file.Path), modeSuffix)
		if opts.Seed {
			return seed(ctx, stderr, sess)
		}
		return nil
	}

	fmt.Fprintf(stderr, "f2s: streaming %s (%s)%s\n", ui.SanitizeText(file.Path), ui.FormatBytes(file.Length), modeSuffix)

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

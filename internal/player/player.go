// Package player spawns mpv or vlc with the streaming URL and waits for it to
// exit.
package player

import (
	"context"
	"fmt"
	"os"
	"os/exec"
)

// Supported player names.
const (
	MPV = "mpv"
	VLC = "vlc"
)

// Options configures a player invocation.
type Options struct {
	Player string
	URL    string
}

// Args returns the player binary and its arguments for the given URL.
func Args(player, url string) (string, []string, error) {
	switch player {
	case "", MPV:
		return MPV, []string{"--force-seekable=yes", "--cache=yes", url}, nil
	case VLC:
		return VLC, []string{"--play-and-exit", url}, nil
	default:
		return "", nil, fmt.Errorf("unsupported player %q", player)
	}
}

// Run launches the player and blocks until it exits. Player stdio is attached
// to the process stdio so terminal controls and logs work as usual.
func Run(ctx context.Context, opts Options) error {
	name, args, err := Args(opts.Player, opts.URL)
	if err != nil {
		return err
	}

	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("%s not found in PATH: %w", name, err)
	}

	// #nosec G204 -- name is whitelisted by Args and args are fixed flags plus
	// a locally generated loopback URL.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("running %s: %w", name, err)
	}
	return nil
}

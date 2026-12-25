// Package ui provides the interactive picker (fzf with a numbered fallback)
// and the live progress line.
package ui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/heinhtetzaw346/f2s-cli/internal/torrent"
)

const defaultProgressInterval = 500 * time.Millisecond

// Progress periodically renders a single-line status to out until stopped or
// the context is canceled.
type Progress struct {
	out  io.Writer
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// StartProgress begins printing stats snapshots to out. A zero interval uses
// the default (500ms). Call Stop when done to stop printing and end the line.
func StartProgress(ctx context.Context, out io.Writer, interval time.Duration, stats func() torrent.Stats) *Progress {
	if interval <= 0 {
		interval = defaultProgressInterval
	}
	p := &Progress{
		out:  out,
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}

	go func() {
		defer close(p.done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		p.write(snapshot(stats))
		for {
			select {
			case <-p.stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.write(snapshot(stats))
			}
		}
	}()
	return p
}

func snapshot(stats func() torrent.Stats) torrent.Stats {
	if stats == nil {
		return torrent.Stats{}
	}
	return stats()
}

func (p *Progress) write(st torrent.Stats) {
	fmt.Fprintf(p.out, "\r\x1b[K%s", FormatStatus(st))
}

// Stop stops the progress goroutine and terminates the status line.
func (p *Progress) Stop() {
	p.once.Do(func() {
		close(p.stop)
		<-p.done
		fmt.Fprint(p.out, "\n")
	})
}

// FormatStatus renders one status line from a torrent snapshot.
func FormatStatus(st torrent.Stats) string {
	label := SanitizeText(st.File)
	if label == "" {
		label = SanitizeText(st.Name)
	}
	if label == "" {
		label = "stream"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "f2s: %s  %5.1f%%  %s/%s  %s/s  peers %d/%d  seeds %d",
		truncate(label, 32),
		st.Percent,
		FormatBytes(st.Downloaded),
		FormatBytes(st.Total),
		FormatBytes(st.DownloadRate),
		st.ActivePeers,
		st.TotalPeers,
		st.ConnectedSeeders,
	)
	if st.BufferedAhead > 0 {
		fmt.Fprintf(&b, "  buf %s", FormatBytes(st.BufferedAhead))
	}
	if st.NoUpload {
		b.WriteString("  no-upload")
	}
	return b.String()
}

// FormatBytes renders a byte count using binary units.
func FormatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := [...]string{"B", "KiB", "MiB", "GiB", "TiB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return "..." + s[len(s)-(max-3):]
}

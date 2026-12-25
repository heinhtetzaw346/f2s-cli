// Package torrent wraps the torrent engine: resolving magnet/torrent metadata,
// selecting the file to play, prioritizing pieces around the playhead, and
// reporting session statistics.
package torrent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gotorrent "github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
)

const (
	// DefaultMetadataTimeout bounds how long Open waits for magnet metadata
	// (info dictionary) before giving up.
	DefaultMetadataTimeout = 90 * time.Second

	// readaheadBytes is how far ahead of the playhead the torrent reader keeps
	// pieces prioritized.
	readaheadBytes = 16 << 20 // 16 MiB

	maxTorrentFileBytes = 16 << 20 // defensive cap for remote .torrent files
)

// Config configures a torrent session.
type Config struct {
	// DataDir is where pieces and torrent metadata are spooled.
	DataDir string
	// Seed keeps announce/upload enabled for the lifetime of the session.
	Seed bool
	// ListenPort optionally pins the peer listen port; 0 uses the client default.
	ListenPort int
	// MetadataTimeout bounds waiting for magnet metadata. Zero uses
	// DefaultMetadataTimeout.
	MetadataTimeout time.Duration
}

// File describes the torrent file selected for playback.
type File struct {
	Index  int
	Path   string
	Length int64
}

// Stats is a snapshot of session progress and swarm state.
type Stats struct {
	Name             string  `json:"name"`
	File             string  `json:"file"`
	Downloaded       int64   `json:"downloaded"`
	Total            int64   `json:"total"`
	Percent          float64 `json:"percent"`
	DownloadRate     int64   `json:"download_rate_bps"`
	ActivePeers      int     `json:"active_peers"`
	TotalPeers       int     `json:"total_peers"`
	ConnectedSeeders int     `json:"connected_seeders"`
	BufferedAhead    int64   `json:"buffered_ahead"`
}

// Session is a resolved torrent with one selected, prioritized file.
type Session struct {
	client  *gotorrent.Client
	torrent *gotorrent.Torrent
	file    *gotorrent.File
	info    File

	playhead atomic.Int64

	statsMu      sync.Mutex
	lastStatTime time.Time
	lastNetBytes int64
}

// Open resolves source (magnet link, .torrent URL, or local .torrent path),
// waits for metadata, and selects the largest video file.
func Open(ctx context.Context, cfg Config, source string) (*Session, error) {
	if cfg.DataDir == "" {
		return nil, errors.New("torrent: DataDir is required")
	}

	clientCfg := gotorrent.NewDefaultClientConfig()
	clientCfg.DataDir = cfg.DataDir
	clientCfg.Seed = cfg.Seed
	if cfg.ListenPort != 0 {
		clientCfg.ListenPort = cfg.ListenPort
	}

	client, err := gotorrent.NewClient(clientCfg)
	if err != nil {
		return nil, fmt.Errorf("torrent: create client: %w", err)
	}

	ok := false
	defer func() {
		if !ok {
			client.Close()
		}
	}()

	t, err := addSource(ctx, client, source)
	if err != nil {
		return nil, err
	}

	timeout := cfg.MetadataTimeout
	if timeout <= 0 {
		timeout = DefaultMetadataTimeout
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	select {
	case <-t.GotInfo():
	case <-waitCtx.Done():
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("torrent: timed out after %s waiting for metadata", timeout)
	}

	info, err := selectVideoFile(t.Files())
	if err != nil {
		return nil, err
	}
	tf := t.Files()[info.Index]
	tf.SetPriority(gotorrent.PiecePriorityReadahead)

	ok = true
	return &Session{
		client:  client,
		torrent: t,
		file:    tf,
		info:    info,
	}, nil
}

func addSource(ctx context.Context, client *gotorrent.Client, source string) (*gotorrent.Torrent, error) {
	switch {
	case strings.HasPrefix(source, "magnet:"):
		t, err := client.AddMagnet(source)
		if err != nil {
			return nil, fmt.Errorf("torrent: add magnet: %w", err)
		}
		return t, nil

	case strings.HasPrefix(source, "http://"), strings.HasPrefix(source, "https://"):
		mi, err := fetchMetaInfo(ctx, source)
		if err != nil {
			return nil, err
		}
		return addMetaInfo(client, mi, source)

	default:
		stat, err := os.Stat(source)
		if err != nil {
			return nil, fmt.Errorf("torrent: %q is not a magnet, URL, or readable .torrent file: %w", source, err)
		}
		if stat.IsDir() {
			return nil, fmt.Errorf("torrent: %q is a directory, want a .torrent file", source)
		}
		mi, err := metainfo.LoadFromFile(source)
		if err != nil {
			return nil, fmt.Errorf("torrent: load %q: %w", source, err)
		}
		return addMetaInfo(client, mi, source)
	}
}

func addMetaInfo(client *gotorrent.Client, mi *metainfo.MetaInfo, source string) (*gotorrent.Torrent, error) {
	t, err := client.AddTorrent(mi)
	if err != nil {
		return nil, fmt.Errorf("torrent: add %q: %w", source, err)
	}
	return t, nil
}

func fetchMetaInfo(ctx context.Context, url string) (*metainfo.MetaInfo, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("torrent: build request for %q: %w", url, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("torrent: fetch %q: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("torrent: fetch %q: unexpected status %s", url, resp.Status)
	}
	mi, err := metainfo.Load(io.LimitReader(resp.Body, maxTorrentFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("torrent: parse %q: %w", url, err)
	}
	return mi, nil
}

var videoExts = map[string]bool{
	".3gp":  true,
	".avi":  true,
	".flv":  true,
	".m2ts": true,
	".m4v":  true,
	".mkv":  true,
	".mov":  true,
	".mp4":  true,
	".mpeg": true,
	".mpg":  true,
	".ogv":  true,
	".ts":   true,
	".webm": true,
	".wmv":  true,
}

func isVideoPath(path string) bool {
	return videoExts[strings.ToLower(filepath.Ext(path))]
}

func selectVideoFile(files []*gotorrent.File) (File, error) {
	if len(files) == 0 {
		return File{}, errors.New("torrent: no files in torrent")
	}
	candidates := make([]File, len(files))
	for i, f := range files {
		candidates[i] = File{
			Index:  i,
			Path:   f.Path(),
			Length: f.Length(),
		}
	}
	return pickLargestVideo(candidates)
}

// pickLargestVideo returns the largest file with a known video extension.
func pickLargestVideo(files []File) (File, error) {
	if len(files) == 0 {
		return File{}, errors.New("torrent: no files in torrent")
	}

	var (
		best  File
		found bool
	)
	for _, f := range files {
		if !isVideoPath(f.Path) {
			continue
		}
		if !found || f.Length > best.Length {
			best = f
			found = true
		}
	}
	if !found {
		return File{}, errors.New("torrent: no video files found")
	}
	return best, nil
}

// File returns the selected file.
func (s *Session) File() File {
	return s.info
}

// OpenReader returns a fresh seekable reader at the start of the selected
// file. Each HTTP request should use its own reader. Seeking the reader
// re-prioritizes pieces around the new playhead.
func (s *Session) OpenReader(ctx context.Context) (io.ReadSeekCloser, error) {
	r := s.file.NewReader()
	r.SetContext(ctx)
	r.SetReadahead(readaheadBytes)
	r.SetResponsive()
	return &trackingReader{ReadSeekCloser: r, session: s}, nil
}

// trackingReader records how far the player has read so Stats can report
// how much data is buffered ahead of the playhead. Seek is delegated to the
// torrent reader, which re-prioritizes pieces around the new offset.
type trackingReader struct {
	io.ReadSeekCloser
	session *Session
	pos     int64
}

func (r *trackingReader) Read(p []byte) (int, error) {
	n, err := r.ReadSeekCloser.Read(p)
	if n > 0 {
		r.pos += int64(n)
		r.session.playhead.Store(r.pos)
	}
	return n, err
}

func (r *trackingReader) Seek(offset int64, whence int) (int64, error) {
	pos, err := r.ReadSeekCloser.Seek(offset, whence)
	if err == nil {
		r.pos = pos
	}
	return pos, err
}

// Stats returns a current snapshot of download progress, speed, and peers.
func (s *Session) Stats() Stats {
	ts := s.torrent.Stats()
	completed := s.file.BytesCompleted()
	total := s.info.Length

	percent := 0.0
	if total > 0 {
		percent = float64(completed) * 100 / float64(total)
		if percent > 100 {
			percent = 100
		}
	}
	percent = math.Round(percent*10) / 10

	now := time.Now()
	netBytes := ts.BytesReadUsefulData.Int64()

	s.statsMu.Lock()
	var rate int64
	if !s.lastStatTime.IsZero() {
		if dt := now.Sub(s.lastStatTime).Seconds(); dt > 0 {
			if delta := netBytes - s.lastNetBytes; delta > 0 {
				rate = int64(float64(delta) / dt)
			}
		}
	}
	s.lastStatTime = now
	s.lastNetBytes = netBytes
	s.statsMu.Unlock()

	buffered := completed - s.playhead.Load()
	if buffered < 0 {
		buffered = 0
	}

	return Stats{
		Name:             s.torrent.Name(),
		File:             s.info.Path,
		Downloaded:       completed,
		Total:            total,
		Percent:          percent,
		DownloadRate:     rate,
		ActivePeers:      ts.ActivePeers,
		TotalPeers:       ts.TotalPeers,
		ConnectedSeeders: ts.ConnectedSeeders,
		BufferedAhead:    buffered,
	}
}

// Download prioritizes the whole selected file and blocks until it is
// completely downloaded or ctx is canceled.
func (s *Session) Download(ctx context.Context) error {
	s.file.Download()

	check := func() bool {
		return s.file.BytesCompleted() >= s.info.Length
	}
	if check() {
		return nil
	}

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if check() {
				return nil
			}
		}
	}
}

// Close shuts down the torrent client and releases the session's resources.
func (s *Session) Close() error {
	s.client.Close()
	return nil
}

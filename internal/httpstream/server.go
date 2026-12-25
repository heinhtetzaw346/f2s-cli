// Package httpstream serves a torrent file over HTTP with Range support and
// exposes a JSON control API (for example /stats) for the progress UI.
package httpstream

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"time"
)

// OpenFunc returns a fresh reader positioned at the start of the file. It is
// called once per HTTP request so Range requests and seeks never share reader
// state.
type OpenFunc func(ctx context.Context) (io.ReadSeekCloser, error)

// Config configures the streaming HTTP server.
type Config struct {
	// Name is the file name used for Content-Type detection.
	Name string
	// Open creates a fresh seekable reader for each request.
	Open OpenFunc
	// Stats, when non-nil, is JSON-encoded at /stats.
	Stats func() any
}

// Server is a local HTTP server exposing /stream with Range support and a
// /stats control endpoint.
type Server struct {
	// URL is the full URL players should request.
	URL string
	// StatsURL is the /stats JSON endpoint; empty if Stats was not configured.
	StatsURL string

	srv       *http.Server
	ln        net.Listener
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// Start binds a loopback listener and begins serving cfg. The server shuts
// down when ctx is canceled or Close is called.
func Start(ctx context.Context, cfg Config) (*Server, error) {
	if cfg.Open == nil {
		return nil, errors.New("httpstream: Config.Open is required")
	}

	token, err := newToken()
	if err != nil {
		return nil, fmt.Errorf("httpstream: generate token: %w", err)
	}
	prefix := "/" + token

	mux := http.NewServeMux()
	mux.HandleFunc(prefix+"/stream", func(w http.ResponseWriter, r *http.Request) {
		serveStream(w, r, cfg)
	})
	if cfg.Stats != nil {
		mux.HandleFunc(prefix+"/stats", serveStats(cfg.Stats))
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("httpstream: listen: %w", err)
	}

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	baseURL := "http://" + ln.Addr().String() + prefix
	s := &Server{
		URL:  baseURL + "/stream",
		srv:  srv,
		ln:   ln,
		done: make(chan struct{}),
	}
	if cfg.Stats != nil {
		s.StatsURL = baseURL + "/stats"
	}

	go func() {
		_ = srv.Serve(ln)
	}()
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-s.done:
		}
	}()

	return s, nil
}

func newToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Close shuts down the server and waits briefly for active handlers.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		close(s.done)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		s.closeErr = s.srv.Shutdown(ctx)
		if s.closeErr != nil {
			_ = s.srv.Close()
		}
	})
	return s.closeErr
}

func serveStream(w http.ResponseWriter, r *http.Request, cfg Config) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Closing the reader when the request ends unblocks reads that are still
	// waiting on pieces after the player disconnects.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	reader, err := cfg.Open(ctx)
	if err != nil {
		http.Error(w, "failed to open stream", http.StatusInternalServerError)
		return
	}
	var closeOnce sync.Once
	closeReader := func() {
		closeOnce.Do(func() {
			_ = reader.Close()
		})
	}
	defer closeReader()
	go func() {
		<-ctx.Done()
		closeReader()
	}()

	w.Header().Set("Content-Type", contentType(cfg.Name))
	http.ServeContent(w, r, cfg.Name, time.Time{}, reader)
}

func serveStats(stats func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodHead {
			return
		}
		if err := json.NewEncoder(w).Encode(stats()); err != nil {
			return
		}
	}
}

func contentType(name string) string {
	if ext := filepath.Ext(name); ext != "" {
		if t := mime.TypeByExtension(ext); t != "" {
			return t
		}
	}
	return "application/octet-stream"
}

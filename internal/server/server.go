// Package server hosts the pixeltwin dashboard: the embedded UI, a JSON
// API, server-side thumbnails and a server-sent event stream, behind a
// token guard.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

// TokenHeader carries the access token on API requests.
const TokenHeader = "X-Pixeltwin-Token" // #nosec G101 -- a header name, not a secret

// Config configures a Server.
type Config struct {
	Addr        string
	Token       string // random when empty
	AllowRemote bool
	Root        string // directory to scan
	IndexFile   string // optional index cache, read at start and written after each scan
	Demo        bool   // the root holds the procedural demo set
	Algo        phash.Algo
	Threshold   int           // < 0 means the algorithm default
	Poll        time.Duration // how often the root is checked for changes; default 5s, < 0 disables
	Workers     int
	MaxPixels   int
	Version     string
	Logger      *slog.Logger
}

// Server is the dashboard server.
type Server struct {
	cfg Config

	mu        sync.RWMutex
	idx       *index.Index
	res       *analysis.Result
	algo      phash.Algo
	threshold int
	version   int
	scanning  bool
	done      int
	total     int
	scanErr   string
	indexedAt time.Time
	subs      map[chan string]struct{}

	rescan chan struct{}
	thumbs *thumbCache
}

// New validates the configuration. Scanning starts with Serve.
func New(cfg Config) (*Server, error) {
	if cfg.Root == "" {
		return nil, errors.New("server: no directory to scan")
	}
	if err := CheckBind(cfg.Addr, cfg.AllowRemote); err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		t, err := NewToken()
		if err != nil {
			return nil, err
		}
		cfg.Token = t
	}
	if cfg.Algo == "" {
		cfg.Algo = phash.PHash
	}
	if cfg.Threshold < 0 || cfg.Threshold > cfg.Algo.MaxDistance() {
		cfg.Threshold = cfg.Algo.DefaultThreshold()
	}
	if cfg.Poll == 0 {
		cfg.Poll = 5 * time.Second
	}
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	s := &Server{
		cfg:       cfg,
		algo:      cfg.Algo,
		threshold: cfg.Threshold,
		subs:      map[chan string]struct{}{},
		rescan:    make(chan struct{}, 1),
		thumbs:    newThumbCache(512, runtime.GOMAXPROCS(0)),
	}
	s.idx = &index.Index{Root: cfg.Root, Version: index.Version}
	s.res = analysis.Analyze(s.idx, analysis.Options{Algo: s.algo, Threshold: s.threshold})
	return s, nil
}

// Token returns the access token.
func (s *Server) Token() string { return s.cfg.Token }

// NewToken returns a random 128-bit hex token.
func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CheckBind refuses non-loopback listen addresses unless allowRemote is set.
func CheckBind(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if allowRemote || host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to listen on %q: the dashboard binds to loopback only; pass -allow-remote to expose it", addr)
	}
	return nil
}

func (s *Server) broadcast(msg string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subs {
		select {
		case ch <- msg:
		default: // a slow client misses an event and catches up on the next
		}
	}
}

func (s *Server) bumpLocked() string {
	s.version++
	return fmt.Sprintf("event: state\ndata: {\"version\":%d}\n\n", s.version)
}

// Scan builds the index once, reusing the previous one for unchanged
// files, regroups and notifies the dashboards.
func (s *Server) Scan(ctx context.Context) error {
	s.mu.Lock()
	prev := s.idx
	if len(prev.Entries) == 0 && s.cfg.IndexFile != "" {
		if x, err := index.Load(s.cfg.IndexFile); err == nil {
			prev = x
		}
	}
	s.scanning, s.done, s.total = true, 0, 0
	msg := s.bumpLocked()
	s.mu.Unlock()
	s.broadcast(msg)

	var lastSent time.Time
	var progressMu sync.Mutex
	x, err := index.Build(ctx, s.cfg.Root, index.Options{
		Workers: s.cfg.Workers, MaxPixels: s.cfg.MaxPixels, Previous: prev,
		Progress: func(done, total int) {
			s.mu.Lock()
			s.done, s.total = max(s.done, done), total
			s.mu.Unlock()
			progressMu.Lock()
			send := done == total || time.Since(lastSent) > 150*time.Millisecond
			if send {
				lastSent = time.Now()
			}
			progressMu.Unlock()
			if send {
				s.broadcast(fmt.Sprintf("event: progress\ndata: {\"done\":%d,\"total\":%d}\n\n", done, total))
			}
		},
	})

	s.mu.Lock()
	s.scanning = false
	if err != nil {
		s.scanErr = err.Error()
	} else {
		s.scanErr = ""
		s.idx = x
		s.indexedAt = time.Now().UTC()
		s.res = analysis.Analyze(x, analysis.Options{Algo: s.algo, Threshold: s.threshold})
	}
	msg = s.bumpLocked()
	res := s.res
	s.mu.Unlock()
	s.broadcast(msg)
	if err != nil {
		s.cfg.Logger.Warn("scan failed", "err", err)
		return err
	}
	s.cfg.Logger.Info("scan finished", "images", res.Stats.Images, "groups", res.Stats.Groups, "failed", res.Stats.Failed)
	if s.cfg.IndexFile != "" {
		if err := index.Save(s.cfg.IndexFile, x); err != nil {
			s.cfg.Logger.Warn("index not saved", "file", s.cfg.IndexFile, "err", err)
		}
	}
	return nil
}

// Regroup changes the hash and threshold and regroups without rehashing.
func (s *Server) Regroup(algo phash.Algo, threshold int) error {
	if threshold < 0 || threshold > algo.MaxDistance() {
		return fmt.Errorf("threshold must be between 0 and %d for %s", algo.MaxDistance(), algo)
	}
	s.mu.Lock()
	s.algo, s.threshold = algo, threshold
	s.res = analysis.Analyze(s.idx, analysis.Options{Algo: algo, Threshold: threshold})
	msg := s.bumpLocked()
	s.mu.Unlock()
	s.broadcast(msg)
	s.cfg.Logger.Info("regrouped", "hash", algo, "threshold", threshold)
	return nil
}

// run scans at start, then rescans when the directory changes or a
// rescan is requested.
func (s *Server) run(ctx context.Context) {
	_ = s.Scan(ctx)
	last, _ := index.Stamp(s.cfg.Root)
	var tick <-chan time.Time
	if s.cfg.Poll > 0 {
		t := time.NewTicker(s.cfg.Poll)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.rescan:
		case <-tick:
			cur, err := index.Stamp(s.cfg.Root)
			if err != nil || cur == last {
				continue
			}
		}
		_ = s.Scan(ctx)
		last, _ = index.Stamp(s.cfg.Root)
	}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err) // the embedded tree is fixed at build time
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	mux.Handle("GET /api/state", s.guard(http.HandlerFunc(s.handleState)))
	mux.Handle("GET /api/thumb", s.guard(http.HandlerFunc(s.handleThumb)))
	mux.Handle("GET /api/compare", s.guard(http.HandlerFunc(s.handleCompare)))
	mux.Handle("POST /api/settings", s.guard(http.HandlerFunc(s.handleSettings)))
	mux.Handle("POST /api/rescan", s.guard(http.HandlerFunc(s.handleRescan)))
	mux.Handle("GET /api/events", s.guard(http.HandlerFunc(s.handleEvents)))
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// guard accepts the token from the header or, for EventSource and <img>
// which cannot set headers, from the token query parameter.
func (s *Server) guard(next http.Handler) http.Handler {
	want := []byte(s.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(TokenHeader)
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or wrong token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// Serve scans the root and serves on ln until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go s.run(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
		return nil
	}
}

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"image/jpeg"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/pixeltwin/internal/phash"
	"github.com/melisakumral/pixeltwin/internal/synth"
)

const token = "test-token"

func newServer(t *testing.T, mutate func(*Config)) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range synth.Plan()[:8] { // aurora (5 copies), dunes (3 copies)
		data, err := synth.Render(f)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{Addr: "127.0.0.1:0", Token: token, Root: dir, Threshold: -1, Poll: -1,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if mutate != nil {
		mutate(&cfg)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func get(t *testing.T, h http.Handler, path string, withToken bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if withToken {
		req.Header.Set(TokenHeader, token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCheckBindAndNew(t *testing.T) {
	for addr, ok := range map[string]bool{"127.0.0.1:1": true, "[::1]:1": true, "localhost:1": true, "0.0.0.0:1": false, "192.0.2.4:1": false, "nonsense": false} {
		if err := CheckBind(addr, false); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
	if err := CheckBind("0.0.0.0:1", true); err != nil {
		t.Error(err)
	}
	if _, err := New(Config{Addr: "127.0.0.1:0"}); err == nil {
		t.Error("missing root accepted")
	}
	s, err := New(Config{Addr: "127.0.0.1:0", Root: t.TempDir(), Threshold: 999})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Token()) != 32 || s.threshold != phash.PHash.DefaultThreshold() || s.cfg.Poll != 5*time.Second {
		t.Errorf("defaults: token %q threshold %d poll %v", s.Token(), s.threshold, s.cfg.Poll)
	}
}

func TestStateAfterScan(t *testing.T) {
	idxFile := filepath.Join(t.TempDir(), "idx.json")
	s, _ := newServer(t, func(c *Config) { c.IndexFile = idxFile; c.Demo = true })
	if err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	if rec := get(t, h, "/api/state", false); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", rec.Code)
	}
	rec := get(t, h, "/api/state?token="+token, false)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("state: %d %v", rec.Code, rec.Header())
	}
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Result.Stats.Images != 8 || st.Result.Stats.Groups != 2 || st.Scanning || st.Root != "procedural demo set" || st.IndexedAt == nil || len(st.Algos) != 4 {
		t.Errorf("state %+v stats %+v", st, st.Result.Stats)
	}
	if st.Progress.Done != 8 || st.Progress.Total != 8 {
		t.Errorf("progress %+v", st.Progress)
	}
	if _, err := os.Stat(idxFile); err != nil {
		t.Errorf("index file not saved: %v", err)
	}
	// A second server reads the cache file before its first scan.
	s2, _ := newServer(t, func(c *Config) { c.IndexFile = idxFile })
	if err := s2.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s2.State().Result.Stats.Images != 8 {
		t.Error("second scan")
	}
}

func TestThumbAndCompare(t *testing.T) {
	s, _ := newServer(t, nil)
	if err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	rec := get(t, h, "/api/thumb?id=0&token="+token, false)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("thumb: %d %s", rec.Code, rec.Body.String())
	}
	img, err := jpeg.Decode(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() > ThumbSize || b.Dy() > ThumbSize || (b.Dx() != ThumbSize && b.Dy() != ThumbSize) {
		t.Errorf("thumb size %v", b)
	}
	get(t, h, "/api/thumb?id=0", true)
	if s.thumbs.len() != 1 {
		t.Errorf("cache holds %d", s.thumbs.len())
	}
	for _, q := range []string{"id=x", "id=999", "id=-1"} {
		if rec := get(t, h, "/api/thumb?"+q, true); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
	rec = get(t, h, "/api/compare?a=0&b=1", true)
	var c CompareResult
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("compare: %d %s", rec.Code, rec.Body.String())
	}
	if c.IDs != [2]int{0, 1} || c.A.Path == "" || c.Distances[phash.PHash] < 0 || c.Verdict == "" {
		t.Errorf("compare %+v", c)
	}
	if rec := get(t, h, "/api/compare?a=0", true); rec.Code != http.StatusBadRequest {
		t.Errorf("compare without b: %d", rec.Code)
	}
}

func post(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSettingsAndRescan(t *testing.T) {
	s, _ := newServer(t, nil)
	if err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	v := s.State().Version
	if rec := post(t, h, "/api/settings", `{"algo":"combined","threshold":0}`); rec.Code != http.StatusOK {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}
	st := s.State()
	if st.Settings.Algo != phash.Combined || st.Result.Threshold != 0 || st.Version <= v {
		t.Errorf("after settings: %+v", st.Settings)
	}
	for _, body := range []string{`{`, `{"algo":"md5","threshold":3}`, `{"algo":"phash","threshold":65}`, `{"algo":"phash","threshold":-2}`} {
		if rec := post(t, h, "/api/settings", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, rec.Code)
		}
	}
	if rec := post(t, h, "/api/rescan", ""); rec.Code != http.StatusAccepted {
		t.Errorf("rescan: %d", rec.Code)
	}
	if rec := post(t, h, "/api/rescan", ""); rec.Code != http.StatusAccepted {
		t.Errorf("second rescan: %d", rec.Code)
	}
}

func TestScanErrorKeepsLastResult(t *testing.T) {
	s, dir := newServer(t, nil)
	if err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := s.Scan(context.Background()); err == nil {
		t.Fatal("scan of a removed directory succeeded")
	}
	st := s.State()
	if st.Error == "" || st.Result.Stats.Images != 8 {
		t.Errorf("state after error: %q, %d images", st.Error, st.Result.Stats.Images)
	}
}

func TestServeEventsAndUI(t *testing.T) {
	s, dir := newServer(t, func(c *Config) { c.Poll = 50 * time.Millisecond })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()
	base := "http://" + ln.Addr().String()

	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(page), "pixeltwin") {
		t.Errorf("index page: %d", resp.StatusCode)
	}

	resp, err = http.Get(base + "/api/events?token=" + token)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	events := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if line := sc.Text(); strings.HasPrefix(line, "event: ") {
				events <- strings.TrimPrefix(line, "event: ")
			}
		}
		close(events)
	}()
	waitFor := func(name string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case e, ok := <-events:
				if !ok {
					t.Fatalf("stream closed waiting for %s", name)
				}
				if e == name {
					return
				}
			case <-deadline:
				t.Fatalf("no %s event", name)
			}
		}
	}
	waitFor("state")
	for s.State().Scanning || s.State().Result.Stats.Images == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	// A new file is picked up by the watcher.
	data, _ := synth.Render(synth.File{Scene: "moon-phases", Variant: "original"})
	if err := os.WriteFile(filepath.Join(dir, "new.png"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("progress")
	deadline := time.Now().Add(10 * time.Second)
	for s.State().Result.Stats.Images != 9 {
		if time.Now().After(deadline) {
			t.Fatal("watcher did not rescan")
		}
		time.Sleep(25 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
}

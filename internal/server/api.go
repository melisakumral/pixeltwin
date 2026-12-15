package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/phash"
	"github.com/melisakumral/pixeltwin/internal/report"
)

// Settings are the grouping parameters the dashboard can change.
type Settings struct {
	Algo      phash.Algo `json:"algo"`
	Threshold int        `json:"threshold"`
}

// AlgoInfo describes one hash for the settings page.
type AlgoInfo struct {
	Algo             phash.Algo `json:"algo"`
	MaxDistance      int        `json:"maxDistance"`
	DefaultThreshold int        `json:"defaultThreshold"`
}

// Progress reports a running scan.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// State is everything the dashboard draws.
type State struct {
	Version   int              `json:"version"`
	App       string           `json:"app"`
	Root      string           `json:"root"`
	Demo      bool             `json:"demo"`
	IndexFile string           `json:"indexFile,omitempty"`
	IndexedAt *time.Time       `json:"indexedAt,omitempty"`
	Scanning  bool             `json:"scanning"`
	Progress  Progress         `json:"progress"`
	Error     string           `json:"error,omitempty"`
	Settings  Settings         `json:"settings"`
	Algos     []AlgoInfo       `json:"algos"`
	Result    *analysis.Result `json:"result"`
}

// State builds the current dashboard state.
func (s *Server) State() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := State{
		Version:   s.version,
		App:       s.cfg.Version,
		Root:      s.cfg.Root,
		Demo:      s.cfg.Demo,
		IndexFile: s.cfg.IndexFile,
		Scanning:  s.scanning,
		Progress:  Progress{Done: s.done, Total: s.total},
		Error:     s.scanErr,
		Settings:  Settings{Algo: s.algo, Threshold: s.threshold},
		Result:    s.res,
	}
	if s.cfg.Demo {
		st.Root = "procedural demo set"
	}
	if !s.indexedAt.IsZero() {
		t := s.indexedAt
		st.IndexedAt = &t
	}
	for _, a := range phash.Algos {
		st.Algos = append(st.Algos, AlgoInfo{Algo: a, MaxDistance: a.MaxDistance(), DefaultThreshold: a.DefaultThreshold()})
	}
	return st
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.State())
}

// imageParam reads an image ID from the query string and returns the
// image, its file path and a cache key that changes with the file.
func (s *Server) imageParam(r *http.Request, name string) (analysis.Image, string, string, error) {
	id, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return analysis.Image{}, "", "", fmt.Errorf("%s must be an image id", name)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	im, ok := s.res.Image(id)
	if !ok {
		return analysis.Image{}, "", "", fmt.Errorf("no image %d", id)
	}
	for _, e := range s.idx.Entries {
		if e.Path == im.Path {
			abs := s.idx.Abs(e)
			return im, abs, abs + "\x00" + e.ModTime.String() + "\x00" + strconv.FormatInt(e.Bytes, 10), nil
		}
	}
	return analysis.Image{}, "", "", fmt.Errorf("no image %d", id)
}

func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	_, abs, key, err := s.imageParam(r, "id")
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	data, err := s.thumbs.get(key, func() ([]byte, error) { return renderThumb(abs, s.cfg.MaxPixels) })
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// CompareResult is the comparison of two indexed images.
type CompareResult struct {
	report.Comparison
	IDs [2]int `json:"ids"`
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	a, _, _, errA := s.imageParam(r, "a")
	b, _, _, errB := s.imageParam(r, "b")
	if errA != nil || errB != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a and b must be image ids"})
		return
	}
	s.mu.RLock()
	algo, th := s.algo, s.threshold
	s.mu.RUnlock()
	side := func(im analysis.Image) report.Side {
		return report.Side{Path: im.Path, Hash: im.Hash, Info: imageInfo(im)}
	}
	c := report.Compare(side(a), side(b), algo, th)
	writeJSON(w, http.StatusOK, CompareResult{Comparison: c, IDs: [2]int{a.ID, b.ID}})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in Settings
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be {\"algo\":..., \"threshold\":...}"})
		return
	}
	algo, err := phash.ParseAlgo(string(in.Algo))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.Regroup(algo, in.Threshold); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, Settings{Algo: algo, Threshold: in.Threshold})
}

func (s *Server) handleRescan(w http.ResponseWriter, _ *http.Request) {
	select {
	case s.rescan <- struct{}{}:
	default: // one is already queued
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"queued": true})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan string, 8)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	v := s.version
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	_, _ = fmt.Fprintf(w, "retry: 3000\nevent: state\ndata: {\"version\":%d}\n\n", v)
	fl.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprint(w, msg)
		case <-ping.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
		}
		fl.Flush()
	}
}

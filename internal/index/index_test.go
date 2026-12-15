package index

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/melisakumral/pixeltwin/internal/synth"
)

// demoDir writes a few demo files plus noise the walk must skip.
func demoDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range synth.Plan()[:6] {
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
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o600))
	must(os.WriteFile(filepath.Join(dir, "broken.png"), []byte("not really a png"), 0o600))
	must(os.MkdirAll(filepath.Join(dir, ".cache"), 0o750))
	must(os.WriteFile(filepath.Join(dir, ".cache", "skip.png"), []byte("x"), 0o600))
	return dir
}

func TestBuild(t *testing.T) {
	dir := demoDir(t)
	var calls atomic.Int32
	x, err := Build(context.Background(), dir, Options{Workers: 3, Progress: func(done, total int) {
		calls.Add(1)
		if done > total {
			t.Errorf("progress %d/%d", done, total)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Entries) != 7 || int(calls.Load()) != 7 {
		t.Fatalf("entries %d, progress calls %d", len(x.Entries), calls.Load())
	}
	if x.Entries[0].Path != "broken.png" || x.Entries[0].OK() {
		t.Errorf("first entry %+v", x.Entries[0])
	}
	if len(x.Valid()) != 6 {
		t.Errorf("valid %d", len(x.Valid()))
	}
	e := x.Valid()[0]
	if e.Path != "camera/aurora-veil.png" || e.Width != 640 || e.Format != "png" || e.Hash.P == 0 {
		t.Errorf("entry %+v", e)
	}
	if _, err := os.Stat(x.Abs(e)); err != nil {
		t.Error(err)
	}
	if e.Info().Pixels() != 640*480 {
		t.Error("info")
	}
}

func TestBuildReusesPrevious(t *testing.T) {
	dir := demoDir(t)
	first, err := Build(context.Background(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Poison a previous hash: if Build reuses the entry, the poison survives.
	first.Entries[1].Hash.P = 42
	second, err := Build(context.Background(), dir, Options{Previous: first})
	if err != nil {
		t.Fatal(err)
	}
	if second.Entries[1].Hash.P != 42 {
		t.Error("unchanged file was hashed again")
	}
	// Touching the file invalidates the reuse.
	p := second.Abs(second.Entries[1])
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	third, err := Build(context.Background(), dir, Options{Previous: second})
	if err != nil {
		t.Fatal(err)
	}
	if third.Entries[1].Hash.P == 42 {
		t.Error("modified file was not hashed again")
	}
}

func TestBuildCancelAndMissing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Build(ctx, demoDir(t), Options{Workers: 1}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled build: %v", err)
	}
	if _, err := Build(context.Background(), filepath.Join(t.TempDir(), "nope"), Options{}); err == nil {
		t.Error("missing root accepted")
	}
}

func TestStampChanges(t *testing.T) {
	dir := demoDir(t)
	a, err := Stamp(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Stamp(dir)
	if a != b {
		t.Error("stamp not stable")
	}
	if err := os.WriteFile(filepath.Join(dir, "new.gif"), []byte("GIF89a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _ := Stamp(dir); c == a {
		t.Error("stamp ignored a new file")
	}
}

package index

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	x, err := Build(context.Background(), demoDir(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "idx.json")
	if err := Save(p, x); err != nil {
		t.Fatal(err)
	}
	y, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(y.Entries) != len(x.Entries) || y.Entries[2].Hash != x.Entries[2].Hash || !y.Entries[2].ModTime.Equal(x.Entries[2].ModTime) {
		t.Errorf("round trip lost data")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".pixeltwin-*"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestLoadRejects(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := Load(write("bad.json", "{")); err == nil {
		t.Error("broken json")
	}
	if _, err := Load(write("old.json", `{"version":0}`)); err == nil {
		t.Error("old version")
	}
	for _, p := range []string{"../etc/passwd.png", "/abs.png", "a/../../b.png", `a\b.png`, "", "./a.png"} {
		x := &Index{Version: Version, Entries: []Entry{{Path: p}}}
		if err := x.Validate(); !errors.Is(err, ErrBadEntry) {
			t.Errorf("%q accepted", p)
		}
	}
	ok := &Index{Version: Version, Entries: []Entry{{Path: "camera/a b.png"}, {Path: "x.gif"}}}
	if err := ok.Validate(); err != nil {
		t.Error(err)
	}
	if _, err := Load(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("missing file")
	}
}

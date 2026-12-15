package analysis

import (
	"context"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/phash"
	"github.com/melisakumral/pixeltwin/internal/synth"
)

var (
	demoOnce sync.Once
	demoIdx  *index.Index
	demoErr  error
)

func demo(t *testing.T) *index.Index {
	t.Helper()
	demoOnce.Do(func() {
		dir, err := tempDir()
		if err != nil {
			demoErr = err
			return
		}
		if _, demoErr = synth.WriteDemo(dir); demoErr != nil {
			return
		}
		demoIdx, demoErr = index.Build(context.Background(), dir, index.Options{})
	})
	if demoErr != nil {
		t.Fatal(demoErr)
	}
	return demoIdx
}

// scene maps a demo path such as "phone/aurora-veil_web.jpg" to its scene.
func scene(p string) string {
	base := path.Base(p)
	base = strings.TrimSuffix(base, path.Ext(base))
	if i := strings.Index(base, "_"); i >= 0 {
		base = base[:i]
	}
	return base
}

func TestDemoGroupsMatchScenes(t *testing.T) {
	x := demo(t)
	want := map[string]int{}
	for _, f := range synth.Plan() {
		want[f.Scene]++
	}
	multi := 0
	for _, n := range want {
		if n > 1 {
			multi++
		}
	}
	for _, algo := range []phash.Algo{phash.PHash, phash.Combined} {
		r := Analyze(x, Options{Algo: algo, Threshold: -1})
		if len(r.Groups) != multi {
			t.Errorf("%s: %d groups, want %d", algo, len(r.Groups), multi)
		}
		for _, g := range r.Groups {
			keep := r.Images[g.Keep]
			s := scene(keep.Path)
			if !strings.HasPrefix(keep.Path, "camera/") || !keep.Keep {
				t.Errorf("%s: group %d keeps %s", algo, g.ID, keep.Path)
			}
			if len(g.Members) != want[s] {
				t.Errorf("%s: group %s has %d members, want %d", algo, s, len(g.Members), want[s])
			}
			for _, id := range g.Members {
				if im := r.Images[id]; scene(im.Path) != s || im.Group != g.ID || im.Distance > r.Threshold && g.Spread < im.Distance {
					t.Errorf("%s: %s in group of %s", algo, im.Path, s)
				}
			}
			if g.Members[0] != g.Keep || g.Reclaim >= g.Bytes {
				t.Errorf("%s: group %d bookkeeping %+v", algo, g.ID, g)
			}
		}
		st := r.Stats
		if st.Images != len(synth.Plan()) || st.Grouped+st.Unique != st.Images || st.Duplicates != st.Grouped-st.Groups {
			t.Errorf("%s: stats %+v", algo, st)
		}
		if st.Formats["png"] == 0 || st.Formats["jpeg"] == 0 || st.Formats["gif"] == 0 || st.ReclaimBytes <= 0 {
			t.Errorf("%s: stats %+v", algo, st)
		}
	}
}

func TestWeakerHashesStillRun(t *testing.T) {
	x := demo(t)
	for _, algo := range []phash.Algo{phash.AHash, phash.DHash} {
		r := Analyze(x, Options{Algo: algo, Threshold: -1})
		if len(r.Groups) < 5 {
			t.Errorf("%s: only %d groups", algo, len(r.Groups))
		}
		t.Logf("%s: %d groups, %d grouped", algo, len(r.Groups), r.Stats.Grouped)
	}
}

func TestEdgesAndNearest(t *testing.T) {
	r := Analyze(demo(t), Options{Threshold: -1})
	if len(r.Edges) == 0 {
		t.Fatal("no edges")
	}
	perImage := map[int]int{}
	for i, e := range r.Edges {
		if e.A >= e.B || e.D > 2*r.Threshold {
			t.Errorf("edge %+v", e)
		}
		if i > 0 && r.Edges[i-1] == e {
			t.Errorf("duplicate edge %+v", e)
		}
		perImage[e.A]++
	}
	for _, im := range r.Images {
		if im.Nearest < 0 || (im.Group != 0 && im.Nearest > r.Threshold) {
			t.Errorf("%s: nearest %d", im.Path, im.Nearest)
		}
	}
	if im, ok := r.Image(0); !ok || im.ID != 0 {
		t.Error("Image(0)")
	}
	if _, ok := r.Image(-1); ok {
		t.Error("Image(-1)")
	}
	if im, ok := r.FindPath("camera/aurora-veil.png"); !ok || !im.Keep {
		t.Errorf("FindPath: %+v", im)
	}
	if _, ok := r.FindPath("nope.png"); ok {
		t.Error("FindPath(nope)")
	}
}

func TestOptionsAndFailures(t *testing.T) {
	x := &index.Index{Entries: []index.Entry{
		{Path: "a.png", Format: "png", Width: 10, Height: 10, Bytes: 100, Hash: phash.Set{P: 0}},
		{Path: "b.png", Format: "png", Width: 5, Height: 5, Bytes: 50, Hash: phash.Set{P: 1}},
		{Path: "c.png", Format: "png", Width: 5, Height: 5, Bytes: 50, Hash: phash.Set{P: 3}},
		{Path: "bad.png", Error: "unsupported image format"},
	}}
	r := Analyze(x, Options{Threshold: 1})
	if len(r.Groups) != 1 || len(r.Groups[0].Members) != 3 || r.Groups[0].Keep != 0 || r.Groups[0].Spread != 2 {
		t.Errorf("groups %+v", r.Groups)
	}
	if len(r.Failures) != 1 || r.Stats.Failed != 1 || r.Algo != phash.PHash {
		t.Errorf("failures %+v", r.Failures)
	}
	if r := Analyze(x, Options{Threshold: 1, MinSize: 4}); len(r.Groups) != 0 || r.Stats.Unique != 3 {
		t.Errorf("min size: %+v", r.Groups)
	}
	if r := Analyze(&index.Index{}, Options{Threshold: -1}); r.Stats.Images != 0 || r.Groups == nil || r.Edges == nil {
		t.Error("empty index")
	}
}

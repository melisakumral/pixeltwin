package synth

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/melisakumral/pixeltwin/internal/imageio"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

func TestRNGDeterministic(t *testing.T) {
	a, b := newRNG(5), newRNG(5)
	for range 100 {
		if a.next() != b.next() {
			t.Fatal("same seed, different stream")
		}
	}
	r := newRNG(9)
	for range 1000 {
		if v := r.between(2, 3); v < 2 || v >= 3 {
			t.Fatalf("between out of range: %v", v)
		}
	}
}

func TestScenesDrawAndDiffer(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Scenes() {
		if seen[s.Name] {
			t.Errorf("duplicate scene %s", s.Name)
		}
		seen[s.Name] = true
		m := s.Draw(64, 48)
		if m.Bounds() != image.Rect(0, 0, 64, 48) {
			t.Errorf("%s: bounds %v", s.Name, m.Bounds())
		}
		if !bytes.Equal(m.Pix, s.Draw(64, 48).Pix) {
			t.Errorf("%s: not deterministic", s.Name)
		}
	}
	for name := range demoPlan {
		if !seen[name] {
			t.Errorf("plan names unknown scene %s", name)
		}
	}
}

func TestCrop(t *testing.T) {
	src := Scenes()[0].Draw(100, 50)
	c := Crop(src, 0.1)
	if c.Bounds().Dx() != 80 || c.Bounds().Dy() != 40 {
		t.Fatalf("crop bounds %v", c.Bounds())
	}
	if c.RGBAAt(0, 0) != src.RGBAAt(10, 5) || c.RGBAAt(79, 39) != src.RGBAAt(89, 44) {
		t.Error("crop offset")
	}
}

func TestPlanAndWrite(t *testing.T) {
	plan := Plan()
	if len(plan) < 40 {
		t.Fatalf("demo set has only %d files", len(plan))
	}
	dir := t.TempDir()
	files, err := WriteDemo(dir)
	if err != nil {
		t.Fatal(err)
	}
	formats := map[string]int{}
	for _, f := range files {
		img, info, err := imageio.Decode(filepath.Join(dir, filepath.FromSlash(f.Path)), 0)
		if err != nil {
			t.Fatalf("%s: %v", f.Path, err)
		}
		formats[info.Format]++
		if f.Variant == "original" && (img.Bounds().Dx() != BaseWidth || info.Format != imageio.PNG) {
			t.Errorf("%s: %+v", f.Path, info)
		}
		if f.Variant == "half" && info.Width != BaseWidth/2 {
			t.Errorf("%s: width %d", f.Path, info.Width)
		}
	}
	if formats[imageio.PNG] == 0 || formats[imageio.JPEG] == 0 || formats[imageio.GIF] == 0 {
		t.Errorf("formats %v", formats)
	}
	if _, err := os.Stat(filepath.Join(dir, "camera", "aurora-veil.png")); err != nil {
		t.Error(err)
	}
	if _, err := Render(File{Scene: "nope", Variant: "original"}); err == nil {
		t.Error("unknown scene rendered")
	}
	if _, err := Render(File{Scene: "aurora-veil", Variant: "nope"}); err == nil {
		t.Error("unknown variant rendered")
	}
}

// TestVariantsStayTwins pins the property the demo set exists for: every
// copy of a scene is within the default pHash threshold of the original,
// and different scenes are far outside it.
func TestVariantsStayTwins(t *testing.T) {
	plan := Plan()
	sets := make([]phash.Set, len(plan))
	for i, f := range plan {
		data, err := Render(f)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := imageio.DecodeReader(bytes.NewReader(data), int64(len(data)), 0)
		if err != nil {
			t.Fatal(err)
		}
		sets[i] = phash.Compute(img)
	}
	th := phash.PHash.DefaultThreshold()
	for i := range plan {
		for j := i + 1; j < len(plan); j++ {
			d := sets[i].Distance(sets[j], phash.PHash)
			sameScene := plan[i].Scene == plan[j].Scene
			if sameScene && d > th {
				t.Errorf("%s vs %s: distance %d > %d", plan[i].Path, plan[j].Path, d, th)
			}
			if !sameScene && d <= th+4 {
				t.Errorf("%s vs %s: different scenes only %d apart", plan[i].Path, plan[j].Path, d)
			}
		}
	}
	if !strings.HasPrefix(plan[0].Path, "camera/") {
		t.Errorf("first file %s", plan[0].Path)
	}
}

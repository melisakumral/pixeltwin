package phash

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestDCTConstant(t *testing.T) {
	c := DCT(grid(32, 32, func(int, int) float64 { return 100 }))
	if math.Abs(c[0]-3200) > 1e-6 {
		t.Errorf("DC = %v, want 3200", c[0])
	}
	for i, v := range c[1:] {
		if math.Abs(v) > 1e-6 {
			t.Errorf("coefficient %d = %v", i+1, v)
		}
	}
}

func TestDCTSingleFrequency(t *testing.T) {
	c := DCT(grid(32, 32, func(x, _ int) float64 {
		return 100 * math.Cos(math.Pi*float64(2*x+1)*3/64)
	}))
	best := 0
	for i := range c {
		if math.Abs(c[i]) > math.Abs(c[best]) {
			best = i
		}
	}
	if best != 3 {
		t.Errorf("peak at %d, want 3 (u=3, v=0)", best)
	}
}

// scene draws a few soft shapes at any resolution.
func scene(w, h int) image.Image {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			v := 40 + 120*fy
			if (fx-0.3)*(fx-0.3)+(fy-0.4)*(fy-0.4) < 0.04 {
				v = 240
			}
			if fx > 0.6 && fx < 0.9 && fy > 0.55 && fy < 0.85 {
				v = 20
			}
			m.Set(x, y, color.Gray{Y: uint8(v)})
		}
	}
	return m
}

func TestComputeSurvivesScaling(t *testing.T) {
	big, small := Compute(scene(640, 480)), Compute(scene(160, 120))
	for _, a := range []Algo{AHash, DHash, PHash} {
		if d := big.Distance(small, a); d > 4 {
			t.Errorf("%s distance after scaling = %d", a, d)
		}
	}
	flipped := image.NewRGBA(image.Rect(0, 0, 320, 240))
	src := scene(320, 240)
	for y := range 240 {
		for x := range 320 {
			flipped.Set(319-x, y, src.At(x, y))
		}
	}
	if d := big.Distance(Compute(flipped), PHash); d < 16 {
		t.Errorf("mirror image too close: %d", d)
	}
}

func TestPerceptualIgnoresDCBit(t *testing.T) {
	h := Perceptual(grid(32, 32, func(x, y int) float64 { return float64(x*7 + y*3) }))
	if h.Bit(0, 0) {
		t.Error("DC bit set")
	}
}

package phash

import (
	"encoding/json"
	"testing"

	"github.com/melisakumral/pixeltwin/internal/imageio"
)

func grid(w, h int, f func(x, y int) float64) *imageio.Gray {
	g := &imageio.Gray{W: w, H: h, Pix: make([]float64, w*h)}
	for y := range h {
		for x := range w {
			g.Pix[y*w+x] = f(x, y)
		}
	}
	return g
}

func TestHashText(t *testing.T) {
	h := Hash(0xf0f0_0000_dead_beef)
	if h.String() != "f0f00000deadbeef" {
		t.Fatal(h.String())
	}
	b, _ := json.Marshal(struct{ H Hash }{h})
	var back struct{ H Hash }
	if err := json.Unmarshal(b, &back); err != nil || back.H != h {
		t.Fatalf("%s: %v %v", b, err, back.H)
	}
	for _, bad := range []string{"", "abc", "zzzzzzzzzzzzzzzz", "f0f00000deadbeef0"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func TestBitAndDistance(t *testing.T) {
	h := Hash(1 << 63)
	if !h.Bit(0, 0) || h.Bit(1, 0) || Hash(1).Bit(7, 7) != true {
		t.Error("bit order")
	}
	if Distance(0, ^Hash(0)) != 64 || Distance(0b1011, 0b0001) != 2 || Distance(h, h) != 0 {
		t.Error("distance")
	}
}

func TestAverage(t *testing.T) {
	// The left half is bright, so its 32 bits are set.
	h := Average(grid(8, 8, func(x, _ int) float64 {
		if x < 4 {
			return 200
		}
		return 10
	}))
	for y := range 8 {
		for x := range 8 {
			if h.Bit(x, y) != (x < 4) {
				t.Fatalf("bit %d,%d", x, y)
			}
		}
	}
	// Brightening everything does not change the hash.
	h2 := Average(grid(16, 16, func(x, _ int) float64 {
		if x < 8 {
			return 250
		}
		return 60
	}))
	if h != h2 {
		t.Errorf("%s != %s", h, h2)
	}
}

func TestDifference(t *testing.T) {
	falling := Difference(grid(9, 8, func(x, _ int) float64 { return float64(255 - 20*x) }))
	if falling != ^Hash(0) {
		t.Errorf("falling ramp: %s", falling)
	}
	rising := Difference(grid(9, 8, func(x, _ int) float64 { return float64(20 * x) }))
	if rising != 0 {
		t.Errorf("rising ramp: %s", rising)
	}
	if Distance(falling, rising) != 64 {
		t.Error("opposite ramps")
	}
}

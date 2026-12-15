package imageio

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"testing"
)

// halves is white on the left half and black on the right.
func halves(w, h int) *image.RGBA {
	m := solid(w, h, color.RGBA{A: 255})
	for y := range h {
		for x := range w / 2 {
			m.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	return m
}

func TestLumaBoxAverage(t *testing.T) {
	g := Luma(halves(64, 32), 2, 1)
	if math.Abs(g.At(0, 0)-255) > 0.01 || g.At(1, 0) != 0 {
		t.Errorf("halves: %v", g.Pix)
	}
	g = Luma(halves(64, 32), 1, 1)
	if math.Abs(g.Pix[0]-127.5) > 0.01 {
		t.Errorf("mean: %v", g.Pix)
	}
}

func TestLumaTypesAgree(t *testing.T) {
	src := halves(48, 48)
	gray := image.NewGray(src.Bounds())
	nrgba := image.NewNRGBA(src.Bounds())
	pal := image.NewPaletted(src.Bounds(), color.Palette{color.Black, color.White})
	for y := range 48 {
		for x := range 48 {
			c := src.At(x, y)
			gray.Set(x, y, c)
			nrgba.Set(x, y, c)
			pal.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, src, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	ycc, err := jpeg.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	want := Luma(src, 4, 4)
	for name, img := range map[string]image.Image{"gray": gray, "nrgba": nrgba, "paletted": pal, "ycbcr": ycc, "generic": image.Image(struct{ image.Image }{src})} {
		got := Luma(img, 4, 4)
		for i := range want.Pix {
			if math.Abs(got.Pix[i]-want.Pix[i]) > 4 {
				t.Errorf("%s: cell %d = %.1f, want %.1f", name, i, got.Pix[i], want.Pix[i])
				break
			}
		}
	}
}

func TestLumaUpsamplesSmallImages(t *testing.T) {
	g := Luma(halves(2, 2), 8, 8)
	for i, v := range g.Pix {
		x := i % 8
		if (x < 4 && v != 255) || (x >= 4 && v != 0) {
			t.Fatalf("cell %d (x=%d) = %v", i, x, v)
		}
	}
}

func TestGrayResize(t *testing.T) {
	g := Luma(halves(64, 64), 64, 64).Resize(2, 2)
	if math.Abs(g.At(0, 1)-255) > 0.01 || g.At(1, 1) != 0 {
		t.Errorf("resize: %v", g.Pix)
	}
	up := g.Resize(4, 4)
	if up.At(0, 0) != g.At(0, 0) || up.At(3, 3) != g.At(1, 1) {
		t.Errorf("upsize: %v", up.Pix)
	}
}

func TestResizeAndFit(t *testing.T) {
	r := Resize(halves(100, 50), 10, 5)
	if r.Bounds().Dx() != 10 || r.RGBAAt(0, 0).R != 255 || r.RGBAAt(9, 4).R != 0 {
		t.Errorf("resize: %v %v", r.Bounds(), r.RGBAAt(0, 0))
	}
	up := Resize(halves(2, 2), 4, 4)
	if up.RGBAAt(1, 3).R != 255 || up.RGBAAt(2, 0).R != 0 {
		t.Error("nearest upscale")
	}
	cases := [][4]int{{800, 600, 160, 160}, {600, 800, 160, 120}, {100, 50, 160, 100}, {5000, 2, 160, 160}}
	for _, c := range cases {
		w, h := Fit(c[0], c[1], c[2])
		if w > c[2] || h > c[2] || (c[0] <= c[2] && w != c[0]) || h < 1 {
			t.Errorf("Fit(%d,%d,%d) = %d,%d", c[0], c[1], c[2], w, h)
		}
	}
	if w, h := Fit(800, 600, 160); w != 160 || h != 120 {
		t.Errorf("landscape: %d %d", w, h)
	}
}

func TestThumbnailJPEG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 400, 300)) // fully transparent
	data, err := ThumbnailJPEG(src, 100, 80, color.RGBA{20, 10, 60, 255})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 100 || b.Dy() != 75 {
		t.Errorf("size %v", b)
	}
	r, _, bl, _ := img.At(50, 40).RGBA()
	if r>>8 > 40 || bl>>8 < 40 {
		t.Errorf("background not applied: r=%d b=%d", r>>8, bl>>8)
	}
}

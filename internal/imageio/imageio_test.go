package imageio

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func solid(w, h int, c color.RGBA) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return m
}

func encode(t *testing.T, format string, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	var err error
	switch format {
	case PNG:
		err = png.Encode(&b, img)
	case JPEG:
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 90})
	case GIF:
		err = gif.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDecodeFormats(t *testing.T) {
	img := solid(40, 30, color.RGBA{200, 40, 120, 255})
	for _, f := range []string{PNG, JPEG, GIF} {
		data := encode(t, f, img)
		got, info, err := DecodeReader(bytes.NewReader(data), int64(len(data)), 0)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if info.Format != f || info.Width != 40 || info.Height != 30 || info.Bytes != int64(len(data)) {
			t.Errorf("%s: info %+v", f, info)
		}
		if got.Bounds().Dx() != 40 || info.Pixels() != 1200 {
			t.Errorf("%s: bounds %v", f, got.Bounds())
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	data := []byte("BM this is not an image at all")
	if _, _, err := DecodeReader(bytes.NewReader(data), int64(len(data)), 0); !errors.Is(err, ErrUnsupported) {
		t.Errorf("garbage: %v", err)
	}
	big := encode(t, PNG, solid(100, 100, color.RGBA{A: 255}))
	if _, info, err := DecodeReader(bytes.NewReader(big), int64(len(big)), 5000); !errors.Is(err, ErrTooLarge) || info.Width != 100 {
		t.Errorf("budget: %v %+v", err, info)
	}
}

func TestDecodeFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(p, encode(t, PNG, solid(8, 8, color.RGBA{A: 255})), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, info, err := Decode(p, 0); err != nil || info.Format != PNG {
		t.Fatalf("%v %+v", err, info)
	}
	if _, _, err := Decode(filepath.Join(t.TempDir(), "missing.png"), 0); err == nil {
		t.Error("missing file decoded")
	}
}

func TestIsImagePath(t *testing.T) {
	for name, want := range map[string]bool{
		"a.png": true, "B.JPG": true, "c.jpeg": true, "d.gif": true, "e.Jpe": true,
		"f.webp": false, "g.txt": false, "png": false,
	} {
		if IsImagePath(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

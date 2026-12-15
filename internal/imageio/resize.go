package imageio

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
)

// Resize scales img to w×h. Downscaling averages every source pixel into
// its target pixel; upscaling repeats the nearest source pixel.
func Resize(img image.Image, w, h int) *image.RGBA {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if sw <= 0 || sh <= 0 {
		return out
	}
	if w > sw || h > sh {
		for y := range h {
			for x := range w {
				out.Set(x, y, img.At(b.Min.X+x*sw/w, b.Min.Y+y*sh/h))
			}
		}
		return out
	}
	sums := make([]uint64, w*h*4)
	counts := make([]uint64, w*h)
	col := make([]int, sw)
	for x := range sw {
		col[x] = x * w / sw
	}
	for y := range sh {
		row := (y * h / sh) * w
		for x := range sw {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := row + col[x]
			sums[i*4] += uint64(r)
			sums[i*4+1] += uint64(g)
			sums[i*4+2] += uint64(bl)
			sums[i*4+3] += uint64(a)
			counts[i]++
		}
	}
	for i, n := range counts {
		if n == 0 {
			continue
		}
		for c := range 4 {
			out.Pix[i*4+c] = uint8(sums[i*4+c] / n >> 8) // #nosec G115 -- a 16-bit mean shifted to 8 bits
		}
	}
	return out
}

// Fit returns the size of a w×h image scaled to fit inside max×max,
// keeping the aspect ratio and never enlarging.
func Fit(w, h, maxSide int) (int, int) {
	if w <= maxSide && h <= maxSide {
		return w, h
	}
	if w >= h {
		return maxSide, max(1, h*maxSide/w)
	}
	return max(1, w*maxSide/h), maxSide
}

// Thumbnail scales img to fit inside maxSide×maxSide.
func Thumbnail(img image.Image, maxSide int) *image.RGBA {
	b := img.Bounds()
	w, h := Fit(b.Dx(), b.Dy(), maxSide)
	return Resize(img, w, h)
}

// ThumbnailJPEG renders a thumbnail as JPEG, flattened onto bg so that
// transparent areas do not turn black.
func ThumbnailJPEG(img image.Image, maxSide, quality int, bg color.RGBA) ([]byte, error) {
	t := Thumbnail(img, maxSide)
	for i := 0; i < len(t.Pix); i += 4 {
		a := uint32(t.Pix[i+3])
		if a == 255 {
			continue
		}
		inv := 255 - a
		t.Pix[i] = uint8(uint32(t.Pix[i]) + uint32(bg.R)*inv/255)     // #nosec G115 -- premultiplied sum stays within 255
		t.Pix[i+1] = uint8(uint32(t.Pix[i+1]) + uint32(bg.G)*inv/255) // #nosec G115 -- as above
		t.Pix[i+2] = uint8(uint32(t.Pix[i+2]) + uint32(bg.B)*inv/255) // #nosec G115 -- as above
		t.Pix[i+3] = 255
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, t, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

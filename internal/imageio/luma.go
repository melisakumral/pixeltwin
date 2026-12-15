package imageio

import (
	"image"
	"image/color"
)

// Gray is a row-major luminance grid with values from 0 to 255.
type Gray struct {
	W, H int
	Pix  []float64
}

// At returns the luminance of cell (x, y).
func (g *Gray) At(x, y int) float64 { return g.Pix[y*g.W+x] }

// lumaFunc returns a fast per-pixel luminance reader for common image types.
func lumaFunc(img image.Image) func(x, y int) float64 {
	switch m := img.(type) {
	case *image.YCbCr:
		return func(x, y int) float64 { return float64(m.Y[m.YOffset(x, y)]) }
	case *image.Gray:
		return func(x, y int) float64 { return float64(m.Pix[m.PixOffset(x, y)]) }
	case *image.RGBA:
		return func(x, y int) float64 {
			i := m.PixOffset(x, y)
			return luma8(m.Pix[i], m.Pix[i+1], m.Pix[i+2])
		}
	case *image.NRGBA:
		return func(x, y int) float64 {
			i := m.PixOffset(x, y)
			a := float64(m.Pix[i+3]) / 255
			return luma8(m.Pix[i], m.Pix[i+1], m.Pix[i+2]) * a
		}
	case *image.Paletted:
		pal := make([]float64, len(m.Palette))
		for i, c := range m.Palette {
			pal[i] = lumaColor(c)
		}
		return func(x, y int) float64 {
			idx := int(m.Pix[m.PixOffset(x, y)])
			if idx < len(pal) {
				return pal[idx]
			}
			return 0
		}
	}
	return func(x, y int) float64 { return lumaColor(img.At(x, y)) }
}

// luma8 is the Rec. 601 luma of an 8-bit RGB triple, the same weights
// JPEG uses for its Y channel, so a PNG and its JPEG copy agree.
func luma8(r, g, b uint8) float64 {
	return 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
}

func lumaColor(c color.Color) float64 {
	r, g, b, _ := c.RGBA() // premultiplied, as the encoders see it
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}

// Luma reduces img to a w×h luminance grid. Every source pixel is averaged
// into the cell it falls in (a box filter), so detail is not aliased away.
// Cells that receive no pixel, when the image is smaller than the grid,
// take the nearest source pixel.
func Luma(img image.Image, w, h int) *Gray {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	g := &Gray{W: w, H: h, Pix: make([]float64, w*h)}
	if sw <= 0 || sh <= 0 || w <= 0 || h <= 0 {
		return g
	}
	at := lumaFunc(img)
	counts := make([]int, w*h)
	col := make([]int, sw)
	for x := range sw {
		col[x] = x * w / sw
	}
	for y := range sh {
		row := (y * h / sh) * w
		for x := range sw {
			i := row + col[x]
			g.Pix[i] += at(b.Min.X+x, b.Min.Y+y)
			counts[i]++
		}
	}
	for i, n := range counts {
		if n > 0 {
			g.Pix[i] /= float64(n)
			continue
		}
		cx, cy := i%w, i/w
		sx := b.Min.X + (2*cx+1)*sw/(2*w)
		sy := b.Min.Y + (2*cy+1)*sh/(2*h)
		g.Pix[i] = at(sx, sy)
	}
	return g
}

// Resize scales g to w×h with the same box filter as Luma.
func (g *Gray) Resize(w, h int) *Gray {
	out := &Gray{W: w, H: h, Pix: make([]float64, w*h)}
	counts := make([]int, w*h)
	for y := range g.H {
		ty := y * h / g.H
		for x := range g.W {
			i := ty*w + x*w/g.W
			out.Pix[i] += g.Pix[y*g.W+x]
			counts[i]++
		}
	}
	for i, n := range counts {
		if n > 0 {
			out.Pix[i] /= float64(n)
			continue
		}
		cx, cy := i%w, i/w
		out.Pix[i] = g.At((2*cx+1)*g.W/(2*w), (2*cy+1)*g.H/(2*h))
	}
	return out
}

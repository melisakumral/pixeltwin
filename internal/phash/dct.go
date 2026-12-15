package phash

import (
	"image"
	"math"
	"slices"

	"github.com/melisakumral/pixeltwin/internal/imageio"
)

const (
	dctN    = 32 // input grid side
	dctKeep = 8  // low-frequency coefficients kept per axis
)

// cosTable[u][x] = alpha(u) * cos(pi*(2x+1)*u / 2N): the orthonormal
// DCT-II basis, built once.
var cosTable = func() [dctKeep][dctN]float64 {
	var t [dctKeep][dctN]float64
	for u := range dctKeep {
		alpha := math.Sqrt(2.0 / dctN)
		if u == 0 {
			alpha = math.Sqrt(1.0 / dctN)
		}
		for x := range dctN {
			t[u][x] = alpha * math.Cos(math.Pi*float64(2*x+1)*float64(u)/(2*dctN))
		}
	}
	return t
}()

// DCT returns the top-left 8×8 block of the two-dimensional DCT-II of a
// 32×32 grid, row-major (index v*8+u, v vertical frequency). The
// transform is separable: rows first, then columns of the row results.
func DCT(g *imageio.Gray) [dctKeep * dctKeep]float64 {
	if g.W != dctN || g.H != dctN {
		g = g.Resize(dctN, dctN)
	}
	var rows [dctN][dctKeep]float64
	for y := range dctN {
		line := g.Pix[y*dctN : (y+1)*dctN]
		for u := range dctKeep {
			var s float64
			for x, v := range line {
				s += v * cosTable[u][x]
			}
			rows[y][u] = s
		}
	}
	var out [dctKeep * dctKeep]float64
	for v := range dctKeep {
		for u := range dctKeep {
			var s float64
			for y := range dctN {
				s += rows[y][u] * cosTable[v][y]
			}
			out[v*dctKeep+u] = s
		}
	}
	return out
}

// Perceptual returns the pHash of a 32×32 luminance grid. It keeps the
// 8×8 lowest frequencies of the DCT, which describe the overall structure
// of the picture, and sets a bit where a coefficient is above the median
// of the 63 non-DC coefficients. Fine detail, JPEG noise and scaling live
// in the discarded high frequencies.
func Perceptual(g *imageio.Gray) Hash {
	c := DCT(g)
	ac := make([]float64, 0, len(c)-1)
	ac = append(ac, c[1:]...)
	slices.Sort(ac)
	median := ac[len(ac)/2]
	return fromBits(func(i int) bool { return i != 0 && c[i] > median })
}

// Compute hashes an image. It reduces the image once to a 64×64 grid and
// derives the three smaller grids from it.
func Compute(img image.Image) Set {
	g := imageio.Luma(img, 64, 64)
	return Set{
		A: Average(g.Resize(8, 8)),
		D: Difference(g.Resize(9, 8)),
		P: Perceptual(g.Resize(dctN, dctN)),
	}
}

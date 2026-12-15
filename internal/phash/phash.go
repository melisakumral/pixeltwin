// Package phash computes 64-bit perceptual hashes of images: an average
// hash, a difference hash and a DCT-based hash, compared by Hamming distance.
package phash

import (
	"encoding/hex"
	"fmt"
	"math/bits"
	"strconv"

	"github.com/melisakumral/pixeltwin/internal/imageio"
)

// Hash is a 64-bit perceptual hash. Bit 63 is the top-left cell of the
// 8×8 grid it was computed from, bit 0 the bottom-right one.
type Hash uint64

// String returns the hash as 16 lowercase hex digits.
func (h Hash) String() string { return fmt.Sprintf("%016x", uint64(h)) }

// MarshalText implements encoding.TextMarshaler.
func (h Hash) MarshalText() ([]byte, error) { return []byte(h.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler.
func (h *Hash) UnmarshalText(b []byte) error {
	v, err := Parse(string(b))
	if err != nil {
		return err
	}
	*h = v
	return nil
}

// Parse reads a hash written by String.
func Parse(s string) (Hash, error) {
	if len(s) != 16 {
		return 0, fmt.Errorf("hash %q: want 16 hex digits", s)
	}
	if _, err := hex.DecodeString(s); err != nil {
		return 0, fmt.Errorf("hash %q: %w", s, err)
	}
	v, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		return 0, fmt.Errorf("hash %q: %w", s, err)
	}
	return Hash(v), nil
}

// Bit reports whether the cell at row y, column x of the 8×8 grid is set.
func (h Hash) Bit(x, y int) bool { return h>>(63-(y*8+x))&1 == 1 }

// Distance is the Hamming distance between two hashes: the number of
// differing bits, from 0 (identical) to 64.
func Distance(a, b Hash) int { return bits.OnesCount64(uint64(a ^ b)) }

// fromBits packs 64 booleans, row-major, into a Hash.
func fromBits(set func(i int) bool) Hash {
	var h Hash
	for i := range 64 {
		h <<= 1
		if set(i) {
			h |= 1
		}
	}
	return h
}

// Average returns the aHash of an 8×8 luminance grid: a bit is set where
// the cell is brighter than the mean of all cells.
func Average(g *imageio.Gray) Hash {
	if g.W != 8 || g.H != 8 {
		g = g.Resize(8, 8)
	}
	var sum float64
	for _, v := range g.Pix {
		sum += v
	}
	mean := sum / 64
	return fromBits(func(i int) bool { return g.Pix[i] > mean })
}

// Difference returns the dHash of a 9×8 luminance grid: a bit is set where
// a cell is brighter than its right-hand neighbour. It tracks gradients,
// so it survives brightness and contrast changes.
func Difference(g *imageio.Gray) Hash {
	if g.W != 9 || g.H != 8 {
		g = g.Resize(9, 8)
	}
	return fromBits(func(i int) bool {
		y, x := i/8, i%8
		return g.At(x, y) > g.At(x+1, y)
	})
}

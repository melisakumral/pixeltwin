package group

import (
	"math/bits"
	"slices"
	"testing"
)

func TestBKTreeMatchesBruteForce(t *testing.T) {
	// Pseudo-random 16-bit codes compared by Hamming distance.
	codes := make([]uint16, 300)
	x := uint32(12345)
	for i := range codes {
		x = x*1103515245 + 12345
		codes[i] = uint16(x >> 16)
	}
	dist := func(a, b int) int { return bits.OnesCount16(codes[a] ^ codes[b]) }
	tree := NewBKTree(dist)
	for i := range codes {
		tree.Insert(i)
	}
	if tree.Len() != len(codes) {
		t.Fatalf("len %d", tree.Len())
	}
	for q := 0; q < len(codes); q += 17 {
		for _, r := range []int{0, 2, 5} {
			got := tree.Within(q, r)
			slices.Sort(got)
			var want []int
			for i := range codes {
				if dist(q, i) <= r {
					want = append(want, i)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("q=%d r=%d: got %v want %v", q, r, got, want)
			}
		}
	}
}

func TestBKTreeEmpty(t *testing.T) {
	tree := NewBKTree(func(a, b int) int { return a - b })
	if tree.Within(0, 3) != nil {
		t.Error("empty tree returned items")
	}
}

package phash

import (
	"fmt"
	"strings"
)

// Algo selects the hash used to compare images.
type Algo string

// Hash algorithms.
const (
	AHash    Algo = "ahash"
	DHash    Algo = "dhash"
	PHash    Algo = "phash"
	Combined Algo = "combined" // sum of the three distances
)

// Algos lists the algorithms in display order.
var Algos = []Algo{PHash, DHash, AHash, Combined}

// ParseAlgo accepts an algorithm name, case-insensitively.
func ParseAlgo(s string) (Algo, error) {
	a := Algo(strings.ToLower(strings.TrimSpace(s)))
	switch a {
	case AHash, DHash, PHash, Combined:
		return a, nil
	case "":
		return PHash, nil
	}
	return "", fmt.Errorf("unknown hash %q (want phash, dhash, ahash or combined)", s)
}

// MaxDistance is the largest possible distance for the algorithm.
func (a Algo) MaxDistance() int {
	if a == Combined {
		return 192
	}
	return 64
}

// DefaultThreshold is the largest distance at which two images are still
// considered the same picture. The values were tuned on the procedural
// demo set: resized, recompressed, palette-reduced and slightly cropped
// copies stay within them while different pictures stay well outside.
func (a Algo) DefaultThreshold() int {
	switch a {
	case AHash:
		return 8
	case DHash:
		return 12
	case Combined:
		return 32
	}
	return 12
}

// Set holds the three hashes of one image.
type Set struct {
	A Hash `json:"a"`
	D Hash `json:"d"`
	P Hash `json:"p"`
}

// Of returns the hash for one algorithm. Combined has no single hash and
// returns the pHash.
func (s Set) Of(a Algo) Hash {
	switch a {
	case AHash:
		return s.A
	case DHash:
		return s.D
	}
	return s.P
}

// Distance compares two sets with the given algorithm. Combined adds the
// three Hamming distances, which keeps it a metric.
func (s Set) Distance(o Set, a Algo) int {
	switch a {
	case AHash:
		return Distance(s.A, o.A)
	case DHash:
		return Distance(s.D, o.D)
	case Combined:
		return Distance(s.A, o.A) + Distance(s.D, o.D) + Distance(s.P, o.P)
	}
	return Distance(s.P, o.P)
}

// Distances returns every distance between two sets, keyed by algorithm.
func (s Set) Distances(o Set) map[Algo]int {
	out := make(map[Algo]int, len(Algos))
	for _, a := range Algos {
		out[a] = s.Distance(o, a)
	}
	return out
}

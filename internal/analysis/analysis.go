// Package analysis turns an index into twin groups with keep suggestions,
// summary statistics and the similarity edges drawn by the star map.
package analysis

import (
	"slices"

	"github.com/melisakumral/pixeltwin/internal/group"
	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

// Image is one hashed image with its place in the grouping.
type Image struct {
	ID       int       `json:"id"`
	Path     string    `json:"path"`
	Format   string    `json:"format"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Bytes    int64     `json:"bytes"`
	Hash     phash.Set `json:"hash"`
	Group    int       `json:"group"` // group ID, 0 when the image has no twin
	Keep     bool      `json:"keep"`
	Score    float64   `json:"score,omitempty"`
	Reasons  []string  `json:"reasons,omitempty"`
	Distance int       `json:"distance"` // to the keep of its group
	Nearest  int       `json:"nearest"`  // distance to the closest other image, -1 if unknown
}

// Group is a set of images that look the same.
type Group struct {
	ID      int   `json:"id"`
	Members []int `json:"members"` // image IDs, best first
	Keep    int   `json:"keep"`    // image ID of the suggested keeper
	Bytes   int64 `json:"bytes"`   // total size of the group
	Reclaim int64 `json:"reclaim"` // size of every member except the keeper
	Spread  int   `json:"spread"`  // largest distance from the keeper
}

// Edge links two similar images for the star map.
type Edge struct {
	A int `json:"a"`
	B int `json:"b"`
	D int `json:"d"`
}

// Failure is a file that could not be hashed.
type Failure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Stats summarises a result.
type Stats struct {
	Images       int            `json:"images"`
	Failed       int            `json:"failed"`
	Groups       int            `json:"groups"`
	Grouped      int            `json:"grouped"`    // images that belong to a group
	Duplicates   int            `json:"duplicates"` // grouped images that are not the keeper
	Unique       int            `json:"unique"`
	TotalBytes   int64          `json:"totalBytes"`
	ReclaimBytes int64          `json:"reclaimBytes"`
	Formats      map[string]int `json:"formats"`
}

// Result is the full analysis of an index.
type Result struct {
	Algo      phash.Algo `json:"algo"`
	Threshold int        `json:"threshold"`
	Images    []Image    `json:"images"`
	Groups    []Group    `json:"groups"`
	Edges     []Edge     `json:"edges"`
	Failures  []Failure  `json:"failures"`
	Stats     Stats      `json:"stats"`
}

// Options tune Analyze.
type Options struct {
	Algo      phash.Algo
	Threshold int // < 0 means the algorithm's default
	// MinSize drops groups smaller than this (default 2).
	MinSize int
	// EdgeRadius links images up to this distance in the star map;
	// default twice the threshold, capped at half the hash width.
	EdgeRadius int
	// EdgesPerImage caps the edges kept per image (default 4), nearest first.
	EdgesPerImage int
}

// bruteForceLimit is the image count up to which the nearest neighbour of
// every image is found exactly by comparing all pairs.
const bruteForceLimit = 4000

// Analyze groups the hashed entries of x.
func Analyze(x *index.Index, opt Options) *Result {
	if opt.Algo == "" {
		opt.Algo = phash.PHash
	}
	if opt.Threshold < 0 {
		opt.Threshold = opt.Algo.DefaultThreshold()
	}
	if opt.MinSize < 2 {
		opt.MinSize = 2
	}
	if opt.EdgeRadius <= 0 {
		opt.EdgeRadius = min(2*opt.Threshold, opt.Algo.MaxDistance()/2)
	}
	if opt.EdgesPerImage <= 0 {
		opt.EdgesPerImage = 4
	}
	r := &Result{Algo: opt.Algo, Threshold: opt.Threshold, Images: []Image{}, Groups: []Group{}, Edges: []Edge{}, Failures: []Failure{}}
	r.Stats.Formats = map[string]int{}
	for _, e := range x.Entries {
		if !e.OK() {
			r.Failures = append(r.Failures, Failure{Path: e.Path, Error: e.Error})
			continue
		}
		r.Images = append(r.Images, Image{
			ID: len(r.Images), Path: e.Path, Format: e.Format, Width: e.Width, Height: e.Height,
			Bytes: e.Bytes, Hash: e.Hash, Nearest: -1,
		})
		r.Stats.Formats[e.Format]++
		r.Stats.TotalBytes += e.Bytes
	}
	dist := func(a, b int) int { return r.Images[a].Hash.Distance(r.Images[b].Hash, opt.Algo) }
	n := len(r.Images)
	for _, members := range group.Cluster(n, dist, opt.Threshold) {
		if len(members) < opt.MinSize {
			continue
		}
		r.addGroup(members, dist)
	}
	r.edges(dist, opt.EdgeRadius, opt.EdgesPerImage)
	if n <= bruteForceLimit {
		for i := range n {
			for j := i + 1; j < n; j++ {
				d := dist(i, j)
				if r.Images[i].Nearest < 0 || d < r.Images[i].Nearest {
					r.Images[i].Nearest = d
				}
				if r.Images[j].Nearest < 0 || d < r.Images[j].Nearest {
					r.Images[j].Nearest = d
				}
			}
		}
	}
	r.Stats.Images = n
	r.Stats.Failed = len(r.Failures)
	r.Stats.Groups = len(r.Groups)
	for _, g := range r.Groups {
		r.Stats.Grouped += len(g.Members)
		r.Stats.Duplicates += len(g.Members) - 1
		r.Stats.ReclaimBytes += g.Reclaim
	}
	r.Stats.Unique = n - r.Stats.Grouped
	return r
}

func (r *Result) addGroup(members []int, dist func(a, b int) int) {
	cands := make([]group.Candidate, len(members))
	for i, id := range members {
		im := r.Images[id]
		cands[i] = group.Candidate{Path: im.Path, Format: im.Format, Width: im.Width, Height: im.Height, Bytes: im.Bytes}
	}
	order, scores := group.Rank(cands)
	g := Group{ID: len(r.Groups) + 1, Keep: members[order[0]]}
	for rank, o := range order {
		id := members[o]
		im := &r.Images[id]
		im.Group, im.Keep = g.ID, rank == 0
		im.Score, im.Reasons = scores[o].Total, scores[o].Reasons
		im.Distance = dist(id, g.Keep)
		g.Members = append(g.Members, id)
		g.Bytes += im.Bytes
		if rank > 0 {
			g.Reclaim += im.Bytes
		}
		g.Spread = max(g.Spread, im.Distance)
	}
	r.Groups = append(r.Groups, g)
}

// edges keeps, for every image, its nearest neighbours within radius.
func (r *Result) edges(dist func(a, b int) int, radius, perImage int) {
	n := len(r.Images)
	tree := group.NewBKTree(dist)
	for i := range n {
		tree.Insert(i)
	}
	seen := map[[2]int]bool{}
	for i := range n {
		var near []Edge
		for _, j := range tree.Within(i, radius) {
			if j != i {
				near = append(near, Edge{A: min(i, j), B: max(i, j), D: dist(i, j)})
			}
		}
		slices.SortFunc(near, func(a, b Edge) int {
			if a.D != b.D {
				return a.D - b.D
			}
			return (a.A + a.B) - (b.A + b.B)
		})
		for _, e := range near[:min(perImage, len(near))] {
			k := [2]int{e.A, e.B}
			if !seen[k] {
				seen[k] = true
				r.Edges = append(r.Edges, e)
			}
		}
	}
	slices.SortFunc(r.Edges, func(a, b Edge) int {
		if a.A != b.A {
			return a.A - b.A
		}
		return a.B - b.B
	})
}

// Image returns the image with the given ID.
func (r *Result) Image(id int) (Image, bool) {
	if id < 0 || id >= len(r.Images) {
		return Image{}, false
	}
	return r.Images[id], true
}

// FindPath returns the image with the given relative path.
func (r *Result) FindPath(p string) (Image, bool) {
	for _, im := range r.Images {
		if im.Path == p {
			return im, true
		}
	}
	return Image{}, false
}

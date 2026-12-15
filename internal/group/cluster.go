package group

import (
	"slices"
)

// unionFind is a disjoint-set forest with path halving and union by size.
type unionFind struct {
	parent []int
	size   []int
}

func newUnionFind(n int) *unionFind {
	u := &unionFind{parent: make([]int, n), size: make([]int, n)}
	for i := range u.parent {
		u.parent[i] = i
		u.size[i] = 1
	}
	return u
}

func (u *unionFind) find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *unionFind) union(a, b int) {
	ra, rb := u.find(a), u.find(b)
	if ra == rb {
		return
	}
	if u.size[ra] < u.size[rb] {
		ra, rb = rb, ra
	}
	u.parent[rb] = ra
	u.size[ra] += u.size[rb]
}

// Cluster joins items 0..n-1 whose distance is at most threshold, and
// joins clusters transitively (single linkage): if A is close to B and B
// to C, all three end up together even when A and C are further apart.
// That is what a chain of edits looks like: original, resized copy,
// recompressed copy of the resized copy.
//
// Only clusters with two or more items are returned. Members are sorted,
// and clusters are ordered by size, then by their first member.
func Cluster(n int, dist func(a, b int) int, threshold int) [][]int {
	if n == 0 {
		return nil
	}
	tree := NewBKTree(dist)
	uf := newUnionFind(n)
	for i := range n {
		for _, j := range tree.Within(i, threshold) {
			uf.union(i, j)
		}
		tree.Insert(i)
	}
	byRoot := map[int][]int{}
	for i := range n {
		r := uf.find(i)
		byRoot[r] = append(byRoot[r], i)
	}
	var out [][]int
	for _, members := range byRoot {
		if len(members) > 1 {
			slices.Sort(members)
			out = append(out, members)
		}
	}
	slices.SortFunc(out, func(a, b []int) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return a[0] - b[0]
	})
	return out
}

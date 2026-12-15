package group

import (
	"slices"
	"testing"
)

func TestClusterSingleLinkage(t *testing.T) {
	// Points on a line: 0,1,2 chain together, 10,11 pair up, 20 and 30 stay alone.
	pos := []int{0, 10, 1, 20, 2, 11, 30}
	dist := func(a, b int) int {
		d := pos[a] - pos[b]
		if d < 0 {
			d = -d
		}
		return d
	}
	got := Cluster(len(pos), dist, 1)
	want := [][]int{{0, 2, 4}, {1, 5}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("cluster %d: %v, want %v", i, got[i], want[i])
		}
	}
	if Cluster(0, dist, 3) != nil {
		t.Error("empty input")
	}
	if all := Cluster(len(pos), dist, 100); len(all) != 1 || len(all[0]) != len(pos) {
		t.Errorf("huge threshold: %v", all)
	}
	if none := Cluster(len(pos), dist, 0); len(none) != 0 {
		t.Errorf("zero threshold: %v", none)
	}
}

func TestUnionFind(t *testing.T) {
	u := newUnionFind(5)
	u.union(0, 1)
	u.union(3, 4)
	u.union(1, 4)
	if u.find(0) != u.find(3) || u.find(2) == u.find(0) {
		t.Error("union-find sets")
	}
	u.union(0, 3) // already joined
	if u.size[u.find(0)] != 4 {
		t.Errorf("size %d", u.size[u.find(0)])
	}
}

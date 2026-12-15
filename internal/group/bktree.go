// Package group clusters images whose hashes are close and picks the copy
// worth keeping in each cluster.
package group

// BKTree is a Burkhard-Keller tree over item indices. It finds every item
// within a radius of a query without comparing against all of them, which
// works because Hamming distance obeys the triangle inequality.
type BKTree struct {
	dist func(a, b int) int
	root *bkNode
	size int
}

type bkNode struct {
	id       int
	children map[int]*bkNode
}

// NewBKTree returns an empty tree using dist, which must be a metric.
func NewBKTree(dist func(a, b int) int) *BKTree { return &BKTree{dist: dist} }

// Len returns the number of items in the tree.
func (t *BKTree) Len() int { return t.size }

// Insert adds an item.
func (t *BKTree) Insert(id int) {
	t.size++
	if t.root == nil {
		t.root = &bkNode{id: id}
		return
	}
	n := t.root
	for {
		d := t.dist(id, n.id)
		child, ok := n.children[d]
		if !ok {
			if n.children == nil {
				n.children = map[int]*bkNode{}
			}
			n.children[d] = &bkNode{id: id}
			return
		}
		n = child
	}
}

// Within returns the items at distance <= radius from query, in no
// particular order. The query itself is included if it is in the tree.
func (t *BKTree) Within(query, radius int) []int {
	if t.root == nil {
		return nil
	}
	var out []int
	stack := []*bkNode{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := t.dist(query, n.id)
		if d <= radius {
			out = append(out, n.id)
		}
		for cd, c := range n.children {
			if cd >= d-radius && cd <= d+radius {
				stack = append(stack, c)
			}
		}
	}
	return out
}

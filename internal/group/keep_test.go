package group

import (
	"slices"
	"strings"
	"testing"
)

func TestRankPrefersResolutionThenFormat(t *testing.T) {
	c := []Candidate{
		{Path: "phone/a_web.jpg", Format: "jpeg", Width: 320, Height: 240, Bytes: 20_000},
		{Path: "chat/a.gif", Format: "gif", Width: 640, Height: 480, Bytes: 150_000},
		{Path: "camera/a.png", Format: "png", Width: 640, Height: 480, Bytes: 400_000},
		{Path: "phone/a_q25.jpg", Format: "jpeg", Width: 640, Height: 480, Bytes: 25_000},
		{Path: "edits/a_crop.png", Format: "png", Width: 602, Height: 452, Bytes: 380_000},
	}
	order, scores := Rank(c)
	names := make([]string, len(order))
	for i, o := range order {
		names[i] = c[o].Path
	}
	want := []string{"camera/a.png", "edits/a_crop.png", "phone/a_q25.jpg", "chat/a.gif", "phone/a_web.jpg"}
	if !slices.Equal(names, want) {
		t.Errorf("order %v", names)
	}
	best := scores[order[0]]
	if best.Total != 100 || !slices.Contains(best.Reasons, "highest resolution") || !slices.Contains(best.Reasons, "lossless png") {
		t.Errorf("best %+v", best)
	}
	if r := strings.Join(scores[0].Reasons, ","); !strings.Contains(r, "25% of the largest") {
		t.Errorf("small copy reasons %s", r)
	}
}

func TestRankJPEGQualityBreaksTies(t *testing.T) {
	c := []Candidate{
		{Path: "b.jpg", Format: "jpeg", Width: 100, Height: 100, Bytes: 3_000},
		{Path: "a.jpg", Format: "jpeg", Width: 100, Height: 100, Bytes: 9_000},
	}
	order, scores := Rank(c)
	if order[0] != 1 || !slices.Contains(scores[1].Reasons, "highest jpeg quality") {
		t.Errorf("order %v scores %+v", order, scores)
	}
	// Identical candidates fall back to the path for a stable answer.
	order, _ = Rank([]Candidate{{Path: "z.png", Format: "png", Width: 1, Height: 1}, {Path: "a.png", Format: "png", Width: 1, Height: 1}})
	if order[0] != 1 {
		t.Errorf("tie order %v", order)
	}
	if o, s := Rank(nil); o != nil || len(s) != 0 {
		t.Error("empty rank")
	}
}

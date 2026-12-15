package phash

import "testing"

func TestParseAlgo(t *testing.T) {
	for in, want := range map[string]Algo{"phash": PHash, " DHash ": DHash, "ahash": AHash, "combined": Combined, "": PHash} {
		got, err := ParseAlgo(in)
		if err != nil || got != want {
			t.Errorf("ParseAlgo(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseAlgo("md5"); err == nil {
		t.Error("md5 accepted")
	}
}

func TestSetDistance(t *testing.T) {
	a := Set{A: 0, D: 0, P: 0}
	b := Set{A: 0b1, D: 0b11, P: 0b111}
	want := map[Algo]int{AHash: 1, DHash: 2, PHash: 3, Combined: 6}
	for algo, d := range a.Distances(b) {
		if d != want[algo] {
			t.Errorf("%s: %d, want %d", algo, d, want[algo])
		}
	}
	if b.Of(AHash) != 1 || b.Of(DHash) != 3 || b.Of(PHash) != 7 || b.Of(Combined) != 7 {
		t.Error("Of")
	}
}

func TestThresholds(t *testing.T) {
	for _, a := range Algos {
		th := a.DefaultThreshold()
		if th <= 0 || th >= a.MaxDistance()/2 {
			t.Errorf("%s: threshold %d of %d", a, th, a.MaxDistance())
		}
	}
}

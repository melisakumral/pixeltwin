package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/imageio"
	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

func sample() *index.Index {
	return &index.Index{Root: "/photos", Entries: []index.Entry{
		{Path: "camera/a.png", Format: "png", Width: 640, Height: 480, Bytes: 400_000, Hash: phash.Set{P: 0}},
		{Path: "phone/a|web.jpg", Format: "jpeg", Width: 320, Height: 240, Bytes: 20_000, Hash: phash.Set{P: 0b11}},
		{Path: "chat/b.gif", Format: "gif", Width: 100, Height: 100, Bytes: 5_000, Hash: phash.Set{P: ^phash.Hash(0)}},
		{Path: "bad.png", Error: "unsupported image format"},
	}}
}

func TestParseFormat(t *testing.T) {
	for in, want := range map[string]Format{"": Table, "TABLE": Table, "json": JSON, "md": Markdown, "markdown": Markdown} {
		if got, err := ParseFormat(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Error("xml accepted")
	}
}

func TestBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KiB", 5 << 20: "5.0 MiB", 3 << 30: "3.0 GiB"} {
		if got := Bytes(n); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestIndexFormats(t *testing.T) {
	s := Summarize(sample(), "idx.json", 1500*time.Millisecond)
	if s.Images != 3 || s.Failed != 1 || s.Formats["png"] != 1 || s.Elapsed != "1.5s" {
		t.Fatalf("summary %+v", s)
	}
	var b bytes.Buffer
	if err := Index(&b, s, Table); err != nil || !strings.Contains(b.String(), "gif 1, jpeg 1, png 1") || !strings.Contains(b.String(), "bad.png") {
		t.Errorf("table: %v\n%s", err, b.String())
	}
	b.Reset()
	if err := Index(&b, s, Markdown); err != nil || !strings.Contains(b.String(), "| Images | 3 |") {
		t.Errorf("markdown: %s", b.String())
	}
	b.Reset()
	var back IndexSummary
	if err := Index(&b, s, JSON); err != nil || json.Unmarshal(b.Bytes(), &back) != nil || back.Images != 3 {
		t.Errorf("json: %s", b.String())
	}
	if formatList(nil) != "none" {
		t.Error("empty format list")
	}
}

func TestGroupsFormats(t *testing.T) {
	r := analysis.Analyze(sample(), analysis.Options{Threshold: 4})
	var b bytes.Buffer
	if err := Groups(&b, r, Table); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "keep") || !strings.Contains(out, "duplicate") || !strings.Contains(out, "Nothing was deleted") {
		t.Errorf("table:\n%s", out)
	}
	b.Reset()
	if err := Groups(&b, r, Markdown); err != nil || !strings.Contains(b.String(), "**keep**") || !strings.Contains(b.String(), `a\|web.jpg`) {
		t.Errorf("markdown:\n%s", b.String())
	}
	b.Reset()
	var doc struct {
		Groups []struct {
			Members []struct{ Path, Action string }
		}
		Failures []analysis.Failure
	}
	if err := Groups(&b, r, JSON); err != nil || json.Unmarshal(b.Bytes(), &doc) != nil {
		t.Fatalf("json: %v %s", err, b.String())
	}
	if len(doc.Groups) != 1 || doc.Groups[0].Members[0].Action != "keep" || doc.Groups[0].Members[0].Path != "camera/a.png" || len(doc.Failures) != 1 {
		t.Errorf("json doc %+v", doc)
	}
	b.Reset()
	empty := analysis.Analyze(&index.Index{}, analysis.Options{Threshold: -1})
	if err := Groups(&b, empty, Markdown); err != nil || !strings.Contains(b.String(), "No twins found") {
		t.Errorf("empty markdown: %s", b.String())
	}
}

func TestCompare(t *testing.T) {
	a := Side{Path: "a.png", Info: imageio.Info{Format: "png", Width: 2, Height: 2, Bytes: 10}, Hash: phash.Set{A: 0, D: 0, P: 0}}
	b := Side{Path: "b.jpg", Info: imageio.Info{Format: "jpeg", Width: 1, Height: 1, Bytes: 5}, Hash: phash.Set{A: 1, D: 3, P: 0xff}}
	cases := []struct {
		b     Side
		twins bool
		word  string
	}{
		{a, true, "identical"},
		{Side{Hash: phash.Set{P: 0b111}}, true, "twins"},
		{Side{Hash: phash.Set{P: 0xfff}}, false, "related"},
		{Side{Hash: phash.Set{P: 0xffffff}}, false, "different"},
	}
	for _, c := range cases {
		got := Compare(a, c.b, phash.PHash, 8)
		if got.Twins != c.twins || !strings.Contains(got.Verdict, c.word) {
			t.Errorf("%+v: %v %q", c.b.Hash, got.Twins, got.Verdict)
		}
	}
	c := Compare(a, b, phash.PHash, 12)
	if c.Distances[phash.Combined] != 1+2+8 {
		t.Errorf("distances %v", c.Distances)
	}
	for _, f := range []Format{Table, Markdown, JSON} {
		var out bytes.Buffer
		if err := WriteCompare(&out, c, f); err != nil || !strings.Contains(out.String(), "b.jpg") || !strings.Contains(out.String(), "00000000000000ff") {
			t.Errorf("%s: %v\n%s", f, err, out.String())
		}
	}
}

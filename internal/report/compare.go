package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/melisakumral/pixeltwin/internal/imageio"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

// Side is one image of a comparison.
type Side struct {
	Path string       `json:"path"`
	Info imageio.Info `json:"info"`
	Hash phash.Set    `json:"hash"`
}

// Comparison is the outcome of comparing two images.
type Comparison struct {
	A         Side               `json:"a"`
	B         Side               `json:"b"`
	Distances map[phash.Algo]int `json:"distances"`
	Algo      phash.Algo         `json:"algo"`
	Threshold int                `json:"threshold"`
	Twins     bool               `json:"twins"`
	Verdict   string             `json:"verdict"`
}

// Compare builds a comparison of two hashed images.
func Compare(a, b Side, algo phash.Algo, threshold int) Comparison {
	c := Comparison{A: a, B: b, Distances: a.Hash.Distances(b.Hash), Algo: algo, Threshold: threshold}
	d := c.Distances[algo]
	c.Twins = d <= threshold
	switch {
	case d == 0:
		c.Verdict = fmt.Sprintf("identical %s fingerprints", algo)
	case c.Twins:
		c.Verdict = fmt.Sprintf("twins: %s distance %d is within %d", algo, d, threshold)
	case d <= 2*threshold:
		c.Verdict = fmt.Sprintf("related but different: %s distance %d is above %d", algo, d, threshold)
	default:
		c.Verdict = fmt.Sprintf("different pictures: %s distance %d", algo, d)
	}
	return c
}

// WriteCompare writes a comparison.
func WriteCompare(w io.Writer, c Comparison, f Format) error {
	switch f {
	case JSON:
		return writeJSON(w, c)
	case Markdown:
		var b strings.Builder
		b.WriteString("## Comparison\n\n| | A | B |\n|---|---|---|\n")
		fmt.Fprintf(&b, "| Path | `%s` | `%s` |\n", mdEscape(c.A.Path), mdEscape(c.B.Path))
		fmt.Fprintf(&b, "| Size | %s %s | %s %s |\n", dims(c.A.Info.Width, c.A.Info.Height), c.A.Info.Format, dims(c.B.Info.Width, c.B.Info.Height), c.B.Info.Format)
		fmt.Fprintf(&b, "| Bytes | %s | %s |\n", Bytes(c.A.Info.Bytes), Bytes(c.B.Info.Bytes))
		for _, a := range []phash.Algo{phash.AHash, phash.DHash, phash.PHash} {
			fmt.Fprintf(&b, "| %s | `%s` | `%s` |\n", a, c.A.Hash.Of(a), c.B.Hash.Of(a))
		}
		b.WriteString("\n| Hash | Distance |\n|---|---:|\n")
		for _, a := range phash.Algos {
			fmt.Fprintf(&b, "| %s | %d / %d |\n", a, c.Distances[a], a.MaxDistance())
		}
		fmt.Fprintf(&b, "\n**Verdict:** %s.\n", c.Verdict)
		_, err := io.WriteString(w, b.String())
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "\tA\tB\n")
	_, _ = fmt.Fprintf(tw, "path\t%s\t%s\n", c.A.Path, c.B.Path)
	_, _ = fmt.Fprintf(tw, "size\t%s %s\t%s %s\n", dims(c.A.Info.Width, c.A.Info.Height), c.A.Info.Format, dims(c.B.Info.Width, c.B.Info.Height), c.B.Info.Format)
	_, _ = fmt.Fprintf(tw, "bytes\t%s\t%s\n", Bytes(c.A.Info.Bytes), Bytes(c.B.Info.Bytes))
	for _, a := range []phash.Algo{phash.AHash, phash.DHash, phash.PHash} {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\tdistance %d\n", a, c.A.Hash.Of(a), c.B.Hash.Of(a), c.Distances[a])
	}
	_, _ = fmt.Fprintf(tw, "combined\t\t\tdistance %d\n", c.Distances[phash.Combined])
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\nverdict: %s\n", c.Verdict)
	return err
}

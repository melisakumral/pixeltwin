// Package report writes indexes, groups and comparisons as a text table,
// JSON or Markdown.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

// Format is an output format.
type Format string

// Output formats.
const (
	Table    Format = "table"
	JSON     Format = "json"
	Markdown Format = "markdown"
)

// ParseFormat accepts table, json or markdown (md).
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(s) {
	case "", "table", "text":
		return Table, nil
	case "json":
		return JSON, nil
	case "markdown", "md":
		return Markdown, nil
	}
	return "", fmt.Errorf("unknown format %q (want table, json or markdown)", s)
}

// Bytes formats a size with binary units: 512 B, 1.5 KiB, 3.2 MiB.
func Bytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTP"[exp])
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// mdEscape keeps file names from breaking a Markdown table.
func mdEscape(s string) string {
	return strings.NewReplacer("|", `\|`, "`", "'", "\n", " ").Replace(s)
}

func dims(w, h int) string { return fmt.Sprintf("%dx%d", w, h) }

// IndexSummary is the outcome of an index run.
type IndexSummary struct {
	Root     string         `json:"root"`
	File     string         `json:"file,omitempty"`
	Images   int            `json:"images"`
	Failed   int            `json:"failed"`
	Bytes    int64          `json:"bytes"`
	Formats  map[string]int `json:"formats"`
	Failures []string       `json:"failures,omitempty"`
	Elapsed  string         `json:"elapsed,omitempty"`
}

// Summarize builds the summary of an index.
func Summarize(x *index.Index, file string, elapsed time.Duration) IndexSummary {
	s := IndexSummary{Root: x.Root, File: file, Formats: map[string]int{}}
	if elapsed > 0 {
		s.Elapsed = elapsed.Round(time.Millisecond).String()
	}
	for _, e := range x.Entries {
		if !e.OK() {
			s.Failed++
			s.Failures = append(s.Failures, e.Path+": "+e.Error)
			continue
		}
		s.Images++
		s.Bytes += e.Bytes
		s.Formats[e.Format]++
	}
	return s
}

func formatList(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, m[k])
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}

// Index writes an index summary.
func Index(w io.Writer, s IndexSummary, f Format) error {
	switch f {
	case JSON:
		return writeJSON(w, s)
	case Markdown:
		var b strings.Builder
		fmt.Fprintf(&b, "## Index of `%s`\n\n| | |\n|---|---|\n", mdEscape(s.Root))
		fmt.Fprintf(&b, "| Images | %d |\n| Failed | %d |\n| Size | %s |\n| Formats | %s |\n", s.Images, s.Failed, Bytes(s.Bytes), formatList(s.Formats))
		if s.File != "" {
			fmt.Fprintf(&b, "| Index file | `%s` |\n", mdEscape(s.File))
		}
		for _, fl := range s.Failures {
			fmt.Fprintf(&b, "\n- failed: %s", mdEscape(fl))
		}
		b.WriteString("\n")
		_, err := io.WriteString(w, b.String())
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "root\t%s\n", s.Root)
	_, _ = fmt.Fprintf(tw, "images\t%d (%s)\n", s.Images, Bytes(s.Bytes))
	_, _ = fmt.Fprintf(tw, "formats\t%s\n", formatList(s.Formats))
	_, _ = fmt.Fprintf(tw, "failed\t%d\n", s.Failed)
	if s.File != "" {
		_, _ = fmt.Fprintf(tw, "index\t%s\n", s.File)
	}
	if s.Elapsed != "" {
		_, _ = fmt.Fprintf(tw, "elapsed\t%s\n", s.Elapsed)
	}
	for _, fl := range s.Failures {
		_, _ = fmt.Fprintf(tw, "  !\t%s\n", fl)
	}
	return tw.Flush()
}

// groupsDoc is the JSON shape of a grouping.
type groupsDoc struct {
	Algo      phash.Algo         `json:"algo"`
	Threshold int                `json:"threshold"`
	Stats     analysis.Stats     `json:"stats"`
	Groups    []groupDoc         `json:"groups"`
	Failures  []analysis.Failure `json:"failures"`
}

type groupDoc struct {
	ID      int         `json:"id"`
	Reclaim int64       `json:"reclaim"`
	Members []memberDoc `json:"members"`
}

type memberDoc struct {
	Path     string    `json:"path"`
	Action   string    `json:"action"` // keep or duplicate
	Format   string    `json:"format"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Bytes    int64     `json:"bytes"`
	Score    float64   `json:"score"`
	Distance int       `json:"distance"`
	Reasons  []string  `json:"reasons"`
	Hash     phash.Set `json:"hash"`
}

func action(keep bool) string {
	if keep {
		return "keep"
	}
	return "duplicate"
}

// Groups writes the twin groups of a result with their keep suggestion.
func Groups(w io.Writer, r *analysis.Result, f Format) error {
	switch f {
	case JSON:
		doc := groupsDoc{Algo: r.Algo, Threshold: r.Threshold, Stats: r.Stats, Groups: []groupDoc{}, Failures: r.Failures}
		for _, g := range r.Groups {
			gd := groupDoc{ID: g.ID, Reclaim: g.Reclaim}
			for _, id := range g.Members {
				im := r.Images[id]
				gd.Members = append(gd.Members, memberDoc{
					Path: im.Path, Action: action(im.Keep), Format: im.Format, Width: im.Width, Height: im.Height,
					Bytes: im.Bytes, Score: im.Score, Distance: im.Distance, Reasons: im.Reasons, Hash: im.Hash,
				})
			}
			doc.Groups = append(doc.Groups, gd)
		}
		return writeJSON(w, doc)
	case Markdown:
		var b strings.Builder
		fmt.Fprintf(&b, "## Twin groups\n\n%d images, %d groups, %d duplicates, %s reclaimable (%s, threshold %d).\n",
			r.Stats.Images, r.Stats.Groups, r.Stats.Duplicates, Bytes(r.Stats.ReclaimBytes), r.Algo, r.Threshold)
		for _, g := range r.Groups {
			fmt.Fprintf(&b, "\n### Group %d (%d images, %s reclaimable)\n\n", g.ID, len(g.Members), Bytes(g.Reclaim))
			b.WriteString("| Action | Path | Size | Format | Bytes | Distance | Score |\n|---|---|---|---|---:|---:|---:|\n")
			for _, id := range g.Members {
				im := r.Images[id]
				act := action(im.Keep)
				if im.Keep {
					act = "**keep**"
				}
				fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s | %d | %.1f |\n", act, mdEscape(im.Path), dims(im.Width, im.Height), im.Format, Bytes(im.Bytes), im.Distance, im.Score)
			}
		}
		if len(r.Groups) == 0 {
			b.WriteString("\nNo twins found.\n")
		}
		_, err := io.WriteString(w, b.String())
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "GROUP\tACTION\tPATH\tSIZE\tFORMAT\tBYTES\tDIST\tSCORE")
	for _, g := range r.Groups {
		for _, id := range g.Members {
			im := r.Images[id]
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%d\t%.1f\n", g.ID, action(im.Keep), im.Path, dims(im.Width, im.Height), im.Format, Bytes(im.Bytes), im.Distance, im.Score)
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\n%d images, %d groups, %d duplicates, %s reclaimable (%s, threshold %d). Nothing was deleted or moved.\n",
		r.Stats.Images, r.Stats.Groups, r.Stats.Duplicates, Bytes(r.Stats.ReclaimBytes), r.Algo, r.Threshold)
	return err
}

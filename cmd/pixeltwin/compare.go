package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/melisakumral/pixeltwin/internal/imageio"
	"github.com/melisakumral/pixeltwin/internal/phash"
	"github.com/melisakumral/pixeltwin/internal/report"
)

func init() {
	register(command{
		name:    "compare",
		usage:   "compare [flags] a b",
		summary: "show the fingerprints of two images and how far apart they are",
		run:     runCompare,
	})
}

func runCompare(args []string, stdout, stderr io.Writer) error {
	var g groupFlags
	fs := newFlagSet("compare", stderr)
	g.bind(fs)
	format := fs.String("format", "table", "output format: table, json or markdown")
	maxPixels := fs.Int("max-pixels", 0, "refuse images larger than this many pixels (default 100000000)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return errors.New("give exactly two image files")
	}
	f, err := parseFormat(*format)
	if err != nil {
		return err
	}
	opt, err := g.options()
	if err != nil {
		return err
	}
	if opt.Threshold < 0 {
		opt.Threshold = opt.Algo.DefaultThreshold()
	}
	var sides [2]report.Side
	for i, p := range pos {
		img, info, err := imageio.Decode(p, *maxPixels)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		sides[i] = report.Side{Path: p, Info: info, Hash: phash.Compute(img)}
	}
	return report.WriteCompare(stdout, report.Compare(sides[0], sides[1], opt.Algo, opt.Threshold), f)
}

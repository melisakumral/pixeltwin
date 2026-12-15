package main

import (
	"errors"
	"io"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/report"
)

func init() {
	register(command{
		name:    "groups",
		usage:   "groups [flags] [dir]",
		summary: "list groups of look-alike images and the copy to keep",
		run:     runGroups,
	})
}

func runGroups(args []string, stdout, stderr io.Writer) error {
	var s scanFlags
	var g groupFlags
	fs := newFlagSet("groups", stderr)
	s.bind(fs, "index file to read (and to reuse as a cache when a directory is given)")
	g.bind(fs)
	format := fs.String("format", "table", "output format: table, json or markdown")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("give at most one directory")
	}
	f, err := parseFormat(*format)
	if err != nil {
		return err
	}
	opt, err := g.options()
	if err != nil {
		return err
	}
	dir := ""
	if len(pos) == 1 {
		dir = pos[0]
	}
	x, err := s.resolve(dir, stderr)
	if err != nil {
		return err
	}
	return report.Groups(stdout, analysis.Analyze(x, opt), f)
}

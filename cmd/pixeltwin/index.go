package main

import (
	"errors"
	"io"
	"time"

	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/report"
)

func init() {
	register(command{
		name:    "index",
		usage:   "index [flags] dir",
		summary: "hash every png, jpeg and gif under dir into an index file",
		run:     runIndex,
	})
}

func runIndex(args []string, stdout, stderr io.Writer) error {
	var s scanFlags
	fs := newFlagSet("index", stderr)
	s.bind(fs, "index file to write; unchanged files in an existing one are not hashed again")
	format := fs.String("format", "table", "output format: table, json or markdown")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("give exactly one directory")
	}
	f, err := parseFormat(*format)
	if err != nil {
		return err
	}
	if s.index == "" {
		s.index = "pixeltwin-index.json"
	}
	start := time.Now()
	x, err := s.resolve(pos[0], stderr)
	if err != nil {
		return err
	}
	if err := index.Save(s.index, x); err != nil {
		return err
	}
	return report.Index(stdout, report.Summarize(x, s.index, time.Since(start)), f)
}

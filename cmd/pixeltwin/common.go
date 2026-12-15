package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"

	"github.com/melisakumral/pixeltwin/internal/analysis"
	"github.com/melisakumral/pixeltwin/internal/index"
	"github.com/melisakumral/pixeltwin/internal/phash"
	"github.com/melisakumral/pixeltwin/internal/report"
)

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// parseArgs parses flags that may appear before, between or after the
// positional arguments, which flag.Parse alone does not allow. A lone "--"
// ends flag parsing.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if rest[0] == "--" {
			return append(pos, rest[1:]...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// signalCtx is cancelled by Ctrl-C so a long scan stops cleanly.
var signalCtx = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// scanFlags are shared by the commands that build or read an index.
type scanFlags struct {
	index     string
	workers   int
	maxPixels int
	progress  bool
}

func (s *scanFlags) bind(fs *flag.FlagSet, indexUsage string) {
	fs.StringVar(&s.index, "index", "", indexUsage)
	fs.IntVar(&s.workers, "workers", 0, "parallel decoders (default: number of CPUs)")
	fs.IntVar(&s.maxPixels, "max-pixels", 0, "skip images larger than this many pixels (default 100000000)")
	fs.BoolVar(&s.progress, "progress", false, "print scan progress to standard error")
}

// previous loads the index file if it exists; a missing file is not an error.
func (s *scanFlags) previous() (*index.Index, error) {
	if s.index == "" {
		return nil, nil
	}
	x, err := index.Load(s.index)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return x, err
}

func (s *scanFlags) options(prev *index.Index, stderr io.Writer) index.Options {
	opt := index.Options{Workers: s.workers, MaxPixels: s.maxPixels, Previous: prev}
	if s.progress {
		opt.Progress = func(done, total int) {
			if done == total || done%25 == 0 {
				_, _ = fmt.Fprintf(stderr, "\rhashed %d/%d", done, total)
			}
			if done == total {
				_, _ = fmt.Fprintln(stderr)
			}
		}
	}
	return opt
}

// resolve returns an index: built from dir when one is given (reusing the
// index file as a cache), otherwise read from the index file.
func (s *scanFlags) resolve(dir string, stderr io.Writer) (*index.Index, error) {
	prev, err := s.previous()
	if err != nil {
		return nil, err
	}
	if dir == "" {
		if s.index == "" {
			return nil, errors.New("give a directory or -index <file>")
		}
		if prev == nil {
			return nil, fmt.Errorf("index file %s does not exist (create it with pixeltwin index)", s.index)
		}
		return prev, nil
	}
	ctx, stop := signalCtx()
	defer stop()
	return index.Build(ctx, dir, s.options(prev, stderr))
}

// groupFlags select the hash and threshold.
type groupFlags struct {
	hash      string
	threshold int
	minSize   int
}

func (g *groupFlags) bind(fs *flag.FlagSet) {
	fs.StringVar(&g.hash, "hash", "phash", "hash to compare: phash, dhash, ahash or combined")
	fs.IntVar(&g.threshold, "threshold", -1, "largest distance still counted as a twin (default: per hash, phash 12)")
	fs.IntVar(&g.minSize, "min-size", 2, "smallest group to report")
}

func (g *groupFlags) options() (analysis.Options, error) {
	algo, err := phash.ParseAlgo(g.hash)
	if err != nil {
		return analysis.Options{}, err
	}
	if g.threshold > algo.MaxDistance() {
		return analysis.Options{}, fmt.Errorf("-threshold %d is above the %s maximum of %d", g.threshold, algo, algo.MaxDistance())
	}
	return analysis.Options{Algo: algo, Threshold: g.threshold, MinSize: g.minSize}, nil
}

func parseFormat(s string) (report.Format, error) { return report.ParseFormat(s) }

package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/melisakumral/pixeltwin/internal/synth"
)

func init() {
	register(command{
		name:    "demo",
		usage:   "demo [-o dir]",
		summary: "write the procedural demo image set (no photographs)",
		run:     runDemo,
	})
}

func runDemo(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("demo", stderr)
	out := fs.String("o", "pixeltwin-demo", "directory to create; must be missing or empty")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	if err := requireEmpty(*out); err != nil {
		return err
	}
	files, err := synth.WriteDemo(*out)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "wrote %d procedural images to %s\n", len(files), *out)
	_, _ = fmt.Fprintf(stdout, "try: pixeltwin groups %s\n", *out)
	return nil
}

// requireEmpty refuses to write into a directory that already holds
// files, so the demo can never overwrite anything.
func requireEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty; choose a new directory with -o", dir)
	}
	return nil
}

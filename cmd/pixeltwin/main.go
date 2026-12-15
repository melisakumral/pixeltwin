// Command pixeltwin finds images that look the same: resized, recompressed
// and slightly cropped copies of one picture, and suggests which to keep.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

type command struct {
	name    string
	usage   string
	summary string
	run     func(args []string, stdout, stderr io.Writer) error
}

var commands = map[string]command{}

func register(c command) { commands[c.name] = c }

// exitError carries a specific exit status out of a command.
type exitError struct{ code int }

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "-help" || args[0] == "--help" || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "-version" || args[0] == "--version" {
		_, _ = fmt.Fprintln(stdout, "pixeltwin", version)
		return 0
	}
	c, ok := commands[args[0]]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "pixeltwin: unknown command %q\n\n", args[0])
		usage(stderr)
		return 2
	}
	err := c.run(args[1:], stdout, stderr)
	var ee exitError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.As(err, &ee):
		return ee.code
	}
	_, _ = fmt.Fprintf(stderr, "pixeltwin %s: %v\n", c.name, err)
	return 1
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "pixeltwin - find the copies of a picture that pile up")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Usage:")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		_, _ = fmt.Fprintf(w, "  pixeltwin %-36s %s\n", commands[n].usage, commands[n].summary)
	}
	_, _ = fmt.Fprintf(w, "  pixeltwin %-36s %s\n", "version", "print the version")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Run 'pixeltwin <command> -h' for the flags of a command.")
}

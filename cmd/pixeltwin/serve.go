package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/melisakumral/pixeltwin/internal/logging"
	"github.com/melisakumral/pixeltwin/internal/phash"
	"github.com/melisakumral/pixeltwin/internal/server"
	"github.com/melisakumral/pixeltwin/internal/synth"
)

func init() {
	register(command{
		name:    "serve",
		usage:   "serve [flags] dir | -demo",
		summary: "open the star map dashboard on 127.0.0.1 with live rescans",
		run:     runServe,
	})
}

// serveCtx lets tests stop the server; it is a signal context otherwise.
var serveCtx = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// serveListening is called with the listener address once serving starts.
var serveListening = func(string) {}

func runServe(args []string, stdout, stderr io.Writer) error {
	var s scanFlags
	var g groupFlags
	fs := newFlagSet("serve", stderr)
	s.bind(fs, "index file used as a cache: read at start, rewritten after every scan")
	g.bind(fs)
	addr := fs.String("addr", "127.0.0.1:7979", "listen address")
	token := fs.String("token", os.Getenv("PIXELTWIN_TOKEN"), "access token (default: $PIXELTWIN_TOKEN, else random and printed at start)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on a non-loopback address")
	demo := fs.Bool("demo", false, "serve the procedural demo set from a temporary directory")
	poll := fs.Duration("poll", 0, "how often to check the directory for changes (default 5s, negative disables)")
	level := fs.String("log-level", "info", "log level: debug, info, warn, error")
	asJSON := fs.Bool("log-json", false, "write logs as JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	log, err := logging.New(stderr, *level, *asJSON)
	if err != nil {
		return err
	}
	opt, err := g.options()
	if err != nil {
		return err
	}
	var root string
	switch {
	case *demo && len(pos) == 0:
		tmp, err := os.MkdirTemp("", "pixeltwin-demo-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		if _, err := synth.WriteDemo(tmp); err != nil {
			return err
		}
		root = tmp
	case !*demo && len(pos) == 1:
		root = pos[0]
		fi, err := os.Stat(root) // #nosec G703 -- the user names the directory to serve
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return fmt.Errorf("%s is not a directory", root)
		}
	default:
		return errors.New("give one directory, or -demo")
	}
	if opt.Algo == "" {
		opt.Algo = phash.PHash
	}
	srv, err := server.New(server.Config{
		Addr:        *addr,
		Token:       *token,
		AllowRemote: *allowRemote,
		Root:        root,
		IndexFile:   s.index,
		Demo:        *demo,
		Algo:        opt.Algo,
		Threshold:   opt.Threshold,
		Poll:        *poll,
		Workers:     s.workers,
		MaxPixels:   s.maxPixels,
		Version:     version,
		Logger:      log,
	})
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://%s/?token=%s#/overview", ln.Addr(), srv.Token())
	_, _ = fmt.Fprintf(stdout, "pixeltwin dashboard: %s\n", url)
	log.Info("serving", "addr", ln.Addr().String(), "root", root, "demo", *demo)
	serveListening(ln.Addr().String())
	ctx, stop := serveCtx()
	defer stop()
	return srv.Serve(ctx, ln)
}

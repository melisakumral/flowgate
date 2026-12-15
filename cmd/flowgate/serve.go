package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/melisakumral/flowgate/internal/logging"
	"github.com/melisakumral/flowgate/internal/server"
)

func init() {
	register(command{
		name:    "serve",
		usage:   "serve [flags]",
		summary: "open the dashboard on 127.0.0.1 with a live replay",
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
	var pol policy
	fs := newFlagSet("serve", stderr)
	pol.bind(fs)
	addr := fs.String("addr", "127.0.0.1:7979", "listen address")
	token := fs.String("token", os.Getenv("FLOWGATE_TOKEN"), "access token (default: $FLOWGATE_TOKEN, else random and printed at start)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on a non-loopback address")
	seed := fs.Uint64("seed", 1, "random seed for the traffic profiles")
	tick := fs.Duration("tick", 250*time.Millisecond, "wall-clock time per live replay frame")
	level := fs.String("log-level", "info", "log level: debug, info, warn, error")
	asJSON := fs.Bool("log-json", false, "write logs as JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if err := noPositional(pos); err != nil {
		return err
	}
	log, err := logging.New(stderr, *level, *asJSON)
	if err != nil {
		return err
	}
	opt, err := pol.options()
	if err != nil {
		return err
	}
	if *tick < 20*time.Millisecond {
		return fmt.Errorf("-tick must be at least 20ms")
	}
	srv, err := server.New(server.Config{
		Addr:        *addr,
		Token:       *token,
		AllowRemote: *allowRemote,
		Seed:        *seed,
		Options:     opt,
		Tick:        *tick,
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
	_, _ = fmt.Fprintf(stdout, "flowgate dashboard: %s\n", url)
	serveListening(ln.Addr().String())
	ctx, stop := serveCtx()
	defer stop()
	return srv.Serve(ctx, ln)
}

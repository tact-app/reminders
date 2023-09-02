package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"go.octolab.org/tact/reminders/internal/buildinfo"
	"go.octolab.org/tact/reminders/internal/core"
	"go.octolab.org/tact/reminders/internal/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func zoneName() string {
	if s := os.Getenv("TZ"); s != "" {
		return strings.TrimPrefix(s, ":")
	}
	if s, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, z, ok := strings.Cut(s, "/zoneinfo/"); ok {
			return z
		}
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "UTC"
}

func run() error {
	if len(os.Args) == 2 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("reminders", buildinfo.Version)
		return nil
	}
	opts, err := settingsFor(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(opts.Timezone)
	if err != nil {
		return err
	}
	var listeners []net.Listener
	defer func() {
		for _, l := range listeners {
			_ = l.Close()
		}
	}()
	addresses := []string{opts.Listen}
	if opts.Listen == "" {
		addresses = []string{"127.0.0.1:17843", "[::1]:17843"}
	}
	for _, a := range addresses {
		host, p, err := net.SplitHostPort(a)
		port, perr := strconv.Atoi(p)
		if err != nil || !net.ParseIP(host).IsLoopback() || perr != nil || port < 0 || port > 65535 {
			return fmt.Errorf("--listen needs a literal loopback IP and numeric port")
		}
		l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", a)
		if err != nil {
			if opts.Listen == "" && host == "::1" && (errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL)) {
				continue
			}
			return err
		}
		listeners = append(listeners, l)
	}
	s, err := core.Open(opts.Vault, opts.Folder, loc)
	if err != nil {
		return err
	}
	defer s.Close()
	if opts.Templates {
		if err = s.InstallTemplates(); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := http.Server{Handler: web.Handler(s), BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute}
	errs := make(chan error, len(listeners))
	for _, l := range listeners {
		fmt.Fprintf(os.Stderr, "Tact Reminders listening on http://%s/\n", l.Addr())
		go func() { errs <- srv.Serve(l) }()
	}
	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if e := srv.Shutdown(shutdown); e != nil {
		return e
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

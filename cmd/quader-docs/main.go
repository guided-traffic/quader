// Command quader-docs serves the public documentation site of its release (R-ARCH-039, Q-ARCH-1078): the pages the binary embeds,
// rendered once at start by internal/docsite, on a TLS listener whose certificate is read again without a restart, and the probes
// on an ops listener. It holds no session, no database and no secret but its TLS key, writes nothing, dials nothing, and its
// request log keeps no client address. It is not the product's binary and links none of the product's subsystems
// (internal/archtest, CheckDocsSiteImports); the image guidedtraffic/quader-docs runs it, the chart deploy/helm/quader-docs deploys it.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	docsmanual "github.com/guided-traffic/quader/docs/manual"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/docsite"
	"github.com/guided-traffic/quader/internal/manual/dist"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr, nil); err != nil {
		fmt.Fprintln(os.Stderr, "quader-docs:", err)
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// options are the command's flags.
type options struct {
	listen, opsListen string
	certFile, keyFile string
	plainHTTP         bool
	reloadInterval    time.Duration
	base, url, mcp    string
	imprint, privacy  string
	logLevel          string
	shutdownDelay     time.Duration
	shutdownTimeout   time.Duration
	showVersion       bool
}

func parse(args []string, out io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("quader-docs", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&o.listen, "listen", ":8443", "address of the site's listener")
	fs.StringVar(&o.opsListen, "ops-listen", ":8081", "address of the ops listener (/healthz, /readyz)")
	fs.StringVar(&o.certFile, "tls-cert", "", "PEM certificate chain of both listeners, read again every --tls-reload-interval")
	fs.StringVar(&o.keyFile, "tls-key", "", "PEM private key of --tls-cert")
	fs.BoolVar(&o.plainHTTP, "plain-http", false, "serve plain HTTP without a certificate (a local run only)")
	fs.DurationVar(&o.reloadInterval, "tls-reload-interval", 10*time.Second, "how often the certificate and key are read and compared by content")
	fs.StringVar(&o.base, "base", "/", "path the site is served under, with a trailing slash")
	fs.StringVar(&o.url, "url", "", "public address of the site's base, for the sitemap (example: https://docs.example.com/)")
	fs.StringVar(&o.mcp, "mcp-url", "", "public address of the manual's search over MCP, which llms.txt names (example: https://docs.example.com/mcp); empty: none")
	fs.StringVar(&o.imprint, "imprint-file", "", "Markdown file of the operator's imprint; empty: no imprint page")
	fs.StringVar(&o.privacy, "privacy-file", "", "Markdown file of the operator's privacy notice; empty: no privacy page")
	fs.StringVar(&o.logLevel, "log-level", "info", "debug, info, warn or error")
	fs.DurationVar(&o.shutdownDelay, "shutdown-delay", 5*time.Second, "how long the server answers not ready before it stops accepting")
	fs.DurationVar(&o.shutdownTimeout, "shutdown-timeout", 15*time.Second, "how long running requests may take to finish at shutdown")
	fs.BoolVar(&o.showVersion, "version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	switch {
	case o.plainHTTP && (o.certFile != "" || o.keyFile != ""):
		return o, errors.New("--plain-http and --tls-cert/--tls-key exclude each other")
	case !o.plainHTTP && (o.certFile == "" || o.keyFile == ""):
		return o, errors.New("--tls-cert and --tls-key are required; --plain-http serves without TLS for a local run")
	case o.reloadInterval < time.Second:
		return o, errors.New("--tls-reload-interval is at least 1s")
	}
	return o, nil
}

// addrs are the addresses the listeners bound, for a caller that asked for port 0.
type addrs struct{ site, ops string }

// run builds the site, opens both listeners and serves until ctx ends; started, when not nil, is told the bound addresses once
// the server is ready.
func run(ctx context.Context, args []string, stderr io.Writer, started func(addrs)) error {
	o, err := parse(args, stderr)
	if err != nil {
		return err
	}
	if o.showVersion {
		_, err := fmt.Fprintln(stderr, "quader-docs", buildinfo.Get().String())
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(o.logLevel)); err != nil {
		return fmt.Errorf("--log-level: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level})).With("component", "quader-docs")
	imprint, err := readText(o.imprint)
	if err != nil {
		return err
	}
	privacy, err := readText(o.privacy)
	if err != nil {
		return err
	}
	version := buildinfo.Get().Version
	site, err := docsite.Build(docsite.Options{
		Sources: docsmanual.Files, Build: dist.FS(), Base: o.base, Version: version, URL: o.url, MCP: o.mcp, Imprint: imprint, Privacy: privacy,
	})
	if err != nil {
		return err
	}

	var tlsConfig *tls.Config
	var reloader *tlsfiles.Reloader
	if !o.plainHTTP {
		reloader = tlsfiles.New(tlsfiles.Spec{Pairs: []tlsfiles.Pair{{CertFile: o.certFile, KeyFile: o.keyFile}}},
			tlsfiles.Labels{Kind: tlsfiles.KindListener, Listener: "docs"}, tlsfiles.WithLogger(logger))
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: reloader.Certificate, NextProtos: []string{"h2", "http/1.1"}}
		go reloader.Run(ctx, o.reloadInterval)
	}
	var stopping atomic.Bool
	ready := func() error {
		if stopping.Load() {
			return errors.New("shutting down")
		}
		if reloader != nil {
			return reloader.Loaded()
		}
		return nil
	}

	siteLn, err := listen(ctx, o.listen, tlsConfig)
	if err != nil {
		return err
	}
	opsLn, err := listen(ctx, o.opsListen, tlsConfig)
	if err != nil {
		_ = siteLn.Close()
		return err
	}
	errLog := log.New(redacting{logger}, "", 0)
	siteSrv := newServer(docsite.Logged(site, logger), errLog)
	opsSrv := newServer(opsHandler(ready), errLog)
	errs := make(chan error, 2)
	go func() { errs <- serve(siteSrv, siteLn) }()
	go func() { errs <- serve(opsSrv, opsLn) }()
	logger.Info("serving the documentation", "version", version, "base", o.base, "listen", siteLn.Addr().String(),
		"ops_listen", opsLn.Addr().String(), "tls", !o.plainHTTP, "imprint", imprint != "", "privacy", privacy != "", "mcp_url", o.mcp,
		"files", len(site.Paths()))
	if started != nil {
		started(addrs{site: siteLn.Addr().String(), ops: opsLn.Addr().String()})
	}

	select {
	case err := <-errs:
		_ = siteSrv.Close()
		_ = opsSrv.Close()
		return err
	case <-ctx.Done():
	}
	// Not ready first, so that the Service takes the pod out before it stops accepting (R-ARCH-024's order).
	stopping.Store(true)
	logger.Info("shutting down", "delay", o.shutdownDelay.String())
	time.Sleep(o.shutdownDelay)
	sctx, cancel := context.WithTimeout(context.Background(), o.shutdownTimeout)
	defer cancel()
	err = errors.Join(siteSrv.Shutdown(sctx), opsSrv.Shutdown(sctx))
	logger.Info("stopped")
	return err
}

// readText reads an operator's text; an empty name is no text.
func readText(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	data, err := os.ReadFile(name) // #nosec G304 -- the operator's mounted file, named by a flag of the chart
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func listen(ctx context.Context, addr string, cfg *tls.Config) (net.Listener, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if cfg != nil {
		return tls.NewListener(ln, cfg), nil
	}
	return ln, nil
}

func newServer(h http.Handler, errLog *log.Logger) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          errLog,
	}
}

func serve(srv *http.Server, ln net.Listener) error {
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// opsHandler answers the probes: /healthz while the process runs, /readyz while the site serves and its certificate loaded.
func opsHandler(ready func() error) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "alive\n")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err := ready(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "not ready\n")
			return
		}
		_, _ = io.WriteString(w, "ready\n")
	})
	return mux
}

// clientAddress finds the peer's address in the lines net/http writes about a connection ("TLS handshake error from
// 203.0.113.7:51234: …", "panic serving 203.0.113.7:51234: …").
var clientAddress = regexp.MustCompile(`\b(from|serving) \S+:`)

// redacting writes net/http's own lines to the logger without the peer's address (R-ARCH-039: the log keeps no client address).
type redacting struct{ log *slog.Logger }

func (r redacting) Write(p []byte) (int, error) {
	msg := clientAddress.ReplaceAllString(strings.TrimSpace(string(p)), "$1 a client:")
	r.log.Warn("http server", "detail", msg)
	return len(p), nil
}

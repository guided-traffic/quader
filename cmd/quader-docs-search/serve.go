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
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/guided-traffic/quader/internal/docssearch"
	"github.com/guided-traffic/quader/internal/docssearch/granite"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// serveOptions are serve's flags.
type serveOptions struct {
	listen, opsListen string
	certFile, keyFile string
	plainHTTP         bool
	reloadInterval    time.Duration
	database          string
	databaseWait      time.Duration
	modelDir          string
	site              string
	trustedProxies    string
	limits            docssearch.Limits
	logLevel          string
	shutdownDelay     time.Duration
	shutdownTimeout   time.Duration
}

func parseServe(args []string, out io.Writer) (serveOptions, error) {
	var o serveOptions
	fs := flag.NewFlagSet("quader-docs-search serve", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&o.listen, "listen", ":8443", "address of the search's listener")
	fs.StringVar(&o.opsListen, "ops-listen", ":8081", "address of the ops listener (/healthz, /readyz)")
	fs.StringVar(&o.certFile, "tls-cert", "", "PEM certificate chain of both listeners, read again every --tls-reload-interval")
	fs.StringVar(&o.keyFile, "tls-key", "", "PEM private key of --tls-cert")
	fs.BoolVar(&o.plainHTTP, "plain-http", false, "serve plain HTTP without a certificate (a local run only)")
	fs.DurationVar(&o.reloadInterval, "tls-reload-interval", 10*time.Second, "how often the certificate and key are read and compared by content")
	fs.StringVar(&o.database, "database", "host=/run/postgresql dbname=quader_docs user="+DefaultReaderRole,
		"PostgreSQL connection string of the index; every transaction is read-only")
	fs.DurationVar(&o.databaseWait, "database-wait", time.Minute,
		"how long serve tries the database at start, every two seconds, while the PostgreSQL beside it starts")
	fs.StringVar(&o.modelDir, "model", DefaultModelDir, "directory of the model's files (internal/docssearch/granite/model.sums)")
	fs.StringVar(&o.site, "site-url", "", "public address of the manual's base, for each hit's url (example: https://docs.example.com/); empty: no url")
	fs.StringVar(&o.trustedProxies, "trusted-proxies", "",
		"comma-separated addresses or CIDRs of the edge: a request from one is limited by the right-most untrusted address of X-Forwarded-For")
	fs.Float64Var(&o.limits.Rate, "rate", docssearch.DefaultRate, "requests a second one client address earns at /mcp")
	fs.IntVar(&o.limits.Burst, "burst", docssearch.DefaultBurst, "requests one client address may make at once at /mcp")
	fs.IntVar(&o.limits.MaxBuckets, "max-clients", docssearch.DefaultMaxBuckets, "client addresses held in memory; beyond it new ones share one bucket")
	fs.IntVar(&o.limits.MaxConcurrent, "max-concurrent", docssearch.DefaultMaxConcurrent, "requests /mcp serves at once; one more answers 503")
	fs.StringVar(&o.logLevel, "log-level", "info", "debug, info, warn or error")
	fs.DurationVar(&o.shutdownDelay, "shutdown-delay", 5*time.Second, "how long the server answers not ready before it stops accepting")
	fs.DurationVar(&o.shutdownTimeout, "shutdown-timeout", 15*time.Second, "how long running requests may take to finish at shutdown")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("serve: unexpected argument %q", fs.Arg(0))
	}
	switch {
	case o.plainHTTP && (o.certFile != "" || o.keyFile != ""):
		return o, errors.New("serve: --plain-http and --tls-cert/--tls-key exclude each other")
	case !o.plainHTTP && (o.certFile == "" || o.keyFile == ""):
		return o, errors.New("serve: --tls-cert and --tls-key are required; --plain-http serves without TLS for a local run")
	case o.reloadInterval < time.Second:
		return o, errors.New("serve: --tls-reload-interval is at least 1s")
	case o.site != "" && !strings.HasPrefix(o.site, "https://") && !strings.HasPrefix(o.site, "http://"):
		return o, errors.New("serve: --site-url is an http or https address")
	case !(o.limits.Rate > 0) || o.limits.Burst < 1 || o.limits.MaxBuckets < 1 || o.limits.MaxConcurrent < 1:
		return o, errors.New("serve: --rate is above 0 and --burst, --max-clients and --max-concurrent at least 1")
	}
	var err error
	if o.limits.TrustedProxies, err = docssearch.ParseTrustedProxies(o.trustedProxies); err != nil {
		return o, fmt.Errorf("serve: --trusted-proxies: %w", err)
	}
	return o, nil
}

// addrs are the addresses the listeners bound, for a caller that asked for port 0.
type addrs struct{ search, ops string }

// runServe loads the model, checks it against its card, opens the index read-only and refuses one of another model (R-AGENT-017),
// then serves until ctx ends; started, when not nil, is told the bound addresses once the server is ready.
func runServe(ctx context.Context, args []string, stderr io.Writer, started func(addrs, *docssearch.Index)) error {
	o, err := parseServe(args, stderr)
	if err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(o.logLevel)); err != nil {
		return fmt.Errorf("serve: --log-level: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level})).With("component", "quader-docs-search")

	e, err := granite.Load(ctx, o.modelDir)
	if err != nil {
		return err
	}
	defer func() { _ = e.Close() }()
	if _, err := granite.CheckCard(ctx, e); err != nil {
		return err
	}
	ix, closeIndex, err := openIndex(ctx, o, logger, e)
	if err != nil {
		return err
	}
	defer closeIndex()
	return serveIndex(ctx, o, logger, ix, started)
}

// openIndex opens the index, trying again every two seconds for --database-wait while the database is not there yet; an index of
// another model is refused at once.
func openIndex(ctx context.Context, o serveOptions, logger *slog.Logger, e docssearch.Embedder) (*docssearch.Index, func(), error) {
	deadline := time.Now().Add(o.databaseWait)
	for {
		ix, closeIndex, err := docssearch.OpenAt(ctx, o.database, e, o.site)
		if err == nil || errors.Is(err, docssearch.ErrOtherModel) || time.Now().After(deadline) {
			return ix, closeIndex, err
		}
		logger.Info("waiting for the index's database", "error", err.Error())
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// serveIndex opens both listeners and serves until ctx ends.
func serveIndex(ctx context.Context, o serveOptions, logger *slog.Logger, ix *docssearch.Index, started func(addrs, *docssearch.Index)) error {
	var tlsConfig *tls.Config
	var reloader *tlsfiles.Reloader
	if !o.plainHTTP {
		reloader = tlsfiles.New(tlsfiles.Spec{Pairs: []tlsfiles.Pair{{CertFile: o.certFile, KeyFile: o.keyFile}}},
			tlsfiles.Labels{Kind: tlsfiles.KindListener, Listener: "docs-search"}, tlsfiles.WithLogger(logger))
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: reloader.Certificate, NextProtos: []string{"h2", "http/1.1"}}
		go reloader.Run(ctx, o.reloadInterval)
	}
	var stopping atomic.Bool
	ready := func(r *http.Request) error {
		if stopping.Load() {
			return errors.New("shutting down")
		}
		if reloader != nil {
			if err := reloader.Loaded(); err != nil {
				return err
			}
		}
		pctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		return ix.Ping(pctx)
	}
	searchLn, err := listen(ctx, o.listen, tlsConfig)
	if err != nil {
		return err
	}
	opsLn, err := listen(ctx, o.opsListen, tlsConfig)
	if err != nil {
		_ = searchLn.Close()
		return err
	}
	reg := prometheus.NewRegistry()
	metrics, err := docssearch.NewMetrics(reg)
	if err != nil {
		_ = searchLn.Close()
		_ = opsLn.Close()
		return err
	}
	endpoint, err := docssearch.NewEndpoint(ctx, ix, docssearch.EndpointOptions{
		Limits: o.limits, Version: version(), Logger: logger, Metrics: metrics,
	})
	if err != nil {
		_ = searchLn.Close()
		_ = opsLn.Close()
		return err
	}
	errLog := log.New(redacting{logger}, "", 0)
	searchSrv := newServer(endpoint, errLog)
	opsSrv := newServer(opsHandler(ready, reg), errLog)
	errs := make(chan error, 2)
	go func() { errs <- serve(searchSrv, searchLn) }()
	go func() { errs <- serve(opsSrv, opsLn) }()
	meta := ix.Meta()
	logger.Info("serving the search", "version", meta.Version, "model", meta.Model.String(), "listen", searchLn.Addr().String(),
		"ops_listen", opsLn.Addr().String(), "tls", !o.plainHTTP, "site_url", o.site, "rate", o.limits.Rate, "burst", o.limits.Burst,
		"max_concurrent", o.limits.MaxConcurrent, "trusted_proxies", len(o.limits.TrustedProxies))
	if started != nil {
		started(addrs{search: searchLn.Addr().String(), ops: opsLn.Addr().String()}, ix)
	}
	select {
	case err := <-errs:
		_ = searchSrv.Close()
		_ = opsSrv.Close()
		return err
	case <-ctx.Done():
	}
	// Not ready first, so that the Service takes the pod out before it stops accepting.
	stopping.Store(true)
	logger.Info("shutting down", "delay", o.shutdownDelay.String())
	time.Sleep(o.shutdownDelay)
	sctx, cancel := context.WithTimeout(context.Background(), o.shutdownTimeout)
	defer cancel()
	err = errors.Join(searchSrv.Shutdown(sctx), opsSrv.Shutdown(sctx))
	logger.Info("stopped")
	return err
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

// opsHandler answers the probes: /healthz while the process runs, /readyz while the index answers and the certificate loaded; and
// /metrics, the endpoint's counters of reg.
func opsHandler(ready func(*http.Request) error, reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "alive\n")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err := ready(r); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "not ready\n")
			return
		}
		_, _ = io.WriteString(w, "ready\n")
	})
	return mux
}

// clientAddress finds the peer's address in the lines net/http writes about a connection.
var clientAddress = regexp.MustCompile(`\b(from|serving) \S+:`)

// redacting writes net/http's own lines to the logger without the peer's address (R-AGENT-022: the log keeps no client address).
type redacting struct{ log *slog.Logger }

func (r redacting) Write(p []byte) (int, error) {
	msg := clientAddress.ReplaceAllString(strings.TrimSpace(string(p)), "$1 a client:")
	r.log.Warn("http server", "detail", msg)
	return len(p), nil
}

// cpuTime is the process's user and system CPU time so far.
func cpuTime() time.Duration {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

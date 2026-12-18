// Command cargostub runs the counting Cargo registry test upstream of the e2e set cargo (package cargostub, cargostub.NewE2E) as a process
// or container:
//
//	cargostub -listen :8443 -tls-cert f -tls-key f -index-host h -dl-host h -api-host h [-port 443]
//	cargostub -self-signed index.crates.localhost,static.crates.localhost,crates.localhost,127.0.0.1 -ca-out ca.crt     (a throwaway CA, for local runs)
//
// The server answers over TLS only. The index is the host -index-host names, the .crate files the host -dl-host names, the web API's
// search the host -api-host names; the certificate carries all three.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/guided-traffic/quader/test/cargostub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func main() {
	if err := serve(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cargostub:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("cargostub", flag.ContinueOnError)
	listen := fs.String("listen", ":8443", "address to listen on (TLS)")
	certFile := fs.String("tls-cert", "", "PEM certificate file")
	keyFile := fs.String("tls-key", "", "PEM key file")
	selfSigned := fs.String("self-signed", "", "comma-separated host names and addresses: make a throwaway CA and certificate instead of -tls-cert")
	caOut := fs.String("ca-out", "", "with -self-signed: write the CA certificate here")
	indexHost := fs.String("index-host", "", "host name of the index (default "+cargostub.IndexHost+")")
	dlHost := fs.String("dl-host", "", "host name of the .crate files (default "+cargostub.DLHost+")")
	apiHost := fs.String("api-host", "", "host name of the web API (default "+cargostub.APIHost+")")
	port := fs.String("port", "", "the port config.json names the files' and the web API's hosts with; 443 names none (default the listener's)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	tlsCfg, err := tlsConfig(*certFile, *keyFile, *selfSigned, *caOut)
	if err != nil {
		return err
	}
	stub := cargostub.NewE2E(cargostub.Config{IndexHost: *indexHost, DLHost: *dlHost, APIHost: *apiHost, Port: *port})
	run, err := stub.Start(*listen, tlsCfg)
	if err != nil {
		return err
	}
	logger.Info("cargostub listening", "addr", run.Addr, "index", run.URL(cargostub.E2ERegistry))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	return run.Close()
}

func tlsConfig(certFile, keyFile, selfSigned, caOut string) (*tls.Config, error) {
	switch {
	case selfSigned != "" && (certFile != "" || keyFile != ""):
		return nil, errors.New("-self-signed and -tls-cert/-tls-key are exclusive")
	case selfSigned != "":
		ss, err := stubkit.NewSelfSigned("cargostub", strings.Split(selfSigned, ",")...)
		if err != nil {
			return nil, err
		}
		if caOut != "" {
			if err := os.WriteFile(caOut, ss.CAPEM, 0o644); err != nil { //nolint:gosec // a CA certificate is public
				return nil, err
			}
		}
		return ss.ServerConfig(), nil
	case certFile != "" && keyFile != "":
		pair, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, err
		}
		return &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, nil
	}
	return nil, errors.New("TLS only: give -tls-cert and -tls-key (or -self-signed for a throwaway certificate)")
}

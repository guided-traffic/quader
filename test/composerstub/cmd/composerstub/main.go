// Command composerstub runs the counting Composer repository test upstream of the e2e set composer (package composerstub,
// composerstub.NewE2E) as a process or container:
//
//	composerstub -listen :8443 -tls-cert f -tls-key f -repo-host h -api-host h -files-host h [-port 443]
//	composerstub -self-signed repo.composer.localhost,api.composer.localhost,files.composer.localhost,127.0.0.1 -ca-out ca.crt   (a throwaway CA, for local runs)
//
// The server answers over TLS only. The repository is the host -repo-host names, the archives' addresses (a 302 as GitHub's API answers)
// the host -api-host names, the archives the host -files-host names; the certificate carries all three.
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

	"github.com/guided-traffic/quader/test/composerstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func main() {
	if err := serve(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "composerstub:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("composerstub", flag.ContinueOnError)
	listen := fs.String("listen", ":8443", "address to listen on (TLS)")
	certFile := fs.String("tls-cert", "", "PEM certificate file")
	keyFile := fs.String("tls-key", "", "PEM key file")
	selfSigned := fs.String("self-signed", "", "comma-separated host names and addresses: make a throwaway CA and certificate instead of -tls-cert")
	caOut := fs.String("ca-out", "", "with -self-signed: write the CA certificate here")
	repoHost := fs.String("repo-host", "", "host name of the repository (default "+composerstub.RepoHost+")")
	apiHost := fs.String("api-host", "", "host name of the archives' addresses (default "+composerstub.APIHost+")")
	filesHost := fs.String("files-host", "", "host name of the archives (default "+composerstub.FilesHost+")")
	port := fs.String("port", "", "the port the documents name the hosts with; 443 names none (default the listener's)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	tlsCfg, err := tlsConfig(*certFile, *keyFile, *selfSigned, *caOut)
	if err != nil {
		return err
	}
	stub := composerstub.NewE2E(composerstub.Config{RepoHost: *repoHost, APIHost: *apiHost, FilesHost: *filesHost, Port: *port})
	run, err := stub.Start(*listen, tlsCfg)
	if err != nil {
		return err
	}
	logger.Info("composerstub listening", "addr", run.Addr, "registry", composerstub.E2ERegistry)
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
		ss, err := stubkit.NewSelfSigned("composerstub", strings.Split(selfSigned, ",")...)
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

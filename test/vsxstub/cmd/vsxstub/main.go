// Command vsxstub runs the counting test upstream of a VS Code extension remote of the e2e set vsx (package vsxstub, vsxstub.NewE2E) as
// a process or container:
//
//	vsxstub -listen :8443 -public vsxstub.quader.svc -tls-cert f -tls-key f
//	vsxstub -public localhost:8443 -self-signed localhost,127.0.0.1 -ca-out ca.crt   (a throwaway CA, for local runs)
//
// The server answers over TLS only, on any host name; -public is the host (and port, where it is not 443) its objects name in their file
// URLs, so the remote's URL is https://<public>/e2e/.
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

	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/vsxstub"
)

func main() {
	if err := serve(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "vsxstub:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("vsxstub", flag.ContinueOnError)
	listen := fs.String("listen", ":8443", "address to listen on (TLS)")
	public := fs.String("public", "", "host[:port] the extensions' objects name in their file URLs: the stub's Service")
	certFile := fs.String("tls-cert", "", "PEM certificate file")
	keyFile := fs.String("tls-key", "", "PEM key file")
	selfSigned := fs.String("self-signed", "", "comma-separated host names and addresses: make a throwaway CA and certificate instead of -tls-cert")
	caOut := fs.String("ca-out", "", "with -self-signed: write the CA certificate here")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *public == "" {
		return errors.New("-public is required: the host the objects' file URLs name")
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	tlsCfg, err := tlsConfig(*certFile, *keyFile, *selfSigned, *caOut)
	if err != nil {
		return err
	}
	run, err := vsxstub.NewE2E(*public).Start(*listen, tlsCfg)
	if err != nil {
		return err
	}
	logger.Info("vsxstub listening", "addr", run.Addr, "registry", "https://"+*public+"/"+vsxstub.E2ERegistry+"/")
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
		ss, err := stubkit.NewSelfSigned("vsxstub", strings.Split(selfSigned, ",")...)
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

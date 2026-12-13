// Command gostub runs the counting Go module proxy test upstream (package gostub) as a process or container, serving the modules of
// gostub.Corpus and a checksum database signed with a key it makes at its start:
//
//	gostub -listen :8443 -tls-cert f -tls-key f -proxy-host h -storage-host h -sum-host h -sumdb-name n [-port 443] [-control-token-file f]
//	gostub -self-signed proxy.go.localhost,storage.go.localhost,sum.go.localhost,127.0.0.1 -ca-out ca.crt  (a throwaway CA, for local runs)
//
// The server answers over TLS only; the certificate carries the three hosts. The control API (/-/stub/sumdb-key) answers the database
// key's verifier, which a go command's GOSUMDB names.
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
	"path/filepath"
	"strings"
	"syscall"

	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func main() {
	if err := serve(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gostub:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("gostub", flag.ContinueOnError)
	listen := fs.String("listen", ":8443", "address to listen on (TLS)")
	certFile := fs.String("tls-cert", "", "PEM certificate file")
	keyFile := fs.String("tls-key", "", "PEM key file")
	selfSigned := fs.String("self-signed", "", "comma-separated host names and addresses: make a throwaway CA and certificate instead of -tls-cert")
	caOut := fs.String("ca-out", "", "with -self-signed: write the CA certificate here")
	proxyHost := fs.String("proxy-host", "", "host name of the module proxy (default "+gostub.ProxyHost+")")
	storageHost := fs.String("storage-host", "", "host name a redirected zip lives on (default "+gostub.StorageHost+")")
	sumHost := fs.String("sum-host", "", "host name of the checksum database (default "+gostub.SumHost+")")
	sumName := fs.String("sumdb-name", "sum.gostub.invalid", "the checksum database's name, the name of its key")
	port := fs.String("port", "", "the port a redirect names the storage host with; 443 names none (default the listener's)")
	controlFile := fs.String("control-token-file", "", "file with the bearer token of the control API (/-/stub/); without it the API is off")
	if err := fs.Parse(args); err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	control, err := readToken(*controlFile)
	if err != nil {
		return err
	}
	tlsCfg, err := tlsConfig(*certFile, *keyFile, *selfSigned, *caOut)
	if err != nil {
		return err
	}
	stub := gostub.NewWith(gostub.Config{ProxyHost: *proxyHost, StorageHost: *storageHost, SumHost: *sumHost, Port: *port, ControlToken: control})
	stub.Set(gostub.Corpus()...)
	if _, err := stub.GenerateSumDB(*sumName); err != nil {
		return err
	}
	run, err := stub.Start(*listen, tlsCfg)
	if err != nil {
		return err
	}
	logger.Info("gostub listening", "addr", run.Addr, "proxy", run.URL(), "sumdb", run.SumURL(), "control", control != "")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	return run.Close()
}

// readToken reads a token from a file; no file is no token.
func readToken(file string) (string, error) {
	if file == "" {
		return "", nil
	}
	raw, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", fmt.Errorf("the token file %s is empty", file)
	}
	return tok, nil
}

func tlsConfig(certFile, keyFile, selfSigned, caOut string) (*tls.Config, error) {
	switch {
	case selfSigned != "" && (certFile != "" || keyFile != ""):
		return nil, errors.New("-self-signed and -tls-cert/-tls-key are exclusive")
	case selfSigned != "":
		ss, err := stubkit.NewSelfSigned("gostub", strings.Split(selfSigned, ",")...)
		if err != nil {
			return nil, err
		}
		if caOut != "" {
			tmp := caOut + ".tmp"
			if err := os.WriteFile(tmp, ss.CAPEM, 0o644); err != nil { //nolint:gosec // a CA certificate is public
				return nil, err
			}
			if err := os.Rename(tmp, caOut); err != nil {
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

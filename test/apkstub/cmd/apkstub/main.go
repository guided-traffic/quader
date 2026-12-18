// Command apkstub runs the counting apk tree of package apkstub as a process or container, for the e2e set apk (formats/alpine.md
// R-APK-026): Alpine's tree of one architecture, signed with the stub's key a. The architecture is the binary's own by default (x86_64 on
// amd64, aarch64 on arm64), so the stub serves what the client pods on the same kind nodes install.
//
//	apkstub -listen :8443 -tls-cert f -tls-key f [-arch <apk architecture>] [-control-token-file f]
//	apkstub -self-signed apkstub.localhost,127.0.0.1 -ca-out ca.crt     (a throwaway CA, for local runs)
//
// The control API below /-/stub/ needs the bearer token of -control-token-file and is off without one:
//
//	GET /-/stub/key?name=a   the public key a, b or e in PEM, as a remote's apk.upstreamKeys holds it
//	GET /-/stub/counts       the requests by kind (stubkit.Counts)
//
// The server answers over TLS only.
package main

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/test/apkstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func main() {
	if err := serve(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "apkstub:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("apkstub", flag.ContinueOnError)
	listen := fs.String("listen", ":8443", "address to listen on (TLS)")
	certFile := fs.String("tls-cert", "", "PEM certificate file")
	keyFile := fs.String("tls-key", "", "PEM key file")
	selfSigned := fs.String("self-signed", "", "comma-separated host names and addresses: make a throwaway CA and certificate instead of -tls-cert")
	caOut := fs.String("ca-out", "", "with -self-signed: write the CA certificate here")
	arch := fs.String("arch", apkArch(runtime.GOARCH), "the architecture of the tree's directories and packages")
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
	stub, err := apkstub.NewFor(*arch)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", *listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler(stub, control), TLSConfig: tlsCfg, ReadHeaderTimeout: 10 * time.Second}
	logger.Info("apkstub listening", "addr", ln.Addr().String(), "arch", *arch, "control", control != "")
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// apkArch is apk's name of a Go architecture.
func apkArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	}
	return goarch
}

// handler serves the tree and, with a token, the control API.
func handler(stub *apkstub.Server, token string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", stub)
	mux.HandleFunc("/-/stub/", func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/-/stub/key":
			// The name selects one of the stub's fixed keys; the answer is the key's PEM, never the request's text.
			var pem string
			switch r.URL.Query().Get("name") {
			case "a":
				pem = stub.KeyPEM("a")
			case "b":
				pem = stub.KeyPEM("b")
			case "e":
				pem = stub.KeyPEM("e")
			}
			if pem == "" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/x-pem-file")
			_, _ = w.Write([]byte(pem))
		case "/-/stub/counts":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(stub.Counts())
		default:
			http.NotFound(w, r)
		}
	})
	return mux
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
		ss, err := stubkit.NewSelfSigned("apkstub", strings.Split(selfSigned, ",")...)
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

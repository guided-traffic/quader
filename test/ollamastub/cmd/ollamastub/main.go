// Command ollamastub runs the counting Ollama test upstream (package ollamastub) and its CONNECT proxy as a process or container:
//
//	ollamastub [serve] -listen :8443 -tls-cert f -tls-key f [-proxy-listen :3128 [-proxy-to host:port]] [-control-token-file f] [-r2-host h] …
//	ollamastub serve -self-signed ollama.localhost,r2.localhost,auth.localhost,hub.localhost,hfco.localhost,cdn.localhost,localhost,127.0.0.1 -ca-out ca.crt
//
// The registry answers over TLS only; it is every host name but the five others, and the certificate carries them all. The proxy listens
// on plain TCP and answers CONNECT only; -proxy-to dials every tunnel at one address instead of its target, as the e2e set's proxy reaches
// the cluster's edge for host names the cluster's DNS does not know (deploy/dev/ollamastub.yaml).
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/test/ollamastub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}
	if err := serve(args); err != nil {
		fmt.Fprintln(os.Stderr, "ollamastub:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := fs.String("listen", ":8443", "address to listen on (TLS)")
	proxyListen := fs.String("proxy-listen", "", "address of the CONNECT proxy (plain TCP); empty: no proxy")
	proxyTo := fs.String("proxy-to", "", "host:port the proxy dials for every CONNECT instead of its target; empty: the target")
	certFile := fs.String("tls-cert", "", "PEM certificate file")
	keyFile := fs.String("tls-key", "", "PEM key file")
	selfSigned := fs.String("self-signed", "", "comma-separated host names and addresses: make a throwaway CA and certificate instead of -tls-cert")
	caOut := fs.String("ca-out", "", "with -self-signed: write the CA certificate here")
	var cfg ollamastub.Config
	fs.StringVar(&cfg.R2Host, "r2-host", "", "host name of the object store (default "+ollamastub.DefaultR2Host+")")
	fs.StringVar(&cfg.AuthHost, "auth-host", "", "host name of the realm elsewhere (default "+ollamastub.DefaultAuthHost+")")
	fs.StringVar(&cfg.HubHost, "hub-host", "", "host name of the Hub's Ollama view (default "+ollamastub.DefaultHubHost+")")
	fs.StringVar(&cfg.HFCoHost, "hfco-host", "", "host name of hf.co (default "+ollamastub.DefaultHFCoHost+")")
	fs.StringVar(&cfg.CDNHost, "cdn-host", "", "host name of the Hub's CDN (default "+ollamastub.DefaultCDNHost+")")
	controlFile := fs.String("control-token-file", "", "file with the bearer token of the control API (/-/stub/); without it the API is off")
	if err := fs.Parse(args); err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg.Logger = logger
	if to := *proxyTo; to != "" {
		cfg.ProxyDial = func(network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 10 * time.Second}
			return d.Dial(network, to)
		}
	}
	var err error
	if cfg.ControlToken, err = readToken(*controlFile); err != nil {
		return err
	}
	tlsCfg, err := tlsConfig(*certFile, *keyFile, *selfSigned, *caOut)
	if err != nil {
		return err
	}
	stub, err := ollamastub.New(cfg)
	if err != nil {
		return err
	}
	run, err := stub.Start(*listen, tlsCfg)
	if err != nil {
		return err
	}
	logger.Info("ollamastub listening", "addr", run.Addr, "control", cfg.ControlToken != "")
	var proxy *ollamastub.Proxy
	if *proxyListen != "" {
		if proxy, err = stub.StartProxy(*proxyListen); err != nil {
			_ = run.Close()
			return err
		}
		logger.Info("ollamastub proxy listening", "addr", proxy.Addr)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	if proxy != nil {
		_ = proxy.Close()
	}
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
		ss, err := stubkit.NewSelfSigned("ollamastub", strings.Split(selfSigned, ",")...)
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

package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http/httptrace"
	"net/url"
	"sync"
	"time"

	"golang.org/x/net/idna"
)

// route is the way one round trip takes: the outbound proxy checkedProxy handed the transport for the attempt that runs, none for a
// direct one. The round tripper puts a fresh one into the context of every round trip (each redirect hop is one of its own), and the
// transport's dial reads there which role the address it dials has: the proxy, which may stand on a private address and whose TLS
// connection Quader makes itself, or a target (repositories-and-proxy.md Q-REPO-2270). It is safe for concurrent use: a dial of an
// attempt that ended may run beside the next attempt.
type route struct {
	mu    sync.Mutex
	proxy *proxyLeg
	// earlier are the https proxies attempts before this one took. net/http takes such a proxy for a plain one, so a late dial of it must
	// not hand out a connection without TLS: the CONNECT with the proxy's password would go over it in clear.
	earlier map[string]bool
}

// proxyLeg is the connection to an outbound proxy.
type proxyLeg struct {
	addr string // "host:port" as the transport dials it
	host string // the name the proxy's certificate is verified for
	tls  bool   // an https proxy
}

type routeKey struct{}

func withRoute(ctx context.Context) context.Context {
	return context.WithValue(ctx, routeKey{}, &route{})
}

func routeFrom(ctx context.Context) *route {
	r, _ := ctx.Value(routeKey{}).(*route)
	return r
}

// errNoRoute refuses a request that takes a proxy outside the round tripper of a client: its dial could not tell the proxy from a target.
var errNoRoute = errors.New("internal error: a request through an outbound proxy has no record of its route")

// take records the proxy of this attempt, nil for a direct one, and returns the URL the transport is given: an https proxy as a plain
// one, because Quader makes the TLS connection to it (dialProxyTLS) and net/http would make a second one inside it with the
// configuration of the targets, whose client certificate a proxy never receives. The fragment, which net/http reads only as a part of
// its pool's key, keeps those connections apart from a plain proxy's on the same address.
func (r *route) take(u *url.URL) *url.URL {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.proxy != nil && r.proxy.tls {
		if r.earlier == nil {
			r.earlier = map[string]bool{}
		}
		r.earlier[r.proxy.addr] = true
	}
	r.proxy = nil
	if u == nil {
		return nil
	}
	addr := canonicalAddr(u)
	r.proxy = &proxyLeg{addr: addr, host: asciiHost(u), tls: u.Scheme == "https"}
	if !r.proxy.tls {
		return u
	}
	return &url.URL{Scheme: "http", User: u.User, Host: addr, Fragment: "tls"}
}

// leg is the proxy of the attempt when addr is its address, nil when addr is a target. A dial without a route is a target's.
func (r *route) leg(addr string) (*proxyLeg, error) {
	if r == nil {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.proxy != nil && r.proxy.addr == addr:
		return r.proxy, nil
	case r.earlier[addr]:
		return nil, fmt.Errorf("the outbound proxy %s is no longer the one this request takes", addr)
	}
	return nil, nil
}

// canonicalAddr is "host:port" of a proxy URL as the transport dials it: the port of the scheme where the URL names none, an
// internationalized host in its ASCII form.
func canonicalAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	return net.JoinHostPort(asciiHost(u), port)
}

// asciiHost is the host of u as net/http dials it.
func asciiHost(u *url.URL) string {
	h := u.Hostname()
	for i := range len(h) {
		if h[i] >= 0x80 {
			if a, err := idna.Lookup.ToASCII(h); err == nil {
				return a
			}
			break
		}
	}
	return h
}

// dialProxyTLS makes the TLS connection to an https proxy over conn: verified against the client's roots for the proxy's host, with no
// client certificate and no way to ask for one, and HTTP/1.1. It reports the handshake to the context's httptrace as net/http does,
// so a connection test shows it, and closes conn when it fails.
func (f *Factory) dialProxyTLS(ctx context.Context, conn net.Conn, leg *proxyLeg, roots *x509.CertPool, timeout time.Duration) (net.Conn, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	trace := httptrace.ContextClientTrace(ctx)
	if trace != nil && trace.TLSHandshakeStart != nil {
		trace.TLSHandshakeStart()
	}
	pc := &proxyConn{Conn: tls.Client(conn, &tls.Config{RootCAs: roots, MinVersion: f.minVersion, ServerName: leg.host}), addr: leg.addr}
	err := pc.HandshakeContext(ctx)
	if err != nil {
		_ = conn.Close()
		err = fmt.Errorf("TLS with the outbound proxy %s: %w", leg.addr, err)
	}
	if trace != nil && trace.TLSHandshakeDone != nil {
		state := tls.ConnectionState{}
		if err == nil {
			state = pc.ConnectionState()
		}
		trace.TLSHandshakeDone(state, err)
	}
	if err != nil {
		return nil, err
	}
	return pc, nil
}

// proxyConn is the TLS connection to an https proxy. Its Read names the proxy in an alert the proxy sent: with TLS 1.3 a refusal for
// want of a client certificate arrives after the handshake, and would read as the target's.
type proxyConn struct {
	*tls.Conn
	addr string
}

func (c *proxyConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "remote error" { // crypto/tls's name for an alert it received
		err = fmt.Errorf("TLS with the outbound proxy %s: %w", c.addr, err)
	}
	return n, err
}

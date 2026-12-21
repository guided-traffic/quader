package testenv

import (
	"context"
	"io"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"
)

// StoreProxy forwards TCP to the stack's object store and can be taken away: while down it refuses new connections and cuts the open
// ones, an outage of the object store as a replica meets it (R-STOR-036). TLS passes through it, so the replica checks the store's
// certificate as before (the address is the same host).
type StoreProxy struct {
	ln     net.Listener
	target string
	mu     sync.Mutex
	down   bool
	conns  map[net.Conn]struct{}
}

// NewStoreProxy starts a proxy in front of the object store of QUADER_TEST_S3_ENDPOINT; it stops when the test ends.
func NewStoreProxy(tb testing.TB) *StoreProxy {
	tb.Helper()
	u, err := url.Parse(S3Config(tb).Endpoint)
	if err != nil {
		tb.Fatal(err)
	}
	host, _, err := net.SplitHostPort(u.Host)
	if err != nil {
		tb.Fatal(err)
	}
	ln, err := new(net.ListenConfig).Listen(context.Background(), "tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		tb.Fatal(err)
	}
	p := &StoreProxy{ln: ln, target: u.Host, conns: map[net.Conn]struct{}{}}
	tb.Cleanup(func() { _ = ln.Close(); p.SetDown(true) })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(c)
		}
	}()
	return p
}

// Env is the environment of a replica of the stack that reaches its object store through the proxy, with a circuit breaker that probes
// again after a second, so the store is back for it soon after SetDown(false).
func (p *StoreProxy) Env(tb testing.TB, s *Stack) []string {
	tb.Helper()
	return []string{
		"QUADER_STORAGE_CONNECTIONS=" + ConnectionsJSONAt(tb, tb.TempDir(), s.ObjectPrefix(), "https://"+p.ln.Addr().String()),
		"QUADER_STORAGE_OBJECT_STORE_CIRCUIT_BREAKER_OPEN_DURATION=1s",
	}
}

// SetDown takes the object store away (true) or brings it back.
func (p *StoreProxy) SetDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
	if down {
		for c := range p.conns {
			_ = c.Close()
		}
		clear(p.conns)
	}
}

func (p *StoreProxy) serve(c net.Conn) {
	p.mu.Lock()
	if p.down {
		p.mu.Unlock()
		_ = c.Close()
		return
	}
	up, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(context.Background(), "tcp", p.target)
	if err != nil {
		p.mu.Unlock()
		_ = c.Close()
		return
	}
	p.conns[c], p.conns[up] = struct{}{}, struct{}{}
	p.mu.Unlock()
	go func() { _, _ = io.Copy(up, c); _ = up.Close(); _ = c.Close() }()
	_, _ = io.Copy(c, up)
	_ = c.Close()
	_ = up.Close()
}

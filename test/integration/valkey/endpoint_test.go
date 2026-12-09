//go:build integration

package valkey

import (
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// endpointProxy plays a managed Valkey's primary endpoint at the TCP level: every new connection goes to the node it names
// now, and a connection made before a re-point stays on its node, as a connection does when a provider moves its DNS name
// or a Service its endpoints (the demoted node then answers READONLY). TLS passes through it end to end.
type endpointProxy struct {
	ln     net.Listener
	target atomic.Pointer[string]
	mu     sync.Mutex
	conns  []net.Conn
}

func newEndpointProxy(t *testing.T, target string) *endpointProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &endpointProxy{ln: ln}
	p.point(target)
	t.Cleanup(func() {
		_ = ln.Close()
		p.mu.Lock()
		for _, c := range p.conns {
			_ = c.Close()
		}
		p.mu.Unlock()
	})
	go p.accept()
	return p
}

func (p *endpointProxy) addr() string        { return p.ln.Addr().String() }
func (p *endpointProxy) point(target string) { p.target.Store(&target) }

func (p *endpointProxy) accept() {
	for {
		in, err := p.ln.Accept()
		if err != nil {
			return
		}
		out, err := net.DialTimeout("tcp", *p.target.Load(), 2*time.Second)
		if err != nil {
			_ = in.Close()
			continue
		}
		p.mu.Lock()
		p.conns = append(p.conns, in, out)
		p.mu.Unlock()
		go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
		go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
	}
}

// TestEndpointFailover: in endpoint mode a replica follows a primary endpoint through a failover (R-HA-056, R-ARCH-031,
// Q-HA-540). The endpoint lags behind the failover, as a provider's DNS name does: it still names the demoted node until
// that node is a replica and the client has met it (its writes answer READONLY, its reconnect finds a replica, and Sentinel
// has closed the node's connections, so the Pub/Sub connection's redial lands there too). Then the endpoint is
// re-pointed: the first write lands on the new primary within reconnect.max_backoff + 1 s, the Pub/Sub connection is on
// it, the hooks ran and the counter counts one change. TLS is verified end to end against valkey.tls.server_name, a name
// of the stack's certificate.
func TestEndpointFailover(t *testing.T) {
	v := testenv.ValkeyConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	t.Cleanup(func() { restoreLayout(t, v) })

	proxy := newEndpointProxy(t, sentinelPrimary(ctx, t, v))
	cfg := stackConfig(t, failoverRefresh)
	cfg.Mode, cfg.Address = "endpoint", proxy.addr()
	cfg.TLS.ServerName = "valkey-primary"
	c := newClient(t, cfg)
	waitAvailable(t, c)
	if st := c.Status(); st.Mode != "endpoint" || st.SentinelsConfigured != 0 {
		t.Fatalf("status: mode %q, %d Sentinels configured", st.Mode, st.SentinelsConfigured)
	}

	ch, _ := c.Channel(chanFamily, "endpoint")
	var in inbox
	stop, err := c.Subscribe(ctx, ch, in.handle)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var change atomic.Pointer[cluster.PrimaryChange]
	c.OnPrimaryChange(func(pc cluster.PrimaryChange) { change.Store(&pc) })
	eventually(t, "the subscription", 10*time.Second, func() bool { return c.Status().Subscribed })

	k, _ := c.Key(kvFamily, "endpoint", randHex(4))
	// A replica that writes all along, as a serving one does.
	writing, stopWriting := context.WithCancel(ctx)
	defer stopWriting()
	go func() {
		for writing.Err() == nil {
			_ = c.Set(writing, k, "before")
			time.Sleep(25 * time.Millisecond)
		}
	}()
	oldAddr, newAddr, _ := failover(ctx, t, v)
	oldAdmin := adminAt(t, v, oldAddr)
	eventually(t, "the old primary to be a replica", 30*time.Second, func() bool {
		role, err := oldAdmin.Do(ctx, oldAdmin.B().Role().Build()).ToArray()
		if err != nil || len(role) == 0 {
			return false
		}
		s, _ := role[0].ToString()
		return s == "slave"
	})
	eventually(t, "the client to meet the replica behind the endpoint", 15*time.Second, func() bool {
		st := c.Status()
		return strings.Contains(st.DegradedReason, "the endpoint names a replica")
	})
	stopWriting()
	proxy.point(newAddr)
	repointed := time.Now()
	t.Logf("primary %s -> %s, endpoint re-pointed", oldAddr, newAddr)

	bound := cfg.Reconnect.MaxBackoff + time.Second
	admin := adminAt(t, v, newAddr)
	var landed bool
	var lastErr error
	for time.Since(repointed) < bound+10*time.Second && !landed {
		val := "after-" + randHex(2)
		if lastErr = c.Set(ctx, k, val); lastErr == nil {
			got, err := admin.Do(ctx, admin.B().Get().Key(k.String()).Build()).ToString()
			landed = err == nil && got == val
		}
		if !landed {
			time.Sleep(25 * time.Millisecond)
		}
	}
	took := time.Since(repointed)
	if !landed {
		t.Fatalf("no write reached the new primary %s after %s (last error %v)", newAddr, took, lastErr)
	}
	t.Logf("first write on the new primary %s after the re-point (bound %s)", took.Round(time.Millisecond), bound)
	if took > bound {
		t.Errorf("the client needed %s to reach the new primary, bound is %s", took, bound)
	}

	defer func() {
		if t.Failed() {
			t.Logf("subscribed %v, numsub new %d, log:\n%s", c.Status().Subscribed, numSub(ctx, t, v, newAddr, ch.String()), c.Log.String())
		}
	}()
	// rebind swaps the new client in and closes the old one before primaryMoved runs, so a write can land before the
	// change is announced; the hooks run after the Pub/Sub connection is moved.
	eventually(t, "OnPrimaryChange", 5*time.Second, func() bool { return change.Load() != nil })
	eventually(t, "the Pub/Sub connection on the new primary", 5*time.Second, func() bool {
		return numSub(ctx, t, v, newAddr, ch.String()) == 1
	})
	eventually(t, "a message after the failover", 5*time.Second, func() bool {
		_ = admin.Do(ctx, admin.B().Publish().Channel(ch.String()).Message("after-failover").Build()).Error()
		return in.has("after-failover")
	})
	// Behind the endpoint the address stays the same: the change is the READONLY, not the address.
	if st := c.Status(); st.Primary != proxy.addr() {
		t.Errorf("status primary %q, want the endpoint %q", st.Primary, proxy.addr())
	}
	if got := metric(t, c.Reg, "quader_valkey_primary_changes_total", ""); got != 1 {
		t.Errorf("quader_valkey_primary_changes_total = %v, want 1", got)
	}
	eventually(t, "the client to be available", 10*time.Second, c.Available)
}

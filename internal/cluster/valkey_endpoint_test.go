package cluster

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// endpointNode is a Valkey node behind a primary endpoint: a minimal RESP server whose role a test flips, as a failover
// of a managed Valkey does. A demoted node keeps its connections and answers a write with READONLY; drop closes them, as
// a provider that ends the connections at a role change does.
type endpointNode struct {
	ln      net.Listener
	replica atomic.Bool
	cluster bool

	mu    sync.Mutex
	conns map[net.Conn]bool
	sets  int
	subs  int
}

func newEndpointNode(t *testing.T) *endpointNode {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	n := &endpointNode{ln: ln, conns: map[net.Conn]bool{}}
	t.Cleanup(func() { _ = ln.Close(); n.drop() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			n.mu.Lock()
			n.conns[conn] = true
			n.mu.Unlock()
			go n.serve(conn)
		}
	}()
	return n
}

func (n *endpointNode) addr() string { return n.ln.Addr().String() }

// drop closes every connection the node holds.
func (n *endpointNode) drop() {
	n.mu.Lock()
	defer n.mu.Unlock()
	for c := range n.conns {
		_ = c.Close()
	}
}

func (n *endpointNode) counts() (sets, subs int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sets, n.subs
}

func (n *endpointNode) serve(conn net.Conn) {
	defer func() {
		_ = conn.Close()
		n.mu.Lock()
		delete(n.conns, conn)
		n.mu.Unlock()
	}()
	r := bufio.NewReader(conn)
	for {
		args, err := readCommand(r)
		if err != nil {
			return
		}
		if _, err := io.WriteString(conn, n.reply(args)); err != nil {
			return
		}
	}
}

func (n *endpointNode) reply(args []string) string {
	switch strings.ToUpper(args[0]) {
	case "HELLO":
		role, mode := "master", "standalone"
		if n.replica.Load() {
			role = "replica"
		}
		if n.cluster {
			mode = "cluster"
		}
		return "%5\r\n" + bulk("server") + bulk("valkey") + bulk("version") + bulk("9.1.3") + bulk("proto") + ":3\r\n" +
			bulk("mode") + bulk(mode) + bulk("role") + bulk(role)
	case "PING":
		return "+PONG\r\n"
	case "CLIENT":
		return "+OK\r\n"
	case "ROLE":
		if n.replica.Load() {
			return "*5\r\n" + bulk("slave") + bulk("127.0.0.1") + ":6379\r\n" + bulk("connected") + ":0\r\n"
		}
		return roleMasterReply
	case "SET":
		if n.replica.Load() {
			return "-READONLY You can't write against a read only replica.\r\n"
		}
		n.mu.Lock()
		n.sets++
		n.mu.Unlock()
		return "+OK\r\n"
	case "SUBSCRIBE":
		n.mu.Lock()
		n.subs++
		n.mu.Unlock()
		var out strings.Builder
		for i, ch := range args[1:] {
			out.WriteString(">3\r\n" + bulk("subscribe") + bulk(ch) + ":" + strconv.Itoa(i+1) + "\r\n")
		}
		return out.String()
	}
	return "-ERR unknown command\r\n"
}

// movingName plays the provider's DNS name of the primary endpoint: every dial of endpointName goes to the node it names
// now.
type movingName struct{ to atomic.Pointer[string] }

const endpointName = "endpoint.test:6379"

func (m *movingName) point(n *endpointNode) { addr := n.addr(); m.to.Store(&addr) }

func (m *movingName) dial(dst string) string {
	if dst == endpointName {
		return *m.to.Load()
	}
	return dst
}

var endpointTestChannel = registerChannelFamily("testendpoint:chan", 1)

func withDialTo(fn func(string) string) ValkeyOption { return func(o *valkeyOptions) { o.dialTo = fn } }

func newEndpointValkey(t *testing.T, name *movingName) (*Valkey, *changes, *prometheus.Registry) {
	t.Helper()
	cfg := standaloneCfg(endpointName)
	cfg.Mode = "endpoint"
	reg := prometheus.NewRegistry()
	v, err := NewValkey(t.Context(), cfg, "test-pod", "web", nil, reg, WithKeyspaceID(testKeyspace), withDialTo(name.dial))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Close)
	ch := &changes{}
	v.OnPrimaryChange(ch.add)
	return v, ch, reg
}

type changes struct {
	mu   sync.Mutex
	seen []PrimaryChange
}

func (c *changes) add(pc PrimaryChange) { c.mu.Lock(); c.seen = append(c.seen, pc); c.mu.Unlock() }

func (c *changes) list() []PrimaryChange {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]PrimaryChange(nil), c.seen...)
}

// TestR_HA_056_EndpointModeFollowsTheNodeBehindTheAddress: in endpoint mode the client follows a primary endpoint
// through a failover (Q-HA-540): a READONLY of the demoted node makes it connect to the address again, which now names
// the promoted node; the next write lands there, the Pub/Sub connection subscribes there, the hooks run once and the
// counter counts the change.
func TestR_HA_056_EndpointModeFollowsTheNodeBehindTheAddress(t *testing.T) {
	a, b := newEndpointNode(t), newEndpointNode(t)
	b.replica.Store(true)
	name := &movingName{}
	name.point(a)
	v, ch, reg := newEndpointValkey(t, name)
	eventually(t, "the client on A", 3*time.Second, v.Available)
	if st := v.Status(); st.Primary != a.addr() || st.Mode != "endpoint" {
		t.Fatalf("status: primary %q, mode %q; want %q, endpoint", st.Primary, st.Mode, a.addr())
	}
	sub, err := v.channel(endpointTestChannel, "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.subscribe(t.Context(), sub, func(Message) {}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the subscription on A", 3*time.Second, func() bool { _, s := a.counts(); return s == 1 })

	// The failover: B is promoted, the name moves to it, A is demoted and keeps its connections.
	b.replica.Store(false)
	name.point(b)
	a.replica.Store(true)

	key := mustKey(t, v)
	_ = v.set(t.Context(), key, "1") // READONLY, unless the health probe met it first
	eventually(t, "the primary change to B", 3*time.Second, func() bool { return v.Status().Primary == b.addr() })
	if err := v.set(t.Context(), key, "1"); err != nil {
		t.Fatalf("the write after the change: %v", err)
	}
	if sets, _ := b.counts(); sets == 0 {
		t.Fatal("no write reached B")
	}
	eventually(t, "the subscription on B", 3*time.Second, func() bool { _, s := b.counts(); return s >= 1 })
	// The Pub/Sub connection may subscribe on B before the hooks have run (primaryMoved pokes it first).
	eventually(t, "the hook of the primary change", 3*time.Second, func() bool { return len(ch.list()) > 0 })
	got := ch.list()
	if len(got) != 1 || got[0].Old != a.addr() || got[0].New != b.addr() {
		t.Fatalf("primary changes %v, want one from %s to %s", got, a.addr(), b.addr())
	}
	if n := gaugeValue(t, reg, "quader_valkey_primary_changes_total", ""); n != 1 {
		t.Fatalf("quader_valkey_primary_changes_total = %v, want 1", n)
	}
	eventually(t, "available on B", 3*time.Second, v.Available)
}

// TestR_HA_056_EndpointModeWaitsWhileTheAddressNamesAReplica: a reconnect after READONLY that meets a replica, because
// the provider's DNS still names the demoted node, is a failed attempt with backoff that reports connecting; once the
// name moves, the client is on the new primary (Q-HA-540). A first attempt that meets a replica is no configuration
// error either.
func TestR_HA_056_EndpointModeWaitsWhileTheAddressNamesAReplica(t *testing.T) {
	t.Run("after READONLY", func(t *testing.T) {
		a, b := newEndpointNode(t), newEndpointNode(t)
		name := &movingName{}
		name.point(a)
		v, ch, _ := newEndpointValkey(t, name)
		eventually(t, "the client on A", 3*time.Second, v.Available)

		a.replica.Store(true) // demoted, and the name still points at it
		_ = v.set(t.Context(), mustKey(t, v), "1")
		eventually(t, "connecting", 3*time.Second, func() bool {
			st := v.Status()
			return st.ReasonCode == ReasonConnecting && strings.Contains(st.DegradedReason, "the endpoint names a replica")
		})
		if len(ch.list()) != 0 {
			t.Fatal("a replica counted as a primary change")
		}
		name.point(b)
		eventually(t, "the primary change to B", 3*time.Second, func() bool { return v.Status().Primary == b.addr() })
		eventually(t, "available on B", 3*time.Second, v.Available)
	})
	t.Run("at the first attempt", func(t *testing.T) {
		a := newEndpointNode(t)
		a.replica.Store(true)
		name := &movingName{}
		name.point(a)
		v, _, _ := newEndpointValkey(t, name)
		st := v.Status()
		if st.Available || st.ReasonCode != ReasonConnecting || !strings.Contains(st.DegradedReason, "the endpoint names a replica") {
			t.Fatalf("status %+v", st)
		}
		if err := v.StartupError(); err != nil {
			t.Fatalf("a replica is no configuration error: %v", err)
		}
		a.replica.Store(false)
		eventually(t, "available once A is the primary", 3*time.Second, v.Available)
	})
}

// TestR_HA_056_EndpointModeCountsAReconnectToAnotherAddress: a provider that ends the connections at a failover leaves
// no READONLY; valkey-go redials the name, and a peer address other than before is a primary change (Q-HA-540).
func TestR_HA_056_EndpointModeCountsAReconnectToAnotherAddress(t *testing.T) {
	a, b := newEndpointNode(t), newEndpointNode(t)
	name := &movingName{}
	name.point(a)
	v, ch, _ := newEndpointValkey(t, name)
	eventually(t, "the client on A", 3*time.Second, v.Available)
	name.point(b)
	_ = a.ln.Close()
	a.drop()
	// The status names B before the hooks run (primaryMoved checks the new node's version first), so the test waits for the
	// hook, not for the status.
	eventually(t, "the primary change to B", 5*time.Second, func() bool {
		_ = v.set(t.Context(), mustKey(t, v), "1")
		return len(ch.list()) > 0
	})
	if got := ch.list(); len(got) != 1 || got[0].Old != a.addr() || got[0].New != b.addr() {
		t.Fatalf("primary changes %v, want one from %s to %s", got, a.addr(), b.addr())
	}
	if p := v.Status().Primary; p != b.addr() {
		t.Fatalf("status primary %q, want %q", p, b.addr())
	}
}

// TestR_HA_056_EndpointModeRefusesAValkeyCluster: a node in cluster mode behind the address is a configuration error
// that stops the first readiness (Q-HA-13, Q-HA-540): Quader supports a primary endpoint with cluster mode disabled.
func TestR_HA_056_EndpointModeRefusesAValkeyCluster(t *testing.T) {
	a := newEndpointNode(t)
	a.cluster = true
	name := &movingName{}
	name.point(a)
	v, _, _ := newEndpointValkey(t, name)
	err := v.StartupError()
	if err == nil || !strings.Contains(err.Error(), "cluster mode disabled") {
		t.Fatalf("startup error %v", err)
	}
	if st := v.Status(); st.ReasonCode != ReasonConfigError {
		t.Fatalf("reason %q", st.ReasonCode)
	}
}

func TestNodeRole(t *testing.T) {
	for _, c := range []struct {
		reply map[string]string
		ok    bool
	}{
		{map[string]string{"role": "master", "mode": "standalone"}, true},
		{map[string]string{"role": "primary"}, true},
		{map[string]string{"role": "replica"}, false},
		{map[string]string{}, false},
		{map[string]string{"role": "master", "mode": "cluster"}, false},
	} {
		if err := nodeRole(c.reply); (err == nil) != c.ok {
			t.Errorf("%v: %v", c.reply, err)
		}
	}
}

package cluster

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/guided-traffic/quader/internal/outbound"
)

// The single-address modes (R-HA-056 "Endpoint mode", Q-HA-540). In the modes endpoint and standalone the client
// connects to valkey.address and nothing names the primary to it: in endpoint mode that address is a primary endpoint
// whose DNS name, or whose Service, a managed Valkey or a platform team moves to the promoted replica at a failover;
// standalone is the same code for development. What Sentinel mode learns from the Sentinels, the client learns here from
// the node itself:
//
//   - Every connection attempt reads HELLO's mode and role on the client's first connection: a node that is not the
//     primary is a failed attempt with backoff (the provider's DNS may still name the old node), a node in cluster mode
//     a configuration error. The peer address of that connection is the primary of the status.
//   - A READONLY reply to any call (the health probe's write included, so a quiet replica notices within
//     health_check_interval) starts one rebind: a new valkey-go client to the same address, whose dial resolves the name
//     again, checked like an attempt, swapped in for the old one, which is closed with its Pub/Sub connection. A rebind
//     after READONLY is a primary change whatever the address (behind a Service the address stays): the hooks run and
//     quader_valkey_primary_changes_total counts it.
//   - The Pub/Sub connection checks ROLE before it subscribes: a provider, or Sentinel behind a Service, closes the
//     demoted node's connections, and a redial before the name moved lands on the replica, which would accept the
//     subscription and keep it after the move. Such a connection is closed and the session tries again with backoff.
//   - valkey-go redials a broken connection by the same name. When such a dial lands on another address than the
//     client's first, the monitor starts a rebind too, and the swap counts as a primary change when the new client's
//     address differs. A redial to the same address (a load balancer's) is no change; the broken Pub/Sub connection
//     subscribes again and runs the change-log poll anyway (OnSubscribed).

var (
	// errNotPrimary is an attempt that met a node whose HELLO names another role than the primary.
	errNotPrimary = errors.New("the endpoint names a replica")
	// errClusterMode is an attempt that met a node in cluster mode: a configuration error (Q-HA-13).
	errClusterMode = errors.New("the endpoint is a Valkey Cluster; Quader supports a primary endpoint with cluster mode disabled")
)

// singleAddress reports whether the client connects to valkey.address instead of asking the Sentinels.
func (v *Valkey) singleAddress() bool { return v.cfg.Mode != "sentinel" }

// peerTrack records the remote addresses of the data connections one client dials: the first, which the attempt checked,
// and the last.
type peerTrack struct{ first, last atomic.Pointer[string] }

// wrap records the peer of every connection dial makes.
func (t *peerTrack) wrap(dial dialFunc) dialFunc {
	return func(ctx context.Context, dst string, d *outbound.Dialer, cfg *tls.Config) (net.Conn, error) {
		conn, err := dial(ctx, dst, d, cfg)
		if err == nil {
			addr := conn.RemoteAddr().String()
			t.first.CompareAndSwap(nil, &addr)
			t.last.Store(&addr)
		}
		return conn, err
	}
}

func load(p *atomic.Pointer[string]) string {
	if s := p.Load(); s != nil {
		return *s
	}
	return ""
}

// newClient builds a valkey-go client. In a single-address mode it also returns the record of its peers.
func (v *Valkey) newClient() (valkey.Client, *peerTrack, error) {
	opt := v.clientOption()
	var peers *peerTrack
	if v.singleAddress() {
		peers = &peerTrack{}
		if v.dialTo != nil {
			dial, to := opt.DialCtxFn, v.dialTo
			opt.DialCtxFn = func(ctx context.Context, dst string, d *outbound.Dialer, cfg *tls.Config) (net.Conn, error) {
				return dial(ctx, to(dst), d, cfg)
			}
		}
		opt.DialCtxFn = peers.wrap(opt.DialCtxFn)
	}
	c, err := valkey.NewClient(opt)
	return c, peers, err
}

// boundAddrLocked is the address of the primary c is bound to: in Sentinel mode the address the Sentinels named, in a
// single-address mode the peer of the client's first connection (the configured address if it has none). It is "" when c
// is no longer the client. The caller holds v.mu.
func (v *Valkey) boundAddrLocked(c valkey.Client) string {
	if !v.singleAddress() {
		return primaryAddr(c)
	}
	if v.client != nil && v.client != c {
		return ""
	}
	if v.peers != nil {
		if addr := load(&v.peers.first); addr != "" {
			return addr
		}
	}
	return primaryAddr(c)
}

// boundAddr is boundAddrLocked for a caller that does not hold v.mu.
func (v *Valkey) boundAddr(c valkey.Client) string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.boundAddrLocked(c)
}

// checkNode reads HELLO on c (the version decision of checkVersion) and, in a single-address mode, refuses a node in
// cluster mode and one that is not the primary.
func (v *Valkey) checkNode(c valkey.Client) error {
	reply, err := v.hello(c)
	if err != nil || !v.singleAddress() || v.isUnsupported() {
		return err
	}
	return nodeRole(reply)
}

// nodeRole decides from HELLO's mode and role whether a single-address client may use the node.
func nodeRole(reply map[string]string) error {
	if reply["mode"] == "cluster" {
		return errClusterMode
	}
	switch role := reply["role"]; role {
	case "master", "primary":
		return nil
	case "":
		return fmt.Errorf("%w: HELLO names no role", errNotPrimary)
	default:
		return fmt.Errorf("%w (role %s)", errNotPrimary, role)
	}
}

// checkPeers is the monitor's check of a single-address client: a redial that landed on another address than the
// client's first starts a rebind, which checks the node and counts the change.
func (v *Valkey) checkPeers(c valkey.Client) {
	v.mu.RLock()
	peers := v.peers
	current := v.client == c
	v.mu.RUnlock()
	if !current || peers == nil {
		return
	}
	if last := load(&peers.last); last != "" && last != load(&peers.first) {
		v.startRebind(c, false)
	}
}

// leaveDemoted starts a rebind after c answered READONLY, in a single-address mode: the node behind the address was
// demoted, and valkey-go keeps a connection that still works.
func (v *Valkey) leaveDemoted(c valkey.Client) {
	if v.singleAddress() {
		v.startRebind(c, true)
	}
}

// startRebind starts the rebind of the client c, unless one runs or c is no longer the client. readonly says that a
// READONLY started it, which makes the swap a primary change whatever the address.
func (v *Valkey) startRebind(c valkey.Client, readonly bool) {
	v.mu.Lock()
	if v.closed || v.refused || v.rebinding || v.client != c {
		v.mu.Unlock()
		return
	}
	v.rebinding = true
	v.wg.Add(1)
	v.mu.Unlock()
	if readonly {
		v.log.Warn("valkey answered READONLY: the node behind the address was demoted; connecting to the address again",
			"address", v.cfg.Address)
	} else {
		v.log.Info("valkey reconnected to another address; connecting to the address again", "address", v.cfg.Address)
	}
	go v.rebindLoop(c, readonly)
}

// rebindLoop rebinds the client away from from, with the backoff of reconnect.*, until it has a primary or the client
// closes.
func (v *Valkey) rebindLoop(from valkey.Client, readonly bool) {
	defer v.wg.Done()
	defer func() {
		v.mu.Lock()
		v.rebinding, v.rebindErr = false, ""
		v.mu.Unlock()
		v.reevaluate()
	}()
	backoff := v.cfg.Reconnect.InitialBackoff
	for !v.rebind(from, readonly) {
		select {
		case <-v.ctx.Done():
			return
		case <-time.After(jitter(backoff)):
		}
		backoff = min(backoff*2, v.cfg.Reconnect.MaxBackoff)
	}
}

// rebind makes one try at a client on the primary behind the address and swaps it in for from. It reports whether the
// loop is done: swapped, or nothing left to do.
func (v *Valkey) rebind(from valkey.Client, readonly bool) bool {
	c, peers, err := v.newClient()
	if v.ctx.Err() != nil {
		if c != nil {
			c.Close()
		}
		return true
	}
	if err == nil {
		if err = v.checkNode(c); err != nil {
			c.Close()
		}
	}
	if err != nil {
		v.rebindFailed(err)
		return false
	}
	v.mu.Lock()
	if v.closed || v.client != from {
		v.mu.Unlock()
		c.Close()
		return true
	}
	old := v.primary
	v.client, v.peers = c, peers
	addr := v.boundAddrLocked(c)
	v.primary = addr
	v.rebindErr, v.probeFailed = "", ""
	v.mu.Unlock()
	from.Close()
	if readonly || addr != old {
		v.primaryMoved(c, old, addr)
	} else {
		v.ps.poke()
		v.reevaluate()
	}
	return true
}

// rebindFailed records a failed try of a rebind and logs it once per distinct cause.
func (v *Valkey) rebindFailed(err error) {
	v.m.errors.WithLabelValues(string(kindLabel(classify(err)))).Inc()
	text := shorten(err)
	v.mu.Lock()
	changed := v.rebindErr != text
	v.rebindErr = text
	v.mu.Unlock()
	if changed {
		v.log.Warn("valkey reconnect to the address failed", "address", v.cfg.Address, "error", text)
	}
	v.reevaluate()
}

// subscriberOnPrimary checks, in a single-address mode, that the Pub/Sub connection ded is on the primary (ROLE).
func (v *Valkey) subscriberOnPrimary(ctx context.Context, ded valkey.DedicatedClient) error {
	if !v.singleAddress() {
		return nil
	}
	reply, err := ded.Do(ctx, ded.B().Role().Build()).ToArray()
	if err != nil {
		return fmt.Errorf("ROLE: %w", err)
	}
	if len(reply) == 0 {
		return fmt.Errorf("%w: ROLE answered nothing", errNotPrimary)
	}
	role, err := reply[0].ToString()
	if err != nil {
		return fmt.Errorf("ROLE: %w", err)
	}
	if role != "master" && role != "primary" {
		return fmt.Errorf("%w (role %s)", errNotPrimary, role)
	}
	return nil
}

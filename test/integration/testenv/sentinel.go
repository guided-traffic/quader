package testenv

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The precondition of a forced Sentinel failover of the stack's Valkey, and the bounds of the waits around one, read from what the
// Sentinels report of their own settings. That an old primary comes back as a replica, and that every Sentinel learns of it, is
// Sentinel's work, not Quader's: a test that fails over waits for it before its failover and asserts what its client does.

// SentinelBounds are the waits around a forced failover, derived from the Sentinels' settings (SentinelBoundsOf).
type SentinelBounds struct {
	// Ready bounds WaitFailoverReady. After a failover a Sentinel converts the old primary at its first look (every INFO-PERIOD) that
	// finds it a primary for longer than four PUBLISH-PERIODs, and every other Sentinel sees the replica at its next look; a Sentinel
	// that a stalled host put in TILT acts on nothing for TILT-PERIOD: 2 × INFO-PERIOD + 4 × PUBLISH-PERIOD + TILT-PERIOD.
	Ready time.Duration
	// Failover bounds the wait for the promoted replica after SENTINEL FAILOVER: the Sentinel promotes it or aborts within the
	// failover-timeout of the primary's name, plus one TILT-PERIOD.
	Failover time.Duration
}

// SentinelBoundsOf reads the periods of the first Sentinel (SENTINEL DEBUG) and the failover-timeout of the primary's name
// (SENTINEL MASTER). With the stack's settings (test/integration/conf/sentinel.conf and Sentinel's defaults) Ready is 58 s and Failover
// 45 s.
func SentinelBoundsOf(ctx context.Context, tb testing.TB, v Valkey) SentinelBounds {
	tb.Helper()
	b, err := sentinelBounds(ctx, sentinelAt(tb, v, v.Sentinels[0]), v)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func sentinelBounds(ctx context.Context, s valkey.Client, v Valkey) (SentinelBounds, error) {
	periods, err := s.Do(ctx, s.B().Arbitrary("SENTINEL", "DEBUG").Build()).AsIntMap()
	if err != nil {
		return SentinelBounds{}, fmt.Errorf("SENTINEL DEBUG on %s: %w", v.Sentinels[0], err)
	}
	master, err := s.Do(ctx, s.B().Arbitrary("SENTINEL", "MASTER", v.PrimaryName).Build()).AsStrMap()
	if err != nil {
		return SentinelBounds{}, fmt.Errorf("SENTINEL MASTER %s on %s: %w", v.PrimaryName, v.Sentinels[0], err)
	}
	var timeout int64
	if _, err := fmt.Sscan(master["failover-timeout"], &timeout); err != nil {
		return SentinelBounds{}, fmt.Errorf("SENTINEL MASTER %s: failover-timeout %q: %w", v.PrimaryName, master["failover-timeout"], err)
	}
	values := map[string]int64{"failover-timeout": timeout}
	for _, name := range []string{"INFO-PERIOD", "PUBLISH-PERIOD", "TILT-PERIOD"} {
		values[name] = periods[name]
	}
	for name, n := range values {
		if n <= 0 {
			return SentinelBounds{}, fmt.Errorf("the Sentinel %s reports %s as %d", v.Sentinels[0], name, n)
		}
	}
	ms := func(name string) time.Duration { return time.Duration(values[name]) * time.Millisecond }
	return SentinelBounds{
		Ready:    2*ms("INFO-PERIOD") + 4*ms("PUBLISH-PERIOD") + ms("TILT-PERIOD"),
		Failover: ms("failover-timeout") + ms("TILT-PERIOD"),
	}, nil
}

// WaitFailoverReady waits until a SENTINEL FAILOVER sent to v.Sentinels[0] can complete, and returns the primary. Every Sentinel names
// the same primary; v.Sentinels[0] lists a replica it would promote, one its own last look found a replica (flags and role-reported
// "slave") linked to that primary (master-link-status ok); and no other Sentinel's last look found that replica a primary.
//
// The last condition is the one the Sentinel that fails over cannot see. A Sentinel turns a replica that reports itself a primary back
// into a replica once its reported role has not changed for four PUBLISH-PERIODs. One whose last look still found the replica the
// primary it was before the previous failover sees no change at the promotion and acts at its next look, before the new configuration
// reaches it, and the failover aborts after failover-timeout (run 47547099617, 2026-12-05: +convert-to-slave 0.6 s after the
// promotion). One that saw it as a replica sees the change and waits, and the new configuration reaches it within one PUBLISH-PERIOD.
// within is SentinelBounds.Ready.
func WaitFailoverReady(ctx context.Context, tb testing.TB, v Valkey, within time.Duration) string {
	tb.Helper()
	sentinels := make([]valkey.Client, len(v.Sentinels))
	for i, addr := range v.Sentinels {
		sentinels[i] = sentinelAt(tb, v, addr)
	}
	primary, err := waitFailoverReady(ctx, v, sentinels, within)
	if err != nil {
		tb.Fatal(err)
	}
	return primary
}

func waitFailoverReady(ctx context.Context, v Valkey, sentinels []valkey.Client, within time.Duration) (string, error) {
	deadline := time.Now().Add(within)
	for {
		primary, why := failoverReady(ctx, v, sentinels)
		if why == "" {
			return primary, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("the stack cannot fail over after %s, the bound of Sentinel's own work: %s", within, why)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// failoverReady returns the primary every Sentinel names, or why a failover through the first Sentinel cannot complete yet.
func failoverReady(ctx context.Context, v Valkey, sentinels []valkey.Client) (primary, why string) {
	for i, s := range sentinels {
		addr, err := s.Do(ctx, s.B().SentinelGetMasterAddrByName().Master(v.PrimaryName).Build()).AsStrSlice()
		if err != nil || len(addr) != 2 {
			return "", fmt.Sprintf("Sentinel %s names no primary: %v", v.Sentinels[i], err)
		}
		switch p := net.JoinHostPort(addr[0], addr[1]); {
		case primary == "":
			primary = p
		case p != primary:
			return "", fmt.Sprintf("Sentinel %s names %s, Sentinel %s names %s", v.Sentinels[0], primary, v.Sentinels[i], p)
		}
		replicas, err := s.Do(ctx, s.B().SentinelReplicas().Master(v.PrimaryName).Build()).ToArray()
		if err != nil {
			return "", fmt.Sprintf("SENTINEL REPLICAS on %s: %v", v.Sentinels[i], err)
		}
		promotable, undoes := false, false
		var seen []string
		for _, r := range replicas {
			m, err := r.AsStrMap()
			if err != nil {
				continue
			}
			seen = append(seen, fmt.Sprintf("%s flags=%s role-reported=%s master-link-status=%s", m["name"], m["flags"], m["role-reported"], m["master-link-status"]))
			undoes = undoes || m["role-reported"] != "slave"
			promotable = promotable || m["flags"] == "slave" && m["role-reported"] == "slave" && m["master-link-status"] == "ok" &&
				net.JoinHostPort(m["master-host"], m["master-port"]) == primary
		}
		switch {
		case i == 0 && !promotable:
			return "", fmt.Sprintf("Sentinel %s lists no replica of %s it would promote: [%s]", v.Sentinels[i], primary, strings.Join(seen, "; "))
		case i > 0 && undoes:
			return "", fmt.Sprintf("Sentinel %s last found a replica of %s a primary and would undo its promotion: [%s]", v.Sentinels[i], primary, strings.Join(seen, "; "))
		}
	}
	return primary, ""
}

// KeepValkeyLayout registers a cleanup of tb that returns the stack's Valkey to its initial layout (RestoreValkeyLayout) when tb
// ends, also when it failed, timed out in a wait or panicked, and fails tb when it cannot. A test that forces a failover calls it:
// the cleanup runs before the run that holds the instance's lock ends, so the next run on the instance finds the first data node the
// primary. A run killed outside the test binary's control (go test's -timeout, a signal) runs no cleanup; test/integration/locked.sh
// recreates an instance whose roles a failover left swapped before the next run uses it.
func KeepValkeyLayout(tb testing.TB) {
	tb.Helper()
	tb.Cleanup(func() {
		// a guard: the restore's waits have bounds of their own, read from the Sentinels' settings
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := RestoreValkeyLayout(ctx); err != nil {
			tb.Errorf("the stack's Valkey is left with its roles swapped, and locked.sh recreates the instance before its next run: %v", err)
		}
	})
}

// RestoreValkeyLayout returns the stack's Valkey to its initial layout, the first data node the primary, when tests left it
// elsewhere: one failover through the first Sentinel, after WaitFailoverReady's precondition, within SentinelBounds. Before the
// failover and after it, a data node that still reports itself a primary although the Sentinels name another is made a replica of
// the one they name (repoint), the step a Sentinel takes itself 8 to 18 s later. It returns once the layout is whole again
// (valkeyLayout): every Sentinel names the first data node, which reports itself the primary, and the second reports itself its
// replica with a connected link. The layout matters beyond the test: the stack's health check holds the
// second node to be a replica (test/integration/compose.yaml), and test/integration/locked.sh recreates an instance whose roles are
// swapped. Without the stack's Valkey in the environment there is nothing to do.
func RestoreValkeyLayout(ctx context.Context) error {
	v, ok := valkeyFromEnv()
	if !ok {
		return nil
	}
	var closers []func()
	defer func() {
		for _, c := range closers {
			c()
		}
	}()
	dial := func(addr, user, pass string) (valkey.Client, error) {
		c, err := dialNode(v, addr, user, pass)
		if err == nil {
			closers = append(closers, c.Close)
		}
		return c, err
	}
	sentinels := make([]valkey.Client, len(v.Sentinels))
	for i, addr := range v.Sentinels {
		c, err := dial(addr, "", v.SentinelPassword)
		if err != nil {
			return err
		}
		sentinels[i] = c
	}
	nodes := make([]valkey.Client, len(v.Nodes))
	for i, addr := range v.Nodes {
		c, err := dial(addr, v.AdminUsername, v.AdminPassword)
		if err != nil {
			return err
		}
		nodes[i] = c
	}
	bounds, err := sentinelBounds(ctx, sentinels[0], v)
	if err != nil {
		return err
	}
	if why := valkeyLayout(ctx, v, sentinels, nodes); why == "" {
		return nil
	}
	s := sentinels[0]
	primaryOf := func() (string, error) {
		addr, err := s.Do(ctx, s.B().SentinelGetMasterAddrByName().Master(v.PrimaryName).Build()).AsStrSlice()
		if err != nil {
			return "", fmt.Errorf("the Sentinel %s names no primary: %w", v.Sentinels[0], err)
		}
		if len(addr) != 2 {
			return "", fmt.Errorf("the Sentinel %s names no primary: %q", v.Sentinels[0], addr)
		}
		return net.JoinHostPort(addr[0], addr[1]), nil
	}
	cur, err := primaryOf()
	if err != nil {
		return err
	}
	if cur != v.Nodes[0] {
		// The failover back needs the first node to be a replica in every Sentinel's view (WaitFailoverReady); repoint spares the
		// wait for a Sentinel to make it one, and the Sentinels' next looks, within an INFO-PERIOD, find it so.
		if err := repoint(ctx, v, nodes, cur); err != nil {
			return err
		}
		old, err := waitFailoverReady(ctx, v, sentinels, bounds.Ready)
		if err != nil {
			return err
		}
		if err := s.Do(ctx, s.B().SentinelFailover().Master(v.PrimaryName).Build()).Error(); err != nil {
			return fmt.Errorf("SENTINEL FAILOVER: %w", err)
		}
		for deadline := time.Now().Add(bounds.Failover); ; time.Sleep(250 * time.Millisecond) {
			if cur, err = primaryOf(); err == nil && cur != old {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("the primary is still %s %s after the failover back to %s", old, bounds.Failover, v.Nodes[0])
			}
		}
		if cur != v.Nodes[0] {
			return fmt.Errorf("the failover from %s made %s the primary, not the first data node %s", old, cur, v.Nodes[0])
		}
	}
	// The Sentinels name the first node, and the old primary is made its replica: the layout is whole once it has synchronised and
	// the other Sentinels have learnt the new configuration, within a PUBLISH-PERIOD. Their own view of the replica is what the next
	// failover's precondition (WaitFailoverReady) waits for. Ready bounds the wait.
	if err := repoint(ctx, v, nodes, v.Nodes[0]); err != nil {
		return err
	}
	var why string
	for deadline := time.Now().Add(bounds.Ready); ; time.Sleep(250 * time.Millisecond) {
		if why = valkeyLayout(ctx, v, sentinels, nodes); why == "" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the layout is not whole %s after the first data node %s became the primary: %s", bounds.Ready, v.Nodes[0], why)
		}
	}
}

// repoint makes every data node but primary that reports itself a primary a replica of primary: what a Sentinel does with an old
// primary at its first look that finds it a primary for four PUBLISH-PERIODs once the Sentinels name another one, 8 to 18 s after a
// failover with the stack's settings. A Sentinel that looks later finds a replica of the primary it names and leaves it. The Sentinels
// name primary when it is called.
func repoint(ctx context.Context, v Valkey, nodes []valkey.Client, primary string) error {
	host, port, err := net.SplitHostPort(primary)
	if err != nil {
		return fmt.Errorf("the primary %q: %w", primary, err)
	}
	for i, n := range nodes {
		if v.Nodes[i] == primary {
			continue
		}
		role, err := n.Do(ctx, n.B().Role().Build()).ToArray()
		if err != nil || len(role) == 0 {
			return fmt.Errorf("the node %s answers no ROLE: %w", v.Nodes[i], err)
		}
		if kind, _ := role[0].ToString(); kind != "master" {
			continue
		}
		if err := n.Do(ctx, n.B().Arbitrary("REPLICAOF").Args(host, port).Build()).Error(); err != nil {
			return fmt.Errorf("REPLICAOF %s on the node %s: %w", primary, v.Nodes[i], err)
		}
	}
	return nil
}

// valkeyLayout returns why the stack's Valkey is not in its initial layout, or "" when it is: every Sentinel names the first data
// node the primary, the first node's ROLE is master, and every other node's ROLE is slave of the first with the link connected.
func valkeyLayout(ctx context.Context, v Valkey, sentinels, nodes []valkey.Client) string {
	for i, s := range sentinels {
		addr, err := s.Do(ctx, s.B().SentinelGetMasterAddrByName().Master(v.PrimaryName).Build()).AsStrSlice()
		if err != nil || len(addr) != 2 {
			return fmt.Sprintf("Sentinel %s names no primary: %v", v.Sentinels[i], err)
		}
		if p := net.JoinHostPort(addr[0], addr[1]); p != v.Nodes[0] {
			return fmt.Sprintf("Sentinel %s names %s the primary", v.Sentinels[i], p)
		}
	}
	for i, n := range nodes {
		role, err := n.Do(ctx, n.B().Role().Build()).ToArray()
		if err != nil || len(role) == 0 {
			return fmt.Sprintf("the node %s answers no ROLE: %v", v.Nodes[i], err)
		}
		kind, _ := role[0].ToString()
		switch {
		case i == 0 && kind != "master":
			return fmt.Sprintf("the first node %s is a %s", v.Nodes[i], kind)
		case i == 0:
		case kind != "slave" || len(role) < 4:
			return fmt.Sprintf("the node %s is a %s, not a replica", v.Nodes[i], kind)
		default:
			host, _ := role[1].ToString()
			port, _ := role[2].AsInt64()
			state, _ := role[3].ToString()
			if p := net.JoinHostPort(host, fmt.Sprint(port)); p != v.Nodes[0] || state != "connected" {
				return fmt.Sprintf("the node %s replicates %s, link %s", v.Nodes[i], p, state)
			}
		}
	}
	return ""
}

// valkeyFromEnv is what RestoreValkeyLayout needs of ValkeyConfig, without a test to fail: false when the stack's Valkey is not in the
// environment.
func valkeyFromEnv() (Valkey, bool) {
	v := Valkey{
		Sentinels:        split(os.Getenv("QUADER_TEST_VALKEY_SENTINELS")),
		Nodes:            split(os.Getenv("QUADER_TEST_VALKEY_NODES")),
		PrimaryName:      os.Getenv("QUADER_TEST_VALKEY_PRIMARY_NAME"),
		SentinelPassword: os.Getenv("QUADER_TEST_VALKEY_SENTINEL_PASSWORD"),
		AdminUsername:    os.Getenv("QUADER_TEST_VALKEY_ADMIN_USERNAME"),
		AdminPassword:    os.Getenv("QUADER_TEST_VALKEY_ADMIN_PASSWORD"),
		CAFile:           os.Getenv("QUADER_TEST_VALKEY_CA_FILE"),
	}
	return v, len(v.Sentinels) > 0 && len(v.Nodes) > 0 && v.PrimaryName != "" && v.CAFile != "" && v.AdminUsername != ""
}

// sentinelAt is a client of one Sentinel of the stack, over TLS with the stack's CA, closed when the test ends.
func sentinelAt(tb testing.TB, v Valkey, addr string) valkey.Client {
	tb.Helper()
	c, err := dialSentinel(v, addr)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(c.Close)
	return c
}

func dialSentinel(v Valkey, addr string) (valkey.Client, error) {
	return dialNode(v, addr, "", v.SentinelPassword)
}

// dialNode is a client of one Sentinel or data node of the stack, over TLS with the stack's CA, as user (empty: the default user).
func dialNode(v Valkey, addr, user, pass string) (valkey.Client, error) {
	pem, err := os.ReadFile(v.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read CA %s: %w", v.CAFile, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("no certificate in " + v.CAFile)
	}
	c, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{addr}, Username: user, Password: pass, TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DisableCache: true, ForceSingleClient: true,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", addr, err)
	}
	return c, nil
}

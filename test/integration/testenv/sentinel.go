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

// RestoreValkeyLayout returns the stack's Valkey to its initial layout, the first data node the primary, when a suite's tests left
// it elsewhere: one failover through the first Sentinel, after WaitFailoverReady's precondition, within SentinelBounds. A test that
// fails over need not fail back, which costs a second failover; the suite's TestMain calls this after m.Run instead. The layout matters
// beyond the suite: the stack's health check holds the second node to be a replica (test/integration/compose.yaml), and
// test/integration/locked.sh skips an instance that fails it. Without the stack's Valkey in the environment there is nothing to do.
func RestoreValkeyLayout(ctx context.Context) error {
	v, ok := valkeyFromEnv()
	if !ok {
		return nil
	}
	sentinels := make([]valkey.Client, len(v.Sentinels))
	for i, addr := range v.Sentinels {
		c, err := dialSentinel(v, addr)
		if err != nil {
			return err
		}
		defer c.Close()
		sentinels[i] = c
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
	if cur, err := primaryOf(); err != nil || cur == v.Nodes[0] {
		return err
	}
	bounds, err := sentinelBounds(ctx, s, v)
	if err != nil {
		return err
	}
	old, err := waitFailoverReady(ctx, v, sentinels, bounds.Ready)
	if err != nil {
		return err
	}
	if err := s.Do(ctx, s.B().SentinelFailover().Master(v.PrimaryName).Build()).Error(); err != nil {
		return fmt.Errorf("SENTINEL FAILOVER: %w", err)
	}
	for deadline := time.Now().Add(bounds.Failover); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		if cur, err := primaryOf(); err == nil && cur != old {
			if cur != v.Nodes[0] {
				return fmt.Errorf("the failover from %s made %s the primary, not the first data node %s", old, cur, v.Nodes[0])
			}
			return nil
		}
	}
	return fmt.Errorf("the primary is still %s %s after the failover back to %s", old, bounds.Failover, v.Nodes[0])
}

// valkeyFromEnv is what RestoreValkeyLayout needs of ValkeyConfig, without a test to fail: false when the stack's Valkey is not in the
// environment.
func valkeyFromEnv() (Valkey, bool) {
	v := Valkey{
		Sentinels:        split(os.Getenv("QUADER_TEST_VALKEY_SENTINELS")),
		Nodes:            split(os.Getenv("QUADER_TEST_VALKEY_NODES")),
		PrimaryName:      os.Getenv("QUADER_TEST_VALKEY_PRIMARY_NAME"),
		SentinelPassword: os.Getenv("QUADER_TEST_VALKEY_SENTINEL_PASSWORD"),
		CAFile:           os.Getenv("QUADER_TEST_VALKEY_CA_FILE"),
	}
	return v, len(v.Sentinels) > 0 && len(v.Nodes) > 0 && v.PrimaryName != "" && v.CAFile != ""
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
	pem, err := os.ReadFile(v.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read CA %s: %w", v.CAFile, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("no certificate in " + v.CAFile)
	}
	c, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{addr}, Password: v.SentinelPassword, TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DisableCache: true, ForceSingleClient: true,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to Sentinel %s: %w", addr, err)
	}
	return c, nil
}

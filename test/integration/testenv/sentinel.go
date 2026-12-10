package testenv

import (
	"context"
	"crypto/tls"
	"crypto/x509"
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
	s := sentinelAt(tb, v, v.Sentinels[0])
	periods, err := s.Do(ctx, s.B().Arbitrary("SENTINEL", "DEBUG").Build()).AsIntMap()
	if err != nil {
		tb.Fatalf("SENTINEL DEBUG on %s: %v", v.Sentinels[0], err)
	}
	master, err := s.Do(ctx, s.B().Arbitrary("SENTINEL", "MASTER", v.PrimaryName).Build()).AsStrMap()
	if err != nil {
		tb.Fatalf("SENTINEL MASTER %s on %s: %v", v.PrimaryName, v.Sentinels[0], err)
	}
	ms := func(name string, n int64) time.Duration {
		if n <= 0 {
			tb.Fatalf("Sentinel %s reports %s as %d", v.Sentinels[0], name, n)
		}
		return time.Duration(n) * time.Millisecond
	}
	var timeout int64
	if _, err := fmt.Sscan(master["failover-timeout"], &timeout); err != nil {
		tb.Fatalf("SENTINEL MASTER %s: failover-timeout %q: %v", v.PrimaryName, master["failover-timeout"], err)
	}
	info, publish, tilt := ms("INFO-PERIOD", periods["INFO-PERIOD"]), ms("PUBLISH-PERIOD", periods["PUBLISH-PERIOD"]), ms("TILT-PERIOD", periods["TILT-PERIOD"])
	return SentinelBounds{Ready: 2*info + 4*publish + tilt, Failover: ms("failover-timeout", timeout) + tilt}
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
	deadline := time.Now().Add(within)
	for {
		primary, why := failoverReady(ctx, v, sentinels)
		if why == "" {
			return primary
		}
		if time.Now().After(deadline) {
			tb.Fatalf("the stack cannot fail over after %s, the bound of Sentinel's own work: %s", within, why)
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

// sentinelAt is a client of one Sentinel of the stack, over TLS with the stack's CA.
func sentinelAt(tb testing.TB, v Valkey, addr string) valkey.Client {
	tb.Helper()
	pem, err := os.ReadFile(v.CAFile)
	if err != nil {
		tb.Fatalf("read CA %s: %v", v.CAFile, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		tb.Fatalf("no certificate in %s", v.CAFile)
	}
	c, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{addr}, Password: v.SentinelPassword, TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DisableCache: true, ForceSingleClient: true,
	})
	if err != nil {
		tb.Fatalf("connect to Sentinel %s: %v", addr, err)
	}
	tb.Cleanup(c.Close)
	return c
}

package kv

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/valkey-io/valkey-go"
)

// heldClient is a client whose commands wait until release is closed, whatever their context says: what valkey-go does to a
// command that waits for the connection attempt another caller started (Q-HA-569).
type heldClient struct {
	valkey.Client
	release chan struct{}
}

func (h heldClient) Do(ctx context.Context, cmd valkey.Completed) valkey.ValkeyResult {
	<-h.release
	return h.Client.Do(ctx, cmd)
}

// TestR_HA_057_ACallEndsAtTheCommandTimeoutWhileTheClientHoldsItsCommand: a call returns at valkey.command_timeout with the
// deadline's error, counts as a timeout for the breaker, and leaves the held command to the client (Q-HA-569).
func TestR_HA_057_ACallEndsAtTheCommandTimeoutWhileTheClientHoldsItsCommand(t *testing.T) {
	srv := standaloneServer(t, "valkey", "9.1.3")
	real, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{srv.addr()}, ForceSingleClient: true, DisableCache: true, DisableRetry: true,
		Dialer: net.Dialer{Timeout: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(real.Close)
	release := make(chan struct{})
	// A regression holds the call until here: it then fails on the time it took instead of hanging the package.
	stop := time.AfterFunc(10*time.Second, func() { close(release) })
	t.Cleanup(func() {
		if stop.Stop() {
			close(release)
		}
	})

	reg := prometheus.NewRegistry()
	m, err := newValkeyMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	cfg := standaloneCfg(srv.addr())
	v := &Valkey{cfg: cfg, m: m, client: heldClient{Client: real, release: release}}
	v.br = newBreaker(cfg.CircuitBreaker.FailureThreshold, cfg.CircuitBreaker.OpenDuration, nil, nil)
	ks := testKeyspace
	v.keyspace.Store(&ks)

	start := time.Now()
	_, _, err = v.get(t.Context(), mustKey(t, v))
	took := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("get = %v, want the deadline's error", err)
	}
	// The command timeout is 300 ms; the second above it is the scheduling of a loaded host, far below the 10 s of a regression.
	if took > cfg.CommandTimeout+time.Second {
		t.Fatalf("get returned after %s, command_timeout %s", took, cfg.CommandTimeout)
	}
	if got := gaugeValue(t, reg, "quader_valkey_errors_total", "timeout"); got != 1 {
		t.Fatalf("quader_valkey_errors_total{kind=timeout} = %v, want 1", got)
	}
	v.br.mu.Lock()
	failures := v.br.failures
	v.br.mu.Unlock()
	if failures != 1 {
		t.Fatalf("the breaker counted %d failures, want 1", failures)
	}
}

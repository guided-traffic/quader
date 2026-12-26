//go:build integration

package valkey

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestBreaker(t *testing.T) {
	t.Run("R-HA-057 repeated timeouts open the circuit, the client reports degraded, then it closes", func(t *testing.T) {
		v := testenv.ValkeyConfig(t)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		c := newClient(t, stackConfig(t, 2*time.Second))
		waitAvailable(t, c)
		admin := adminAt(t, v, c.Status().Primary)
		k, _ := c.Key(kvFamily, "breaker")

		// CLIENT PAUSE WRITE holds every write: the SETs run into command_timeout
		if err := admin.Do(ctx, admin.B().Arbitrary("CLIENT", "PAUSE", "3500", "WRITE").Build()).Error(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = admin.Do(context.Background(), admin.B().Arbitrary("CLIENT", "UNPAUSE").Build()).Error() })
		// the health probe runs into the pause as well, so the circuit may open
		// before the fifth Set of this loop
		for i := 0; i < 10 && !c.Status().CircuitOpen; i++ {
			if err := c.Set(ctx, k, "x"); err == nil {
				t.Fatalf("Set %d during the pause succeeded", i)
			}
		}
		if c.Available() || !c.Status().CircuitOpen {
			t.Fatalf("status after 5 timeouts = %+v", c.Status())
		}
		if got := metric(t, c.Reg, "quader_valkey_circuit_open", ""); got != 1 {
			t.Fatalf("quader_valkey_circuit_open = %v", got)
		}
		if got := metric(t, c.Reg, "quader_valkey_errors_total", "timeout"); got < 5 {
			t.Fatalf("errors_total{timeout} = %v", got)
		}
		start := time.Now()
		if err := c.Set(ctx, k, "x"); !errors.Is(err, kv.ErrUnavailable) || time.Since(start) > 50*time.Millisecond {
			t.Fatalf("Set with the circuit open = %v after %s, want ErrUnavailable at once", err, time.Since(start))
		}

		// the pause ends; open_duration (2 s) and the next probe close the circuit
		eventually(t, "recovery", 15*time.Second, c.Available)
		if got := metric(t, c.Reg, "quader_valkey_circuit_open", ""); got != 0 {
			t.Fatalf("quader_valkey_circuit_open = %v after recovery", got)
		}
		if err := c.Set(ctx, k, "back"); err != nil {
			t.Fatalf("Set after recovery: %v", err)
		}
	})
}

// TestR_HA_057_SlowValkeyBoundsEachRequest holds, on the client wrapper alone, the latency bound that ha_faults_test.go's slow-Valkey
// case measures through k6 on the kind cluster: the primary holds every command for 1.5 s at a time with 300 ms open between two
// pauses (deploy/dev/valkey-slow.sh's pattern, kept below the stack's down-after-milliseconds), while 32 callers each run requests of
// three commands one after the other. No command waits past valkey.command_timeout, and a request of three waits at most twice it:
// once the circuit is open the commands fail at once, and the probe that closes it in a gap lets through only what the next pause
// holds once. A command is held to its bound by the time the process ran while it waited (testenv.Stalls): a runner that stands still
// ends the client's timer late and wakes its caller late, which no code of the client can shorten (Q-HA-12860); the longest wall-clock
// time is logged. A p99 past the kind leg's bound with this one green is the leg's CPU, not the client.
func TestR_HA_057_SlowValkeyBoundsEachRequest(t *testing.T) {
	v := testenv.ValkeyConfig(t)
	cfg := stackConfig(t, 2*time.Second)
	c := newClient(t, cfg)
	waitAvailable(t, c)
	admin := adminAt(t, v, c.Status().Primary)
	t.Cleanup(func() { _ = admin.Do(context.Background(), admin.B().Arbitrary("CLIENT", "UNPAUSE").Build()).Error() })
	k, _ := c.Key(kvFamily, "slow", randHex(4))

	const pause, gap, rounds, callers = 1500 * time.Millisecond, 300 * time.Millisecond, 4, 32
	slack := 150 * time.Millisecond // scheduling of 32 goroutines on a loaded machine that runs the process
	stop := make(chan struct{})
	pauses := make(chan error, 1)
	go func() {
		defer close(stop)
		for range rounds {
			if err := admin.Do(context.Background(), admin.B().Arbitrary("CLIENT", "PAUSE", fmt.Sprint(pause.Milliseconds()), "ALL").Build()).Error(); err != nil {
				pauses <- err
				return
			}
			time.Sleep(pause + gap)
		}
		pauses <- nil
	}()

	type command struct{ from, to time.Time }
	var mu sync.Mutex
	var requests []time.Duration
	var waited []command // the commands that took command_timeout or longer by the clock
	stalls := testenv.WatchStalls()
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := context.Background()
			for {
				select {
				case <-stop:
					return
				default:
				}
				start := time.Now()
				for i := range 3 {
					s := time.Now()
					if i == 1 {
						_ = c.Set(ctx, k, "x")
					} else {
						_, _, _ = c.Get(ctx, k)
					}
					if e := time.Now(); e.Sub(s) >= cfg.CommandTimeout {
						mu.Lock()
						waited = append(waited, command{s, e})
						mu.Unlock()
					}
				}
				d := time.Since(start)
				mu.Lock()
				requests = append(requests, d)
				mu.Unlock()
				time.Sleep(20 * time.Millisecond)
			}
		}()
	}
	wg.Wait()
	stalls.Stop()
	if err := <-pauses; err != nil {
		t.Fatalf("CLIENT PAUSE: %v", err)
	}
	if metric(t, c.Reg, "quader_valkey_errors_total", "timeout") == 0 {
		t.Fatal("no command ran into a pause: the test held nothing")
	}
	p99 := testenv.Percentile(requests, 0.99)
	var longest, ran time.Duration
	for _, w := range waited {
		longest, ran = max(longest, w.to.Sub(w.from)), max(ran, stalls.Ran(w.from, w.to))
	}
	t.Logf("%d requests of three commands: p50 %s, p99 %s, max %s; longest command %s by the clock, %s of the process's time (command_timeout %s); longest stall of the process %s",
		len(requests), testenv.Percentile(requests, 0.5), p99, testenv.Percentile(requests, 1), longest, ran, cfg.CommandTimeout, stalls.Longest())
	if ran > cfg.CommandTimeout+slack {
		t.Errorf("a command waited %s while the process ran, past command_timeout %s", ran, cfg.CommandTimeout)
	}
	if p99 > 2*cfg.CommandTimeout+slack {
		t.Errorf("the p99 of a request of three commands is %s, past twice command_timeout (%s)", p99, 2*cfg.CommandTimeout)
	}
}

//go:build integration

package valkey

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const failoverRefresh = 2 * time.Second

// subscribeDenied creates, on every Sentinel, an ACL user that may ask for the
// primary but may not SUBSCRIBE, so the client never hears +switch-master and
// only the periodic refresh can move it. The user is removed when the test ends.
func subscribeDenied(t *testing.T, v testenv.Valkey) (userFile, passFile string) {
	t.Helper()
	ctx := context.Background()
	for _, s := range v.Sentinels {
		c := sentinelAdmin(t, v, s)
		err := c.Do(ctx, c.B().Arbitrary("ACL", "SETUSER", "nosub", "on", ">nosub-pw", "resetchannels",
			"+sentinel|get-master-addr-by-name", "+sentinel|sentinels", "+sentinel|replicas", "+ping", "+hello", "+client").Build()).Error()
		if err != nil {
			t.Fatalf("ACL SETUSER on Sentinel %s: %v", s, err)
		}
	}
	t.Cleanup(func() {
		for _, s := range v.Sentinels {
			c := sentinelAdmin(t, v, s)
			_ = c.Do(ctx, c.B().Arbitrary("ACL", "DELUSER", "nosub").Build()).Error()
		}
	})
	// the premise of the test, not an assumption: this user cannot subscribe
	nosub := direct(t, v.Sentinels[0], "nosub", "nosub-pw", stackTLS(t, v))
	if err := nosub.Do(ctx, nosub.B().Subscribe().Channel("+switch-master").Build()).Error(); err == nil || !strings.Contains(err.Error(), "NOPERM") {
		t.Fatalf("SUBSCRIBE as the restricted Sentinel user = %v, want NOPERM", err)
	}
	return writeFile(t, "sentinel-username", "nosub\n"), writeFile(t, "sentinel-password", "nosub-pw\n")
}

// sentinelSubscriptions sums the channels this client has subscribed to on the Sentinels.
func sentinelSubscriptions(ctx context.Context, t *testing.T, v testenv.Valkey, c *client) (subscribed int) {
	t.Helper()
	for _, s := range v.Sentinels {
		for _, m := range named(clientList(ctx, t, sentinelAdmin(t, v, s)), c.Instance) {
			if m["name"] == "quader:"+c.Instance+":sentinel" && m["sub"] != "0" && m["sub"] != "" {
				subscribed++
			}
		}
	}
	return subscribed
}

// TestFailover holds R-ARCH-031's bound for a client that hears +switch-master and for one whose Sentinel user may not subscribe,
// so that only its poll moves it. The two clients watch the same two failovers, there and back, each from the Sentinels'
// announcement on: before a failover the stack waits until every Sentinel has seen the one before (testenv.WaitFailoverReady, about
// 20 s), and two failovers of each client's own took 67 s, 40 of them that wait.
func TestFailover(t *testing.T) {
	v := testenv.ValkeyConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	watchers := []*failoverWatcher{watchFailovers(ctx, t, v, false), watchFailovers(ctx, t, v, true)}

	oldAddr, newAddr, announced := failover(ctx, t, v)
	t.Logf("primary %s -> %s", oldAddr, newAddr)
	t.Run("R-ARCH-031 the client moves to the new primary within refresh_interval + 1 s", func(t *testing.T) {
		for _, w := range watchers {
			t.Run(w.name, func(t *testing.T) {
				t.Parallel()
				w.movesTo(ctx, t, v, oldAddr, newAddr, announced)
			})
		}
	})

	// and back: the client follows a second change, to the primary it started on
	_, back, _ := failover(ctx, t, v)
	if back != oldAddr {
		t.Fatalf("the failover back made %s the primary, want %s", back, oldAddr)
	}
	t.Run("R-ARCH-031 the client follows the change back to the primary it started on", func(t *testing.T) {
		for _, w := range watchers {
			t.Run(w.name, func(t *testing.T) {
				t.Parallel()
				eventually(t, "the client to follow the change back", 15*time.Second, func() bool { return w.c.Status().Primary == back })
				if err := w.c.Set(ctx, w.k, "back"); err != nil {
					t.Fatalf("Set after the change back: %v", err)
				}
			})
		}
	})
}

// failoverWatcher is a client of TestFailover, subscribed and available before the first failover, with what it heard since.
type failoverWatcher struct {
	name         string
	c            *client
	ch           kv.Channel
	k            kv.Key
	in           inbox
	resubscribed atomic.Bool
	change       atomic.Pointer[kv.PrimaryChange]
}

// watchFailovers is a client with valkey.sentinel.refresh_interval failoverRefresh; blocked: its Sentinel user may not subscribe,
// so it never hears +switch-master.
func watchFailovers(ctx context.Context, t *testing.T, v testenv.Valkey, blocked bool) *failoverWatcher {
	t.Helper()
	w := &failoverWatcher{name: "hearing +switch-master"}
	cfg := stackConfig(t, failoverRefresh)
	if blocked {
		w.name = "without +switch-master (the poll is the bound)"
		cfg.Sentinel.UsernameFile, cfg.Sentinel.PasswordFile = subscribeDenied(t, v)
	}
	w.c = newClient(t, cfg)
	waitAvailable(t, w.c)
	if got := sentinelSubscriptions(ctx, t, v, w.c); blocked && got != 0 {
		t.Fatalf("%d Sentinel subscriptions although SUBSCRIBE is denied", got)
	} else if !blocked && got == 0 {
		t.Fatal("no Sentinel subscription: the early trigger is not in place in the unblocked run")
	}
	w.ch, _ = w.c.Channel(chanFamily, "failover")
	stop, err := w.c.Subscribe(ctx, w.ch, w.in.handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	w.c.OnSubscribed(func(reconnect bool) {
		if reconnect {
			w.resubscribed.Store(true)
		}
	})
	w.c.OnPrimaryChange(func(pc kv.PrimaryChange) { w.change.Store(&pc) })
	eventually(t, "the subscription", 10*time.Second, func() bool { return w.c.Status().Subscribed })
	w.k, _ = w.c.Key(kvFamily, "failover", randHex(4))
	return w
}

// movesTo holds that the client reached the new primary, its writes and its subscription, within the bound from the Sentinels'
// announcement.
func (w *failoverWatcher) movesTo(ctx context.Context, t *testing.T, v testenv.Valkey, oldAddr, newAddr string, announced time.Time) {
	c := w.c
	bound := failoverRefresh + time.Second

	// Writes from the announcement on, until one is on the new primary. A
	// write that succeeds earlier went to the old primary, which stays
	// writable until the Sentinels have reconfigured it.
	admin := adminAt(t, v, newAddr)
	var landed bool
	var lastErr error
	for i := 0; time.Since(announced) < bound+5*time.Second && !landed; i++ {
		val := "after-" + randHex(2)
		if lastErr = c.Set(ctx, w.k, val); lastErr == nil {
			got, err := admin.Do(ctx, admin.B().Get().Key(w.k.String()).Build()).ToString()
			landed = err == nil && got == val
		}
		if !landed {
			time.Sleep(25 * time.Millisecond)
		}
	}
	took := time.Since(announced)
	if !landed {
		t.Fatalf("no write reached the new primary %s after %s (last error %v)", newAddr, took, lastErr)
	}
	t.Logf("first write on the new primary %s after the Sentinels announced it (bound %s)", took.Round(time.Millisecond), bound)
	if took > bound {
		t.Errorf("the client needed %s to reach the new primary, bound is %s", took, bound)
	}
	eventually(t, "the status to name the new primary", 2*time.Second, func() bool { return c.Status().Primary == newAddr })

	// Pub/Sub: the subscription is on the new primary within the same bound
	eventually(t, "the Pub/Sub connection on the new primary", bound-took+time.Second, func() bool {
		return numSub(ctx, t, v, newAddr, w.ch.String()) == 1
	})
	if took := time.Since(announced); took > bound+time.Second {
		t.Errorf("the subscription moved after %s, bound is %s", took, bound)
	}
	named := named(clientList(ctx, t, admin), c.Instance)
	var pubsubConns int
	for _, m := range named {
		if m["name"] == "quader:"+c.Instance+":pubsub" {
			pubsubConns++
		}
	}
	if pubsubConns != 1 || len(named) > 6 {
		t.Errorf("on the new primary: %d pubsub connections, %d in all: %v", pubsubConns, len(named), named)
	}
	// a message published on the new primary arrives
	eventually(t, "a message after the failover", 5*time.Second, func() bool {
		_ = admin.Do(ctx, admin.B().Publish().Channel(w.ch.String()).Message("after-failover").Build()).Error()
		return w.in.has("after-failover")
	})
	eventually(t, "OnSubscribed(reconnect)", 5*time.Second, w.resubscribed.Load)
	if pc := w.change.Load(); pc == nil || pc.Old != oldAddr || pc.New != newAddr {
		t.Errorf("OnPrimaryChange = %+v, want %s -> %s", pc, oldAddr, newAddr)
	}
	if got := metric(t, c.Reg, "quader_valkey_primary_changes_total", ""); got != 1 {
		t.Errorf("quader_valkey_primary_changes_total = %v, want 1", got)
	}
	eventually(t, "the client to be available", 10*time.Second, c.Available)
}

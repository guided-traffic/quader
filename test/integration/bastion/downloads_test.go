//go:build integration

package bastion

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_016_R_BAS_039_DownloadsServedFromTheCacheAreAuditedAtTheMainInstallation: a cold run is recorded by
// the main installation as the caller's own downloads (no origin); a warm run served from the cache is reported
// by the Bastion and recorded as artifact.downloaded with origin bastion, the caller's token ID and address and
// the content address, within two flush intervals; no download is counted twice. Since R-BAS-140 the warm run also moves the
// tarballs' download statistics once the replica's minute passed (its clock is moved), about 1 s more per variant.
func TestR_BAS_016_R_BAS_039_DownloadsServedFromTheCacheAreAuditedAtTheMainInstallation(t *testing.T) {
	w := newWorld(t, worldOptions{})
	const n = 6
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("dl-lib-%d", i)
		w.publishNPM(names[i], "1.0.0")
	}
	for _, v := range []variant{variants()[0], variants()[2]} {
		t.Run(v.name, func(t *testing.T) {
			w := w.at(t)
			b := w.newBastion(t, v.o).wait()
			r := b.reps[len(b.reps)-1]
			addr := "203.0.113.55"
			if v.name == "volume" {
				addr = "203.0.113.54"
			}
			c := callOpts{token: w.full.token, addr: addr}
			// The tarballs' downloads before this variant; the previous variant waited for all of its own (R-BAS-140 below).
			downloads := func() int64 {
				return w.st.Number(`SELECT coalesce(sum(s.downloads), 0) FROM item_download_stats s JOIN items i ON i.id = s.item_id
					WHERE i.path LIKE 'dl-lib-%.tgz' AND i.trashed_at IS NULL`)
			}
			base := downloads()
			// Each variant works on its own caller address, so the audit rows of the runs can be told apart.
			count := func(origin string) int64 {
				return w.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND host(source_ip) = $1
					AND path LIKE '%.tgz' AND token_id = $2::uuid AND `+origin, addr, w.full.id)
			}
			const viaBastion, direct = "details->>'origin' = 'bastion'", "details->>'origin' IS NULL"

			for _, name := range names {
				if got := r.do(t, "GET", tarballPath(npmAll, name, "1.0.0"), c); got.Status != http.StatusOK {
					t.Fatalf("cold %s: %d", name, got.Status)
				}
			}
			testWait(t, "the main installation's record of the cold run", func() bool { return count(direct) >= n })
			if got := count(viaBastion); got != 0 {
				t.Fatalf("the cold run was reported by the Bastion as well: %d events", got)
			}

			m := w.front.Mark()
			for _, name := range names {
				if got := r.do(t, "GET", tarballPath(npmAll, name, "1.0.0"), c); got.Status != http.StatusOK {
					t.Fatalf("warm %s: %d", name, got.Status)
				}
			}
			if len(w.front.Artifacts(m)) != 0 {
				t.Fatal("the warm run fetched an artifact")
			}
			started := time.Now()
			testWait(t, "the Bastion's report of the warm run", func() bool { return count(viaBastion) >= n })
			t.Logf("reported after %v", time.Since(started).Round(time.Millisecond))
			if got := count(viaBastion); got != n {
				t.Fatalf("%d events with origin bastion, want %d", got, n)
			}
			if got := count(direct); got != n {
				t.Fatalf("%d direct events, want %d (no download is counted twice)", got, n)
			}
			if got := w.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND host(source_ip) = $1
				AND details->>'origin' = 'bastion' AND details->>'bastion' = 'partners' AND coalesce(details->>'replica', '') <> '' AND length(details->>'sha256') = 64`, addr); got != n {
				t.Fatalf("%d events carry the registration, the replica and the content address, want %d", got, n)
			}

			// R-BAS-140: the warm run moves the tarballs' download statistics at the main installation, through the virtual repository
			// into the member that holds them, once the replica's minute passed: the main installation counted the cold run itself, the
			// replica's report adds one download per warm read.
			b.clk.Advance(iface.ServedEvery + time.Second)
			testWait(t, "the report of the served downloads", func() bool { return downloads() == base+2*n })
			if got := w.st.Number(`SELECT count(*) FROM bastion_served bs JOIN principal p ON p.id = bs.bastion_id
				WHERE p.name = 'partners' AND bs.reported_at > now() - interval '1 minute'`); got != 1 {
				t.Fatalf("the registration's time of report was not noted (%d rows)", got)
			}
		})
	}
}

// TestR_BAS_025_TheBudgetAndCollapsedMisses: a flood of distinct cold names reaches the main installation with at
// most max_concurrent requests in flight and the rest is told 503 busy; many requests for one cold
// artifact cost one request per replica, and one in total with Valkey and the bucket backend.
func TestR_BAS_025_TheBudgetAndCollapsedMisses(t *testing.T) {
	w := newWorld(t, worldOptions{})
	const names = 12
	for i := 0; i < names; i++ {
		w.publishNPM(fmt.Sprintf("flood-%d", i), "1.0.0")
	}
	w.publishNPM("collapse-me", "1.0.0")
	slow := func(req *http.Request) {
		if kindOf(req) == "forward" {
			time.Sleep(400 * time.Millisecond)
		}
	}

	t.Run("the budget", func(t *testing.T) {
		w := w.at(t)
		// limits.slots.maxConcurrent 2: the forwarded reads are held at the main installation until every other request has been
		// answered, so the two slots stay taken and each further request waits out queue_timeout. Which requests are served
		// and which are busy is decided by the held slots, not by how fast the host runs them.
		b := w.newBastion(t, bastionOptions{Configure: then(relaxed, func(c *iface.Configuration) {
			c.Limits.Slots = iface.Slots{MaxConcurrent: 2, AnonymousShare: 0.25, QueueTimeoutMillis: 100}
		})}).wait()
		r := b.reps[0]
		release := make(chan struct{})
		var releaseOnce sync.Once
		open := func() { releaseOnce.Do(func() { close(release) }) }
		defer open() // a failed test holds nothing at the front
		var held atomic.Int32
		w.front.SetGate(func(req *http.Request) {
			if kindOf(req) == "forward" {
				held.Add(1)
				<-release
			}
		})
		defer w.front.SetGate(nil)
		w.front.ResetPeak()
		answers := make(chan reply, names)
		for i := 0; i < names; i++ {
			go func() {
				answers <- r.do(t, "GET", tarballPath(npmAll, fmt.Sprintf("flood-%d", i), "1.0.0"), callOpts{token: w.full.token, addr: "198.51.100.101"})
			}()
		}
		next := func() reply {
			t.Helper()
			select {
			case got := <-answers:
				return got
			case <-time.After(time.Minute):
				t.Fatalf("no answer within a minute; %d forwarded reads held", held.Load())
				return reply{}
			}
		}
		for k := 0; k < names-2; k++ {
			if got := next(); got.Status != http.StatusServiceUnavailable || got.Code() != "busy" {
				t.Errorf("a request beyond the two slots: %d %q, want 503 busy", got.Status, got.Code())
			}
		}
		if n := held.Load(); n != 2 {
			t.Fatalf("%d forwarded reads reached the main installation while two slots were taken, max_concurrent is 2", n)
		}
		open()
		for k := 0; k < 2; k++ {
			if got := next(); got.Status != http.StatusOK {
				t.Errorf("a request that held a slot: %d, want 200", got.Status)
			}
		}
		if p := w.front.Peak(); p > 2 {
			t.Fatalf("%d forwarded reads were in flight at the main installation, max_concurrent is 2", p)
		}
	})

	for _, v := range []variant{{"volume, one replica", bastionOptions{Backend: "volume"}}, {"bucket and Valkey, two replicas", bastionOptions{Backend: "bucket", Valkey: true, Replicas: 2}}} {
		t.Run("collapsing/"+v.name, func(t *testing.T) {
			w := w.at(t)
			v.o.Configure = relaxed
			b := w.newBastion(t, v.o).wait()
			w.front.SetGate(slow)
			defer w.front.SetGate(nil)
			path := tarballPath(npmAll, "collapse-me", "1.0.0")
			m := w.front.Mark()
			var wg sync.WaitGroup
			for i := 0; i < 20; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					r := b.reps[i%len(b.reps)]
					if got := r.do(t, "GET", path, callOpts{token: w.full.token, addr: "198.51.100.102"}); got.Status != http.StatusOK {
						t.Errorf("request %d: %d", i, got.Status)
					}
				}()
			}
			wg.Wait()
			got := len(w.front.Forwards(m, path))
			want := len(b.reps)
			if v.o.Valkey && v.o.Backend == "bucket" {
				want = 1 // the fetch lock of the shared state makes the second replica wait (R-BAS-034)
			}
			if got != want {
				t.Fatalf("20 requests for one cold artifact cost %d requests at the main installation, want %d", got, want)
			}
		})
	}
}

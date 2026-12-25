package limits

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/qname"
)

// backgroundTotals sums what the usage store learnt of one subject: requests, background downloads, uncached bytes and upstream
// requests, and the limits met.
func (u *usageRecorder) backgroundTotals(subject string) (requests, bg, uncached, upstream int64, events map[string]int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	events = map[string]int64{}
	for _, d := range u.d {
		if d.Subject.String() != subject {
			continue
		}
		requests += d.Requests
		bg += d.Background
		uncached += d.Uncached
		upstream += d.Upstream
		for _, e := range d.Events {
			events[string(e.Mode)+":"+e.Figure] += e.Count
		}
	}
	return
}

// R-CUR-010, Q-CUR-17: a person's download ahead of one version is charged as a probe's background download is: one background
// download and one upstream request of the person's budget key, and no request of the management API. Unit tier, milliseconds.
func TestR_CUR_010_APersonsDownloadOfOneVersionIsChargedToThePerson(t *testing.T) {
	ctx := context.Background()
	repo := qname.Repo{Project: "platform", Key: "docker-hub"}
	r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
	caller := anonCaller("198.51.100.30")
	ticket, ok, err := r.e.StartDownload(ctx, caller, repo, 21)
	if err != nil || !ok || !ticket.Charged() || ticket.Ceiling != CeilingKey(21, CeilingAnonymous) {
		t.Fatalf("ticket %+v, ok %t, err %v", ticket, ok, err)
	}
	r.e.Flush(ctx)
	s, _ := SubjectOf(caller)
	requests, bg, _, upstream, _ := r.usage.backgroundTotals(s.String())
	if requests != 0 || bg != 1 || upstream != 1 {
		t.Fatalf("requests %d, background downloads %d, upstream requests %d; want 0, 1, 1", requests, bg, upstream)
	}
	var none *Engine
	if _, ok, err := none.StartDownload(ctx, caller, repo, 21); ok || err != nil {
		t.Errorf("an installation without the limits charged the download: %t, %v", ok, err)
	}
}

// R-LIM-037 as revised on 2026-12-04: a probe's background download is the system's work. The decision checks step 9a of the
// probe's caller and counts nothing of it; the system is counted one background download. Its exchanges and uncached bytes count in
// the remote's ceiling of the caller's class and in no budget key (the owner's answer to Q-LIM-315). Unit tier, milliseconds, no data.
func TestR_LIM_037_AProbesBackgroundDownloadIsTheSystems(t *testing.T) {
	ctx := context.Background()
	repo := qname.Repo{Project: "platform", Key: "docker-hub"}
	caller := func(r *rig, addr string) *Charge {
		c := r.e.Begin(anonCaller(addr), repo)
		if _, err := c.MayFetch(ctx, 21, false); err != nil { // the probe's own fetch of the tag
			t.Fatal(err)
		}
		return c
	}
	t.Run("the decision counts no upstream request and no background download of the caller, one background download of the system", func(t *testing.T) {
		r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		probe := caller(r, "198.51.100.40")
		if _, ok, err := probe.AdmitProbe(ctx, 21); !ok || err != nil {
			t.Fatalf("ok %t, err %v", ok, err)
		}
		r.e.Finish(probe)
		r.e.Flush(ctx)
		requests, bg, _, upstream, events := r.usage.backgroundTotals(probe.Subject.String())
		if requests != 1 || bg != 0 || upstream != 1 || len(events) != 0 {
			t.Fatalf("the caller: requests %d, background downloads %d, upstream requests %d, events %v; want 1, 0, 1 (its own fetch), none",
				requests, bg, upstream, events)
		}
		for key, want := range map[string]int64{probe.Key: 1, CeilingKey(21, CeilingAnonymous): 1} {
			if res, err := r.store.mem.Run(ctx, readUpstream(r, key)); err != nil || res[0].Cur != want {
				t.Fatalf("the upstream window of %s holds %v (%v), want %d: the probe's own fetch only", key, res, err, want)
			}
		}
		if _, sbg, _, _, _ := r.usage.backgroundTotals(System().String()); sbg != 1 {
			t.Fatalf("the system was counted %d background downloads, want 1", sbg)
		}
	})

	t.Run("R-LIM-015 the download's every exchange and uncached byte count in the ceiling of the caller's class, none in its budget key", func(t *testing.T) {
		r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		probe := caller(r, "198.51.100.43")
		ticket, _, err := probe.AdmitProbe(ctx, 21)
		ceiling := CeilingKey(21, CeilingAnonymous)
		if err != nil || !ticket.CeilingOnly() || ticket.Ceiling != ceiling || ticket.Charged() {
			t.Fatalf("ticket %+v, err %v; want one of the system naming %s and no budget key", ticket, err, ceiling)
		}
		r.e.Finish(probe)
		r.e.Flush(ctx)
		raw, err := json.Marshal(ticket)
		if err != nil {
			t.Fatal(err)
		}
		var back Ticket
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		// The worker's run: four exchanges and 4,096 bytes, past the ceiling's 3 upstream requests an hour, which the probe's own
		// fetch began to fill. Nothing checks the run; it is counted to its end, as a person's download is (H-1006).
		bg := r.e.Resume(back, 21)
		if bg == nil || bg.Subject.Kind != KindSystem {
			t.Fatalf("the ticket resumed %+v, want a charge of the system", bg)
		}
		for range 4 {
			bg.Exchange()
		}
		bg.AddUncached(4096)
		bg.Done()
		r.e.Flush(ctx)
		for _, w := range []struct {
			name string
			b    *kv.LimitBatch
			want int64
		}{
			{"the ceiling's upstream window", readUpstream(r, ceiling), 1 + 4},
			{"the ceiling's uncached window", readUncached(r, ceiling), 4096},
			{"the caller's upstream window", readUpstream(r, probe.Key), 1},
			{"the caller's uncached window", readUncached(r, probe.Key), 0},
		} {
			if res, err := r.store.mem.Run(ctx, w.b); err != nil || res[0].Cur != w.want {
				t.Fatalf("%s holds %v (%v), want %d", w.name, res, err, w.want)
			}
		}
		_, sbg, sUncached, sUpstream, _ := r.usage.backgroundTotals(System().String())
		if sbg != 1 || sUncached != 4096 || sUpstream != 4 {
			t.Fatalf("the system: background downloads %d, uncached %d, upstream %d; want 1, 4096, 4", sbg, sUncached, sUpstream)
		}
		if requests, cbg, cUncached, cUpstream, _ := r.usage.backgroundTotals(probe.Subject.String()); requests != 1 || cbg != 0 || cUncached != 0 || cUpstream != 1 {
			t.Fatalf("the caller: requests %d, background downloads %d, uncached %d, upstream %d; want 1, 0, 0, 1 (its own fetch)",
				requests, cbg, cUncached, cUpstream)
		}
		// The full ceiling refuses the next anonymous caller's upstream request; a signed-in caller's class is another ceiling.
		next := r.e.Begin(anonCaller("198.51.100.44"), repo)
		if _, err := next.MayFetch(ctx, 21, false); codeOf(err) != CodeUpstreamLimitReached {
			t.Fatalf("err %v; want the ceiling's refusal", err)
		}
		r.e.Finish(next)
	})

	t.Run("a remote without a ceiling of the caller's class gives no ticket, and the download counts in nothing but the system's usage", func(t *testing.T) {
		r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		probe := r.e.Begin(anonCaller("198.51.100.45"), repo)
		ticket, ok, err := probe.AdmitProbe(ctx, 5)
		if !ok || err != nil || ticket != (Ticket{}) {
			t.Fatalf("ticket %+v, ok %t, err %v; want the zero ticket", ticket, ok, err)
		}
		if r.e.Resume(ticket, 5) != nil {
			t.Fatal("the zero ticket resumed a charge")
		}
		r.e.Finish(probe)
	})

	t.Run("R-LIM-022 in enforce the caller's used-up upstream budget or the remote's ceiling starts nothing", func(t *testing.T) {
		f := BuiltinProfiles()[ProfileAnonymous]
		f[UpstreamRequestsPerHour] = 1
		r := newRig(t, ModeEnforce, f)
		probe := caller(r, "198.51.100.41")
		if ticket, ok, err := probe.AdmitProbe(ctx, 21); !ok || codeOf(err) != CodeUpstreamLimitReached || ticket != (Ticket{}) {
			t.Fatalf("ticket %+v, ok %t, err %v; want the refusal of step 9a and no ticket", ticket, ok, err)
		}
		r.e.Finish(probe)
		// The ceiling of repository 21 (3 anonymous upstream requests an hour) is used up by three other addresses' fetches.
		r2 := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		for _, addr := range []string{"198.51.100.51", "198.51.100.52", "198.51.100.53"} {
			r2.e.Finish(caller(r2, addr))
		}
		other := r2.e.Begin(anonCaller("198.51.100.50"), repo)
		if _, _, err := other.AdmitProbe(ctx, 21); codeOf(err) != CodeUpstreamLimitReached {
			t.Fatalf("err %v; want the ceiling's refusal", err)
		}
		r2.e.Finish(other)
		for _, x := range []*rig{r, r2} {
			x.e.Flush(ctx)
			if _, bg, _, _, _ := x.usage.backgroundTotals(System().String()); bg != 0 {
				t.Fatalf("a refused decision counted %d background downloads of the system", bg)
			}
		}
		if _, _, _, _, events := r.usage.backgroundTotals(probe.Subject.String()); events["enforce:upstreamRequestsPerHour"] != 1 {
			t.Fatalf("events %v; want the caller's refusal recorded", events)
		}
	})

	t.Run("R-LIM-026 in audit it starts and is recorded as would_limit of the caller", func(t *testing.T) {
		f := BuiltinProfiles()[ProfileAnonymous]
		f[UpstreamRequestsPerHour] = 1
		r := newRig(t, ModeAudit, f)
		probe := caller(r, "198.51.100.42")
		if _, ok, err := probe.AdmitProbe(ctx, 5); !ok || err != nil {
			t.Fatalf("audit refused a background download: %t, %v", ok, err)
		}
		r.e.Finish(probe)
		r.e.Flush(ctx)
		_, bg, _, _, events := r.usage.backgroundTotals(probe.Subject.String())
		if bg != 0 || events["audit:upstreamRequestsPerHour"] != 1 {
			t.Fatalf("background downloads %d, events %v; want none and one would_limit", bg, events)
		}
		if _, sbg, _, _, _ := r.usage.backgroundTotals(System().String()); sbg != 1 {
			t.Fatalf("the system was counted %d background downloads, want 1", sbg)
		}
	})

	t.Run("R-LIM-026 in audit a full ceiling starts the download, is recorded as would_limit of the caller, and still counts it", func(t *testing.T) {
		r := newRig(t, ModeAudit, BuiltinProfiles()[ProfileAnonymous])
		for _, addr := range []string{"198.51.100.54", "198.51.100.55", "198.51.100.56"} {
			r.e.Finish(caller(r, addr)) // the ceiling's 3 upstream requests an hour
		}
		probe := r.e.Begin(anonCaller("198.51.100.57"), repo)
		ticket, ok, err := probe.AdmitProbe(ctx, 21)
		if !ok || err != nil || ticket.Ceiling != CeilingKey(21, CeilingAnonymous) {
			t.Fatalf("ticket %+v, ok %t, err %v; want the download started with the ceiling's ticket", ticket, ok, err)
		}
		r.e.Finish(probe)
		bg := r.e.Resume(ticket, 21)
		bg.Exchange()
		bg.Done()
		r.e.Flush(ctx)
		if _, _, _, _, events := r.usage.backgroundTotals(probe.Subject.String()); events["audit:ceiling.anonymous"] != 1 {
			t.Fatalf("events %v; want one would_limit of the ceiling", events)
		}
		if res, err := r.store.mem.Run(ctx, readUpstream(r, CeilingKey(21, CeilingAnonymous))); err != nil || res[0].Cur != 4 {
			t.Fatalf("the ceiling's upstream window holds %v (%v), want 4: three fetches and the download's exchange", res, err)
		}
	})

	t.Run("a request without a charge decides nothing", func(t *testing.T) {
		var c *Charge
		if ticket, ok, err := c.AdmitProbe(ctx, 5); ok || err != nil || ticket != (Ticket{}) {
			t.Fatalf("ticket %+v ok %t err %v", ticket, ok, err)
		}
	})
}

// R-LIM-037: the start of a held read's download (a read refused until its image is scanned) counts one upstream request of the caller, in
// its budget key and in the remote's ceiling, and one background download of the system, whose ticket is a probe's; a caller without room
// starts nothing in enforce and starts it in audit; a start that queued nothing gives its count back. Unit tier, milliseconds, no data.
func TestR_LIM_037_TheStartOfAHeldReadsDownloadCountsOneUpstreamRequestOfItsCaller(t *testing.T) {
	ctx := context.Background()
	repo := qname.Repo{Project: "platform", Key: "docker-hub"}
	one := BuiltinProfiles()[ProfileAnonymous]
	one[UpstreamRequestsPerHour] = 1
	ceiling := CeilingKey(21, CeilingAnonymous)
	window := func(t *testing.T, r *rig, key string, want int64) {
		t.Helper()
		if res, err := r.store.mem.Run(ctx, readUpstream(r, key)); err != nil || res[0].Cur != want {
			t.Fatalf("the upstream window of %s holds %v (%v), want %d", key, res, err, want)
		}
	}

	r := newRig(t, ModeEnforce, one)
	held := r.e.Begin(anonCaller("198.51.100.60"), repo)
	ticket, _, ok, err := held.AdmitHeld(ctx, 21)
	if !ok || err != nil || !ticket.CeilingOnly() || ticket.Ceiling != ceiling {
		t.Fatalf("ticket %+v, ok %t, err %v; want the system's, naming the ceiling", ticket, ok, err)
	}
	window(t, r, held.Key, 1)
	window(t, r, ceiling, 1)
	if ticket, start, _, err := held.AdmitHeld(ctx, 21); codeOf(err) != CodeUpstreamLimitReached || start != nil || ticket != (Ticket{}) {
		t.Fatalf("the second start with an upstream budget of one: ticket %+v, err %v; want the refusal of step 9a", ticket, err)
	}
	r.e.Finish(held)
	r.e.Flush(ctx)
	if _, bg, _, upstream, _ := r.usage.backgroundTotals(held.Subject.String()); bg != 0 || upstream != 1 {
		t.Errorf("the caller: background downloads %d, upstream requests %d; want 0, 1", bg, upstream)
	}
	if _, bg, _, upstream, _ := r.usage.backgroundTotals(System().String()); bg != 1 || upstream != 0 {
		t.Errorf("the system: background downloads %d, upstream requests %d; want 1, 0", bg, upstream)
	}

	back := r.e.Begin(anonCaller("198.51.100.61"), repo)
	_, start, _, err := back.AdmitHeld(ctx, 21)
	if err != nil {
		t.Fatal(err)
	}
	start.NotSent(ctx)
	window(t, r, back.Key, 0)
	r.e.Finish(back)

	audit := newRig(t, ModeAudit, one)
	over := audit.e.Begin(anonCaller("198.51.100.62"), repo)
	for range 2 {
		if _, _, ok, err := over.AdmitHeld(ctx, 5); !ok || err != nil {
			t.Fatalf("audit refused a start: %t, %v", ok, err)
		}
	}
	audit.e.Finish(over)
	audit.e.Flush(ctx)
	if _, _, _, _, events := audit.usage.backgroundTotals(over.Subject.String()); events["audit:upstreamRequestsPerHour"] != 1 {
		t.Errorf("events %v; want one would_limit", events)
	}

	var none *Charge
	if ticket, start, ok, err := none.AdmitHeld(ctx, 5); ok || err != nil || start != nil || ticket != (Ticket{}) {
		t.Errorf("a request without a charge: ticket %+v ok %t err %v", ticket, ok, err)
	}
}

// R-LIM-037: a download a person started (R-CUR-010) is charged to the person; the ticket carries the charge to the worker.
func TestR_LIM_037_ADownloadAPersonStartedIsChargedToThePerson(t *testing.T) {
	ctx := context.Background()
	repo := qname.Repo{Project: "platform", Key: "docker-hub"}
	t.Run("the decision counts one upstream request and one background download of the person's budget key", func(t *testing.T) {
		r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		asked := r.e.Begin(anonCaller("198.51.100.20"), repo)
		ticket, ok, err := asked.StartBackground(ctx, 21)
		if err != nil || !ok || !ticket.Charged() || ticket.Key != asked.Key {
			t.Fatalf("ticket %+v, ok %t, err %v", ticket, ok, err)
		}
		if ticket.Ceiling != CeilingKey(21, CeilingAnonymous) {
			t.Fatalf("the ticket names the ceiling %q", ticket.Ceiling)
		}
		r.e.Finish(asked)
		r.e.Flush(ctx)
		requests, bg, _, upstream, _ := r.usage.backgroundTotals(asked.Subject.String())
		if requests != 1 || bg != 1 || upstream != 1 {
			t.Fatalf("requests %d, background downloads %d, upstream requests %d; want 1, 1, 1", requests, bg, upstream)
		}
		res, err := r.store.mem.Run(ctx, readUpstream(r, asked.Key))
		if err != nil || res[0].Cur != 1 {
			t.Fatalf("the budget key's upstream window holds %v (%v), want 1", res, err)
		}
	})

	t.Run("the worker's charge counts uncached bytes and every exchange after the first, and no second background download", func(t *testing.T) {
		r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		asked := r.e.Begin(anonCaller("198.51.100.21"), repo)
		ticket, _, err := asked.StartBackground(ctx, 21)
		if err != nil {
			t.Fatal(err)
		}
		r.e.Finish(asked)
		r.e.Flush(ctx)
		raw, err := json.Marshal(ticket)
		if err != nil {
			t.Fatal(err)
		}
		var back Ticket
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		bg := r.e.Resume(back, 21)
		if bg.Key != asked.Key || bg.Subject.String() != asked.Subject.String() || bg.Resolution.Place.Key() != asked.Resolution.Place.Key() {
			t.Fatalf("resumed %s at %s, want %s at %s", bg.Subject, bg.Key, asked.Subject, asked.Key)
		}
		bg.Exchange() // the first: counted by the decision
		bg.Exchange()
		bg.Exchange()
		bg.AddUncached(4096)
		bg.Done()
		r.e.Flush(ctx)
		requests, bgs, uncached, upstream, _ := r.usage.backgroundTotals(asked.Subject.String())
		if requests != 1 || bgs != 1 || uncached != 4096 || upstream != 3 {
			t.Fatalf("requests %d, background downloads %d, uncached %d, upstream %d; want 1, 1, 4096, 3", requests, bgs, uncached, upstream)
		}
		res, err := r.store.mem.Run(ctx, readUncached(r, CeilingKey(21, CeilingAnonymous)))
		if err != nil || res[0].Cur != 4096 {
			t.Fatalf("the ceiling's uncached window holds %v (%v), want 4096", res, err)
		}
		if a := r.e.Admit(ctx, bg); a != nil {
			t.Fatalf("a background download is admitted without a check: %v", a)
		}
	})

	t.Run("R-LIM-022 in enforce a used-up upstream budget starts nothing and counts no background download", func(t *testing.T) {
		f := BuiltinProfiles()[ProfileAnonymous]
		f[UpstreamRequestsPerHour] = 1
		r := newRig(t, ModeEnforce, f)
		first := r.e.Begin(anonCaller("198.51.100.22"), repo)
		if _, _, err := first.StartBackground(ctx, 5); err != nil {
			t.Fatal(err)
		}
		r.e.Finish(first)
		asked := r.e.Begin(anonCaller("198.51.100.22"), repo)
		_, ok, err := asked.StartBackground(ctx, 5)
		if !ok || codeOf(err) != CodeUpstreamLimitReached {
			t.Fatalf("ok %t, err %v; want the refusal of step 9a", ok, err)
		}
		r.e.Finish(asked)
		r.e.Flush(ctx)
		_, bg, _, _, events := r.usage.backgroundTotals(asked.Subject.String())
		if bg != 1 || events["enforce:upstreamRequestsPerHour"] != 1 {
			t.Fatalf("background downloads %d (want the first only), events %v", bg, events)
		}
	})

	t.Run("R-LIM-026 in audit it starts and is recorded as would_limit", func(t *testing.T) {
		f := BuiltinProfiles()[ProfileAnonymous]
		f[UpstreamRequestsPerHour] = 1
		r := newRig(t, ModeAudit, f)
		for range 2 {
			asked := r.e.Begin(anonCaller("198.51.100.23"), repo)
			ticket, _, err := asked.StartBackground(ctx, 5)
			if err != nil || !ticket.Charged() {
				t.Fatalf("audit refused a background download: %v", err)
			}
			r.e.Finish(asked)
		}
		r.e.Flush(ctx)
		_, bg, _, _, events := r.usage.backgroundTotals("anonymous:198.51.100.23")
		if bg != 2 || events["audit:upstreamRequestsPerHour"] != 1 {
			t.Fatalf("background downloads %d, events %v; want 2 and one would_limit", bg, events)
		}
	})

	t.Run("a request without a charge starts a download charged to nobody", func(t *testing.T) {
		var c *Charge
		ticket, ok, err := c.StartBackground(ctx, 5)
		if ok || err != nil || ticket.Charged() {
			t.Fatalf("ticket %+v ok %t err %v", ticket, ok, err)
		}
		r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous])
		if r.e.Resume(Ticket{}, 5) != nil {
			t.Fatal("an empty ticket resumed a charge")
		}
	})
}

func readUpstream(r *rig, key string) *kv.LimitBatch {
	var b kv.LimitBatch
	idx, _ := kv.WindowIndex(r.clk.now(), hour)
	b.Add(kv.LimitOp{Kind: kv.OpWindowRead, Figure: ctrUpstreamHour, Bucket: kv.LimitBucket(key), Window: hour, Index: idx})
	return &b
}

func readUncached(r *rig, key string) *kv.LimitBatch {
	var b kv.LimitBatch
	idx, _ := kv.WindowIndex(r.clk.now(), hour)
	b.Add(kv.LimitOp{Kind: kv.OpWindowRead, Figure: ctrUncachedHour, Bucket: kv.LimitBucket(key), Window: hour, Index: idx})
	return &b
}

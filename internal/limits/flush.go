package limits

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// The replica's charge buffer (R-LIM-017): every limits.flush_interval one round trip carries the bytes and refused
// requests of the interval as INCRBY, the places of ended downloads that no download took over (ZREM, places.go), the
// renewal of the leases of downloads older than 20 s, the counts of the leases of the keys being paced (ZCARD) and the
// block markers that are due.
// The consumption goes on to the usage store's buffer. No request waits for it.

// Start runs the flush loop until Stop or ctx ends. It returns at once.
func (e *Engine) Start(ctx context.Context) {
	go func() {
		defer close(e.done)
		t := time.NewTicker(e.o.FlushInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-e.stop:
				return
			case <-t.C:
				e.Flush(context.WithoutCancel(ctx))
			}
		}
	}()
}

// Stop ends the loop and flushes what is left (R-ARCH-024: a drain loses no charge).
func (e *Engine) Stop(ctx context.Context) {
	e.once.Do(func() { close(e.stop) })
	select {
	case <-e.done:
	case <-time.After(time.Second):
	}
	for _, c := range e.snapshot() {
		c.finished.Store(true)
	}
	e.Flush(ctx)
}

func (e *Engine) snapshot() []*Charge {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*Charge, 0, len(e.active))
	for c := range e.active {
		out = append(out, c)
	}
	return out
}

// keyCharge sums the deltas of one budget key in a flush.
type keyCharge struct {
	key      string
	figures  Figures
	cached   int64
	uncached int64
	upstream int64
	refused  int64
	subject  Subject
	place    Place
	mode     Mode
}

// ceilingCharge sums the deltas of one ceiling in a flush: the uncached bytes of every charge that names it, and the upstream
// requests of a probe's background download (Q-LIM-315); a request's upstream request is counted in the ceiling by step 9a.
type ceilingCharge struct{ uncached, upstream int64 }

// ceilingCharges are the ceilings of a flush by key.
type ceilingCharges map[string]*ceilingCharge

// add adds deltas to the ceiling key.
func (m ceilingCharges) add(key string, uncached, upstream int64) {
	if uncached <= 0 && upstream <= 0 {
		return
	}
	c := m[key]
	if c == nil {
		c = &ceilingCharge{}
		m[key] = c
	}
	c.uncached += max(uncached, 0)
	c.upstream += max(upstream, 0)
}

// Flush runs one interval of the buffer.
func (e *Engine) Flush(ctx context.Context) {
	now := e.now()
	charges := e.snapshot()
	keys := map[string]*keyCharge{}
	ceilings := ceilingCharges{}
	var drops, renews []lease
	paced := map[string]bool{}
	for _, c := range charges {
		// The request itself, its count and the limits it met, is recorded once it has ended: until then the subject (a token
		// request's, R-LIM-003) and the repository that serves it (a virtual repository's member, R-LIM-027) may still change. Its
		// bytes, upstream requests and refusal go on at every flush, under what is known then.
		ended := c.finished.Load()
		finished := ended && c.holds.Load() <= 0
		cached, uncached := c.pendCached.Swap(0), c.pendUncached.Swap(0)
		upstream, refused := c.pendUpstream.Swap(0), c.pendRefused.Swap(0)
		bg := c.pendBg.Swap(0)
		var requests int64
		if ended {
			requests = c.pendRequests.Swap(0)
		}
		c.mu.Lock()
		subj, res, key, mode, ceil := c.Subject, c.Resolution, c.Key, c.Mode, c.ceiling
		var events []event
		if ended {
			events = c.events
			c.events = nil
		}
		l := c.lease
		if finished && l != nil {
			c.lease = nil
		}
		c.mu.Unlock()
		if cached|uncached|upstream|refused != 0 && subj.Kind != KindSystem {
			k := keys[key]
			if k == nil {
				k = &keyCharge{key: key, figures: res.Figures, subject: subj, place: res.Place, mode: mode}
				keys[key] = k
			}
			k.cached += cached
			k.uncached += uncached
			k.upstream += upstream
			k.refused += refused
			if ceil != "" {
				ceilings.add(ceil, uncached, 0)
			}
		}
		if subj.Kind == KindSystem && ceil != "" {
			// A probe's background download (R-LIM-037, Q-LIM-315): the system's work, whose every exchange and uncached byte counts
			// in the remote's ceiling of the probe caller's class and in no budget key.
			ceilings.add(ceil, uncached, upstream)
		}
		e.m.bytes(subj.Kind, cached, uncached)
		// A charge that ended with nothing but the upstream request step 9a counted (AdmitHeld) is recorded for it.
		counted := ended && subj.Kind != KindSystem && c.upstreamCounted.Load() > 0
		if e.o.Usage != nil && (requests|refused|cached|uncached|upstream|bg != 0 || len(events) > 0 || counted) {
			served := c.served.Load()
			d := UsageDelta{
				At: now, Subject: subj, Place: res.Place, RepoID: served, ViaRepoID: c.viaOf(served), Requests: requests, Refused: refused,
				Cached: cached, Uncached: uncached, Upstream: upstream, Background: bg, Limits: res.Figures,
			}
			if subj.Kind != KindSystem {
				// The upstream request step 9a counted is the request's first, also the one the decision on a person's download
				// counted (R-LIM-037); the store counts every exchange.
				d.Upstream += upstreamOf(c)
			}
			for _, ev := range events {
				d.Events = append(d.Events, EventDelta{Figure: ev.figure, Mode: ev.mode, Count: 1})
			}
			e.o.Usage.Add(d)
		}
		switch {
		case l != nil && finished:
			drops = append(drops, *l)
		case l != nil && now.Sub(l.renewed) >= renewLeasesAfter:
			c.mu.Lock()
			if c.lease != nil {
				c.lease.renewed = now
			}
			c.mu.Unlock()
			renews = append(renews, *l)
		}
		if l != nil && c.download.Load() && !finished {
			paced[key] = true
		}
		if finished {
			e.mu.Lock()
			delete(e.active, c)
			e.mu.Unlock()
		}
	}
	drops = append(drops, e.places.drain()...)
	e.flushCounters(ctx, now, keys, ceilings, drops, renews, paced)
	// The round has ended: what was counted before it began is where its round put it (Q-LIM-112). A test that waits for the bytes
	// of a request reads the counter after the request and waits for two more rounds, since the first may have begun before.
	e.m.flushed()
}

// upstreamOf takes the upstream requests step 9a counted for the charge since the last flush.
func upstreamOf(c *Charge) int64 {
	return c.upstreamCounted.Swap(0)
}

func (e *Engine) flushCounters(ctx context.Context, now time.Time, keys map[string]*keyCharge, ceilings ceilingCharges,
	drops, renews []lease, paced map[string]bool,
) {
	var b kv.LimitBatch
	hIdx, hEl := kv.WindowIndex(now, hour)
	dIdx, _ := kv.WindowIndex(now, day)
	type rfCheck struct {
		k  *keyCharge
		op int
	}
	var rfs []rfCheck
	add := func(fig, bucket string, w time.Duration, idx, n int64) int {
		return b.Add(kv.LimitOp{Kind: kv.OpWindowAdd, Figure: fig, Bucket: bucket, Window: w, Index: idx, N: n})
	}
	for _, k := range keys {
		bucket := kv.LimitBucket(k.key)
		if k.cached > 0 {
			add(ctrCachedHour, bucket, hour, hIdx, k.cached)
		}
		if k.uncached > 0 {
			add(ctrUncachedHour, bucket, hour, hIdx, k.uncached)
		}
		if k.cached+k.uncached > 0 {
			add(ctrBytesDay, bucket, day, dIdx, k.cached+k.uncached)
		}
		if k.upstream > 0 {
			add(ctrUpstreamHour, bucket, hour, hIdx, k.upstream)
		}
		if k.refused > 0 {
			rfs = append(rfs, rfCheck{k: k, op: add(ctrRefusedHour, bucket, hour, hIdx, k.refused)})
		}
	}
	for key, n := range ceilings {
		if n.uncached > 0 {
			add(ctrUncachedHour, kv.LimitBucket(key), hour, hIdx, n.uncached)
		}
		if n.upstream > 0 {
			add(ctrUpstreamHour, kv.LimitBucket(key), hour, hIdx, n.upstream)
		}
	}
	// A lease is given up and renewed in both places it may be held (R-LIM-019, R-LIM-024, engine.go dropLease): on the
	// replica's share here, in Valkey by the batch, with the drops earlier flushes could not send.
	e.dropLocal(drops)
	e.renewLocal(renews, now)
	unsent := e.takeUnsent(now)
	for _, d := range unsent {
		b.Add(kv.LimitOp{Kind: kv.OpLeaseDrop, Bucket: d.bucket, Member: d.member, TTL: 2 * e.o.LeaseTTL})
	}
	for _, l := range drops {
		b.Add(e.dropOp(l))
	}
	for _, l := range renews {
		b.Add(kv.LimitOp{
			Kind: kv.OpLeaseRenew, Bucket: kv.LimitBucket(l.key), Member: l.member,
			Until: now.Add(e.o.LeaseTTL), TTL: 2 * e.o.LeaseTTL,
		})
	}
	pacedOps := map[string]int{}
	for key := range paced {
		pacedOps[key] = b.Add(kv.LimitOp{Kind: kv.OpLeaseCount, Bucket: kv.LimitBucket(key), Now: now, TTL: 2 * e.o.LeaseTTL})
	}
	markers := e.addMarkers(ctx, &b, now)
	res, local, err := e.run(ctx, &b)
	reached := err == nil && !local
	if !reached {
		e.keepUnsent(drops)
	}
	e.settleUnsent(unsent, reached)
	e.settleMarkers(ctx, markers, res, !reached)
	if err != nil {
		e.o.Log.Warn("the charges of the download limits were not counted", "error", err)
		return
	}
	for key, op := range pacedOps {
		e.clusterLeases(key, res[op].Count)
	}
	blockSeconds := e.index().Settings().BlockSeconds
	if blockSeconds <= 0 {
		blockSeconds = 900
	}
	for _, rc := range rfs {
		lim := e.scaled(rc.k.figures[RefusedPerHour], local)
		if lim <= 0 {
			continue
		}
		r := res[rc.op]
		est := kv.Estimate(r.Cur, r.Prev, hEl)
		if est <= float64(lim) {
			continue
		}
		if rc.k.mode != ModeEnforce {
			e.wouldBlock(rc.k, hIdx)
			continue
		}
		blk := Block{
			ID: NewBlockID(), Subject: rc.k.subject, Place: rc.k.place, Started: now, Until: now.Add(time.Duration(blockSeconds) * time.Second),
			Refused: int64(est), Limit: rc.k.figures[RefusedPerHour],
		}
		e.mu.Lock()
		if e.due[rc.k.key] == nil { // a block that waits for Valkey keeps its ID and its end
			e.due[rc.k.key] = &dueBlock{block: blk, key: rc.k.key, share: local}
		}
		e.mu.Unlock()
		e.m.decision(RefusedPerHour.String(), ModeEnforce, "limited")
	}
}

// markerOp is a due block's marker in a flush's batch: the index of its SET and, for a kept block, of the GET after it (-1 without).
type markerOp struct {
	d        *dueBlock
	set, get int
}

// addMarkers takes the due blocks and adds their markers to a flush's batch. A kept block that has ended is recorded and not sent.
func (e *Engine) addMarkers(ctx context.Context, b *kv.LimitBatch, now time.Time) []markerOp {
	e.mu.Lock()
	due := e.due
	e.due = map[string]*dueBlock{}
	e.mu.Unlock()
	ops := make([]markerOp, 0, len(due))
	for _, d := range due {
		ttl := d.block.Until.Sub(now)
		if d.kept && ttl <= 0 {
			e.blockStarted(ctx, d.block)
			continue
		}
		bucket := kv.LimitBucket(d.key)
		op := markerOp{d: d, get: -1}
		op.set = b.Add(kv.LimitOp{Kind: kv.OpMarkerSet, Bucket: bucket, Value: d.block.MarkerValue(), TTL: max(time.Second, ttl)})
		if d.kept {
			op.get = b.Add(kv.LimitOp{Kind: kv.OpMarkerGet, Bucket: bucket})
		}
		ops = append(ops, op)
	}
	return ops
}

// settleMarkers records the blocks whose marker the round set, and keeps those that failed to reach Valkey (R-LIM-025). A kept block
// is recorded when Valkey holds its marker, also one an earlier round set there whose answer was lost.
func (e *Engine) settleMarkers(ctx context.Context, ops []markerOp, res []kv.LimitResult, failed bool) {
	for _, op := range ops {
		if failed && e.keepDue(op.d) || op.set >= len(res) {
			continue
		}
		if res[op.set].Set || op.get >= 0 && res[op.get].Value == op.d.block.MarkerValue() {
			e.blockStarted(ctx, op.d.block)
		}
	}
}

// keepDue leaves a block due whose marker did not reach Valkey; every flush sends it again until one does or the block has ended.
// Nobody can lift it before: it is recorded, and so listed, only then, or a lift on another replica would be undone when the marker is
// sent (Q-LIM-10040). A block the replica's share found is sent once and not kept: it rests on a part of the limit, and what the share
// counted is not merged (R-LIM-019). Beyond kv.MaxFallbackBuckets none is kept.
func (e *Engine) keepDue(d *dueBlock) bool {
	if d.share {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.due) >= kv.MaxFallbackBuckets {
		return false
	}
	d.kept = true
	e.due[d.key] = d
	return true
}

// blockStarted counts and records a block.
func (e *Engine) blockStarted(ctx context.Context, b Block) {
	e.m.blockStarted(b.Subject.Kind)
	if e.o.Blocks != nil {
		e.o.Blocks.Started(context.WithoutCancel(ctx), b)
	}
}

// wouldBlock records, in audit, the block a budget key would have got: once per key and window (R-LIM-025).
func (e *Engine) wouldBlock(k *keyCharge, window int64) {
	e.mu.Lock()
	seen := e.wouldRefused[k.key] == window
	e.wouldRefused[k.key] = window
	if len(e.wouldRefused) > kv.MaxFallbackBuckets {
		for key, w := range e.wouldRefused {
			if w < window {
				delete(e.wouldRefused, key)
			}
		}
	}
	e.mu.Unlock()
	if seen {
		return
	}
	e.m.decision(RefusedPerHour.String(), ModeAudit, "would_limit")
	if e.o.Usage != nil {
		e.o.Usage.Add(UsageDelta{
			At: e.now(), Subject: k.subject, Place: k.place, Limits: k.figures,
			Events: []EventDelta{{Figure: RefusedPerHour.String(), Mode: ModeAudit, Count: 1}},
		})
	}
}

// LiftBlock removes a block's marker and sets the budget key's refused counters of the current and the previous window to 0,
// so that the next refused request does not block again at once (R-LIM-025).
func (e *Engine) LiftBlock(ctx context.Context, b Block) error {
	key := BudgetKey(b.Subject, b.Place)
	bucket := kv.LimitBucket(key)
	now := e.now()
	idx, _ := kv.WindowIndex(now, hour)
	var batch kv.LimitBatch
	batch.Add(kv.LimitOp{Kind: kv.OpMarkerDrop, Bucket: bucket, Value: b.MarkerValue()})
	batch.Add(kv.LimitOp{Kind: kv.OpWindowZero, Figure: ctrRefusedHour, Bucket: bucket, Window: hour, Index: idx})
	batch.Add(kv.LimitOp{Kind: kv.OpWindowZero, Figure: ctrRefusedHour, Bucket: bucket, Window: hour, Index: idx - 1})
	e.mu.Lock()
	delete(e.due, key)
	e.mu.Unlock()
	_, _, err := e.run(ctx, &batch)
	return err
}

// Live is the live estimate of a budget key's windowed figures, for the detail of the usage API (R-LIM-034): one pipeline of
// reads. used is per figure; parallel is the count of leases.
func (e *Engine) Live(ctx context.Context, key string) (used Figures, err error) {
	now := e.now()
	bucket := kv.LimitBucket(key)
	var b kv.LimitBatch
	ops := map[Figure]int{}
	read := func(fig Figure, ctr string, w time.Duration) {
		idx, _ := kv.WindowIndex(now, w)
		ops[fig] = b.Add(kv.LimitOp{Kind: kv.OpWindowRead, Figure: ctr, Bucket: bucket, Window: w, Index: idx})
	}
	read(RequestsPerHour, ctrRequestsHour, hour)
	read(CachedBytesPerHour, ctrCachedHour, hour)
	read(UncachedBytesPerHour, ctrUncachedHour, hour)
	read(UpstreamRequestsPerHour, ctrUpstreamHour, hour)
	read(BytesPerDay, ctrBytesDay, day)
	read(RefusedPerHour, ctrRefusedHour, hour)
	ops[ParallelTransfers] = b.Add(kv.LimitOp{Kind: kv.OpLeaseCount, Bucket: bucket, Now: now, TTL: 2 * e.o.LeaseTTL})
	res, _, err := e.run(ctx, &b)
	if err != nil {
		return used, err
	}
	for fig, op := range ops {
		if fig == ParallelTransfers {
			used[fig] = res[op].Count
			continue
		}
		w := hour
		if fig == BytesPerDay {
			w = day
		}
		_, el := kv.WindowIndex(now, w)
		used[fig] = int64(kv.Estimate(res[op].Cur, res[op].Prev, el))
	}
	return used, nil
}

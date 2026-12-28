// Package usage is the usage store of the download limits (usage-and-limits.md R-LIM-027 to R-LIM-029, R-LIM-034): the
// per-replica buffer that the charge buffer of internal/limits feeds every second and that is written to PostgreSQL every
// limits.usage.flush_interval, the reads of the overview, and the daily task limits-cleanup. It is a write-only buffer
// (R-ARCH-032), as internal/items/stats.go is: no request reads it.
package usage

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/flushslot"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// OverflowRef is the subject of the overflow rows a full buffer merges new keys into (R-LIM-028).
const OverflowRef = "overflow"

// key is a row of the store without its granularity: the five-minute bucket, the subject, the credential, the place, the
// serving repository and the virtual repository of another project it was reached through (Q-LIM-63).
type key struct {
	start      int64 // Unix seconds of the five-minute bucket
	kind       limits.SubjectKind
	ref        string
	credential string
	place      string
	repo       int64
	via        int64
}

type counts struct {
	requests, refused, cached, uncached, upstream, background int64
	limits                                                    limits.Figures
}

// add adds the six counts of o to c, each held at the bounds of int64 instead of wrapping: a count of a Bastion's place is the
// Bastion's word (R-LIM-045), and a wrapped sum would be a negative count.
func (c *counts) add(o counts) {
	c.requests = sum(c.requests, o.requests)
	c.refused = sum(c.refused, o.refused)
	c.cached = sum(c.cached, o.cached)
	c.uncached = sum(c.uncached, o.uncached)
	c.upstream = sum(c.upstream, o.upstream)
	c.background = sum(c.background, o.background)
}

// sum is a+b held at the bounds of int64.
func sum(a, b int64) int64 {
	s := a + b
	switch {
	case b > 0 && s < a:
		return math.MaxInt64
	case b < 0 && s > a:
		return math.MinInt64
	}
	return s
}

type eventKey struct {
	start  int64
	kind   limits.SubjectKind
	ref    string
	place  string
	repo   int64
	figure string
	mode   limits.Mode
}

// Options configure [NewBuffer].
type Options struct {
	Runner   meta.Runner
	Interval time.Duration
	// MaxKeys is limits.usage.max_buffered_keys (100,000).
	MaxKeys  int
	Log      *slog.Logger
	Registry prometheus.Registerer
	// Audit records limits.usage.set_aside for a row the store refuses; nil records nothing.
	Audit audit.Recorder
}

// Buffer sums the consumption of the replica per row and writes it every interval in one transaction: one upsert for the
// rows and one for the limit events, in key order (R-LIM-028). A failed flush keeps its batch merged with what arrived
// meanwhile; a row the store refuses for its data is set aside, so one row never holds the others; at MaxKeys a new key, of a charge
// or of a batch that comes back, is merged into an overflow row per repository and subject kind, so a flood of distinct addresses
// cannot grow the replica's memory without bound.
type Buffer struct {
	o Options

	mu     sync.Mutex
	rows   map[key]*counts
	events map[eventKey]int64
	// writing is held by the flush that writes, until its batch is committed or back in rows and events.
	writing flushslot.Slot

	keys     prometheus.Gauge
	failures prometheus.Counter
	overflow prometheus.Counter

	stop chan struct{}
	once sync.Once
}

// NewBuffer creates the buffer and registers quader_limits_usage_buffer_keys, quader_limits_usage_flush_failures_total and
// quader_limits_usage_overflow_total.
func NewBuffer(o Options) *Buffer {
	if o.Interval <= 0 {
		o.Interval = 10 * time.Second
	}
	if o.MaxKeys <= 0 {
		o.MaxKeys = 100_000
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	b := &Buffer{
		o: o, rows: map[key]*counts{}, events: map[eventKey]int64{}, stop: make(chan struct{}),
		keys: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "quader_limits_usage_buffer_keys",
			Help: "Rows the replica's usage buffer holds for its next flush.",
		}),
		failures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "quader_limits_usage_flush_failures_total",
			Help: "Flushes of the usage buffer that failed and were kept for the next interval.",
		}),
		overflow: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "quader_limits_usage_overflow_total",
			Help: "Charges merged into an overflow row because the usage buffer was full.",
		}),
	}
	if o.Registry != nil {
		for _, c := range []prometheus.Collector{b.keys, b.failures, b.overflow} {
			_ = o.Registry.Register(c)
		}
	}
	return b
}

func bucket5m(t time.Time) int64 { return t.Unix() - t.Unix()%300 }

// Add implements limits.UsageSink.
func (b *Buffer) Add(d limits.UsageDelta) {
	if b == nil {
		return
	}
	start := bucket5m(d.At)
	k := key{start: start, kind: d.Subject.Kind, ref: d.Subject.Ref, credential: d.Subject.Credential, place: d.Place.Key(), repo: d.RepoID, via: d.ViaRepoID}
	if d.Subject.Kind != limits.KindUser && d.Subject.Kind != limits.KindSystem && d.Subject.Kind != limits.KindCertificate {
		// A user's row names the session or the token; the system's names the unit that did the work (vuln-scanner-trivy, Q-LIM-66);
		// a certificate subject's the certificate's serial (Q-CLAMAV-12); no other kind has one.
		k.credential = ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	k = b.putRow(k, counts{
		requests: d.Requests, refused: d.Refused, cached: d.Cached, uncached: d.Uncached, upstream: d.Upstream, background: d.Background,
	})
	b.rows[k].limits = d.Limits
	for _, ev := range d.Events {
		b.putEvent(eventKey{start: start, kind: k.kind, ref: k.ref, place: k.place, repo: k.repo, figure: ev.Figure, mode: ev.Mode}, ev.Count)
	}
	b.keys.Set(float64(len(b.rows)))
}

// putRow adds c to the row of k and returns the key it went to: a key the buffer does not hold at MaxKeys goes to its overflow row
// and is counted. A row that exists keeps its limits, a new one takes those of c. b.mu is held.
func (b *Buffer) putRow(k key, c counts) key {
	cur := b.rows[k]
	if cur == nil && k.ref != OverflowRef && len(b.rows) >= b.o.MaxKeys {
		b.overflow.Inc()
		k.ref, k.credential = OverflowRef, ""
		cur = b.rows[k]
	}
	if cur == nil {
		cur = &counts{limits: c.limits}
		b.rows[k] = cur
	}
	cur.add(c)
	return k
}

// putEvent adds n to the limit event of k by the rule of putRow. b.mu is held.
func (b *Buffer) putEvent(k eventKey, n int64) {
	if _, ok := b.events[k]; !ok && k.ref != OverflowRef && len(b.events) >= b.o.MaxKeys {
		b.overflow.Inc()
		k.ref = OverflowRef
	}
	b.events[k] = sum(b.events[k], n)
}

// Start runs the flush loop until Stop or ctx ends.
func (b *Buffer) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(b.o.Interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-b.stop:
				return
			case <-t.C:
				// A batch that comes back after the stop has no next interval: the flush of Stop, which waits for this one, takes it.
				if err := b.Flush(context.WithoutCancel(ctx)); err != nil && !b.stopped() {
					b.o.Log.Warn("the usage of the download limits was not written; it is kept for the next interval", "error", err)
				}
			}
		}
	}()
}

// stopped reports whether Stop was called.
func (b *Buffer) stopped() bool {
	select {
	case <-b.stop:
		return true
	default:
		return false
	}
}

// Stop ends the loop and flushes what is left (R-ARCH-024: a drain loses nothing). The flush waits for a batch the loop is writing, until
// ctx ends, and writes it again when it came back.
func (b *Buffer) Stop(ctx context.Context) {
	b.once.Do(func() { close(b.stop) })
	if err := b.Flush(ctx); err != nil {
		b.o.Log.Warn("the usage of the download limits was not written at shutdown", "error", err)
	}
}

// row is one row of the upsert, in the JSON form of UpsertUsageBuckets.
type row struct {
	G    string `json:"g"`
	S    string `json:"s"`
	K    string `json:"k"`
	R    string `json:"r"`
	C    string `json:"c"`
	P    string `json:"p"`
	Repo int64  `json:"repo"`
	Via  int64  `json:"via"`
	RQ   int64  `json:"rq"`
	RF   int64  `json:"rf"`
	CB   int64  `json:"cb"`
	UB   int64  `json:"ub"`
	UP   int64  `json:"up"`
	BG   int64  `json:"bg"`
	LRH  *int64 `json:"lrh"`
	LCH  *int64 `json:"lch"`
	LUH  *int64 `json:"luh"`
	LUP  *int64 `json:"lup"`
	LBD  *int64 `json:"lbd"`
}

type eventRow struct {
	G    string `json:"g"`
	S    string `json:"s"`
	K    string `json:"k"`
	R    string `json:"r"`
	P    string `json:"p"`
	Repo int64  `json:"repo"`
	F    string `json:"f"`
	M    string `json:"m"`
	N    int64  `json:"n"`
}

func limitOf(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

func stamp(unix int64) string { return time.Unix(unix, 0).UTC().Format(time.RFC3339) }

// Flush writes the buffer: the five-minute rows, the hourly rows they fold into, and the limit events of both, in one
// transaction. A batch that fails stays in the buffer, except a row the store refuses for its data, which is set aside
// ([Buffer.writePart]). A flush waits for the one that is writing, until ctx ends, so nil says that everything added before the call is
// written; when ctx ends first it returns the context's error and has taken nothing.
func (b *Buffer) Flush(ctx context.Context) error {
	if err := b.writing.Take(ctx); err != nil {
		return err
	}
	defer b.writing.Free()
	b.mu.Lock()
	p := part{rows: b.rows, events: b.events}
	b.rows, b.events = map[key]*counts{}, map[eventKey]int64{}
	b.keys.Set(0)
	b.mu.Unlock()
	if p.size() == 0 {
		return nil
	}
	rest, err := b.writePart(ctx, p)
	if err != nil {
		b.failures.Inc()
		b.mu.Lock()
		for k, c := range rest.rows {
			b.putRow(k, *c)
		}
		for k, n := range rest.events {
			b.putEvent(k, n)
		}
		b.keys.Set(float64(len(b.rows)))
		b.mu.Unlock()
	}
	return err
}

// part is a share of a flush: rows and limit events by their keys.
type part struct {
	rows   map[key]*counts
	events map[eventKey]int64
}

func newPart() part { return part{rows: map[key]*counts{}, events: map[eventKey]int64{}} }

func (p part) size() int { return len(p.rows) + len(p.events) }

// halves splits p into two parts of about half its keys each.
func (p part) halves() (part, part) {
	l, r := newPart(), newPart()
	n, half := 0, p.size()/2
	for k, c := range p.rows {
		if n < half {
			l.rows[k] = c
		} else {
			r.rows[k] = c
		}
		n++
	}
	for k, c := range p.events {
		if n < half {
			l.events[k] = c
		} else {
			r.events[k] = c
		}
		n++
	}
	return l, r
}

// with is p with the keys of o added.
func (p part) with(o part) part {
	out := newPart()
	for _, q := range []part{p, o} {
		for k, c := range q.rows {
			out.rows[k] = c
		}
		for k, n := range q.events {
			out.events[k] = n
		}
	}
	return out
}

// writePart writes p in one transaction (R-LIM-028). When the store refuses p for its data (postgres.IsDataError: a sum past the
// range of bigint, which a Bastion's report of the largest counts brings about), p is written as two halves, down to the one key
// the store refuses alone, which is set aside: the rows of every other place and caller are written, and the poisoned key no longer
// fails every later flush. Another error ends the flush, and what was not written is returned to be kept for the next one. One
// refused key among n costs about 2·log2(n) transactions.
func (b *Buffer) writePart(ctx context.Context, p part) (part, error) {
	err := b.write(ctx, p)
	switch {
	case err == nil:
		return part{}, nil
	case !postgres.IsDataError(err):
		return p, err
	case p.size() == 1:
		b.setAside(ctx, p, err)
		return part{}, nil
	}
	l, r := p.halves()
	if rest, err := b.writePart(ctx, l); err != nil {
		return rest.with(r), err
	}
	return b.writePart(ctx, r)
}

// setAside drops the one key of p the store refused, logs it and records limits.usage.set_aside with what it held.
func (b *Buffer) setAside(ctx context.Context, p part, cause error) {
	d := map[string]any{"error": cause.Error()}
	for k, c := range p.rows {
		d["table"], d["bucketStart"], d["subject"], d["place"], d["repository"] = "usage_bucket", stamp(k.start), string(k.kind)+":"+k.ref, k.place, k.repo
		d["counts"] = map[string]int64{
			"requests": c.requests, "refused": c.refused, "cachedBytes": c.cached, "uncachedBytes": c.uncached,
			"upstreamRequests": c.upstream, "backgroundFetches": c.background,
		}
	}
	for k, n := range p.events {
		d["table"], d["bucketStart"], d["subject"], d["place"], d["repository"] = "usage_limit_event", stamp(k.start), string(k.kind)+":"+k.ref, k.place, k.repo
		d["figure"], d["mode"], d["count"] = k.figure, string(k.mode), n
	}
	b.o.Log.Warn("a row of the usage of the download limits was set aside: the store refuses it", "table", d["table"],
		"subject", d["subject"], "place", d["place"], "error", cause)
	raw, _ := json.Marshal(d)
	b.o.Audit.Record(ctx, audit.Event{Type: audit.EventLimitsUsageSetAside, Actor: audit.Actor{Kind: "system"}, Outcome: audit.Failure, Details: raw})
}

// statements are the rows and the limit events of p as the two upserts take them: the five-minute rows and the hourly rows they
// fold into, each list in the store's key order.
func (p part) statements() ([]row, []eventRow) {
	out := make([]row, 0, 2*len(p.rows))
	hourly := map[key]*counts{}
	for k, c := range p.rows {
		out = append(out, rowOf("5m", k, c))
		hk := k
		hk.start = k.start - k.start%3600
		h := hourly[hk]
		if h == nil {
			h = &counts{}
			hourly[hk] = h
		}
		h.add(*c)
		h.limits = c.limits
	}
	for k, c := range hourly {
		out = append(out, rowOf("1h", k, c))
	}
	sortRows(out)
	evs := make([]eventRow, 0, 2*len(p.events))
	hourlyEv := map[eventKey]int64{}
	for k, n := range p.events {
		evs = append(evs, eventRowOf("5m", k, n))
		hk := k
		hk.start = k.start - k.start%3600
		hourlyEv[hk] = sum(hourlyEv[hk], n)
	}
	for k, n := range hourlyEv {
		evs = append(evs, eventRowOf("1h", k, n))
	}
	sort.Slice(evs, func(i, j int) bool {
		a, c := evs[i], evs[j]
		return a.G+a.S+a.K+a.R+a.P+strconv.FormatInt(a.Repo, 10)+a.F+a.M < c.G+c.S+c.K+c.R+c.P+strconv.FormatInt(c.Repo, 10)+c.F+c.M
	})
	return out, evs
}

func rowOf(g string, k key, c *counts) row {
	return row{
		G: g, S: stamp(k.start), K: string(k.kind), R: k.ref, C: k.credential, P: k.place, Repo: k.repo, Via: k.via,
		RQ: c.requests, RF: c.refused, CB: c.cached, UB: c.uncached, UP: c.upstream, BG: c.background,
		LRH: limitOf(c.limits[limits.RequestsPerHour]), LCH: limitOf(c.limits[limits.CachedBytesPerHour]),
		LUH: limitOf(c.limits[limits.UncachedBytesPerHour]), LUP: limitOf(c.limits[limits.UpstreamRequestsPerHour]),
		LBD: limitOf(c.limits[limits.BytesPerDay]),
	}
}

func eventRowOf(g string, k eventKey, n int64) eventRow {
	return eventRow{G: g, S: stamp(k.start), K: string(k.kind), R: k.ref, P: k.place, Repo: k.repo, F: k.figure, M: string(k.mode), N: n}
}

// sortRows puts the rows in the order of the store's unique key, the order every replica writes in.
func sortRows(rs []row) {
	sort.Slice(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		switch {
		case a.G != b.G:
			return a.G < b.G
		case a.S != b.S:
			return a.S < b.S
		case a.K != b.K:
			return a.K < b.K
		case a.R != b.R:
			return a.R < b.R
		case a.C != b.C:
			return a.C < b.C
		case a.P != b.P:
			return a.P < b.P
		case a.Repo != b.Repo:
			return a.Repo < b.Repo
		}
		return a.Via < b.Via
	})
}

func (b *Buffer) write(ctx context.Context, p part) error {
	rows, events := p.statements()
	rawRows, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	rawEvents, err := json.Marshal(events)
	if err != nil {
		return err
	}
	return b.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return nil
		}
		qs := q.New(ptx)
		if len(rows) > 0 {
			if _, err := qs.UpsertUsageBuckets(ctx, string(rawRows)); err != nil {
				return err
			}
		}
		if len(events) > 0 {
			if _, err := qs.UpsertUsageEvents(ctx, string(rawEvents)); err != nil {
				return err
			}
		}
		return nil
	})
}

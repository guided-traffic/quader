// Package budget holds the download budgets of a Bastion's place (R-BAS-096, the owner's Q-LIM-305): the eleven figures of a
// rule of usage-and-limits.md R-LIM-004, charged per subject on everything the Bastion serves, hits included, in the mode of the
// Bastion (R-LIM-044, Q-LIM-309: Audit counts and refuses nothing of the budgets). The flood protection per address, the
// anonymous ceiling, the slots and the throughput are not this package's: they hold in both modes.
//
// The subject is the main installation's word for a signed-in caller (Q-BAS-328: the key and the rule of the check answer and
// the marking) and the Bastion's own for an anonymous caller (its address, the address and kind rules of the place, Q-LIM-302).
// A [Charge] is one request's subject; the engine asks it at the steps of the request: [Charge.Request] after the credential is
// decided, [Charge.Upstream] before a request to the main installation, [Charge.Bytes] before a download is read into the
// cache, [Charge.Transfer] before one is written to the caller, and it reports the bytes it reads and writes for the caller
// ([Charge.Served]) and a refused request ([Charge.Refused]); [Charge.End] ends it. A fill outlives its request: it goes on reporting what
// it reads and settles its charge with [Charge.Flush] (Q-BAS-182330).
//
// The counters are the Bastion's shared state (shared.State.Budget and the limiters, R-BAS-034): with Valkey the whole
// Bastion's, without it each replica's share (H-2286). An hour or a day is a sliding estimate over two fixed windows counted from
// the Unix epoch, as the throughput's hour is (R-BAS-097); the request rate is a token bucket of the limiters of R-ARCH-034.
package budget

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/usage"
)

// The codes of the refusals of R-LIM-020 at a Bastion (R-BAS-096).
const (
	CodeRateLimited              = iface.CodeRateLimited
	CodeDownloadLimitReached     = "download_limit_reached"
	CodeUpstreamLimitReached     = "upstream_limit_reached"
	CodeTooManyParallelTransfers = "too_many_parallel_transfers"
	CodeCallerBlocked            = "caller_blocked"
)

// The figures of a rule, as iface.FigureNames names them.
const (
	FigureRequestsPerSecond       = "requestsPerSecond"
	FigureRequestsPerHour         = "requestsPerHour"
	FigureCachedBytesPerHour      = "cachedBytesPerHour"
	FigureUncachedBytesPerHour    = "uncachedBytesPerHour"
	FigureUpstreamRequestsPerHour = "upstreamRequestsPerHour"
	FigureParallelTransfers       = "parallelTransfers"
	FigureBytesPerDay             = "bytesPerDay"
	FigureRefusedPerHour          = "refusedPerHour"
)

// The rules of the waits and the pace (Q-BAS-329, Q-BAS-330).
const (
	// LeaseWait is how long a transfer waits for a lease of its subject's parallel transfers before it is refused.
	LeaseWait = 10 * time.Second
	// leasePoll is how often a waiting transfer asks again.
	leasePoll = 100 * time.Millisecond
	// FloorBytesPerSecond is the pace below which a transfer is never slowed: 64 KiB a second.
	FloorBytesPerSecond = 64 << 10
	// Slice is the window of the pace: a tenth of a second.
	Slice = 100 * time.Millisecond
	// BlockWindow is the window of a block (R-LIM-025 at a Bastion, Q-BAS-472): a block holds for the rest of the quarter hour
	// it began in and the whole next one, 15 to 30 minutes.
	BlockWindow = 15 * time.Minute
	// flushBytes is how many bytes a transfer counts before it adds them to the shared counters: the counters are asked at most
	// once a mebibyte, and once at the end.
	flushBytes = 1 << 20
	// limitedWindow is how long a refused subject counts as limited in the replica's status.
	limitedWindow = 5 * time.Minute
	// noteLimited is how often a replica notes a caller that stays limited in the shared state's count.
	noteLimited = time.Minute
	// maxLimited bounds the subjects the status remembers.
	maxLimited = 100_000
	// maxBlocks bounds the blocks of anonymous addresses the status lists.
	maxBlocks = iface.MaxStatusBlocks
)

const (
	hour = time.Hour
	day  = 24 * time.Hour
)

// Options configure a [Budgets].
type Options struct {
	// Limiter holds the subjects' request rates (shared.State.Limiter); Counters their windows, leases, paces and blocks
	// (shared.State.Budget).
	Limiter  shared.Limiter
	Counters shared.Bytes
	// Counts receives the blocked addresses and the limited callers of the shared state (shared.State.Counts); nil notes nothing.
	Counts shared.Counts
	// Usage receives what every request costs, for the reporting batch (R-LIM-045); nil keeps nothing.
	Usage   *usage.Buffer
	Metrics *metrics.Metrics
	Log     *slog.Logger
	// MaxInFlight is the replica's request slots (server.max_in_flight): the waiting leases hold at most a quarter of them
	// (Q-BAS-329), the paced transfers at most half (Q-BAS-551).
	MaxInFlight int
	// Now and Sleep are the clock; nil means time.Now and a timer. Tests inject both.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

// Budgets are a replica's budgets of its Bastion's place. They are safe for concurrent use.
type Budgets struct {
	o       Options
	waiting atomic.Int64
	paced   atomic.Int64

	mu      sync.Mutex
	limited map[string]limitedMark
	blocks  map[string]iface.StatusBlock
}

// limitedMark is when a caller was refused last and when that was last noted in the shared state's count.
type limitedMark struct{ refused, noted time.Time }

// New returns the budgets.
func New(o Options) *Budgets {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Sleep == nil {
		o.Sleep = sleep
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Budgets{o: o, limited: map[string]limitedMark{}, blocks: map[string]iface.StatusBlock{}}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Refusal is a budget's refusal (R-LIM-020): the code, the figure, its limit and window, and the wait.
type Refusal struct {
	Code       string
	Figure     string
	Limit      int64
	Window     time.Duration
	RetryAfter time.Duration
	// Replica marks the refusal of the replica's bound of paced transfers (Q-BAS-551), no figure of the subject: Limit is 0.
	Replica bool
}

// Subject is who a request is charged to at the Bastion's place.
type Subject struct {
	// Key is the subject key, Credential the presented token's ID.
	Key, Credential string
	// Rules are the rules of the place it is charged against, the most generous of their figures (iface.MostGenerous, Q-BAS-555):
	// the rules the main installation named, else the one kind or address rule.
	Rules []string
	// Address is the anonymous caller's address prefix, empty for a signed-in caller.
	Address string
}

// SubjectOf resolves the subject of a request (R-BAS-096, Q-BAS-328, Q-LIM-302): a signed-in caller by the key and rules the main
// installation named (Q-BAS-555), a signed-in caller it named none for, or a rule the table does not hold, by the kind rule of users
// under its principal (Q-BAS-470), an anonymous caller by its address prefix and the address or kind rule of the place. addrKey is the
// guard's key of the address (an IPv4 address, or the /64 of an IPv6 one).
func SubjectOf(place settings.Place, sub iface.Subject, anonymous bool, addr netip.Addr, addrKey string) Subject {
	if anonymous || sub.Kind != iface.SubjectToken {
		return Subject{Key: "anonymous:" + addrKey, Rules: []string{place.Anonymous(addr)}, Address: addrKey}
	}
	if l := sub.Limits; l != nil && l.Valid() {
		if _, ok := iface.MostGenerous(place.Rules, l.Rules); ok {
			return Subject{Key: l.Key, Credential: sub.TokenID, Rules: l.Rules}
		}
	}
	who := sub.PrincipalID
	if who == "" {
		who = sub.TokenID
	}
	return Subject{Key: "user:" + who, Credential: sub.TokenID, Rules: []string{place.Kinds.User}}
}

// Charge is one request's subject at the place, with the configuration the request read. It is not safe for concurrent use
// except [Charge.Served], [Charge.Flush] and [Charge.Pace], which the writer of the request and the fill it leads call.
type Charge struct {
	b       *Budgets
	s       Subject
	repo    string
	fig     iface.Figures
	enforce bool
	hash    string

	mu       sync.Mutex
	cached   int64 // bytes served from the cache, not yet added to the counters
	uncached int64
	lease    *lease
	pace     *pacer
	refused  bool
	// admitted is set once the byte figures admitted uncached bytes of the request (Bytes).
	admitted bool
}

// Charge starts the charge of a request of the subject on repo (the qualified repository name, empty where the request names
// none) with the configuration a.
func (b *Budgets) Charge(a *settings.Applied, s Subject, repo string) *Charge {
	sum := sha256.Sum256([]byte(s.Key))
	fig, _ := iface.MostGenerous(a.Place.Rules, s.Rules)
	return &Charge{
		b: b, s: s, repo: repo, fig: fig, enforce: a.Enforce, hash: hex.EncodeToString(sum[:16]),
	}
}

// Subject returns the subject charged.
func (c *Charge) Subject() Subject { return c.s }

// Enforce reports whether the charge refuses (Enforce) or only counts (Audit).
func (c *Charge) Enforce() bool { return c.enforce }

func (c *Charge) usage(d usage.Delta) {
	if c.b.o.Usage == nil {
		return
	}
	d.At, d.Subject, d.Credential, d.Repository, d.Rules = c.b.o.Now(), c.s.Key, c.s.Credential, c.repo, c.s.Rules
	c.b.o.Usage.Add(d)
}

// decide turns a figure that is met into a refusal in Enforce and into a would-limit in Audit: the event is counted either way, a
// refusal only in Enforce (R-LIM-044).
func (c *Charge) decide(ctx context.Context, r *Refusal) *Refusal {
	if r == nil {
		return nil
	}
	mode := metrics.BudgetWouldLimit
	if c.enforce {
		mode = metrics.BudgetLimited
	}
	if c.b.o.Metrics != nil {
		c.b.o.Metrics.BudgetEvents.WithLabelValues(r.Figure, mode).Inc()
	}
	if !c.enforce {
		c.usage(usage.Delta{WouldLimit: r.Figure})
		return nil
	}
	c.usage(usage.Delta{Limited: r.Figure})
	if c.b.markLimited(c.s.Key) && c.b.o.Counts != nil {
		c.b.o.Counts.Limited(context.WithoutCancel(ctx), c.hash)
	}
	return r
}

// markLimited remembers a caller refused now and reports whether the shared state's count is to be told: at most once a minute per
// caller, and always where the replica remembers no more callers.
func (b *Budgets) markLimited(key string) (note bool) {
	now := b.o.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	m, known := b.limited[key]
	if !known && len(b.limited) >= maxLimited {
		for k, t := range b.limited {
			if now.Sub(t.refused) > limitedWindow {
				delete(b.limited, k)
			}
		}
		if len(b.limited) >= maxLimited {
			return true
		}
	}
	m.refused = now
	if note = m.noted.IsZero() || now.Sub(m.noted) >= noteLimited; note {
		m.noted = now
	}
	b.limited[key] = m
	return note
}

// Limited is the number of subjects a budget refused on this replica within the last five minutes (R-LIM-045's status).
func (b *Budgets) Limited() int64 {
	now := b.o.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	var n int64
	for k, t := range b.limited {
		if now.Sub(t.refused) > limitedWindow {
			delete(b.limited, k)
			continue
		}
		n++
	}
	return n
}

// Blocks are the blocks of anonymous addresses this replica set that have not ended, the newest first, at most
// iface.MaxStatusBlocks.
func (b *Budgets) Blocks() []iface.StatusBlock {
	now := b.o.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]iface.StatusBlock, 0, len(b.blocks))
	for k, bl := range b.blocks {
		if !bl.Until.After(now) {
			delete(b.blocks, k)
			continue
		}
		out = append(out, bl)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Until.After(out[j].Until) })
	return out[:min(len(out), maxBlocks)]
}

// name is a counter's name: what it counts and the subject's hash, the characters of a key part of Valkey.
func (c *Charge) name(what string) string { return what + "-" + c.hash }

// estimate is the sliding estimate of a window over its two counters, prev x (1 - elapsed) + cur, after adding n (0 reads).
func (c *Charge) estimate(ctx context.Context, what string, w time.Duration, n int64) (est float64, cur, prev int64, elapsed float64) {
	now := c.b.o.Now()
	idx := now.UnixNano() / int64(w)
	cur, prev = c.b.o.Counters.Add(ctx, c.name(what), idx, 2*w+time.Hour, n)
	elapsed = float64(now.UnixNano()%int64(w)) / float64(w)
	return float64(prev)*(1-elapsed) + float64(cur), cur, prev, elapsed
}

// windowWait is the time until the sliding estimate prev x (1 - elapsed) + cur falls below limit while nothing is added: within
// the current window as the previous one's weight falls, else in the next one, whose previous counter is cur.
func windowWait(cur, prev, elapsed, limit float64, w time.Duration) time.Duration {
	d := float64(w)
	if prev > 0 && cur < limit {
		if x := 1 - (limit-cur)/prev; x < 1 {
			return time.Duration((max(x, elapsed) - elapsed) * d)
		}
	}
	y := 0.0
	if cur > 0 {
		y = max(0, 1-limit/cur)
	}
	return min(time.Duration(((1-elapsed)+y)*d), w)
}

func value(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// blockIndex is the quarter hour of t.
func blockIndex(t time.Time) int64 { return t.UnixNano() / int64(BlockWindow) }

// blocked reports the subject's block and its remaining time (R-LIM-025): a block set in a quarter hour holds through the next.
func (c *Charge) blocked(ctx context.Context) (bool, time.Duration) {
	now := c.b.o.Now()
	idx := blockIndex(now)
	cur, prev := c.b.o.Counters.Add(ctx, c.name("blk"), idx, 2*BlockWindow+time.Minute, 0)
	switch {
	case cur > 0:
		return true, time.Unix(0, (idx+2)*int64(BlockWindow)).Sub(now)
	case prev > 0:
		return true, time.Unix(0, (idx+1)*int64(BlockWindow)).Sub(now)
	}
	return false, 0
}

// rateLimiter is the limiter of a request rate: one per set of rules a subject is charged against, since a limiter's figures are its
// name's (Q-BAS-449) and those of several rules are their most generous (Q-BAS-555).
func rateLimiter(rules []string) string {
	sum := sha256.Sum256([]byte(strings.Join(rules, ",")))
	return "bastion.budget_rate_" + hex.EncodeToString(sum[:6])
}

// Request charges one request (R-BAS-096: every request of the subject, after the credential is decided): a block, the request
// rate with its burst, the requests of the hour. A refused request counts in no request window (R-LIM-008, Q-LIM-58). It returns
// the refusal in Enforce, nil when the request is admitted (and in Audit always).
func (c *Charge) Request(ctx context.Context) *Refusal {
	c.usage(usage.Delta{Requests: 1})
	if value(c.fig.RefusedPerHour) > 0 {
		if in, left := c.blocked(ctx); in {
			if r := c.decide(ctx, &Refusal{Code: CodeCallerBlocked, Figure: FigureRefusedPerHour, Limit: value(c.fig.RefusedPerHour), Window: hour, RetryAfter: left}); r != nil {
				return r
			}
		}
	}
	if rps := value(c.fig.RequestsPerSecond); rps > 0 {
		burst := max(value(c.fig.RequestsBurst), rps)
		ok, wait, err := c.b.o.Limiter.Allow(ctx, rateLimiter(c.s.Rules), c.s.Key, shared.Rate{PerSecond: float64(rps), Burst: int(burst)})
		if err == nil && !ok {
			if r := c.decide(ctx, &Refusal{Code: CodeRateLimited, Figure: FigureRequestsPerSecond, Limit: burst, Window: time.Duration(max(1, (burst+rps-1)/rps)) * time.Second, RetryAfter: wait}); r != nil {
				return r
			}
		}
	}
	if limit := value(c.fig.RequestsPerHour); limit > 0 {
		est, cur, prev, el := c.estimate(ctx, "req", hour, 1)
		if est > float64(limit) {
			if c.enforce {
				c.undo(ctx, "req", hour)
			}
			if r := c.decide(ctx, &Refusal{Code: CodeRateLimited, Figure: FigureRequestsPerHour, Limit: limit, Window: hour, RetryAfter: windowWait(float64(cur-1), float64(prev), el, float64(limit), hour)}); r != nil {
				return r
			}
		}
	}
	return nil
}

// Count counts a request and the upstream requests it sent before its subject was known (Q-BAS-471): in the windows and the usage,
// deciding nothing.
func (c *Charge) Count(ctx context.Context, upstream int) {
	c.usage(usage.Delta{Requests: 1, Upstream: int64(upstream)})
	if rps := value(c.fig.RequestsPerSecond); rps > 0 {
		_, _, _ = c.b.o.Limiter.Allow(ctx, rateLimiter(c.s.Rules), c.s.Key, shared.Rate{PerSecond: float64(rps), Burst: int(max(value(c.fig.RequestsBurst), rps))})
	}
	if value(c.fig.RequestsPerHour) > 0 {
		c.estimate(ctx, "req", hour, 1)
	}
	if upstream > 0 && value(c.fig.UpstreamRequestsPerHour) > 0 {
		c.estimate(ctx, "up", hour, int64(upstream))
	}
}

// undo takes back the one the window's counter was raised by for a request it then refused.
func (c *Charge) undo(ctx context.Context, what string, w time.Duration) {
	idx := c.b.o.Now().UnixNano() / int64(w)
	c.b.o.Counters.Release(context.WithoutCancel(ctx), c.name(what), idx, 2*w+time.Hour, 1)
}

// Upstream charges a request the Bastion sends to the main installation for the caller (upstreamRequestsPerHour).
func (c *Charge) Upstream(ctx context.Context) *Refusal {
	c.usage(usage.Delta{Upstream: 1})
	limit := value(c.fig.UpstreamRequestsPerHour)
	if limit <= 0 {
		return nil
	}
	est, cur, prev, el := c.estimate(ctx, "up", hour, 1)
	if est <= float64(limit) {
		return nil
	}
	if c.enforce {
		c.undo(ctx, "up", hour)
	}
	return c.decide(ctx, &Refusal{Code: CodeUpstreamLimitReached, Figure: FigureUpstreamRequestsPerHour, Limit: limit, Window: hour, RetryAfter: windowWait(float64(cur-1), float64(prev), el, float64(limit), hour)})
}

// Bytes is the check of the byte figures before a download (R-LIM-021 at a Bastion): the hour figure of its bytes, cached for a hit,
// uncached for what is read for the caller, then the day's bytes. A download the caller leads is checked before its fill starts
// (Q-BAS-182330), and no byte figure is asked again for the request then: its own bytes may have reached it by now.
func (c *Charge) Bytes(ctx context.Context, cached bool) *Refusal {
	if c.admitted {
		return nil
	}
	if r := c.hourBytes(ctx, cached); r != nil {
		return r
	}
	if limit := value(c.fig.BytesPerDay); limit > 0 {
		if est, cur, prev, el := c.estimate(ctx, "day", day, 0); est >= float64(limit) {
			if r := c.decide(ctx, &Refusal{Code: CodeDownloadLimitReached, Figure: FigureBytesPerDay, Limit: limit, Window: day, RetryAfter: windowWait(float64(cur), float64(prev), el, float64(limit), day)}); r != nil {
				return r
			}
		}
	}
	c.admitted = !cached
	return nil
}

// HasRoom reports whether [Charge.Bytes] would admit a download the caller leads, and only reads the two windows: it refuses, counts and
// admits nothing. In Audit, which refuses nothing, there is always room.
func (c *Charge) HasRoom(ctx context.Context) bool {
	if !c.enforce || c.admitted {
		return true
	}
	below := func(what string, w time.Duration, limit int64) bool {
		if limit <= 0 {
			return true
		}
		est, _, _, _ := c.estimate(ctx, what, w, 0)
		return est < float64(limit)
	}
	return below("unc", hour, value(c.fig.UncachedBytesPerHour)) && below("day", day, value(c.fig.BytesPerDay))
}

// Transfer is the check before a download is written to the caller: the byte figures ([Charge.Bytes]), then a lease of the subject's parallel transfers, which waits at most
// [LeaseWait] while the waiting leases of the replica hold at most a quarter of its request slots (Q-BAS-329). An admitted
// transfer is paced to the subject's bytes per second of its kind, never below [FloorBytesPerSecond] (Q-BAS-330), and the paced
// transfers of the replica hold at most half of its request slots: one beyond waits as for a lease and is then refused
// (Q-BAS-551). The lease and the paced slot are held until [Charge.End].
func (c *Charge) Transfer(ctx context.Context, cached bool) *Refusal {
	what, rate := "unc", value(c.fig.UncachedBytesPerSecond)
	if cached {
		what, rate = "cac", value(c.fig.CachedBytesPerSecond)
	}
	if r := c.Bytes(ctx, cached); r != nil {
		return r
	}
	if r := c.takeLease(ctx); r != nil {
		return r
	}
	if c.enforce && rate > 0 && c.pace == nil {
		if r := c.takePaced(ctx); r != nil {
			c.giveLease(ctx)
			return r
		}
		c.mu.Lock()
		c.pace = &pacer{c: c, rate: rate, kind: what}
		c.mu.Unlock()
	}
	return nil
}

// Uncached is the check before the Bastion reads for the caller a document it does not write to it, the GET of a HEAD
// (Q-BAS-549): the hour figure of the uncached bytes, as before a transfer the caller leads; no day figure, no lease, no pace. The
// bytes read are then counted as uncached ([Charge.Served]).
func (c *Charge) Uncached(ctx context.Context) *Refusal { return c.hourBytes(ctx, false) }

// hourBytes checks the hour figure of the cached or the uncached bytes before bytes of that kind are moved for the subject.
func (c *Charge) hourBytes(ctx context.Context, cached bool) *Refusal {
	what, fig, code, limit := "unc", FigureUncachedBytesPerHour, CodeUpstreamLimitReached, value(c.fig.UncachedBytesPerHour)
	if cached {
		what, fig, code, limit = "cac", FigureCachedBytesPerHour, CodeDownloadLimitReached, value(c.fig.CachedBytesPerHour)
	}
	if limit <= 0 {
		return nil
	}
	est, cur, prev, el := c.estimate(ctx, what, hour, 0)
	if est < float64(limit) {
		return nil
	}
	return c.decide(ctx, &Refusal{Code: code, Figure: fig, Limit: limit, Window: hour, RetryAfter: windowWait(float64(cur), float64(prev), el, float64(limit), hour)})
}

// lease is a held transfer of the subject: the counter it was claimed in.
type lease struct {
	name string
	idx  int64
}

func leaseTTL() time.Duration { return 2*hour + time.Minute }

// takeLease claims one of the subject's parallel transfers, waiting for one at most LeaseWait.
func (c *Charge) takeLease(ctx context.Context) *Refusal {
	limit := value(c.fig.ParallelTransfers)
	if limit <= 0 || c.lease != nil {
		return nil
	}
	refusal := &Refusal{Code: CodeTooManyParallelTransfers, Figure: FigureParallelTransfers, Limit: limit, RetryAfter: time.Second}
	if c.claimLease(ctx, limit) {
		return nil
	}
	if !c.enforce {
		return c.decide(ctx, refusal)
	}
	if !c.wait(ctx, func() bool { return c.claimLease(ctx, limit) }) {
		return c.decide(ctx, refusal)
	}
	return nil
}

// wait asks claim again every leasePoll for at most LeaseWait and reports whether it succeeded; it waits only while the waiting
// claims of the replica hold at most a quarter of its request slots (Q-BAS-329).
func (c *Charge) wait(ctx context.Context, claim func() bool) bool {
	if quarter := int64(c.b.o.MaxInFlight / 4); c.b.waiting.Add(1) > max(quarter, 1) {
		c.b.waiting.Add(-1)
		return false
	}
	defer c.b.waiting.Add(-1)
	deadline := c.b.o.Now().Add(LeaseWait)
	for c.b.o.Now().Before(deadline) {
		if err := c.b.o.Sleep(ctx, leasePoll); err != nil {
			return false
		}
		if claim() {
			return true
		}
	}
	return false
}

// claimLease claims one transfer in the counter of the current hour, counting the leases still held in the previous hour's
// (Q-BAS-550): a transfer that began before the hour's turn keeps its room after it. A lease outlives no more than two hours of
// counters, and is given back in the counter it was claimed in.
func (c *Charge) claimLease(ctx context.Context, limit int64) bool {
	l := &lease{name: c.name("par"), idx: c.b.o.Now().UnixNano() / int64(hour)}
	if c.b.o.Counters.ClaimWithPrevious(ctx, l.name, l.idx, leaseTTL(), 1, limit) == 0 {
		return false
	}
	c.lease = l
	return true
}

// giveLease gives the lease back, if one is held.
func (c *Charge) giveLease(ctx context.Context) {
	c.mu.Lock()
	l := c.lease
	c.lease = nil
	c.mu.Unlock()
	if l != nil {
		c.b.o.Counters.Release(context.WithoutCancel(ctx), l.name, l.idx, leaseTTL(), 1)
	}
}

// takePaced holds one of the replica's paced transfers (Q-BAS-551): at most half of its request slots, so that transfers slowed
// to their subjects' figures leave the other callers room. A transfer beyond waits as for a lease and is then refused; the
// refusal is the replica's, so it counts in no figure and no usage of the subject.
func (c *Charge) takePaced(ctx context.Context) *Refusal {
	bound := max(int64(c.b.o.MaxInFlight/2), 1)
	claim := func() bool {
		if c.b.paced.Add(1) <= bound {
			return true
		}
		c.b.paced.Add(-1)
		return false
	}
	if claim() || c.wait(ctx, claim) {
		return nil
	}
	if c.b.o.Metrics != nil {
		c.b.o.Metrics.BudgetEvents.WithLabelValues(FigureParallelTransfers, metrics.BudgetLimited).Inc()
	}
	return &Refusal{Code: CodeTooManyParallelTransfers, Figure: FigureParallelTransfers, RetryAfter: time.Second, Replica: true}
}

// Served counts n bytes moved for the caller: written to it from the cache, or passed on to it from the main installation (uncached);
// and the uncached bytes the Bastion read for it, whether it receives them or not: a fill it leads, a document, the GET of a HEAD
// (Q-BAS-182330, Q-BAS-549). The counters are raised once a mebibyte and at the end ([Charge.Flush]).
func (c *Charge) Served(ctx context.Context, cached bool, n int64) {
	if n <= 0 {
		return
	}
	c.mu.Lock()
	if cached {
		c.cached += n
	} else {
		c.uncached += n
	}
	full := c.cached+c.uncached >= flushBytes
	c.mu.Unlock()
	if full {
		c.Flush(ctx)
	}
}

// Flush adds the counted bytes to the hour and day counters and the usage. It gives back no lease and may be called at any time, also
// after the request ended, by a fill that outlived it.
func (c *Charge) Flush(ctx context.Context) {
	c.mu.Lock()
	cached, uncached := c.cached, c.uncached
	c.cached, c.uncached = 0, 0
	c.mu.Unlock()
	if cached+uncached == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	c.usage(usage.Delta{Cached: cached, Uncached: uncached})
	if cached > 0 && value(c.fig.CachedBytesPerHour) > 0 {
		c.estimate(ctx, "cac", hour, cached)
	}
	if uncached > 0 && value(c.fig.UncachedBytesPerHour) > 0 {
		c.estimate(ctx, "unc", hour, uncached)
	}
	if value(c.fig.BytesPerDay) > 0 {
		c.estimate(ctx, "day", day, cached+uncached)
	}
}

// Refused counts a refused request of the subject (R-LIM-008: a refusal of the decision point or a failed credential, never a
// refusal of a figure), and blocks the subject once its refused requests of the hour pass refusedPerHour (R-LIM-025).
func (c *Charge) Refused(ctx context.Context) {
	if c.refused {
		return
	}
	c.refused = true
	c.usage(usage.Delta{Refused: 1})
	limit := value(c.fig.RefusedPerHour)
	if limit <= 0 {
		return
	}
	est, _, _, _ := c.estimate(ctx, "ref", hour, 1)
	if est <= float64(limit) {
		return
	}
	if c.decide(ctx, &Refusal{Code: CodeCallerBlocked, Figure: FigureRefusedPerHour, Limit: limit, Window: hour}) == nil {
		return
	}
	now := c.b.o.Now()
	idx := blockIndex(now)
	until := time.Unix(0, (idx+2)*int64(BlockWindow)).UTC()
	ctx = context.WithoutCancel(ctx)
	// The count's entry goes before the block: a failure between the two leaves the count high, never low.
	if c.s.Address != "" && c.b.o.Counts != nil {
		c.b.o.Counts.Blocked(ctx, c.s.Address, until)
	}
	if c.b.o.Counters.Claim(ctx, c.name("blk"), idx, 2*BlockWindow+time.Minute, 1, 1) == 0 {
		return // blocked already
	}
	if c.b.o.Metrics != nil {
		c.b.o.Metrics.Blocks.WithLabelValues(metrics.BlockRefusedRequests).Inc()
	}
	if c.s.Address != "" {
		c.b.mu.Lock()
		if len(c.b.blocks) < 10*maxBlocks {
			c.b.blocks[c.s.Address] = iface.StatusBlock{
				Address: canonical(c.s.Address), Until: until, Reason: metrics.BlockRefusedRequests,
			}
		}
		c.b.mu.Unlock()
	}
	c.b.o.Log.Info("bastion caller blocked", "subject", c.s.Key, "refused", int64(est))
}

// canonical writes an address key as the canonical prefix the status carries: an IPv4 address as its /32.
func canonical(addrKey string) string {
	if p, err := netip.ParsePrefix(addrKey); err == nil {
		return p.Masked().String()
	}
	if a, err := netip.ParseAddr(addrKey); err == nil {
		return netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()).String()
	}
	return addrKey
}

// End ends the charge: the bytes not yet counted are counted, the lease and the paced slot are given back. It may be called again.
func (c *Charge) End(ctx context.Context) {
	c.Flush(ctx)
	c.giveLease(ctx)
	c.mu.Lock()
	paced := c.pace != nil
	c.pace = nil
	c.mu.Unlock()
	if paced {
		c.b.paced.Add(-1)
	}
}

// Pace waits until n bytes of the transfer may be written (Q-BAS-330) and returns how long it waited. It paces only an admitted
// transfer in Enforce whose figure is set; everything else is written at once.
func (c *Charge) Pace(ctx context.Context, n int) time.Duration {
	c.mu.Lock()
	p := c.pace
	c.mu.Unlock()
	if p == nil || n <= 0 {
		return 0
	}
	return p.take(ctx, int64(n))
}

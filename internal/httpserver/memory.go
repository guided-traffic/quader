package httpserver

import (
	"context"
	"math"
	"runtime"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Reasons of a request the in-flight stage refused (quader_http_requests_shed_total).
const (
	ShedInFlight    = "in_flight"    // the endpoint's max_in_flight
	ShedMemorySlots = "memory_slots" // the replica's memory charges
	ShedWorkShare   = "work_share"   // one holder's share of the replica's memory charges
	ShedHeap        = "heap"         // the live heap at the high-water mark
	ShedKernel      = "kernel"       // the kernel's memory of the replica at its high-water mark
)

// High- and low-water marks of the memory guard, shares of the Go memory limit
// (Q-ARCH-240). The start checks that a replica's retained memory stays below the
// low-water mark (Q-HA-508).
const (
	memoryHighWater = 0.80
	MemoryLowWater  = 0.70
)

// MemorySampleInterval is how often the guard reads the heap. The live heap
// changes only at a GC cycle, which near the limit comes every few milliseconds.
const MemorySampleInterval = 50 * time.Millisecond

// WorkWait is how long a charge of a request's own work memory waits for room
// before the request is refused (Ticket.ChargeWork, Q-ARCH-1080): as long as an
// avatar waits for a decoding slot.
const WorkWait = 2 * time.Second

// WorkShare is the part of the guard's budget the work charges made in one holder's name hold together at most (Ticket.ChargeWorkFor,
// Q-BAS-37540): a quarter, so that three quarters stay for every other caller of the replica.
const WorkShare = 4

// FlightWait is how long a charge of a remote's fetch waits for room before the
// fetch, or the attempt of a job, ends with the same refusal (Flight,
// Q-ARCH-1566): below the wait of other replicas for a fetch's flight
// (proxy.fetch_wait_timeout_seconds, 120 s).
const FlightWait = 30 * time.Second

// HeapGateStuck is how long the heap gate may stay closed on retained memory before the replica reports itself not live
// (MemoryGuard.HeapGateProgress, Q-ARCH-40700). It is above what passes by itself: an idle connection leaves after
// server.idle_timeout (2 minutes), a fetch's wait for room ends after FlightWait.
const HeapGateStuck = 5 * time.Minute

// memoryRecheck is how long a closed gate waits for a GC cycle before it runs
// one: once the load stops nothing allocates, and the live heap of the last
// cycle would keep the gate closed until the runtime's forced GC two minutes on.
const memoryRecheck = time.Second

// MemoryGuard bounds what the client listeners of one replica admit by its
// memory (R-ARCH-005 step 4, Q-ARCH-240, Q-ARCH-328). Every endpoint's chain
// shares it.
//
//   - Charges: a request is charged what it may hold, a download of a large
//     object (RequestBytes), when it is admitted and until it ends. A download
//     that knows its size hands back the difference at once (Ticket.Settle), so
//     what a long transfer holds is what it uses, and the readers it opens one
//     after the other never pass the admission charge. A request is refused when the
//     charges of the admitted requests plus the bytes the caches hold would pass
//     the high-water mark of the Go memory limit. It bounds a burst that arrives
//     faster than a GC cycle can show it. A charge grows after the admission only
//     for readers open together, beyond the one the admission paid for.
//   - Work: what a request's own work holds beside its download, the parse of
//     a manifest or the decode of an image, is charged before the work starts
//     and given back when it ends (Ticket.ChargeWork, Q-ARCH-1080). A charge
//     that does not fit, or meets a closed heap gate, waits up to WorkWait for
//     room and then refuses the request as the door does. Charges made in a
//     holder's name (Ticket.ChargeWorkFor, Q-BAS-37540) hold at most a share
//     of the budget together; a charge beyond it waits and is refused alike.
//   - Flights: a remote's fetch outlives the request that started it and holds
//     a ticket of its own (Flight, Q-ARCH-1566), which charges its work alone.
//     It waits up to FlightWait, and one flight at a time may pass the free
//     share, so that a document larger than what is free is still read; the
//     door refuses new requests while it does. A job's run holds such a ticket
//     too, on a worker without a door as well (Q-ARCH-179560), and each of its
//     steps a part of it (Ticket.ChargeScope).
//   - Heap: while the live heap and the goroutine stacks are at the high-water
//     mark, no request is admitted, until they fall below the low-water mark. It
//     bounds what the charges do not see, such as a cache that grew after its
//     requests were admitted.
//   - Kernel: while the memory the kernel charges to the replica's cgroup beside
//     the Go runtime (the socket buffers of its connections and the kernel's own
//     memory) is at the high-water mark of the share the Go memory limit leaves
//     of the container's, no request is admitted, until it falls below the
//     low-water mark (Q-ARCH-500). It bounds the send queues of downloads whose
//     clients do not read, which no charge and no heap reading sees.
type MemoryGuard struct {
	budget    int64 // the high-water mark in bytes
	perSlot   int64 // what a download of a large object holds: the charge at admission
	overhead  int64 // what a download holds besides its buffer and window
	high, low uint64
	used      atomic.Int64 // charges of the admitted requests
	held      atomic.Int64 // bytes the caches held at the last sample
	heapShut  atomic.Bool  // the heap gate is closed
	kernShut  atomic.Bool  // the kernel gate is closed
	// retained is since when the closed heap gate is held by memory no request accounts for; nil while it is not.
	retained  atomic.Pointer[time.Time]
	read      func() (heap, cycles uint64)
	readHeld  func() int64
	readKern  func() (int64, error)
	kernHigh  int64        // the kernel share's high-water mark in bytes
	kernMarks [2]uint64    // the same high-water mark and the low-water mark, for the gate
	kernPer   int64        // what one request may make the kernel hold: its connection's send buffer
	kernUsed  atomic.Int64 // kernel charges of the admitted requests
	kernExtra atomic.Int64 // what the kernel held beyond the charges at the last sample
	roomMu    sync.Mutex
	room      chan struct{} // closed when kernel room may have come free
	workRoom  chan struct{} // closed when room for a work charge may have come free
	waiting   atomic.Int32  // work charges waiting for room
	workWait  time.Duration // WorkWait; a test shortens it
	workShare int64         // what the charges of one holder hold together at most
	holdersMu sync.Mutex
	holders   map[string]int64 // what each holder's charges hold now; no entry for one that holds nothing
	// flightWait is FlightWait; a test shortens it. pass is the flight whose charges may exceed the free share, until it holds none.
	flightWait time.Duration
	pass       atomic.Pointer[Ticket]
	onSlots    func(slots int)
	slots      int
	onChange   func(gate string, closed bool, bytes uint64)
	onError    func(error)
	collect    func()
	now        func() time.Time

	// The sampling goroutine's own state.
	cycles    uint64
	lastCycle time.Time
}

// MemoryGuardConfig configures NewMemoryGuard.
type MemoryGuardConfig struct {
	// Limit is the Go memory limit in bytes (debug.SetMemoryLimit).
	Limit int64
	// RequestBytes is what a download of a large object holds: the charge at
	// admission and the unit in which Slots and InUse count.
	RequestBytes int64
	// Overhead is what a download holds besides its buffer and receive window:
	// the connection, the goroutine stacks, the request. It is what a settled
	// request keeps charged on top of its download. Zero, or more than
	// RequestBytes, settles to RequestBytes.
	Overhead int64
	// Held returns the bytes the replica's caches hold now; nil holds none. It
	// is read at each sample, not per request.
	Held func() int64
	// Read returns the live heap plus the goroutine stacks and the number of
	// completed GC cycles; nil reads them from runtime/metrics.
	Read func() (heap, cycles uint64)
	// Kernel returns the bytes the kernel charges to the replica's cgroup beside
	// the Go runtime: its socket buffers and its own memory (Q-ARCH-500). nil, or
	// a KernelBudget <= 0, means no kernel gate.
	Kernel func() (int64, error)
	// KernelBudget is the share of the container's memory limit that the Go
	// memory limit leaves to the kernel: the container's limit less Limit.
	KernelBudget int64
	// KernelRequestBytes is what one request may make the kernel hold: the send
	// buffer of its connection. Every admitted request is charged it against the
	// high-water mark of KernelBudget, beside what the kernel held beyond the
	// charges at the last sample; zero charges nothing.
	KernelRequestBytes int64
	// OnChange is called when a gate closes or opens: ShedHeap with the heap
	// read, ShedKernel with the kernel's bytes.
	OnChange func(gate string, closed bool, bytes uint64)
	// OnError is called when Kernel fails; the kernel gate keeps its state.
	OnError func(error)
	// OnSlots is called when Slots changes, which the caches' bytes cause.
	OnSlots func(slots int)
	// Now replaces time.Now; tests set it.
	Now func() time.Time
}

// NewMemoryGuard returns the guard for a limit; nil when no limit is known
// (Limit <= 0 or math.MaxInt64), which admits everything.
func NewMemoryGuard(c MemoryGuardConfig) *MemoryGuard {
	if c.Limit <= 0 || c.Limit == math.MaxInt64 || c.RequestBytes <= 0 {
		return nil
	}
	high := memoryHighWater * float64(c.Limit)
	g := &MemoryGuard{
		budget: int64(high), perSlot: c.RequestBytes, overhead: c.Overhead,
		high: uint64(high), low: uint64(MemoryLowWater * float64(c.Limit)),
		read: c.Read, readHeld: c.Held, onSlots: c.OnSlots, onChange: c.OnChange, onError: c.OnError, collect: runtime.GC, now: time.Now,
		workWait: WorkWait, workShare: int64(high) / WorkShare, holders: map[string]int64{}, flightWait: FlightWait,
	}
	if c.Kernel != nil && c.KernelBudget > 0 {
		g.readKern = c.Kernel
		g.kernHigh = int64(memoryHighWater * float64(c.KernelBudget))
		g.kernMarks = [2]uint64{uint64(memoryHighWater * float64(c.KernelBudget)), uint64(MemoryLowWater * float64(c.KernelBudget))}
		g.kernPer = max(c.KernelRequestBytes, 0)
	}
	if g.overhead <= 0 || g.overhead > g.perSlot {
		g.overhead = g.perSlot
	}
	if g.read == nil {
		g.read = readHeap
	}
	if c.Now != nil {
		g.now = c.Now
	}
	return g
}

// avail is what the admitted requests may hold together: the high-water mark
// less what the caches held at the last sample.
func (g *MemoryGuard) avail() int64 { return g.budget - g.held.Load() }

// kernAvail is what the admitted requests may make the kernel hold together: its
// high-water mark less what it held beyond their charges at the last sample.
func (g *MemoryGuard) kernAvail() int64 { return g.kernHigh - g.kernExtra.Load() }

// Slots is the number of downloads of a large object the guard admits at once
// beside what the caches hold, at least 1; 0 for a nil guard.
func (g *MemoryGuard) Slots() int {
	if g == nil {
		return 0
	}
	return int(max(1, g.avail()/g.perSlot))
}

// Writers is the number of responses whose send buffers the kernel's share holds
// at once beside what the kernel holds beyond the charges, at least 1; 0 without
// a kernel charge (Q-ARCH-500).
func (g *MemoryGuard) Writers() int {
	if g == nil || g.kernPer == 0 {
		return 0
	}
	return int(max(1, g.kernAvail()/g.kernPer))
}

// InUse is what the admitted requests hold, in downloads of a large object,
// rounded up; 0 for a nil guard.
func (g *MemoryGuard) InUse() int {
	if g == nil {
		return 0
	}
	return int((g.used.Load() + g.perSlot - 1) / g.perSlot)
}

// charge adds n to what the admitted requests hold if it fits. A request is
// always admitted when nothing else is held, so a limit smaller than one
// request still serves one at a time.
func (g *MemoryGuard) charge(n int64) bool {
	for {
		u := g.used.Load()
		if u+n > g.avail() && u > 0 {
			return false
		}
		if g.used.CompareAndSwap(u, u+n) {
			return true
		}
	}
}

// chargeKernel adds a response's kernel charge if it fits beside what the kernel
// held beyond the charges at the last sample; like charge, a response alone
// always fits.
func (g *MemoryGuard) chargeKernel() bool {
	for {
		u := g.kernUsed.Load()
		if u+g.kernPer > g.kernAvail() && u > 0 {
			return false
		}
		if g.kernUsed.CompareAndSwap(u, u+g.kernPer) {
			return true
		}
	}
}

// chargeWork adds n to what the admitted requests hold if it fits beside them;
// own is what the charging request holds already, so a request that is alone
// on the replica always gets its charge, as at the door.
func (g *MemoryGuard) chargeWork(n, own int64) bool {
	for {
		u := g.used.Load()
		if u+n > g.avail() && u > own {
			return false
		}
		if g.used.CompareAndSwap(u, u+n) {
			return true
		}
	}
}

// hold takes a charge of n bytes in the name of holder if it fits into the holder's share and take gets it of the replica; short is the
// reason it did not. own is what the charging request holds in that name already, so the only request of a holder is never refused for
// the share, as one alone on the replica is not. Both are one step: a charge that finds no room on the replica never stands in the way of
// another one of its holder, which nothing would wake.
func (g *MemoryGuard) hold(holder string, n, own int64, take func(int64) bool) (short string) {
	g.holdersMu.Lock()
	defer g.holdersMu.Unlock()
	if sum := g.holders[holder]; sum+n > g.workShare && sum > own {
		return ShedWorkShare
	}
	if !take(n) {
		return ShedMemorySlots
	}
	g.holders[holder] += n
	return ""
}

// unhold takes n off what the holder's charges hold.
func (g *MemoryGuard) unhold(holder string, n int64) {
	g.holdersMu.Lock()
	defer g.holdersMu.Unlock()
	if g.holders[holder] -= n; g.holders[holder] <= 0 {
		delete(g.holders, holder)
	}
}

// chargeFlight adds n to what is held for the work of the flight t: where it
// fits, else past the free share if no other flight does so (Q-ARCH-1566). A
// flight that does so waits for the ones started under it, which therefore may
// too; and what a run is handed is charged to the run while its step holds the
// pass (Q-ARCH-192350): the run takes the pass with it, so the step's end leaves
// no charge past the free share without it.
func (g *MemoryGuard) chargeFlight(t *Ticket, n int64) bool {
	for {
		u := g.used.Load()
		if u+n > g.avail() {
			break
		}
		if g.used.CompareAndSwap(u, u+n) {
			return true
		}
	}
	if !g.passFree(t) {
		return false
	}
	g.used.Add(n)
	return true
}

// passFree reports whether the flight t may charge past the free share, and makes it the flight that does where none or a part of t does.
func (g *MemoryGuard) passFree(t *Ticket) bool {
	for {
		holder := g.pass.Load()
		if holder != nil && t.under(holder) {
			return true
		}
		if holder != nil && !holder.under(t) {
			return false
		}
		if g.pass.CompareAndSwap(holder, t) {
			return true
		}
	}
}

// workRoomCh returns a channel that is closed when a charge is given back, the
// caches' bytes fall or the heap gate opens.
func (g *MemoryGuard) workRoomCh() <-chan struct{} {
	g.roomMu.Lock()
	defer g.roomMu.Unlock()
	if g.workRoom == nil {
		g.workRoom = make(chan struct{})
	}
	return g.workRoom
}

// wakeWork closes the channel workRoomCh handed out, so the work charges that
// wait for room try again; it costs one atomic read while none waits.
func (g *MemoryGuard) wakeWork() {
	if g.waiting.Load() == 0 {
		return
	}
	g.roomMu.Lock()
	defer g.roomMu.Unlock()
	if g.workRoom != nil {
		close(g.workRoom)
		g.workRoom = nil
	}
}

// kernelRoom returns a channel that is closed when a kernel charge is given back
// or a sample has moved what the kernel holds beyond the charges.
func (g *MemoryGuard) kernelRoom() <-chan struct{} {
	g.roomMu.Lock()
	defer g.roomMu.Unlock()
	if g.room == nil {
		g.room = make(chan struct{})
	}
	return g.room
}

// wakeWriters closes the channel kernelRoom handed out, so the responses that
// wait for room try again.
func (g *MemoryGuard) wakeWriters() {
	g.roomMu.Lock()
	defer g.roomMu.Unlock()
	if g.room != nil {
		close(g.room)
		g.room = nil
	}
}

// Ticket is what one admitted request, the flight of a remote's fetch or the
// run of a job holds of the guard.
type Ticket struct {
	g        *MemoryGuard
	flight   bool                // a flight's: no admission charge, chargeFlight for its work
	onShed   func(reason string) // the chain's count of a refused request
	mu       sync.Mutex
	held     int64            // what the request is charged now
	work     int64            // what the request's own work is charged now (ChargeWork)
	named    map[string]int64 // the part of work charged in a holder's name (ChargeWorkFor)
	kern     int64            // what the request is charged of the kernel's share
	open     int64            // the costs of the readers open now
	readers  int
	settled  bool
	released bool
	within   *Ticket              // the flight this one is a part of, or was started under
	parts    map[*Ticket]struct{} // the parts that have not ended (ChargeScope)
}

// resize moves the charge to what the request holds now: the admission charge
// until the first Settle, then the overhead plus the readers open right now,
// which for one reader at a time never passes the admission charge. mu is held.
func (t *Ticket) resize() {
	if !t.settled {
		return
	}
	want := t.g.overhead + t.open
	if t.readers <= 1 {
		want = min(want, t.g.perSlot)
	}
	t.g.used.Add(want - t.held)
	if want < t.held {
		t.g.wakeWork()
	}
	t.held = want
}

// Settle tells the guard that the request opened a reader whose buffer and
// receive window take n bytes (blob.DownloadCost): the request is charged that
// and the overhead instead of a download of a large object. The returned
// function, called when the reader is closed, takes the n bytes off again, so
// objects read one after the other never pass the admission charge and readers
// open together are charged together. Nothing is charged to a request that has
// ended. A nil ticket and a flight's charge nothing.
func (t *Ticket) Settle(n int64) (undo func()) {
	if t == nil || t.flight || n < 0 {
		return func() {}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return func() {}
	}
	t.settled = true
	t.open += n
	t.readers++
	t.resize()
	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.released {
				return
			}
			t.open -= n
			t.readers--
			t.resize()
		})
	}
}

// release gives back everything the request holds, and later Settles charge
// nothing. The parts of a flight's ticket that have not ended end with it.
func (t *Ticket) release() {
	for part := range t.end() {
		part.release()
	}
}

// end is release for the ticket alone and returns the parts it leaves to end.
func (t *Ticket) end() (parts map[*Ticket]struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	parts, t.parts = t.parts, nil
	t.g.used.Add(-t.held - t.work)
	kern := t.kern
	t.g.kernUsed.Add(-kern)
	for holder, n := range t.named {
		t.g.unhold(holder, n)
	}
	t.held, t.work, t.named, t.kern, t.released = 0, 0, nil, 0, true
	t.g.pass.CompareAndSwap(t, nil)
	t.g.wakeWork()
	if kern > 0 {
		t.g.wakeWriters()
	}
	return parts
}

// ChargeScope implements workmem.ScopeCharger: a flight's ticket hands out a
// ticket of its own for one step of its work, which ends with the step or with
// the flight (Q-ARCH-179560). A part may pass the free share on its own, so steps
// that run side by side do not do so together, and it gives the pass back when
// it holds nothing. A request's ticket is its own scope: a request is one step.
func (t *Ticket) ChargeScope() (_ workmem.Charger, end func()) {
	if t == nil || !t.flight {
		return t, func() {}
	}
	part := &Ticket{g: t.g, flight: true, within: t}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		part.released = true
		return part, func() {}
	}
	if t.parts == nil {
		t.parts = map[*Ticket]struct{}{}
	}
	t.parts[part] = struct{}{}
	return part, func() {
		t.mu.Lock()
		delete(t.parts, part)
		t.mu.Unlock()
		part.release()
	}
}

// under reports whether t is o, a part of it or a fetch started under it.
func (t *Ticket) under(o *Ticket) bool {
	for ; t != nil; t = t.within {
		if t == o {
			return true
		}
	}
	return false
}

// ChargeWork charges n bytes that the request's own work holds beside its
// download, a parse or a decode, before the work starts (Q-ARCH-1080): the guard
// sees what the work will hold, so no load passes the replica's limit unseen
// (Q-ARCH-328). A charge that does not fit beside the admitted requests and the
// caches, or that meets a closed heap gate, waits for room up to WorkWait, a
// flight's up to FlightWait; then it is refused as at the door, 503 server_busy
// with Retry-After: 1, and a request is counted as shed. release gives the n
// bytes back once the work's memory is garbage. A nil ticket, a charge of
// nothing and a request that has ended charge nothing; ctx's error is returned
// when the request ends while it waits.
func (t *Ticket) ChargeWork(ctx context.Context, n int64) (release func(), err error) {
	return t.ChargeWorkFor(ctx, "", n)
}

// ChargeWorkFor is ChargeWork in the name of holder, "" for none (Q-BAS-37540). What the charges of one holder hold together, over all
// its requests, is at most the guard's budget divided by WorkShare; a charge beyond it waits and is refused as one that finds no room,
// and is counted as ShedWorkShare. A request that alone holds something in the holder's name always gets its charge.
func (t *Ticket) ChargeWorkFor(ctx context.Context, holder string, n int64) (release func(), err error) {
	if t == nil || n <= 0 {
		return func() {}, nil
	}
	charged, short := t.tryWork(holder, n)
	if short == "" {
		return t.workRelease(holder, n, charged), nil
	}
	g, wait := t.g, t.g.workWait
	if t.flight {
		wait = g.flightWait
	}
	g.waiting.Add(1)
	defer g.waiting.Add(-1)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		room := g.workRoomCh()
		if charged, short = t.tryWork(holder, n); short == "" {
			return t.workRelease(holder, n, charged), nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-room:
		case <-timer.C:
			short = t.shed(short)
			detail := "The replica is at the limit of what its memory holds; retry."
			if short == ShedWorkShare {
				detail = "Other requests of the same caller or repository hold their share of the replica's memory; retry when one of them has ended."
			}
			return nil, errs.E(errs.Unavailable, CodeServerBusy, detail, errs.WithRetryAfter(time.Second))
		}
	}
}

// ChargeWorkNow implements workmem.NowCharger: ChargeWork for work that must not
// wait, a transaction's (Q-CONDA-60770). It takes the n bytes when there is room
// now; when there is none ok is false, and a request is counted as shed.
func (t *Ticket) ChargeWorkNow(n int64) (release func(), ok bool) {
	if t == nil || n <= 0 {
		return func() {}, true
	}
	charged, short := t.tryWork("", n)
	if short != "" {
		t.shed(short)
		return nil, false
	}
	return t.workRelease("", n, charged), true
}

// shed counts the request of a refused work charge and returns the reason it is
// counted under: short, or the heap's while its gate is closed. A flight's
// counts nothing.
func (t *Ticket) shed(short string) (reason string) {
	if t.g.heapShut.Load() {
		short = ShedHeap
	}
	if t.onShed != nil {
		t.onShed(short)
	}
	return short
}

// tryWork takes a work charge of n bytes in the name of holder if the heap
// gate is open and the charge fits; short is the reason it was not taken, a
// Shed constant. A request that has ended is charged nothing, for no reason.
func (t *Ticket) tryWork(holder string, n int64) (charged bool, short string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.released:
		return false, ""
	case t.g.heapShut.Load():
		return false, ShedHeap
	case holder == "":
		if !t.take(n) {
			return false, ShedMemorySlots
		}
	default:
		if short = t.g.hold(holder, n, t.named[holder], t.take); short != "" {
			return false, short
		}
		if t.named == nil {
			t.named = map[string]int64{}
		}
		t.named[holder] += n
	}
	t.work += n
	return true, ""
}

// take is the guard's charge of n bytes by the ticket's rule. mu is held.
func (t *Ticket) take(n int64) bool {
	if t.flight {
		return t.g.chargeFlight(t, n)
	}
	return t.g.chargeWork(n, t.held+t.work)
}

// workRelease returns the function that gives a work charge back: once, and
// nothing after the request has ended, whose release gave everything back.
func (t *Ticket) workRelease(holder string, n int64, charged bool) func() {
	if !charged {
		return func() {}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.released {
				return
			}
			t.work -= n
			t.g.used.Add(-n)
			if holder != "" {
				t.named[holder] -= n
				t.g.unhold(holder, n)
			}
			if t.work == 0 {
				t.g.pass.CompareAndSwap(t, nil)
			}
			t.g.wakeWork()
		})
	}
}

// waitKernel charges the send buffer of the request's connection against the
// kernel's share before the response's first byte (Q-ARCH-500), and waits for
// room while the share is taken by the responses of other requests: a request
// that waits for the database, or does other work before it answers, holds
// nothing of the kernel's share, and none answers more than the share holds at
// once. It returns ctx's error when the request ends first. A nil ticket, a
// guard without a kernel charge and a charged or released ticket charge nothing.
func (t *Ticket) waitKernel(ctx context.Context) error {
	if t == nil || t.g.kernPer == 0 {
		return nil
	}
	for {
		room := t.g.kernelRoom()
		t.mu.Lock()
		if t.released || t.kern > 0 {
			t.mu.Unlock()
			return nil
		}
		if t.g.chargeKernel() {
			t.kern = t.g.kernPer
			t.mu.Unlock()
			return nil
		}
		t.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-room:
		}
	}
}

// The ticket rides in the request's context as its workmem.Charger, so that the
// formats and the avatar processor charge their work through that leaf.
var (
	_ workmem.HolderCharger = (*Ticket)(nil)
	_ workmem.NowCharger    = (*Ticket)(nil)
	_ workmem.ScopeCharger  = (*Ticket)(nil)
)

// SettleMemory is Ticket.Settle for the request of ctx; it does nothing for a
// context outside a request, one without a ticket, a flight's (Flight) or on a
// replica without a guard.
func SettleMemory(ctx context.Context, n int64) (undo func()) {
	t, _ := workmem.From(ctx).(*Ticket)
	return t.Settle(n)
}

// Flight returns ctx with a ticket of its own in place of the request's, for a
// remote's fetch, which outlives the request that started it and is read by
// others (Q-ARCH-1566), and for the run of a job (Q-ARCH-179560). The ticket holds
// no admission charge and settles nothing; it charges the work of the fetch or
// the run (Ticket.ChargeWork). end gives back what the work did not, may be
// called more than once, and later charges count nothing. A nil guard gives a
// ticket that charges nothing.
func (g *MemoryGuard) Flight(ctx context.Context) (_ context.Context, end func()) {
	if g == nil {
		return workmem.With(ctx, (*Ticket)(nil)), func() {}
	}
	t := &Ticket{g: g, flight: true}
	if from, _ := workmem.From(ctx).(*Ticket); from != nil && from.flight {
		t.within = from
	}
	return workmem.With(ctx, t), t.release
}

// Admit charges a request what a download of a large object holds; the send
// buffer of its connection is charged when its response starts (waitKernel).
// reason is empty when the request is admitted; release gives back everything it
// holds and must be called once. The ticket is nil for a nil guard.
func (g *MemoryGuard) Admit() (t *Ticket, release func(), reason string) {
	if g == nil {
		return nil, func() {}, ""
	}
	if g.heapShut.Load() {
		return nil, nil, ShedHeap
	}
	if g.kernShut.Load() {
		return nil, nil, ShedKernel
	}
	if !g.charge(g.perSlot) {
		return nil, nil, ShedMemorySlots
	}
	t = &Ticket{g: g, held: g.perSlot}
	return t, t.release, ""
}

// Run reads the heap every interval until ctx ends.
func (g *MemoryGuard) Run(ctx context.Context, every time.Duration) {
	if g == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		g.Sample()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Sample reads the caches' bytes, the heap and the kernel's bytes once and moves
// the gates: each closed at its high-water mark, open again below its low-water
// mark. A heap gate that has been closed for memoryRecheck without a GC cycle
// runs one, so it opens once the load is gone; the kernel's bytes fall without
// one, as the clients read or close. Only one goroutine samples: Run, or a test.
func (g *MemoryGuard) Sample() {
	room := false // a work charge that waits may fit now
	if g.readHeld != nil {
		n := g.readHeld()
		room = n < g.held.Swap(n)
	}
	shut := g.heapShut.Load()
	heap, cycles := g.read()
	if t := g.now(); cycles != g.cycles || g.lastCycle.IsZero() {
		g.cycles, g.lastCycle = cycles, t
	} else if g.heapShut.Load() && t.Sub(g.lastCycle) >= memoryRecheck {
		g.collect()
		g.lastCycle = t
		heap, g.cycles = g.read()
	}
	g.move(&g.heapShut, ShedHeap, heap, g.high, g.low)
	g.sampleRetained(heap)
	if room || shut && !g.heapShut.Load() {
		g.wakeWork()
	}
	g.sampleKernel()
	if n := g.Slots(); n != g.slots && g.onSlots != nil {
		g.slots = n
		g.onSlots(n)
	}
}

// sampleRetained notes since when the closed heap gate is held by memory no request accounts for: heap less the charges of the admitted
// requests and fetches reaches the low-water mark, so the gate stays closed when all of them have ended.
func (g *MemoryGuard) sampleRetained(heap uint64) {
	if !g.heapShut.Load() || heap < g.low+uint64(max(g.used.Load(), 0)) {
		g.retained.Store(nil)
		return
	}
	if g.retained.Load() == nil {
		t := g.now()
		g.retained.Store(&t)
	}
}

// HeapGateProgress is what the liveness watchdog reads of the heap gate (R-OPS-001, Q-ARCH-40700): now, or since when the gate is closed
// on retained memory, which only a restart frees. A gate that the admitted requests hold closed makes progress: they end.
func (g *MemoryGuard) HeapGateProgress() time.Time {
	if t := g.retained.Load(); t != nil {
		return *t
	}
	return g.now()
}

// sampleKernel reads the kernel's bytes, keeps what it holds beyond the charges
// of the admitted requests and moves the kernel gate. A failed reading changes
// nothing.
func (g *MemoryGuard) sampleKernel() {
	if g.readKern == nil {
		return
	}
	n, err := g.readKern()
	if err != nil {
		if g.onError != nil {
			g.onError(err)
		}
		return
	}
	extra := max(n-g.kernUsed.Load(), 0)
	if old := g.kernExtra.Swap(extra); extra < old {
		g.wakeWriters() // the room grew: the responses waiting for it try again
	}
	if n < 0 {
		n = 0
	}
	g.move(&g.kernShut, ShedKernel, uint64(n), g.kernMarks[0], g.kernMarks[1])
}

// move closes a gate at high and opens it again below low.
func (g *MemoryGuard) move(shut *atomic.Bool, gate string, v, high, low uint64) {
	was := shut.Load()
	now := was
	switch {
	case !was && v >= high:
		now = true
	case was && v < low:
		now = false
	}
	if now != was {
		shut.Store(now)
		if g.onChange != nil {
			g.onChange(gate, now, v)
		}
	}
}

// readHeap is the heap the last GC cycle marked live plus the goroutine stacks,
// and the number of completed GC cycles.
func readHeap() (heap, cycles uint64) {
	s := []metrics.Sample{{Name: "/gc/heap/live:bytes"}, {Name: "/memory/classes/heap/stacks:bytes"}, {Name: "/gc/cycles/total:gc-cycles"}}
	metrics.Read(s)
	u := func(i int) uint64 {
		if s[i].Value.Kind() == metrics.KindUint64 {
			return s[i].Value.Uint64()
		}
		return 0
	}
	return u(0) + u(1), u(2)
}

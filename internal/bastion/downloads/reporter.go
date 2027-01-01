package downloads

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/config"
)

// Sender sends a batch to the main installation; mainclient.Client implements it. A 2xx is nil.
type Sender interface {
	Downloads(ctx context.Context, req iface.DownloadsRequest) error
}

// Spool is the audit spool of the cache backend (R-BAS-039) and the markers of the running replicas beside it (R-BAS-140):
// cache.Backend implements it.
type Spool interface {
	SpoolWrite(ctx context.Context, replica string, jsonl []byte) error
	SpoolList(ctx context.Context) ([]cache.SpoolFile, error)
	SpoolRead(ctx context.Context, f cache.SpoolFile) ([]byte, error)
	SpoolDelete(ctx context.Context, f cache.SpoolFile) error
	RunMark(ctx context.Context, replica, id string) error
	RunList(ctx context.Context) ([]cache.RunMarker, error)
	RunUnmark(ctx context.Context, m cache.RunMarker) error
}

// DefaultAdoptEvery is how often a replica looks for spool files.
const DefaultAdoptEvery = 30 * time.Second

// ReporterOptions configure a [Reporter].
type ReporterOptions struct {
	// Config is bastion.audit: buffer_events, batch_size, flush_interval, spool_max_events.
	Config config.BastionAudit
	// Replica names the spool directory this replica writes to and is the replica of an event.
	Replica string
	Sender  Sender
	// Spool is the backend's audit spool; nil spools nothing, a drain drops what it cannot send, and no marker says that the replica runs.
	Spool Spool
	// Reachable tells whether the main installation is reachable (link.Link.Reachable); nil means always.
	Reachable func() bool
	// Claim takes the exclusive right to deliver one spool file, so that two replicas do not send the same
	// file (shared.FlightLock.TryAcquire with Valkey). nil, or a claim that fails, delivers without one.
	Claim   func(ctx context.Context, keyHash string) (held bool, release func(), err error)
	Metrics *metrics.Metrics
	Log     *slog.Logger
	// AdoptEvery is how often the spool is looked at; zero means [DefaultAdoptEvery].
	AdoptEvery time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Usage drains the usage counted since the last cut and Status returns the replica's state (R-LIM-045). Every flush sends both, also
	// while downloads are not recorded and without an event: the state with the first batch, the usage in parts of at most
	// iface.MaxUsageRows rows, one per batch (Q-BAS-552). nil sends neither, and a batch only when it holds events.
	Usage  func() iface.UsageReport
	Status func() iface.ReplicaStatus
}

// Reporter is the download buffer of a replica (R-BAS-016, R-BAS-039, Q-BAS-45). It implements [Buffer].
type Reporter struct {
	o   ReporterOptions
	log *slog.Logger
	now func() time.Time

	kick chan struct{}
	// run is the UUID of this start of the process: the name of its marker and the stream of its batches' numbers.
	run  string
	runs runs

	sendMu sync.Mutex // one send at a time: the flush loop, the drain
	// usage are the parts of the usage's last cut no batch carries yet, sequence the number of the last batch cut (Q-BAS-30161). Both are
	// guarded by sendMu.
	usage    []iface.UsageReport
	sequence int64

	mu     sync.Mutex
	enable bool
	// waiting is the numbered batch that was sent last and has no answer yet, nil for none: its events, its dropped count and its usage
	// have left the buffer, and it is sent again as it is. Only the holder of sendMu sets another one.
	waiting *iface.DownloadsRequest
	events  []iface.DownloadEvent
	// dropped counts the events lost since droppedSince that no batch carries yet.
	dropped      int
	droppedSince time.Time
	drained      bool
	// looked: the markers of the running replicas were read once, so a report can say what an ended replica lost.
	looked bool
	// served is the count of the downloads served from the cache per content (R-BAS-140), kept whatever recordDownloads says.
	served served
}

var _ Buffer = (*Reporter)(nil)

// NewReporter returns a buffer that sends nothing until [Reporter.SetEnabled] says recordDownloads.
func NewReporter(o ReporterOptions) *Reporter {
	if o.AdoptEvery <= 0 {
		o.AdoptEvery = DefaultAdoptEvery
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Reachable == nil {
		o.Reachable = func() bool { return true }
	}
	return &Reporter{o: o, log: o.Log.With("component", "downloads"), now: o.Now, kick: make(chan struct{}, 1), run: eventID()}
}

// bufferedLocked is the number of events the main installation has not taken, those of the waiting batch included. r.mu is held.
func (r *Reporter) bufferedLocked() int {
	n := len(r.events)
	if r.waiting != nil {
		n += len(r.waiting.Events)
	}
	return n
}

func (r *Reporter) gaugeLocked() { r.o.Metrics.AuditBuffer.Set(float64(r.bufferedLocked())) }

// Add implements [Buffer].
func (r *Reporter) Add(e iface.DownloadEvent) {
	r.mu.Lock()
	if !r.drained {
		r.countLocked(e)
	}
	if !r.enable && e.LinkID == "" {
		// A download through a link is sent whatever the handshake says: the main installation counts it for the link's publisher,
		// who sees how often a link was used (R-BAS-139, storage.md R-STOR-113), and records it only where downloads are recorded.
		r.mu.Unlock()
		return
	}
	if r.drained || r.bufferedLocked() >= r.o.Config.BufferEvents {
		r.dropLocked(1, e.At)
		r.mu.Unlock()
		return
	}
	r.events = append(r.events, e)
	r.gaugeLocked()
	full := len(r.events) >= r.o.Config.BatchSize
	r.mu.Unlock()
	if full {
		select {
		case r.kick <- struct{}{}:
		default:
		}
	}
}

// dropLocked counts n lost events; since is the time of the oldest. r.mu is held.
func (r *Reporter) dropLocked(n int, since time.Time) {
	if n <= 0 {
		return
	}
	r.oweLocked(n, since)
	r.o.Metrics.AuditDropped.Add(float64(n))
	r.o.Metrics.AuditEvents.WithLabelValues(metrics.AuditDropped).Add(float64(n))
}

// oweLocked adds n lost events, the oldest at since, to the count the next batch reports. r.mu is held.
func (r *Reporter) oweLocked(n int, since time.Time) {
	if r.dropped == 0 {
		if since.IsZero() {
			since = r.now()
		}
		r.droppedSince = since.UTC()
	}
	r.dropped += n
}

// SetEnabled implements [Buffer]. Turning it off discards what is buffered: the main installation records
// nothing (R-BAS-016), so nothing is owed. The waiting batch loses its events and its dropped count too and keeps its number while it
// holds usage.
func (r *Reporter) SetEnabled(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.enable == on {
		return
	}
	r.enable = on
	if !on {
		r.events, r.dropped, r.droppedSince = nil, 0, time.Time{}
		if r.waiting != nil {
			rest := iface.DownloadsRequest{Stream: r.waiting.Stream, Sequence: r.waiting.Sequence, Events: []iface.DownloadEvent{}, Usage: r.waiting.Usage}
			if r.waiting = &rest; !rest.Counts() {
				r.waiting = nil
			}
		}
		r.gaugeLocked()
	}
}

// Enabled reports whether the buffer records events: the handshake said recordDownloads and the link's watcher has
// passed it on ([Reporter.SetEnabled]). The link marks itself handshaken before its watchers run, so an event added in
// between is discarded, as one before the handshake is.
func (r *Reporter) Enabled() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.enable
}

// Run implements [Buffer]: it flushes every flush interval and when a batch is full, and looks at the spool and at the
// markers of the running replicas.
func (r *Reporter) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); r.adoptLoop(ctx) }()
	go func() { defer wg.Done(); r.lookLoop(ctx) }()
	t := time.NewTicker(r.o.Config.FlushInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil
		case <-t.C:
		case <-r.kick:
		}
		r.flush(ctx)
	}
}

func (r *Reporter) adoptLoop(ctx context.Context) {
	t := time.NewTicker(r.o.AdoptEvery)
	defer t.Stop()
	for {
		if err := r.Adopt(ctx); err != nil && ctx.Err() == nil {
			r.log.Warn("the audit spool could not be delivered", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// next returns the batch a flush sends: the waiting one as it is, or, when none waits, the next one cut from the buffer, the dropped count
// and the first part of the usage, with the next number, which waits from now on (Q-BAS-30161). ok is false when there is nothing to
// count. r.sendMu is held.
func (r *Reporter) next() (req iface.DownloadsRequest, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waiting != nil {
		return *r.waiting, true
	}
	n := min(len(r.events), r.o.Config.BatchSize)
	req.Events = append(make([]iface.DownloadEvent, 0, n), r.events[:n]...)
	req.Dropped, req.DroppedSince = r.owedLocked()
	if len(r.usage) > 0 {
		req.Usage, r.usage = r.usage[0], r.usage[1:]
	}
	if !req.Counts() {
		return req, false
	}
	r.events = append(r.events[:0], r.events[n:]...)
	r.number(&req)
	w := req
	r.waiting = &w
	return req, true
}

// number gives a batch the next number of this process's stream. r.sendMu is held.
func (r *Reporter) number(req *iface.DownloadsRequest) {
	r.sequence++
	req.Stream, req.Sequence = r.run, r.sequence
}

// owedLocked takes the dropped count no batch carries yet, with its time. r.mu is held.
func (r *Reporter) owedLocked() (int, *time.Time) {
	n, since := r.dropped, r.droppedSince
	r.dropped, r.droppedSince = 0, time.Time{}
	if n == 0 {
		return 0, nil
	}
	return n, &since
}

// taken lets go of the waiting batch req, which the main installation took.
func (r *Reporter) taken(req iface.DownloadsRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waiting = nil
	r.gaugeLocked()
	r.o.Metrics.AuditEvents.WithLabelValues(metrics.AuditSent).Add(float64(len(req.Events)))
}

// rejected lets go of the waiting batch, which the main installation refused for good: its events are lost, and the next batch says so
// beside the loss this one reported. What a recording turned off meanwhile took out of it is owed to nobody.
func (r *Reporter) rejected() {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.waiting
	r.waiting = nil
	if w == nil {
		return
	}
	if w.Dropped > 0 {
		later, since := r.owedLocked()
		r.oweLocked(w.Dropped, *w.DroppedSince)
		if later > 0 {
			r.oweLocked(later, *since)
		}
	}
	if len(w.Events) > 0 {
		r.dropLocked(len(w.Events), w.Events[0].At)
	}
	r.gaugeLocked()
}

// permanent reports whether the main installation refused the batch itself, so that sending it again cannot
// help: 400, 413 or 422. Every other failure is retried (Q-BAS-78).
func permanent(err error) bool {
	var ae *mainclient.AnswerError
	if !errors.As(err, &ae) {
		return false
	}
	switch ae.Status {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return true
	}
	return false
}

// flush sends the buffer in batches while the main installation is reachable. After [Reporter.Drain] it sends nothing: an ordinary
// state behind the goodbye would read as a replica that runs again.
func (r *Reporter) flush(ctx context.Context) {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	r.mu.Lock()
	drained := r.drained
	r.mu.Unlock()
	if drained {
		return
	}
	r.flushLocked(ctx, false)
}

// flushLocked is a flush; leaving marks its state as the replica's last one (R-BAS-010). r.sendMu is held.
func (r *Reporter) flushLocked(ctx context.Context, leaving bool) (ok bool) {
	if !r.o.Reachable() {
		return false
	}
	// Every flush sends the usage and the state (R-LIM-045): the state with the first batch, the usage one part per batch beside the
	// events, so a flush sends at least one batch, whether or not it holds events (Q-BAS-552).
	idle, state := r.cutUsage()
	var status iface.ReplicaStatus
	if r.o.Status != nil {
		status = r.o.Status()
		status.Leaving = leaving
	}
	// The count of the downloads served from the cache goes one report per batch beside the events and the usage, the reports that
	// wait first (R-BAS-140); a report stays waiting until the main installation took it.
	served := r.servedParts(r.now())
	for ; ctx.Err() == nil && r.o.Reachable(); state = false {
		req, counts := r.next()
		if !counts && !state && len(served) == 0 {
			return true
		}
		if !counts && state {
			req.Usage = idle
		}
		if len(served) > 0 {
			p := served[0]
			p.SentAt, served = r.now().UTC(), served[1:]
			req.Served = &p
		}
		req.Status, status = status, iface.ReplicaStatus{}
		err := r.o.Sender.Downloads(ctx, req)
		switch {
		case err == nil:
			if counts {
				r.taken(req)
			}
			r.servedSent(req.Served)
		case permanent(err):
			// The main installation stored nothing of the batch; its usage part is lost, its served downloads are reported as lost, the
			// other parts are sent.
			r.log.Error("the main installation refused a batch of download events and usage; its events are counted as dropped", "events", len(req.Events), "usageRows", len(req.Usage.Rows), "error", err)
			if counts {
				r.rejected()
			}
			r.servedRefused(req.Served)
			if len(req.Events) == 0 && req.Usage.Empty() {
				return false // what is left of it is the loss it reported: the next flush reports it, not this one over and over
			}
		default:
			// Whether the main installation stored the batch is not known: its answer may be what was lost. The batch waits with its
			// number, which the main installation takes once.
			r.log.Debug("download events and usage could not be sent; they stay buffered", "events", len(req.Events), "error", err)
			return false
		}
	}
	return false
}

// cutUsage cuts the usage counted since the last cut into parts of at most iface.MaxUsageRows rows (Q-BAS-552), the overflow on the
// first; each goes with a batch of its own, which has the number. Nothing is cut while a part of the last cut waits, so an outage of any
// length holds one cut and one buffer. idle is a usage without rows, which the flush's first batch carries when it counts nothing else;
// reports is false without a source of usage. r.sendMu is held.
func (r *Reporter) cutUsage() (idle iface.UsageReport, reports bool) {
	if r.o.Usage == nil {
		return idle, false
	}
	r.mu.Lock()
	waits := len(r.usage) > 0 || (r.waiting != nil && !r.waiting.Usage.Empty())
	r.mu.Unlock()
	if waits {
		return idle, true
	}
	u := r.o.Usage()
	if u.Empty() {
		return u, true
	}
	for i := 0; i == 0 || i < len(u.Rows); i += iface.MaxUsageRows {
		p := iface.UsageReport{BucketSeconds: u.BucketSeconds, Rows: u.Rows[i:min(i+iface.MaxUsageRows, len(u.Rows))]}
		if i == 0 {
			p.Overflow = u.Overflow
		}
		r.usage = append(r.usage, p)
	}
	return idle, true
}

// Drain implements [Buffer]: it sends what is buffered while the main installation is reachable and spools the
// rest, at most bastion.audit.spool_max_events (R-BAS-039); the state it sends is the replica's goodbye (R-BAS-010); then the marker of the running replica goes (R-BAS-140). Calling it again
// does nothing.
func (r *Reporter) Drain(ctx context.Context) error {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	r.mu.Lock()
	if r.drained {
		r.mu.Unlock()
		return nil
	}
	// The drain reports the count of the served downloads whether or not its time came.
	r.served.due = time.Time{}
	r.mu.Unlock()
	r.flushLocked(ctx, true)

	r.mu.Lock()
	r.drained = true
	waiting, events := r.waiting, r.events
	r.waiting, r.events = nil, nil
	dropped, since := r.owedLocked()
	r.gaugeLocked()
	r.mu.Unlock()
	served := r.servedRest()
	var counted []iface.DownloadsRequest
	if waiting != nil {
		// As it was sent, but its usage, which is not spooled: the number says whether the main installation took it.
		if w := (iface.DownloadsRequest{Stream: waiting.Stream, Sequence: waiting.Sequence, Events: waiting.Events, Dropped: waiting.Dropped, DroppedSince: waiting.DroppedSince}); w.Counts() {
			counted = append(counted, w)
		}
	}
	if dropped > 0 {
		loss := iface.DownloadsRequest{Events: []iface.DownloadEvent{}, Dropped: dropped, DroppedSince: since}
		r.number(&loss)
		counted = append(counted, loss)
	}
	var err error
	if len(counted) > 0 || len(events) > 0 || len(served) > 0 {
		err = r.spool(ctx, counted, events, served)
	}
	return errors.Join(err, r.closeRun(ctx, err == nil || len(served) == 0))
}

// eventID returns a random UUID (RFC 9562, version 4): the ID of a spooled event, which every delivery of its line carries, so that
// the main installation records the event once however often the line is delivered (Q-BAS-546).
func eventID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand does not fail on supported platforms
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// spool writes one file of the audit spool, a batch per line: the numbered ones first and in their order (the batch without an answer, the
// loss no batch reported), then the events, each with its ID (Q-BAS-546), then the reports of the served downloads that were not taken,
// each with its ID (R-BAS-140). So every line is taken once however often it is delivered.
func (r *Reporter) spool(ctx context.Context, counted []iface.DownloadsRequest, events []iface.DownloadEvent, served []iface.ServedReport) error {
	m := r.o.Metrics
	room, total, dropped := r.o.Config.SpoolMaxEvents, len(events), 0
	for i := range counted {
		total += len(counted[i].Events)
		counted[i].Events = counted[i].Events[:min(len(counted[i].Events), room)]
		room -= len(counted[i].Events)
		dropped += counted[i].Dropped
	}
	events = events[:min(len(events), room)]
	keep := r.o.Config.SpoolMaxEvents - room + len(events)
	if r.o.Spool == nil {
		keep, counted, events = 0, nil, nil
	}
	lost := total - keep
	reqs := slices.DeleteFunc(counted, func(req iface.DownloadsRequest) bool { return !req.Counts() })
	for batch := range slices.Chunk(events, r.o.Config.BatchSize) {
		batch = slices.Clone(batch)
		for j := range batch {
			batch[j].ID = eventID()
		}
		reqs = append(reqs, iface.DownloadsRequest{Events: batch})
	}
	var servedN int64
	for i := range served {
		if r.o.Spool == nil {
			n, _ := lossOf(served[i])
			m.ServedDownloads.WithLabelValues(metrics.ServedLost).Add(float64(n))
			continue
		}
		servedN += sumServed(served[i])
		reqs = append(reqs, iface.DownloadsRequest{Events: []iface.DownloadEvent{}, Served: &served[i]})
	}
	if r.o.Spool == nil && len(served) > 0 {
		r.log.Error("downloads served from the cache were lost at shutdown: no spool", "reports", len(served))
	}
	var buf bytes.Buffer
	for _, req := range reqs {
		line, err := iface.Marshal(req)
		if err != nil {
			return fmt.Errorf("downloads: encoding the spool: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	if lost > 0 {
		m.AuditDropped.Add(float64(lost))
		m.AuditEvents.WithLabelValues(metrics.AuditDropped).Add(float64(lost))
		r.log.Error("download events were lost at shutdown: no spool, or more than spool_max_events", "events", lost)
	}
	if buf.Len() == 0 {
		return nil
	}
	if err := r.o.Spool.SpoolWrite(ctx, r.o.Replica, buf.Bytes()); err != nil {
		m.AuditDropped.Add(float64(keep))
		m.AuditEvents.WithLabelValues(metrics.AuditDropped).Add(float64(keep))
		for _, p := range served {
			n, _ := lossOf(p)
			m.ServedDownloads.WithLabelValues(metrics.ServedLost).Add(float64(n))
		}
		return fmt.Errorf("downloads: writing the audit spool: %w", err)
	}
	m.AuditEvents.WithLabelValues(metrics.AuditSpooled).Add(float64(keep))
	m.ServedDownloads.WithLabelValues(metrics.ServedSpooled).Add(float64(servedN))
	r.log.Info("download events spooled", "events", keep, "dropped", dropped, "servedReports", len(served))
	return nil
}

// Adopt implements [Buffer]: any replica delivers the files of the audit spool once the main installation is
// reachable and deletes each after a 2xx (R-BAS-039).
func (r *Reporter) Adopt(ctx context.Context) error {
	if r.o.Spool == nil {
		return nil
	}
	r.mu.Lock()
	done := r.drained
	r.mu.Unlock()
	if done || !r.o.Reachable() {
		return nil
	}
	files, err := r.o.Spool.SpoolList(ctx)
	if err != nil {
		return fmt.Errorf("downloads: listing the audit spool: %w", err)
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !r.o.Reachable() {
			return nil
		}
		if err := r.adoptFile(ctx, f); err != nil {
			return err
		}
	}
	return nil
}

func (r *Reporter) adoptFile(ctx context.Context, f cache.SpoolFile) error {
	if r.o.Claim != nil {
		sum := sha256.Sum256([]byte("audit-spool/" + f.Replica + "/" + f.Name))
		held, release, err := r.o.Claim(ctx, hex.EncodeToString(sum[:]))
		if err == nil {
			if !held {
				return nil // another replica delivers it
			}
			defer release()
		}
	}
	data, err := r.o.Spool.SpoolRead(ctx, f)
	if errors.Is(err, cache.ErrNotFound) {
		return nil // delivered by another replica meanwhile
	}
	if err != nil {
		return fmt.Errorf("downloads: reading spool file %s/%s: %w", f.Replica, f.Name, err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	progressed := false
	for i, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var req iface.DownloadsRequest
		if err := iface.DecodeStrict(bytes.NewReader(line), &req); err != nil {
			r.log.Error("a line of the audit spool does not decode and is skipped", "file", f.Name, "line", i+1, "error", err)
			continue
		}
		if req.Served != nil {
			// The report's times count by their distance to the time it is sent (R-BAS-140).
			req.Served.SentAt = r.now().UTC()
		}
		if err := r.o.Sender.Downloads(ctx, req); err != nil {
			if permanent(err) {
				r.log.Error("the main installation refused a spooled batch; it is skipped", "file", f.Name, "line", i+1, "events", len(req.Events), "error", err)
				r.o.Metrics.AuditEvents.WithLabelValues(metrics.AuditDropped).Add(float64(len(req.Events)))
				if req.Served != nil {
					// The next report of this replica says what was lost.
					n, last := lossOf(*req.Served)
					r.mu.Lock()
					r.loseLocked(n, last)
					r.mu.Unlock()
				}
				progressed = true
				continue
			}
			if progressed {
				r.keepRest(ctx, f, lines[i:])
			}
			return fmt.Errorf("downloads: delivering spool file %s/%s: %w", f.Replica, f.Name, err)
		}
		r.o.Metrics.AuditEvents.WithLabelValues(metrics.AuditSent).Add(float64(len(req.Events)))
		if req.Served != nil {
			r.o.Metrics.ServedDownloads.WithLabelValues(metrics.ServedSent).Add(float64(sumServed(*req.Served)))
		}
		progressed = true
	}
	if err := r.o.Spool.SpoolDelete(ctx, f); err != nil {
		return fmt.Errorf("downloads: deleting spool file %s/%s: %w", f.Replica, f.Name, err)
	}
	return nil
}

// keepRest replaces a file of which the first lines were delivered by one with the lines that were not, so that
// the next delivery does not send the first ones again. The lines are copied as they are, so their events keep their IDs: a crash
// between the write and the delete, or two replicas without a claim, deliver a line twice, and the main installation records each
// ID once (Q-BAS-546). The caller passes the line that failed first.
func (r *Reporter) keepRest(ctx context.Context, f cache.SpoolFile, rest [][]byte) {
	data := append(bytes.Join(rest, []byte("\n")), '\n')
	if err := r.o.Spool.SpoolWrite(ctx, r.o.Replica, data); err != nil {
		r.log.Warn("the undelivered rest of a spool file could not be saved; the whole file is sent again", "file", f.Name, "error", err)
		return
	}
	if err := r.o.Spool.SpoolDelete(ctx, f); err != nil {
		r.log.Warn("a spool file could not be deleted after its rest was saved", "file", f.Name, "error", err)
	}
}

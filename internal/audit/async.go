package audit

import (
	"context"
	"time"
)

// Record queues an event of an Async type. It never blocks and never fails the
// request (R-OPS-015): an event of the wrong type or an invalid event is logged
// as a programming error and skipped, deduplicated events are counted in memory,
// and a full buffer writes the log copy only and counts
// quader_audit_events_dropped_total.
func (w *Writer) Record(_ context.Context, ev Event) {
	t, ok := Lookup(ev.Type)
	if !ok || t.Mode != Async {
		w.app.Error("audit: Record called with an event that is not a registered async type", "type", ev.Type)
		return
	}
	if !w.wanted(ev) {
		return
	}
	now := w.now()
	at := now
	if !ev.At.IsZero() {
		at = ev.At
	}
	r, err := toRow(t, ev, newID(at), at, w.o.Replica)
	if err != nil {
		w.app.Error("audit: invalid event skipped", "type", ev.Type, "error", err)
		return
	}
	for _, out := range w.dedup.admit(ev, r, now) {
		w.enqueue(out)
	}
}

// wanted applies the switches of R-OPS-015: anonymous denials and successful
// downloads are recorded only when enabled; otherwise they appear in the request
// log and the metrics only.
func (w *Writer) wanted(ev Event) bool {
	switch ev.Type {
	case typeDenied:
		return ev.Actor.Kind != "anonymous" || w.o.Config.RecordAnonymousDenials
	case typeDownloaded:
		return w.o.Config.RecordDownloads
	}
	return true
}

// enqueue hands a row to the batch writer without ever waiting.
func (w *Writer) enqueue(r row) {
	if w.closed.Load() {
		w.drop(r, DropShutdown, "the writer is closed")
		return
	}
	select {
	case w.ch <- r:
	default:
		w.drop(r, DropBufferFull, "the buffer is full")
	}
}

// drop is the path of an event that cannot reach the table: it is written to the
// log stream, counted by reason, and announced on the app log at most once a minute.
func (w *Writer) drop(r row, reason, why string) {
	w.logCopy(r)
	w.metrics.Dropped(reason)
	w.mu.Lock()
	w.droppedSince++
	n, due := w.droppedSince, w.now().Sub(w.lastDropWarn) >= time.Minute
	if due {
		w.lastDropWarn, w.droppedSince = w.now(), 0
	}
	w.mu.Unlock()
	if due {
		w.app.Warn("audit events are not reaching the table; they are in the log stream only", "reason", why, "events", n)
	}
}

// stored runs once a row is in the table: the log copy and the counter.
func (w *Writer) stored(r row) {
	w.logCopy(r)
	w.metrics.Recorded(r.Category, Outcome(r.Outcome))
}

// Start launches the batch writer. It runs until Flush.
func (w *Writer) Start() {
	if w.started.CompareAndSwap(false, true) {
		go w.loop()
	}
}

// Flush stops intake, writes what is buffered and the open dedup summaries, and
// stops the writer (R-OPS-015: step 6 of the shutdown). It returns when the
// buffer is empty or ctx ends; whatever could not be written is in the log
// stream and counted as dropped, and Flush returns the error that stopped it. It
// is safe to call more than once.
func (w *Writer) Flush(ctx context.Context) error {
	if !w.started.Load() {
		w.closed.Store(true)
		return nil
	}
	if w.closed.CompareAndSwap(false, true) {
		w.stopCtx = ctx
		close(w.stop)
	}
	select {
	case <-w.done:
		return w.finalErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

// loop is the one goroutine that writes asynchronous events.
func (w *Writer) loop() {
	defer close(w.done)
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	var (
		pending  []row
		failures int
		retryAt  time.Time
	)
	// attempt writes the pending batch unless a backoff is running.
	attempt := func() {
		if len(pending) == 0 || w.now().Before(retryAt) {
			return
		}
		rest, err := w.writeBatch(context.Background(), pending)
		pending = rest
		if err == nil {
			if failures > 0 {
				w.app.Info("audit writer recovered", "after_failures", failures)
			}
			failures, retryAt = 0, time.Time{}
			return
		}
		if failures == 0 {
			w.app.Warn("audit events cannot be written; retrying", "error", err, "pending", len(pending))
		}
		failures++
		retryAt = w.now().Add(backoff(failures))
	}
	for {
		// A full batch stops the intake until it is written: the channel then
		// fills behind it and Record drops, instead of the writer growing.
		in := w.ch
		if len(pending) >= batchMax {
			in = nil
		}
		select {
		case r := <-in:
			pending = append(pending, r)
			if len(pending) >= batchMax {
				attempt()
			}
		case <-tick.C:
			_ = w.keepPartitions(context.Background(), false)
			pending = append(pending, w.dedup.expire(w.now())...)
			attempt()
		case <-w.recheck:
			_ = w.keepPartitions(context.Background(), true)
		case <-w.stop:
			w.finish(pending)
			return
		}
	}
}

// backoff is the wait before attempt n+1 after n consecutive failures.
func backoff(failures int) time.Duration {
	d := retryMin
	for i := 1; i < failures && d < retryMax; i++ {
		d *= 2
	}
	return min(d, retryMax)
}

// writeBatch stores rows under parent. On success it returns nil rest. When the
// failure is the data of the batch, it falls back to one row at a time and drops
// the rows that the table refuses; when it is the database, it returns the rows
// to keep.
func (w *Writer) writeBatch(parent context.Context, rows []row) (rest []row, err error) {
	ctx, cancel := context.WithTimeout(parent, writeTimeout)
	defer cancel()
	if err = w.sink.write(ctx, rows); err == nil {
		w.storedAll(rows)
		return nil, nil
	}
	if w.isNoPartition(err) && w.keepPartitions(ctx, true) == nil {
		// A row met no partition of its month: the partitions exist now, so the batch is tried once more before its rows are
		// judged one by one. A row that still has none (a clock months off) is refused and dropped below.
		if err = w.sink.write(ctx, rows); err == nil {
			w.storedAll(rows)
			return nil, nil
		}
	}
	if !w.isData(err) {
		return rows, err
	}
	for i, r := range rows {
		one := []row{r}
		e := w.sink.write(ctx, one)
		switch {
		case e == nil:
			w.storedAll(one)
		case w.isData(e):
			w.app.Error("audit: an event the table refuses was dropped", "type", r.Action, "id", r.ID, "error", e)
			w.drop(r, DropRefused, "the table refuses the event")
		default:
			return rows[i:], e
		}
	}
	return nil, nil
}

// keepPartitions makes sure that the partitions of the current and the next month exist (R-OPS-015): every partitionsEvery
// on the loop's tick, and at once when forced (an insert met a missing partition). The audit-retention task does the same
// daily; this check keeps the writer from depending on the scheduler, so a replica that runs while the task has not run for
// months still stores every event. Only the loop goroutine calls it.
func (w *Writer) keepPartitions(parent context.Context, force bool) error {
	now := w.now()
	if !force && now.Before(w.partitionsDue) {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, writeTimeout)
	defer cancel()
	created, err := w.sink.keepPartitions(ctx)
	if err != nil {
		if !w.partitionsFailing {
			w.app.Warn("audit partitions cannot be checked; retrying", "error", err, "retry_in", partitionsRetry.String())
		}
		w.partitionsDue, w.partitionsFailing = now.Add(partitionsRetry), true
		return err
	}
	w.partitionsDue, w.partitionsFailing = now.Add(partitionsEvery), false
	if created {
		w.app.Warn("the audit partitions of the current or the next month were missing and this replica created them; " +
			"check that the audit-retention task runs")
	}
	return nil
}

// checkPartitionsNow asks the loop to check the partitions at once, without waiting for it.
func (w *Writer) checkPartitionsNow() {
	select {
	case w.recheck <- struct{}{}:
	default:
	}
}

func (w *Writer) storedAll(rows []row) {
	for _, r := range rows {
		w.stored(r)
	}
}

// finish is the shutdown: drain the channel, add every open summary, write
// everything under the flush context and give up on what remains.
func (w *Writer) finish(pending []row) {
	ctx := w.stopCtx
	for draining := true; draining; {
		select {
		case r := <-w.ch:
			pending = append(pending, r)
		default:
			draining = false
		}
	}
	pending = append(pending, w.dedup.all(w.now())...)
	wait := retryMin
	for len(pending) > 0 {
		n := min(len(pending), batchMax)
		rest, err := w.writeBatch(ctx, pending[:n])
		pending = append(rest[:len(rest):len(rest)], pending[n:]...)
		if err == nil {
			continue
		}
		w.finalErr = err
		select {
		case <-ctx.Done():
			// The process exits after this, mostly before a scrape reads the counter, so one line says how many were lost;
			// drop's limit of a line a minute would name the first only.
			for _, r := range pending {
				w.logCopy(r)
				w.metrics.Dropped(DropShutdown)
			}
			w.app.Warn("audit events are not reaching the table; they are in the log stream only",
				"reason", "the shutdown ended before the event was written", "events", len(pending))
			return
		case <-time.After(wait):
			wait = min(wait*2, retryMax)
		}
	}
}

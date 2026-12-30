package bastionmain

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

const (
	// watchFlush is how often the writer looks at what waits; the first case of a rule wakes it at once.
	watchFlush = 10 * time.Second
	// signWriteEvery is the least time between two writes of one replica to the same row.
	signWriteEvery = time.Minute
	// signWriteTimeout bounds one write, signStopBound the last one of a stop, whose phase other buffers share.
	signWriteTimeout = 5 * time.Second
	signStopBound    = 500 * time.Millisecond
)

// SignWriter is the store a [Watch] writes to; *Signs implements it.
type SignWriter interface {
	Raise(ctx context.Context, c Cases) error
	CloseQuiet(ctx context.Context) error
}

// WatchOptions configure a [Watch].
type WatchOptions struct {
	Signs SignWriter
	Log   *slog.Logger
	Now   func() time.Time
}

// Watch collects the cases of the rules of R-BAS-9350 on one replica and writes them as signs. What a request calls adds to memory and
// returns: no request waits for a sign, and none is answered differently because of one. What it holds is bounded by the registrations
// and the rules, not by the requests. A nil Watch notes nothing. It is a Component and a Flusher of the composition root.
type Watch struct {
	o    WatchOptions
	wake chan struct{}

	mu    sync.Mutex
	tally map[signKey]*tally

	writing sync.Mutex // one writer at a time: the loop, then the flush of the stop
	quietAt time.Time

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type signKey struct {
	bastionID string
	rule      SignRule
}

// tally is what waits of a rule at a registration: the first case since the last write, how many there were and when the last one was.
type tally struct {
	c         Case
	n         int64
	last      time.Time
	writtenAt time.Time
}

// NewWatch returns the watch; Start runs its writer.
func NewWatch(o WatchOptions) *Watch {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Watch{o: o, wake: make(chan struct{}, 1), tally: map[signKey]*tally{}}
}

// Note counts a case, whose time is now. The first one of a rule that this replica has not written lately wakes the writer.
func (w *Watch) Note(c Case) {
	if w == nil || c.BastionID == "" || c.Rule.Kind() == "" {
		return
	}
	c.At = w.o.Now()
	key := signKey{c.BastionID, c.Rule}
	w.mu.Lock()
	t, ok := w.tally[key]
	if !ok {
		t = &tally{}
		w.tally[key] = t
	}
	if t.n == 0 {
		t.c = c
	}
	t.n++
	t.last = c.At
	w.mu.Unlock()
	if !ok {
		w.wakeUp()
	}
}

func (w *Watch) wakeUp() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// write writes what waits: a row at most once a minute, or everything with all. What was not written waits for the next call.
func (w *Watch) write(ctx context.Context, all bool) {
	w.writing.Lock()
	defer w.writing.Unlock()
	for _, key := range w.due(all) {
		w.mu.Lock()
		t := w.tally[key]
		took := *t
		t.n = 0
		w.mu.Unlock()
		now := w.o.Now()
		wctx, cancel := context.WithTimeout(ctx, signWriteTimeout)
		err := w.o.Signs.Raise(wctx, Cases{Case: took.c, Count: took.n, FirstAge: now.Sub(took.c.At), LastAge: now.Sub(took.last)})
		cancel()
		w.mu.Lock()
		if err == nil {
			t.writtenAt = now
		} else {
			if t.n == 0 {
				t.last = took.last
			}
			t.c, t.n = took.c, t.n+took.n
		}
		w.mu.Unlock()
		if err != nil {
			w.o.Log.Warn("a sign of a Bastion was not written; it is written with the next attempt", "bastion", took.c.Bastion, "rule", string(took.c.Rule), "error", err)
		}
	}
}

// due returns the keys whose cases are written now, in a fixed order, and forgets the rules that have been quiet since their last write.
func (w *Watch) due(all bool) []signKey {
	now := w.o.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []signKey
	for key, t := range w.tally {
		rested := now.Sub(t.writtenAt) >= signWriteEvery
		switch {
		case t.n > 0 && (rested || all):
			out = append(out, key)
		case t.n == 0 && rested:
			delete(w.tally, key)
		}
	}
	slices.SortFunc(out, func(a, b signKey) int {
		return cmp.Or(cmp.Compare(a.bastionID, b.bastionID), cmp.Compare(a.rule, b.rule))
	})
	return out
}

// quiet closes the signs that are not certain and were quiet for a day, once an hour.
func (w *Watch) quiet(ctx context.Context) {
	now := w.o.Now()
	if now.Sub(w.quietAt) < pruneInterval {
		return
	}
	w.quietAt = now
	qctx, cancel := context.WithTimeout(ctx, signWriteTimeout)
	defer cancel()
	if err := w.o.Signs.CloseQuiet(qctx); err != nil && ctx.Err() == nil {
		w.o.Log.Warn("the quiet signs of the Bastions were not closed; the next hour tries again", "error", err)
	}
}

// Name implements the composition root's Component.
func (w *Watch) Name() string { return "bastion-watch" }

// Start runs the writer.
func (w *Watch) Start(ctx context.Context) error {
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.cancel = cancel
	w.wg.Go(func() {
		t := time.NewTicker(watchFlush)
		defer t.Stop()
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.C:
				w.quiet(lctx)
			case <-w.wake:
			}
			w.write(lctx, false)
		}
	})
	return nil
}

// Flush ends the writer and writes what waits, once, after the last request (R-ARCH-024 step 6).
func (w *Watch) Flush(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, signStopBound)
	defer cancel()
	done := make(chan struct{})
	go func() { // a write that ignores its context is left behind, so the bound holds
		defer close(done)
		w.end()
		w.write(ctx, true)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return nil
}

// Stop ends the writer.
func (w *Watch) Stop(context.Context) error {
	w.end()
	return nil
}

func (w *Watch) end() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}

package sysstate

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"sync"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// The installation-wide cache flush (operations-and-observability.md R-OPS-047): one transaction writes a flush entry to the change
// area cache and the negative invalidations of every remote repository, with system.caches_flushed. Every web and worker replica applies
// the entry through its [FlushListener], which empties every registered in-process cache; no Valkey key is deleted.

// FlushKind is the payload kind of a flush entry in the area cache; the other kinds of that area (ChangeKind, LogLevelsKind) concern
// their own copies.
const FlushKind = "flush"

// flushPayload is a flush entry. ID tells one flush from another, so a replica that applies the entry from its own commit, from the
// Valkey message and from the poll flushes once (Q-OPS-483).
type flushPayload struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// FlushRequest says what the flush drops: every replica's in-process caches, and the cached misses of every remote repository.
type FlushRequest struct {
	InProcess bool
	Negative  bool
}

// FlushResult is the answer: whether the in-process caches are flushed, and the number of remote repositories whose misses now count
// as expired.
type FlushResult struct {
	InProcess            bool
	NegativeRepositories int64
}

// NegativeInvalidator makes the cached misses of every remote repository count as expired, in the caller's transaction;
// *invalidation.Service implements it.
type NegativeInvalidator interface {
	InvalidateNegativeEverywhereTx(ctx context.Context, tx meta.Tx, actorID string) (int64, error)
}

// CacheFlushOptions configure [NewCacheFlush].
type CacheFlushOptions struct {
	Runner    meta.Runner
	Notifier  Notifier
	Negatives NegativeInvalidator
	// Recorder records system.caches_flushed in the transaction; nil discards it.
	Recorder audit.Recorder
}

// CacheFlush is the write side of the flush.
type CacheFlush struct{ o CacheFlushOptions }

// NewCacheFlush creates the flush.
func NewCacheFlush(o CacheFlushOptions) (*CacheFlush, error) {
	if o.Runner == nil || o.Notifier == nil || o.Negatives == nil {
		return nil, errors.New("sysstate: the cache flush needs a runner, the change log and the invalidations")
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	return &CacheFlush{o: o}, nil
}

// Flush writes what req asks for and the event in one transaction, and answers once it committed: the writing replica has emptied its
// caches by then, every other one does within cluster.epoch_poll_interval plus 1 s, with or without Valkey. A request that drops
// nothing is refused (Q-API-553).
func (f *CacheFlush) Flush(ctx context.Context, c Caller, req FlushRequest) (FlushResult, error) {
	if !req.InProcess && !req.Negative {
		return FlushResult{}, fieldErrors([]errs.FieldError{
			{Pointer: "/inProcess", Code: "invalid_value", Detail: "inProcess or negative must be true."},
			{Pointer: "/negative", Code: "invalid_value", Detail: "inProcess or negative must be true."},
		})
	}
	var out FlushResult
	err := f.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		out = FlushResult{InProcess: req.InProcess}
		if req.InProcess {
			if err := f.o.Notifier.Notify(tx, cluster.AreaCache, ChangeVersion, flushPayload{Kind: FlushKind, ID: rand.Text()}); err != nil {
				return err
			}
		}
		if req.Negative {
			n, err := f.o.Negatives.InvalidateNegativeEverywhereTx(ctx, tx, c.Actor.ID)
			if err != nil {
				return err
			}
			out.NegativeRepositories = n
		}
		return f.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventCachesFlushed, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "caches"},
			Details: mustJSON(map[string]any{"inProcess": out.InProcess, "negativeRepositories": out.NegativeRepositories}),
		})
	})
	if err != nil {
		return FlushResult{}, err
	}
	return out, nil
}

// Flusher empties every in-process cache of a replica; *cache.Registry implements it.
type Flusher interface {
	FlushAll(reason string)
}

// recentFlushes is how many flush IDs a listener remembers: a flush reaches a replica up to three times within seconds, and flushes
// are rare.
const recentFlushes = 16

// FlushListener applies the flush entries of the area cache to a replica's caches; it implements cluster.Listener and is registered
// beside the registry.
type FlushListener struct {
	caches Flusher

	mu   sync.Mutex
	seen [recentFlushes]string
	next int
}

var _ cluster.Listener = (*FlushListener)(nil)

// NewFlushListener creates the listener of a replica's caches.
func NewFlushListener(caches Flusher) *FlushListener { return &FlushListener{caches: caches} }

// ApplyChange flushes every cache with the reason admin on a flush entry it has not applied yet; every other change is not its business.
func (l *FlushListener) ApplyChange(area string, _ int, payload json.RawMessage) {
	if area != cluster.AreaCache {
		return
	}
	var p flushPayload
	if err := json.Unmarshal(payload, &p); err != nil || p.Kind != FlushKind || !l.first(p.ID) {
		return
	}
	l.caches.FlushAll(cache.ReasonAdmin)
}

// FlushArea flushes every cache when the poll resynchronised the area cache (a gap, a payload version this build does not know, an
// epoch that went backwards): what it skipped may have been a flush entry, and the coarse reaction is always safe.
func (l *FlushListener) FlushArea(area, reason string) {
	if area == cluster.AreaCache {
		l.caches.FlushAll(reason)
	}
}

// first reports whether id was not applied yet, and remembers it. An entry without an ID always flushes.
func (l *FlushListener) first(id string) bool {
	if id == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.seen {
		if s == id {
			return false
		}
	}
	l.seen[l.next] = id
	l.next = (l.next + 1) % recentFlushes
	return true
}

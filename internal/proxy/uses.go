package proxy

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/flushslot"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The use of a metadata entry (repositories-and-proxy.md R-REPO-046): the task remote-cache-cleanup removes a document no client used
// for its remote's period, so a replica records when a client was served one. It notes the use in memory and writes it in batches, one
// statement per flush and repository, so serving a document causes no write on the request path. No request reads the buffer; the
// shutdown flushes it (R-ARCH-024 step 6), and a crash loses at most one batch, which the document's next use records again.
const (
	// UseGranularity is how much newer a use must be than the recorded one to be written: a document served all day costs one write an
	// hour, however many replicas serve it.
	UseGranularity = time.Hour
	// UseFlushInterval is how often a replica writes the uses it noted.
	UseFlushInterval = time.Minute
	// UseLag is how far a document's recorded use may trail its last use: the granularity and one flush. The cleanup counts a remote's
	// period from the recorded use plus this lag, so a document a client used within the period is never removed (Q-REPO-600).
	UseLag = UseGranularity + UseFlushInterval
)

// entryMetadata is the kind of a metadata entry in remote_cache_entries.
const entryMetadata = "metadata"

// useKey names a metadata entry of a repository.
type useKey struct{ path, variant string }

// useWriter writes the uses of one repository; the default runs ProxyMetadataUsed.
type useWriter func(ctx context.Context, repoID int64, keys []useKey) error

// uses is the write-only buffer of the metadata uses (R-ARCH-032).
type uses struct {
	write useWriter

	mu      sync.Mutex
	pending map[int64]map[useKey]struct{}
	// writing is held by the flush that writes, until its batches are written or back in pending.
	writing flushslot.Slot
}

func newUses(run meta.Runner) *uses {
	u := &uses{pending: map[int64]map[useKey]struct{}{}}
	u.write = func(ctx context.Context, repoID int64, keys []useKey) error { return writeUses(ctx, run, repoID, keys) }
	return u
}

// note records that a client was served the document at path and variant of the repository. It takes a lock for a map write and does
// nothing else.
func (u *uses) note(repoID int64, path, variant string) {
	if u == nil {
		return
	}
	u.mu.Lock()
	m := u.pending[repoID]
	if m == nil {
		m = map[useKey]struct{}{}
		u.pending[repoID] = m
	}
	m[useKey{path, variant}] = struct{}{}
	u.mu.Unlock()
}

// flush writes the noted uses, repository by repository in the order of their IDs, each in a transaction of its own. The batch of a
// repository that fails stays in the buffer, merged with what arrived meanwhile, for the next flush; the others are written. A flush
// waits for the one that is writing, until ctx ends, so nil says that every use noted before the call is written; when ctx ends first it
// returns the context's error and has taken nothing.
func (u *uses) flush(ctx context.Context) error {
	if u == nil {
		return nil
	}
	if err := u.writing.Take(ctx); err != nil {
		return err
	}
	defer u.writing.Free()
	u.mu.Lock()
	batch := u.pending
	u.pending = map[int64]map[useKey]struct{}{}
	u.mu.Unlock()
	repos := make([]int64, 0, len(batch))
	for id := range batch {
		repos = append(repos, id)
	}
	slices.Sort(repos)
	var first error
	for _, id := range repos {
		keys := make([]useKey, 0, len(batch[id]))
		for k := range batch[id] {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b useKey) int { return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.variant, b.variant)) })
		if err := u.write(ctx, id, keys); err != nil {
			u.keep(id, batch[id])
			if first == nil {
				first = err
			}
		}
	}
	return first
}

// keep puts a batch that was not written back into the buffer.
func (u *uses) keep(repoID int64, keys map[useKey]struct{}) {
	u.mu.Lock()
	defer u.mu.Unlock()
	m := u.pending[repoID]
	if m == nil {
		u.pending[repoID] = keys
		return
	}
	for k := range keys {
		m[k] = struct{}{}
	}
}

// useFlushTimeout bounds one flush of the loop. The flush runs without the cancellation of the loop's context, so ending the loop never
// cancels a batch that is being written.
const useFlushTimeout = 10 * time.Second

// loop flushes every interval until ctx ends; the shutdown flushes once more after the last request.
func (u *uses) loop(ctx context.Context, every time.Duration, log *slog.Logger) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), useFlushTimeout)
			err := u.flush(fctx)
			cancel()
			if err != nil {
				log.Warn("the use of cached documents was not written; it is kept for the next flush", "error", err)
			}
		}
	}
}

// writeUses runs the flush statement of one repository.
func writeUses(ctx context.Context, run meta.Runner, repoID int64, keys []useKey) error {
	type use struct {
		P string `json:"p"`
		V string `json:"v"`
	}
	rows := make([]use, len(keys))
	for i, k := range keys {
		rows[i] = use{P: k.path, V: k.variant}
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		_, err = qs.ProxyMetadataUsed(ctx, q.ProxyMetadataUsedParams{RepoID: repoID, Uses: string(raw), GranularitySecs: UseGranularity.Seconds()})
		return err
	})
}

// useDue says whether serving the stored entry to the request is a use to note: a client's request, not a background one of a mirror's
// pass or a probe's download (the system's work is no use, as a system read of a file is no download), of an entry whose recorded use is
// older than the granularity.
func useDue(rq Request, en entry) bool {
	return !rq.background() && en.Kind == entryMetadata && en.UsedAge >= UseGranularity
}

// Flush writes the noted metadata uses (R-ARCH-024 step 6: after the last request of a shutdown).
func (e *Engine) Flush(ctx context.Context) error { return e.uses.flush(ctx) }

// Sync is Flush for a running replica (App.Flush): the buffer keeps working afterwards.
func (e *Engine) Sync(ctx context.Context) error { return e.uses.flush(ctx) }

package nuget

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
)

// The extraction in the request (formats/nuget.md Q-NUGET-193): a copy that takes no .nuspec queues nuget-nuspec-extract in its
// transaction, and once that transaction has committed, the request itself stores the .nuspec of the first versions it copied, within
// the bound below, so that the flat container answers it when the copy answers. The queued job still runs and does the rest; it is
// queued the budget later, so that it normally finds the request's versions held.

const (
	// nowVersions, nowBytes and nowBudget bound the extraction in the request: the first four versions it copied, at most 32 MiB read
	// of their packages together, within five seconds. A version past the bound, and one the bound cuts short, are the queued job's.
	nowVersions = 4
	nowBytes    = 32 << 20
	nowBudget   = 5 * time.Second
)

// errReadBound ends the extraction in the request when a read would pass nowBytes.
var errReadBound = errors.New("nuget: the request's read bound of the packages is spent")

// readBound counts what the request reads of the stored packages: each ranged read is charged before it is made, and the first that
// would pass the bound is refused.
type readBound struct {
	mu    sync.Mutex
	left  int64
	spent bool
}

// wrap returns r charged to b; a nil b leaves r as it is (the job's read).
func (b *readBound) wrap(r io.ReaderAt) io.ReaderAt {
	if b == nil {
		return r
	}
	return boundedReaderAt{r: r, b: b}
}

// isSpent reports whether a read was refused; false for a nil b.
func (b *readBound) isSpent() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.spent
}

func (b *readBound) charge(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.left {
		b.spent = true
		return false
	}
	b.left -= n
	return true
}

type boundedReaderAt struct {
	r io.ReaderAt
	b *readBound
}

func (r boundedReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if !r.b.charge(int64(len(p))) {
		return 0, errReadBound
	}
	return r.r.ReadAt(p, off)
}

// nuspecPending is the slot of a transaction that lists the versions whose .nuspec its request extracts once it committed. It is
// rewindable: a unit of a copy rolled back to its savepoint takes its version back (storage.md Q-STOR-776).
type nuspecPending struct{ ids []int64 }

type nuspecPendingKey struct{}

// Checkpoint implements meta.Rewindable.
func (p *nuspecPending) Checkpoint() func() {
	n := len(p.ids)
	return func() { p.ids = p.ids[:n] }
}

var _ meta.Rewindable = (*nuspecPending)(nil)

// BindNuspecExtractor gives the store the extractor its copies run in the request once they committed (Q-NUGET-193); the composition
// root binds it where the store reads blobs. Without one, a copy leaves every .nuspec to the queued job, which then runs at once.
func (s *Store) BindNuspecExtractor(x *NuspecExtractor) { s.now = x }

// noteNuspec lists a version in the transaction's slot; the first registers the extraction that runs once the transaction committed. A
// retried attempt starts with an empty slot and notes again; a rolled-back one extracts nothing.
func (s *Store) noteNuspec(ctx context.Context, tx meta.Tx, versionID int64) {
	p, _ := tx.Value(nuspecPendingKey{}).(*nuspecPending)
	if p == nil {
		p = new(nuspecPending)
		tx.SetValue(nuspecPendingKey{}, p)
		// The extraction belongs to the committed copy, not to the attempt or the client's connection: its own budget bounds it.
		bg := context.WithoutCancel(ctx)
		x := s.now
		tx.After(func() { x.extractNow(bg, p.ids) })
	}
	p.ids = append(p.ids, versionID)
}

// extractNow stores the .nuspec of the versions in the order the copy noted them, within the bound. A failure ends it and is logged with
// the request's logger: the copy stands, and the queued job does what is left.
func (x *NuspecExtractor) extractNow(ctx context.Context, ids []int64) {
	ctx, cancel := context.WithTimeout(ctx, nowBudget)
	defer cancel()
	at, err := extractFirst(ctx, ids, x.extract)
	if err == nil {
		return
	}
	level := slog.LevelWarn
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errReadBound) {
		level = slog.LevelInfo
	}
	observability.LoggerFrom(ctx).Log(ctx, level, "nuget: the .nuspec extraction in the request stopped; the queued job does the rest",
		"version_id", at, "error", err)
}

// extractFirst runs one for the versions in order until four have read their package, a read would pass 32 MiB together with those
// before it, or one fails; a version that left or holds its .nuspec already reads nothing and does not count. It returns the version it
// stopped at with the error, or 0 and nil.
func extractFirst(ctx context.Context, ids []int64, one func(context.Context, int64, *readBound) (NuspecResult, error)) (int64, error) {
	bound := &readBound{left: nowBytes}
	done := 0
	for _, id := range ids {
		if done == nowVersions {
			return 0, nil
		}
		res, err := one(ctx, id, bound)
		if err != nil {
			return id, err
		}
		if res.State == NuspecStored || res.State == NuspecUnreadable {
			done++
		}
	}
	return 0, nil
}

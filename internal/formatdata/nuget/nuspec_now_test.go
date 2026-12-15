package nuget

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
)

type fakeTx struct{ meta.TxState }

type enqueued struct{ specs []jobs.EnqueueSpec }

func (e *enqueued) Enqueue(_ context.Context, _ meta.Tx, s jobs.EnqueueSpec) (jobs.Result, error) {
	e.specs = append(e.specs, s)
	return jobs.Result{Created: true}, nil
}

func (e *enqueued) Running(context.Context, meta.Tx, string) (jobs.Job, bool, error) {
	return jobs.Job{}, false, nil
}

func notedNuspecs(tx meta.Tx) []int64 {
	p, _ := tx.Value(nuspecPendingKey{}).(*nuspecPending)
	if p == nil {
		return nil
	}
	return p.ids
}

// TestR_NUGET_005_TheCopysRequestExtractsAtMostFourNuspecsWithin32MiB: the bound of the .nuspec extraction a copy from a remote runs in
// its request (Q-NUGET-193): the first four versions that read their package, a version that left or holds its .nuspec not counted; a
// read that would pass 32 MiB together with those before it ends the request's part; what is past the bound is the queued job's. Unit,
// microseconds, reads of 16 bytes; the versions' reads are charged, not made.
func TestR_NUGET_005_TheCopysRequestExtractsAtMostFourNuspecsWithin32MiB(t *testing.T) {
	const mib = 1 << 20
	ctx := context.Background()
	run := func(ids []int64, held map[int64]bool, read int64) ([]int64, int64, error) {
		var extracted []int64
		at, err := extractFirst(ctx, ids, func(_ context.Context, id int64, b *readBound) (NuspecResult, error) {
			if held[id] {
				return NuspecResult{State: NuspecHeld}, nil
			}
			// The central directory and the entry: two ranged reads of half the version's read each.
			for range 2 {
				if !b.charge(read / 2) {
					return NuspecResult{}, errReadBound
				}
			}
			extracted = append(extracted, id)
			return NuspecResult{State: NuspecStored}, nil
		})
		return extracted, at, err
	}

	got, at, err := run([]int64{1, 2, 3, 4, 5, 6}, map[int64]bool{2: true}, 2)
	if want := []int64{1, 3, 4, 5}; !slices.Equal(got, want) || at != 0 || err != nil {
		t.Errorf("six versions, the second held: extracted %v (stopped at %d, %v), want %v and 6 left to the job", got, at, err, want)
	}
	got, at, err = run([]int64{1, 2, 3}, nil, 12*mib)
	if want := []int64{1, 2}; !slices.Equal(got, want) || at != 3 || !errors.Is(err, errReadBound) {
		t.Errorf("three versions of 12 MiB read each: extracted %v, stopped at %d with %v; want %v and the third left past 32 MiB", got, at, err, want)
	}
	got, _, err = run([]int64{1}, nil, 32*mib)
	if !slices.Equal(got, []int64{1}) || err != nil {
		t.Errorf("one version of exactly 32 MiB read: extracted %v, %v; want it extracted", got, err)
	}
	// The reader the request reads the package through: a read is charged before it is made, the first past the bound refused.
	small := &readBound{left: 10}
	r := small.wrap(bytes.NewReader(make([]byte, 16)))
	if n, err := r.ReadAt(make([]byte, 6), 0); n != 6 || err != nil || small.isSpent() {
		t.Errorf("a read within the bound: %d, %v", n, err)
	}
	if n, err := r.ReadAt(make([]byte, 6), 6); n != 0 || !errors.Is(err, errReadBound) || !small.isSpent() {
		t.Errorf("a read past the bound: %d, %v, spent %v", n, err, small.isSpent())
	}
	var nilBound *readBound
	if r := bytes.NewReader(nil); nilBound.wrap(r) != r || nilBound.isSpent() {
		t.Error("the job's read (no bound) is wrapped or spent")
	}
}

// TestR_NUGET_005_ACopyQueuesTheExtractionBehindItsOwnAndTakesBackARolledBackUnit: with an extractor bound, the copy of a version without
// its .nuspec queues nuget-nuspec-extract the request's budget later and notes the version for the request's own extraction; a unit rolled
// back to its savepoint takes its version back, so the request reads only what committed (Q-NUGET-193, storage.md Q-STOR-776). Without an
// extractor the job is queued at once and nothing is noted. Unit, microseconds.
func TestR_NUGET_005_ACopyQueuesTheExtractionBehindItsOwnAndTakesBackARolledBackUnit(t *testing.T) {
	ctx := context.Background()
	q := &enqueued{}
	s := &Store{o: Options{Jobs: q}}
	s.BindNuspecExtractor(&NuspecExtractor{Store: s})
	tx := &fakeTx{}
	if err := s.queueNuspec(ctx, tx, 11, 7); err != nil {
		t.Fatal(err)
	}
	mark := tx.Mark()
	if err := s.queueNuspec(ctx, tx, 12, 7); err != nil {
		t.Fatal(err)
	}
	tx.Discard(mark)
	if got := notedNuspecs(tx); !slices.Equal(got, []int64{11}) {
		t.Errorf("noted after the rollback of the second unit: %v, want 11 alone", got)
	}
	for i, sp := range q.specs {
		id := int64(11 + i)
		if sp.Delay != nowBudget || sp.Kind != NuspecJobKind || sp.DedupKey != NuspecDedupKey(id) || sp.Args != (NuspecArgs{VersionID: id, RepositoryID: 7}) {
			t.Errorf("queued %+v, want the extraction of version %d the budget later", sp, id)
		}
	}

	q.specs = nil
	plain := &Store{o: Options{Jobs: q}}
	tx = &fakeTx{}
	if err := plain.queueNuspec(ctx, tx, 11, 7); err != nil {
		t.Fatal(err)
	}
	if len(q.specs) != 1 || q.specs[0].Delay != 0 || notedNuspecs(tx) != nil {
		t.Errorf("without an extractor: queued %+v, noted %v; want the job at once and nothing noted", q.specs, notedNuspecs(tx))
	}
}

// levels records the level of every record a logger writes.
type levels struct{ got []slog.Level }

func (l *levels) Enabled(context.Context, slog.Level) bool { return true }
func (l *levels) Handle(_ context.Context, r slog.Record) error {
	l.got = append(l.got, r.Level)
	return nil
}
func (l *levels) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *levels) WithGroup(string) slog.Handler      { return l }

func (l *levels) warnings() int {
	n := 0
	for _, lv := range l.got {
		if lv >= slog.LevelWarn {
			n++
		}
	}
	return n
}

// TestR_NUGET_005_AnUnreadablePackageWarnsOnceFromTheJob: a copied .nupkg the reader refuses is warned of by the job, which decides the
// version stays without a .nuspec; the request's extraction leaves it to that job and writes no warning, to the job's logger or to its
// own, so that one package warns once (Q-NUGET-193). Unit, microseconds.
func TestR_NUGET_005_AnUnreadablePackageWarnsOnceFromTheJob(t *testing.T) {
	job, request := &levels{}, &levels{}
	x := &NuspecExtractor{Log: slog.New(job)}
	ctx := observability.ContextWithLogger(context.Background(), slog.New(request))
	row := q.NuGetNuspecTargetRow{ProjectKey: "it", RepositoryKey: "local", LowerID: "acme.widgets", LowerVersion: "1.0.0"}
	refused := errors.New("the content is not a ZIP archive")

	x.unreadable(ctx, row, refused, true)
	if job.warnings() != 0 || request.warnings() != 0 || len(request.got) != 1 {
		t.Errorf("the request: job logger %v, request logger %v; want one record below warn on the request's logger", job.got, request.got)
	}
	x.unreadable(ctx, row, refused, false)
	if job.warnings() != 1 || request.warnings() != 0 {
		t.Errorf("the job: job logger %v, request logger %v; want one warning on the job's logger", job.got, request.got)
	}
}

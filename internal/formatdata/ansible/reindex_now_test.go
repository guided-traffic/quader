package ansible

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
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

type noArchives struct{}

func (noArchives) ReadArchive(context.Context, rows.ArchiveRef) (rows.ArchiveFacts, error) {
	return rows.ArchiveFacts{}, nil
}

func noted(tx meta.Tx) []nowVersion {
	p, _ := tx.Value(pendingKey{}).(*pending)
	if p == nil {
		return nil
	}
	return p.list
}

// TestR_ANS_012_TheRequestReindexesAtMostFourVersionsOf32MiB: the bound of the reindex a restore or a copy runs in its request
// (Q-ANS-166): four versions whose archives hold at most 32 MiB together; whatever passes it is the queued job's. Unit, microseconds.
func TestR_ANS_012_TheRequestReindexesAtMostFourVersionsOf32MiB(t *testing.T) {
	const mib = 1 << 20
	for _, c := range []struct {
		done       int
		held, size int64
		want       bool
	}{
		{0, 0, 1024, true},
		{3, 30 * mib, 2 * mib, true},
		{4, 0, 1024, false},
		{1, 30 * mib, 2*mib + 1, false},
		{0, 0, 33 * mib, false},
	} {
		if got := withinBound(c.done, c.held, c.size); got != c.want {
			t.Errorf("withinBound(%d, %d, %d) = %v, want %v", c.done, c.held, c.size, got, c.want)
		}
	}
}

// TestR_ANS_012_ARestoreOrCopyQueuesTheReindexBehindItsOwnAndTakesBackARolledBackUnit: with a reader of the archives, the narrowed
// reindex is queued the request's budget later and the version is noted for the request's own reindex; a unit rolled back to its
// savepoint takes its version back, so the request reads only what committed (Q-ANS-166, Q-STOR-776). Without a reader the job is
// queued at once and nothing is noted. Unit, microseconds.
func TestR_ANS_012_ARestoreOrCopyQueuesTheReindexBehindItsOwnAndTakesBackARolledBackUnit(t *testing.T) {
	ctx := context.Background()
	q := &enqueued{}
	s := localStore{&group{o: Options{Jobs: q, Archives: noArchives{}}}}
	tx := &fakeTx{}
	if err := s.queueMissing(ctx, tx, 7, "acme.tools", "1.0.0", ""); err != nil {
		t.Fatal(err)
	}
	mark := tx.Mark()
	if err := s.queueMissing(ctx, tx, 7, "acme.tools", "1.1.0", ""); err != nil {
		t.Fatal(err)
	}
	tx.Discard(mark)
	if got := noted(tx); len(got) != 1 || got[0] != (nowVersion{repoID: 7, name: "acme.tools", version: "1.0.0"}) {
		t.Errorf("noted after the rollback of the second unit: %+v, want 1.0.0 alone", got)
	}
	for _, sp := range q.specs {
		if sp.Delay != nowBudget || sp.Kind != ReindexJobKind || sp.DedupKey != "index:7" || sp.Args != (ReindexArgs{Missing: true}) {
			t.Errorf("queued %+v, want the narrowed reindex of repository 7 the budget later", sp)
		}
	}

	q.specs = nil
	plain := localStore{&group{o: Options{Jobs: q}}}
	tx = &fakeTx{}
	if err := plain.queueMissing(ctx, tx, 7, "acme.tools", "1.0.0", ""); err != nil {
		t.Fatal(err)
	}
	if len(q.specs) != 1 || q.specs[0].Delay != 0 || noted(tx) != nil {
		t.Errorf("without a reader: queued %+v, noted %+v; want the job at once and nothing noted", q.specs, noted(tx))
	}
}

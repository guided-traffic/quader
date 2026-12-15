package items

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// shapeRunner records the shape the store asks the database for, a transaction or a read outside one, and runs nothing.
type shapeRunner struct{ tx, reads int }

func (r *shapeRunner) InTx(context.Context, func(meta.Tx) error) error { r.tx++; return nil }

func (r *shapeRunner) Read(context.Context, func(q.DBTX) error) error { r.reads++; return nil }

// unusedBlobs is a blob store the test never reaches.
type unusedBlobs struct{ Blobs }

// R-ARCH-027, Q-ARCH-1292: the item lookup of a download is one statement outside a transaction, one round trip, not a BEGIN, a
// SET LOCAL and a COMMIT around it.
func TestR_ARCH_027_TheItemLookupIsOneReadOutsideATransaction(t *testing.T) {
	run := &shapeRunner{}
	s, err := New(Options{Runner: run, Blobs: unusedBlobs{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Live(context.Background(), RepoRef{ID: 1}, "a/b.tgz"); err != nil {
		t.Fatal(err)
	}
	if run.reads != 1 || run.tx != 0 {
		t.Fatalf("the lookup ran %d reads and %d transactions, want one read and no transaction", run.reads, run.tx)
	}
}

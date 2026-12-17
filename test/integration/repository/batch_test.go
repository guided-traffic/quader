//go:build integration

package repository

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_014_BatchOperations runs the batch operations of the domain service on the stack's database: a batch-create is one
// transaction whose refused entry creates nothing and is named by its index, a virtual repository may stand before its members of
// the same batch, the limit refuses a larger batch, a batch-update entry without a precondition fails the batch with 428, and a
// batch-delete goes on past a refused key. Rows only: no item, no payload.
func TestR_REPO_014_BatchOperations(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("batch", replicaOpts{catalog: pkgCatalog(), batchLimit: 3})
	ctx := context.Background()
	remote := `"remote":{"url":"https://upstream.example.test/"}`
	virtual := `"virtual":{"members":["b-local","b-remote"],"deployTarget":"b-local"}`
	count := func() int64 { return e.scalar(`SELECT count(*) FROM repositories WHERE key LIKE 'b-%'`) }
	create := func(docs ...[]byte) ([]repository.Stored, error) {
		entries := make([]repository.BatchCreate, len(docs))
		for i, d := range docs {
			entries[i].Body = d
		}
		var out []repository.Stored
		err := r.db.InTx(ctx, func(tx meta.Tx) error {
			var err error
			out, err = r.svc.BatchCreateTx(ctx, tx, caller, "it", entries, repository.BatchConfirm{})
			return err
		})
		return out, err
	}

	t.Run("R-REPO-014 R-API-023 a refused entry of a batch-create creates nothing and is named by its index", func(t *testing.T) {
		_, err := create(doc("b-local", "local", "pkgfmt", ""), doc("b-remote", "remote", "pkgfmt", remote), doc("b-all", "virtual", "nopkg", ""))
		ee := wantCode(t, err, 422, errs.CodeValidation)
		for _, f := range ee.Fields {
			if !strings.HasPrefix(f.Pointer, "/repositories/2/") {
				t.Errorf("field %+v points outside the refused entry", f)
			}
		}
		if len(ee.Fields) == 0 || count() != 0 || len(r.rec.types()) != 0 {
			t.Fatalf("fields %+v, %d rows, events %v: the batch left something behind", ee.Fields, count(), r.rec.types())
		}
	})

	t.Run("R-REPO-014 a virtual repository before its members of the same batch is created after them", func(t *testing.T) {
		out, err := create(doc("b-all", "virtual", "pkgfmt", virtual), doc("b-local", "local", "pkgfmt", ""), doc("b-remote", "remote", "pkgfmt", remote))
		if err != nil {
			t.Fatal(err)
		}
		keys := []string{out[0].Repository.Name.Key, out[1].Repository.Name.Key, out[2].Repository.Name.Key}
		if !slices.Equal(keys, []string{"b-all", "b-local", "b-remote"}) || !slices.Equal(out[0].Document.Virtual.Members, []string{"b-local", "b-remote"}) {
			t.Fatalf("answer %v, members %v", keys, out[0].Document.Virtual.Members)
		}
		if got := r.rec.types(); len(got) != 3 || got[0] != repository.EventCreated {
			t.Fatalf("events %v, want one repository.created per entry", got)
		}
	})

	t.Run("R-REPO-014 a batch larger than repositories.batch_limit answers 400 batch_too_large", func(t *testing.T) {
		_, err := create(doc("b-1", "local", "nopkg", ""), doc("b-2", "local", "nopkg", ""), doc("b-3", "local", "nopkg", ""), doc("b-4", "local", "nopkg", ""))
		wantCode(t, err, 400, errs.CodeBatchTooLarge)
	})

	t.Run("R-REPO-014 a batch-update entry without ifMatch fails the batch with 428 naming it; with * it goes through", func(t *testing.T) {
		e := e.at(t)
		update := func(second repository.Precondition) error {
			return r.db.InTx(ctx, func(tx meta.Tx) error {
				_, err := r.svc.BatchUpdateTx(ctx, tx, caller, "it", []repository.BatchUpdate{
					{Key: "b-local", Pre: repository.MatchVersion(1), Apply: mergePatch(`{"description":"one"}`)},
					{Key: "b-remote", Pre: second, Apply: mergePatch(`{"description":"two"}`)},
				}, repository.BatchConfirm{})
				return err
			})
		}
		ee := wantCode(t, update(repository.Precondition{}), 428, errs.CodePreconditionRequired)
		if len(ee.Fields) != 1 || ee.Fields[0].Pointer != "/updates/1/ifMatch" || e.scalar(`SELECT count(*) FROM repositories WHERE config->>'description' IN ('one', 'two')`) != 0 {
			t.Fatalf("fields %+v; the refused batch changed a repository", ee.Fields)
		}
		if err := update(repository.MatchAny()); err != nil {
			t.Fatal(err)
		}
		if n := e.scalar(`SELECT count(*) FROM repositories WHERE config->>'description' IN ('one', 'two')`); n != 2 {
			t.Fatalf("%d repositories changed, want 2", n)
		}
	})

	t.Run("R-REPO-014 a batch-delete goes on past a refused key, in request order", func(t *testing.T) {
		got, err := r.svc.BatchGet(ctx, "it", []string{"b-remote", "b-gone"})
		if _, ok := got["b-remote"]; err != nil || !ok || len(got) != 1 {
			t.Fatalf("batch-get %v, %v", got, err)
		}
		before := len(r.rec.types())
		var res []repository.BatchDeleted
		err = r.db.InTx(ctx, func(tx meta.Tx) error {
			var err error
			res, err = r.svc.BatchDeleteTx(ctx, tx, caller, "it", []string{"b-all", "b-gone", "b-local"}, false, nil)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if !res[0].Result.Done || res[1].Err == nil || res[1].Err.Status() != 404 || res[2].Result.JobID == "" || res[2].Err != nil {
			t.Fatalf("results %+v", res)
		}
		if evs := r.rec.types()[before:]; len(evs) != 2 || evs[0] != repository.EventDeleted || evs[1] != repository.EventDeleted {
			t.Fatalf("events %v, want repository.deleted for the two deleted keys", evs)
		}
	})
}

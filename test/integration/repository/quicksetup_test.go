//go:build integration

package repository

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_015_QuickSetup runs a quick setup of the domain service on the stack's database: the set is three creates in one
// transaction with the suggested keys, the virtual repository over the local and the remote one deploying to the local one; a
// refused part, also the last one, leaves no row and no event behind, and a taken key is refused at the part's key. Rows only: no
// item, no payload, no upstream contacted.
func TestR_REPO_015_QuickSetup(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("quick", replicaOpts{catalog: pkgCatalog()})
	ctx := context.Background()
	remote := repository.BatchCreate{Body: []byte(`{"remote":{"url":"https://upstream.example.test/"}}`)}
	setup := func(in repository.QuickSetup) (repository.Set, error) {
		in.Format = "pkgfmt"
		var out repository.Set
		err := r.db.InTx(ctx, func(tx meta.Tx) error {
			var err error
			out, err = r.svc.QuickSetupTx(ctx, tx, caller, "it", in)
			return err
		})
		return out, err
	}
	count := func() int64 { return e.scalar(`SELECT count(*) FROM repositories`) }

	t.Run("R-REPO-015 R-API-023 a refused key of the virtual repository rolls back the local and the remote repository", func(t *testing.T) {
		_, err := setup(repository.QuickSetup{Remote: remote, Virtual: repository.BatchCreate{Body: []byte(`{"key":"Not A Key"}`)}})
		ee := wantCode(t, err, 422, errs.CodeValidation)
		if len(ee.Fields) == 0 || ee.Fields[0].Pointer != "/virtual/key" {
			t.Fatalf("fields %+v, want the virtual repository's key", ee.Fields)
		}
		if count() != 0 || len(r.rec.types()) != 0 {
			t.Fatalf("%d rows, events %v: the refused set left something behind", count(), r.rec.types())
		}
	})

	t.Run("R-REPO-015 a set is a local, a remote and a virtual repository over both, under the suggested keys", func(t *testing.T) {
		set, err := setup(repository.QuickSetup{Remote: remote})
		if err != nil {
			t.Fatal(err)
		}
		keys := []string{set.Local.Repository.Name.Key, set.Remote.Repository.Name.Key, set.Virtual.Repository.Name.Key}
		if !slices.Equal(keys, []string{"pkgfmt-local", "pkgfmt-remote", "pkgfmt-virtual"}) {
			t.Fatalf("keys %v", keys)
		}
		v := set.Virtual.Document.Virtual
		if !slices.Equal(v.Members, []string{"pkgfmt-local", "pkgfmt-remote"}) || v.DeployTarget == nil || *v.DeployTarget != "pkgfmt-local" {
			t.Fatalf("members %v, deployment target %v", v.Members, v.DeployTarget)
		}
		if got := r.rec.types(); len(got) != 3 || got[0] != repository.EventCreated || got[2] != repository.EventCreated {
			t.Fatalf("events %v, want one repository.created per repository", got)
		}
	})

	t.Run("R-REPO-015 a key the project holds is refused at the part's key, and the next suggestion is free", func(t *testing.T) {
		_, err := setup(repository.QuickSetup{Local: repository.BatchCreate{Body: []byte(`{"key":"pkgfmt-local"}`)}, Remote: remote})
		ee := wantCode(t, err, 409, errs.CodeAlreadyExists)
		if len(ee.Fields) != 1 || ee.Fields[0].Pointer != "/local/key" || count() != 3 {
			t.Fatalf("fields %+v, %d rows", ee.Fields, count())
		}
		set, err := setup(repository.QuickSetup{Remote: remote})
		if err != nil || set.Local.Repository.Name.Key != "pkgfmt-local-2" || set.Virtual.Repository.Name.Key != "pkgfmt-virtual-2" {
			t.Fatalf("second set %v, %v", set.Local.Repository.Name, err)
		}
	})
}

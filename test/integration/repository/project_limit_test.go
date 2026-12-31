//go:build integration

package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_009_AProjectHoldsAtMost1000Repositories: every way to create a repository in a project that holds 1,000 is refused whole
// with repository_limit_reached (Q-REPO-121430). One being deleted is not counted, so a delete frees its place at once, and a project
// that holds more keeps them all and works on. The project is filled with rows of a few bytes, the count being the point, and without the
// trigger that reads the whole project once per row.
func TestR_REPO_009_AProjectHoldsAtMost1000Repositories(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("limit", replicaOpts{catalog: pkgCatalog(), batchLimit: 3})
	ctx := context.Background()
	fill := func(prefix, lifecycle string, n int) {
		t.Helper()
		e.exec(fmt.Sprintf(`ALTER TABLE repositories DISABLE TRIGGER repositories_within_project;
			INSERT INTO repositories (key, class, format, config, lifecycle, project_id)
			SELECT '%s' || g, 'local', 'nopkg', '{}'::jsonb, '%s', p.id FROM project p, generate_series(1, %d) g WHERE p.key = 'it';
			ALTER TABLE repositories ENABLE TRIGGER repositories_within_project`, prefix, lifecycle, n))
	}
	active := func() int64 { return e.scalar(`SELECT count(*) FROM repositories WHERE lifecycle = 'active'`) }
	create := func(key string) error {
		_, err := r.svc.Create(ctx, caller, "it", doc(key, "local", "nopkg", ""))
		return err
	}
	const sentence = "The project holds 1000 repositories; 1000 is the most. Delete one first, or use another project."
	refused := func(what string, err error, pointer string, holds int64) {
		t.Helper()
		ee := wantCode(t, err, 409, errs.CodeRepositoryLimitReached)
		if !strings.HasSuffix(ee.Detail, sentence) {
			t.Errorf("%s says %q", what, ee.Detail)
		}
		if pointer != "" && (len(ee.Fields) != 1 || ee.Fields[0].Pointer != pointer) {
			t.Errorf("%s names %+v, want %s", what, ee.Fields, pointer)
		}
		if n := active(); n != holds {
			t.Errorf("%s left %d repositories, want %d", what, n, holds)
		}
	}
	fill("fill-", "active", 998)
	fill("going-", "deleting", 2)

	err := r.db.InTx(ctx, func(tx meta.Tx) error {
		_, err := r.svc.QuickSetupTx(ctx, tx, caller, "it", repository.QuickSetup{
			Format: "pkgfmt", Remote: repository.BatchCreate{Body: []byte(`{"remote":{"url":"https://upstream.example.test/"}}`)},
		})
		return err
	})
	refused("a quick setup past the bound", err, "/virtual", 998)
	err = r.db.InTx(ctx, func(tx meta.Tx) error {
		_, err := r.svc.BatchCreateTx(ctx, tx, caller, "it", []repository.BatchCreate{
			{Body: doc("b-1", "local", "nopkg", "")}, {Body: doc("b-2", "local", "nopkg", "")}, {Body: doc("b-3", "local", "nopkg", "")},
		}, repository.BatchConfirm{})
		return err
	})
	refused("a batch past the bound", err, "/repositories/2", 998)

	for _, key := range []string{"last-but-one", "last"} {
		if err := create(key); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	refused("the 1,001st create", create("over"), "", 1000)
	wantCode(t, create("last"), 409, errs.CodeAlreadyExists)
	if _, err := r.svc.Delete(ctx, caller, qr("fill-1"), false); err != nil {
		t.Fatal(err)
	}
	if err := create("in-its-place"); err != nil {
		t.Errorf("a create after a delete: %v", err)
	}

	fill("more-", "active", 3)
	if _, err := r.svc.Patch(ctx, caller, qr("more-1"), repository.MatchAny(), mergePatch(`{"description":"goes on"}`)); err != nil {
		t.Errorf("a change in a project past the bound: %v", err)
	}
	wantCode(t, create("over"), 409, errs.CodeRepositoryLimitReached)
	if n := active(); n != 1003 {
		t.Errorf("the project holds %d repositories, want the 1003 it had", n)
	}
}

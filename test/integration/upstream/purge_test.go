//go:build integration

package upstream

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_067_ThePurgeOfARetiredRepository: the purge removes what the removal of the row would have taken with it and keeps the
// rows, and it refuses a repository that is not retired (Q-REPO-376). Which tables it treats, purged or kept, is held against the
// schema's foreign keys by the area conventions (TestR_REPO_067_EveryTableThatReferencesARepositoryIsPurgedOrKeptByADecision).
func TestR_REPO_067_ThePurgeOfARetiredRepository(t *testing.T) {
	f := newFixture(t)
	id := f.id("galaxy")
	f.e.Exec(`INSERT INTO remote_url_map (repo_id, path, upstream_url) VALUES ($1, 'x', 'https://galaxy.ansible.com/api/x')`, id)
	// A signature of a remote's document: its attachment names no item, so only the purge's own delete removes it (R-SIG-004).
	f.e.Exec(`INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES (decode(repeat('ab', 32), 'hex'), 'openpgp', '\x01', 1)`)
	sig := f.e.Number(`INSERT INTO signatures (object_sha256, subject_sha256, role)
	                   VALUES (decode(repeat('ab', 32), 'hex'), decode(repeat('cd', 32), 'hex'), 'registry') RETURNING id`)
	f.e.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source) VALUES ($1, $2, 'x#/signatures/0', 'document')`, id, sig)
	f.listVirtual("web", "galaxy-all", "ansible", "galaxy")
	t.Run("a repository that is not retired is not purged", func(t *testing.T) {
		f := f.at(t)
		if err := f.e.TryExec("SELECT upstream_repository_purge($1)", id); err == nil || !strings.Contains(err.Error(), "AI010") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("the purge removes the content and keeps the rows and the member that names it", func(t *testing.T) {
		f := f.at(t)
		f.e.Exec("UPDATE upstream_repository SET retired_at = now() WHERE repository_id = $1", id)
		f.e.Exec("SELECT upstream_repository_purge($1)", id)
		if f.e.Number("SELECT count(*) FROM remote_url_map WHERE repo_id = $1", id) != 0 {
			t.Error("the URL mapping stayed")
		}
		if f.e.Number("SELECT count(*) FROM signature_attachments WHERE repo_id = $1", id) != 0 {
			t.Error("the signature attachment stayed")
		}
		// The signature left without an attachment is the store's orphan, removed by the job of R-SIG-011 like any other, not by the purge.
		if f.e.Number("SELECT count(*) FROM signatures WHERE id = $1", sig) != 1 {
			t.Error("the purge removed the signature, which belongs to the installation, not to the repository")
		}
		if f.id("galaxy") != id || f.e.Number("SELECT count(*) FROM virtual_members WHERE member_id = $1", id) != 1 {
			t.Error("the tombstone or the member row went")
		}
	})
}

// afterBatch is the run of a purge that calls next after each batch with the items removed so far.
type afterBatch func(done int64)

func (f afterBatch) SaveProgress(_ context.Context, done, _ int64, _ jobs.Unit) error {
	f(done)
	return nil
}

// beforeTx is a runner that calls do before its n-th transaction.
type beforeTx struct {
	meta.Runner
	n  int
	do func()
}

func (r *beforeTx) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	if r.n--; r.n == 0 {
		r.do()
	}
	return r.Runner.InTx(ctx, fn)
}

// noNotifier is the change log of a purge, which notes nothing.
type noNotifier struct{}

func (noNotifier) Notify(meta.Tx, string, int, any) error { return nil }

// TestR_REPO_067_ThePurgeStopsWhenTheRepositoryIsDeclaredAgain: a release that declares the repository again while its purge runs leaves
// it what the purge has not removed yet, whichever of the purge's transactions it comes before, and a purge of a retired one removes all
// of it. Integration tier, three folders, under 1 s beside the fixture.
func TestR_REPO_067_ThePurgeStopsWhenTheRepositoryIsDeclaredAgain(t *testing.T) {
	f := newFixture(t)
	id := f.id("galaxy")
	db, err := postgres.Open(t.Context(), f.e.Cfg, "purge", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	svc, err := repository.NewService(repository.Options{Runner: db, Notifier: noNotifier{}, DeleteBatch: 1})
	if err != nil {
		t.Fatal(err)
	}
	f.e.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, explicit_folder) SELECT $1, 'dir' || i, '', 'folder', true FROM generate_series(1, 3) i`, id)
	f.e.Exec(`INSERT INTO remote_url_map (repo_id, path, upstream_url) VALUES ($1, 'x', 'https://galaxy.ansible.com/api/x')`, id)
	purge := func(t *testing.T, next func(done int64)) (items, mapped int64) {
		t.Helper()
		f := f.at(t)
		f.e.Exec("UPDATE upstream_repository SET retired_at = now() WHERE repository_id = $1", id)
		if err := svc.RunUpstreamPurgeJob(t.Context(), fmt.Appendf(nil, `{"repoId":%d,"key":"upstream/galaxy"}`, id), afterBatch(next)); err != nil {
			t.Fatal(err)
		}
		return f.e.Number("SELECT count(*) FROM items WHERE repo_id = $1", id), f.e.Number("SELECT count(*) FROM remote_url_map WHERE repo_id = $1", id)
	}
	t.Run("declared again after the first batch it keeps the rest", func(t *testing.T) {
		items, mapped := purge(t, func(done int64) {
			if done == 1 {
				if err := reconcile(t, f.e, nil); err != nil {
					t.Error(err)
				}
			}
		})
		if items != 2 || mapped != 1 {
			t.Errorf("%d items and %d URL mappings stayed, want 2 and 1", items, mapped)
		}
	})
	t.Run("declared again before any of its transactions it removes nothing more", func(t *testing.T) {
		const transactions = 6              // the count, three batches of one, the empty one and the last step
		for k := transactions; k > 0; k-- { // the last leaves its items to the next case
			f := f.at(t)
			f.e.Exec("DELETE FROM items WHERE repo_id = $1", id)
			f.e.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, explicit_folder) SELECT $1, 'dir' || i, '', 'folder', true FROM generate_series(1, 3) i`, id)
			f.e.Exec("UPDATE upstream_repository SET retired_at = now() WHERE repository_id = $1", id)
			noted := int64(-1)
			svc, err := repository.NewService(repository.Options{Notifier: noNotifier{}, DeleteBatch: 1, Runner: &beforeTx{Runner: db, n: k, do: func() {
				f.e.Exec("UPDATE upstream_repository SET retired_at = NULL WHERE repository_id = $1", id)
				noted = f.e.Number("SELECT count(*) FROM items WHERE repo_id = $1", id)
			}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.RunUpstreamPurgeJob(t.Context(), fmt.Appendf(nil, `{"repoId":%d,"key":"upstream/galaxy"}`, id), afterBatch(func(int64) {})); err != nil {
				t.Fatal(err)
			}
			items := f.e.Number("SELECT count(*) FROM items WHERE repo_id = $1", id)
			mapped := f.e.Number("SELECT count(*) FROM remote_url_map WHERE repo_id = $1", id)
			if items != noted || mapped != 1 {
				t.Errorf("declared again before transaction %d with %d items left: %d items and %d URL mappings stayed", k, noted, items, mapped)
			}
		}
	})
	t.Run("retired to the end it keeps nothing", func(t *testing.T) {
		if items, mapped := purge(t, func(int64) {}); items != 0 || mapped != 0 {
			t.Errorf("%d items and %d URL mappings stayed, want none", items, mapped)
		}
	})
}

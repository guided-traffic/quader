//go:build integration

package cleanup

import (
	"context"
	"crypto/md5"  //nolint:gosec // the blob row's md5 column
	"crypto/sha1" //nolint:gosec // the blob row's sha1 column
	"crypto/sha256"
	"crypto/sha512"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// openBatch calls open in the transaction of each batch of files, or of metadata entries, before their removal.
type openBatch struct {
	remotecache.Remover
	remotecache.Documents
	open func() error
}

func (o openBatch) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if err := o.open(); err != nil {
		return err
	}
	return o.Remover.RemoveIn(ctx, tx, spec)
}

func (o openBatch) OnDocumentsRemoved(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths, variants []string, evidence bool) error {
	if err := o.open(); err != nil {
		return err
	}
	return o.Documents.OnDocumentsRemoved(ctx, tx, repo, paths, variants, evidence)
}

// aChangedPeriodHoldsForTheNextBatch: a save that gives a remote a longer period while remote-cache-cleanup removes a batch
// of its files, or of its metadata entries, waits for that batch and holds for the next one: the run removes nothing more in the
// repository and names it under held; so it is where the repository is marked for deletion between two batches. Three files and three
// entries of one byte written into the database.
func aChangedPeriodHoldsForTheNextBatch(t *testing.T, e *env, db meta.Runner) {
	body := []byte("x")
	s1, s2, s5, s512 := sha1.Sum(body), sha256.Sum256(body), md5.Sum(body), sha512.Sum512(body) //nolint:gosec // blob columns
	e.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`, s2[:], s1[:], s5[:], s512[:])
	// A remote of the service's making, whose stored document a later save finds whole; its upstream is never asked.
	e.st.CreateRepository(e.r, e.tokA, map[string]any{
		"key": "npm-short", "class": "remote", "format": "npm",
		"remote": map[string]any{"url": "https://registry.example/", "cache": map[string]any{"unusedRetentionHours": 48}},
	})
	const files, entries = `SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'npm-short' AND i.kind = 'file'`,
		`SELECT count(*) FROM remote_cache_entries c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'npm-short'`
	period := func(hours int) {
		t.Helper()
		if a := e.st.Do(e.r, "PATCH", "/api/v1/projects/it/repositories/npm-short", e.tokA,
			map[string]any{"remote": map[string]any{"cache": map[string]any{"unusedRetentionHours": hours}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != 200 {
			t.Fatalf("a period of %d hours: %d %s", hours, a.Status, a.Body)
		}
	}
	run := func(open func() error) (remotecache.Result, error) {
		batch := openBatch{Remover: e.r.App.Items(), Documents: e.r.App.DocumentRows(), open: open}
		c, err := remotecache.New(remotecache.Options{
			DB: db, Repos: e.r.App.Repositories(), Batch: 1,
			Items: func() remotecache.Remover { return batch }, Documents: func() remotecache.Documents { return batch },
		})
		if err != nil {
			return remotecache.Result{}, err
		}
		return c.Clean(context.Background(), remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
	}
	left := func(res remotecache.Result) {
		t.Helper()
		if len(res.Held) != 1 || res.Held[0] != (remotecache.HeldRepository{Repository: "it/npm-short", Reason: jobs.RetentionChanged}) {
			t.Errorf("held %+v: want the repository with its changed period", res.Held)
		}
	}

	e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at,
			expires_at, last_used_at)
		SELECT id, 'd' || n, '', 'metadata', $1, 'https://registry.example/d' || n, now() - interval '80 hours', now() - interval '80 hours',
			now(), now() - interval '72 hours' FROM repositories, generate_series(1, 3) n WHERE key = 'npm-short'`, s2[:])
	res, err := testenv.SaveDuring(t, testenv.SettingsSaves(e.st, testenv.DefaultProject, "npm-short"), func() { period(200) }, run)
	if n := e.st.Number(entries); err != nil || res.Entries != 1 || n != 2 {
		t.Errorf("%+v, %v, %d entries left: want the one removed whose batch the save waited for", res, err, n)
	}
	left(res)

	e.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, created_at)
		SELECT id, 'f' || n, '', 'file', $1, 1, now() - interval '300 hours' FROM repositories, generate_series(1, 3) n WHERE key = 'npm-short'`, s2[:])
	res, err = testenv.SaveDuring(t, testenv.SettingsSaves(e.st, testenv.DefaultProject, "npm-short"), func() { period(0) }, run)
	if n := e.st.Number(files); err != nil || res.Removed != 1 || n != 2 || res.Entries != 0 {
		t.Errorf("%+v, %v, %d files left: want the one removed whose batch the save waited for", res, err, n)
	}
	left(res)
	// A repository marked for deletion between two batches: its deletion removes the rest.
	period(48)
	var once sync.Once
	res, err = run(func() error {
		once.Do(func() { e.st.Exec(`UPDATE repositories SET lifecycle = 'deleting' WHERE key = 'npm-short'`) })
		return nil
	})
	if n := e.st.Number(files); err != nil || res.Removed != 1 || n != 1 {
		t.Errorf("%+v, %v, %d files left: want the one removed whose batch began before the repository was marked", res, err, n)
	}
	left(res)
}

// aRepositoryThatGoesHasNoRetention: what the removals of maven-sweep and oci-sweep read of a repository's retention is there while the
// repository is active and not once it is marked for deletion. The statements alone, no data.
func aRepositoryThatGoesHasNoRetention(t *testing.T, e *env, db meta.Runner) {
	e.st.Repository("jars", "local", "maven", `{"maven":{"snapshotBuildSweep":true}}`)
	settings := func() (n int) {
		t.Helper()
		id := func(key string) int64 { return e.st.Number(`SELECT id FROM repositories WHERE key = $1`, key) }
		if err := db.InTx(context.Background(), func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			qs := q.New(ptx)
			jars, err := qs.MavenSweepSetting(context.Background(), id("jars"))
			if err != nil {
				return err
			}
			images, err := qs.OCIUntaggedSetting(context.Background(), id("images"))
			n = len(jars) + len(images)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := settings(); n != 2 {
		t.Errorf("%d retentions of the two active repositories, want 2", n)
	}
	e.st.Exec(`UPDATE repositories SET lifecycle = 'deleting' WHERE key IN ('jars', 'images')`)
	if n := settings(); n != 0 {
		t.Errorf("%d retentions of the two repositories marked for deletion, want none", n)
	}
}

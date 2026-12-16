//go:build integration

package debremote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_045_AnIndexTakesItsRowsWithItsLastStoredCopy: the rows a Debian remote parsed from an index go with the last copy of the
// index the task remote-cache-cleanup removes, not before (storage.md R-STOR-045, Q-STOR-788). After an update the remote holds the
// index twice: the Packages.gz the client fetched, a metadata entry, and the by-hash file of the SHA-256 the parse read, an item. The
// cleanup that removes the entries alone leaves the rows; the one that removes the by-hash file too takes them, with their entries.
// The release's record stays, whose floor the anti-rollback rule needs. Integration, about 2 s, the stub's index of main/binary-amd64.
func TestR_STOR_045_AnIndexTakesItsRowsWithItsLastStoredCopy(t *testing.T) {
	e := newEnv(t)
	db := openDB(t, e)
	c, err := remotecache.New(remotecache.Options{
		DB: db, Repos: e.r.App.Repositories(), Items: func() remotecache.Remover { return e.r.App.Items() },
		Documents: e.r.App.DocumentRows,
	})
	if err != nil {
		t.Fatal(err)
	}
	clean := func() remotecache.Result {
		t.Helper()
		res, err := c.Clean(context.Background(), remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	e.fetchIndexes(rUnused)
	id := e.repoID(rUnused)
	indexRows := func() int64 {
		return e.st.Number(`SELECT count(*) FROM deb_remote_indexes WHERE repo_id = $1 AND path = $2`, id, packages)
	}
	eventually(t, 10*time.Second, "the rows of main/binary-amd64 and the by-hash file the parse read", func() bool {
		return indexRows() == 1 && e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path LIKE '%/by-hash/SHA256/%'`, id) == 1
	})
	e.parsesSettled(id)

	// The documents go unused for three days; the by-hash file was fetched just now.
	e.st.Exec(`UPDATE remote_cache_entries SET last_used_at = now() - interval '72 hours' WHERE repo_id = $1 AND kind = 'metadata'`, id)
	if res := clean(); res.Entries == 0 || res.Removed != 0 {
		t.Fatalf("%+v: want the documents removed and no file", res)
	}
	if n := indexRows(); n != 1 {
		t.Fatalf("the rows of an index whose by-hash copy is stored: %d, want them kept", n)
	}

	// Then the by-hash file goes unused too: the last copy, and the rows with it.
	e.st.Exec(`UPDATE items SET created_at = now() - interval '72 hours' WHERE repo_id = $1`, id)
	e.st.Exec(`UPDATE item_download_stats s SET last_download_at = now() - interval '72 hours' FROM items i
		WHERE i.id = s.item_id AND i.repo_id = $1`, id)
	if res := clean(); res.Removed == 0 {
		t.Fatalf("%+v: want the by-hash file removed", res)
	}
	if n := indexRows(); n != 0 {
		t.Fatalf("the rows of an index without a stored copy: %d, want none", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_entries WHERE repo_id = $1 AND index_path = $2`, id, packages); n != 0 {
		t.Fatalf("the entries of the dropped index: %d, want none", n)
	}
	if n := e.rows("deb_remote_releases", rUnused); n == 0 {
		t.Fatal("the release's record went with its document")
	}
}

// TestR_DEB_022_APackageFileFetchedAfterItsIndexRowsWentIsVerified: a client whose package lists are older than the remote's period asks
// for a package file after the cache cleanup removed the release document and the index with its rows (storage.md Q-STOR-788, here by
// statement, the state the cleanup leaves). The gate finds no row, queues the parse of main/binary-amd64, whose run reads the release
// again from the upstream and the index, and answers once it ran (formats/debian.md R-DEB-022, Q-DEB-160): under require the file is
// served and stored against the parsed digest instead of refused with upstream_digest_missing; then the statement of the parses' state.
// Integration, about 1 s beside the stack, the stub's release, index and one package file.
func TestR_DEB_022_APackageFileFetchedAfterItsIndexRowsWentIsVerified(t *testing.T) {
	e := newEnv(t)
	path, digest := e.poolFile()
	e.fetchIndexes(rRequire)
	id := e.repoID(rRequire)
	listed := func() int64 {
		return e.st.Number(`SELECT count(*) FROM deb_remote_entries WHERE repo_id = $1 AND path = $2`, id, path)
	}
	eventually(t, 10*time.Second, "the rows of main/binary-amd64", func() bool { return listed() > 0 })
	e.parsesSettled(id)

	// What the cleanup leaves: the release's record without its document, the index and its rows gone.
	e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata'`, id)
	e.st.Exec(`DELETE FROM deb_remote_indexes WHERE repo_id = $1`, id)
	if listed() != 0 || e.rows("deb_remote_releases", rRequire) == 0 {
		t.Fatal("the state of the cleanup was not set up")
	}
	e.stub.Reset()
	start := time.Now()
	a := e.get(rRequire, path)
	if a.Status != http.StatusOK || sum(a.Body) != digest {
		t.Fatalf("%d %.300s; want the file verified against the parsed row", a.Status, a.Body)
	}
	t.Logf("the gate answered after %v", time.Since(start))
	if listed() == 0 {
		t.Error("no parsed row lists the file after the gate's parse")
	}
	if n := e.requests(inRelease); n == 0 {
		t.Error("the parse did not read the release again from the upstream")
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2`, id, path); n != 1 {
		t.Errorf("%d items stored for the file, want 1", n)
	}
	parseStateStatement(t, e)
}

// parseStateStatement holds the statement the gate asks where the parse of each of a scope's indexes stands (formats/debian.md R-DEB-022,
// Q-DEB-163): a job that runs, waits for its first attempt or is due for a retry runs; one that failed and waits for its retry's later
// run time retries; a key whose job succeeded or failed with no attempt left, or that has none, has no row. Jobs of keys no repository uses, in one transaction that is rolled back, so no
// worker sees them. Milliseconds, no request.
func parseStateStatement(t *testing.T, e *denv) {
	t.Helper()
	rolledBack(t, e, func(ctx context.Context, tx pgx.Tx) error {
		for i, j := range []struct{ key, state, runAt string }{
			{"first", "queued", "now()"},
			{"running", "running", "now()"},
			{"due", "queued", "now() - interval '1 second'"},
			{"retry", "queued", "now() + interval '1 hour'"},
			{"failed", "failed", "now()"},
			{"succeeded", "succeeded", "now()"},
		} {
			attempt := 1
			if j.key == "first" {
				attempt = 0
			}
			if _, err := tx.Exec(ctx, `INSERT INTO job (id, kind, state, attempt, run_at, dedup_key, dedup_mode)
				VALUES (('00000000-0000-7000-8000-0000000fc0' || lpad($1::int::text, 2, '0'))::uuid, 'deb-remote-parse', $2::job_state, $3,
				        `+j.runAt+`, 'it-parse-state:' || $4, 'coalesce')`, i, j.state, attempt, j.key); err != nil {
				return err
			}
		}
		want := map[string]q.DebRemoteParseStatesRow{
			"first":   {Runs: true},
			"running": {Runs: true},
			"due":     {Runs: true},
			"retry":   {Retries: true},
		}
		var list []string
		for _, k := range []string{"first", "running", "due", "retry", "failed", "succeeded", "none"} {
			list = append(list, "it-parse-state:"+k)
		}
		got, err := q.New(tx).DebRemoteParseStates(ctx, list)
		if err != nil {
			return err
		}
		if len(got) != len(want) {
			t.Errorf("states of %d keys %+v, want %d: a key whose job ended or that has none has no row", len(got), got, len(want))
		}
		for _, g := range got {
			k := strings.TrimPrefix(g.Key, "it-parse-state:")
			if w, ok := want[k]; !ok || w.Runs != g.Runs || w.Retries != g.Retries {
				t.Errorf("parse %q: %+v, want %+v", k, g, want[k])
			}
		}
		return nil
	})
}

// parsesSettled waits until no parse of the repository is queued or runs. The fetch of InRelease and the fetch of Packages.gz each enqueue
// the parse of main/binary-amd64, and the second job may still run once the first one's rows are written: a case that sets up the state
// the cleanup leaves days later waits for both, or the second job reads the release and writes the rows after the setup removed them.
func (e *denv) parsesSettled(id int64) {
	e.t.Helper()
	eventually(e.t, 10*time.Second, "the parses of the repository", func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key LIKE 'deb-remote-parse:' || $1::bigint || ':%'
			AND state IN ('queued', 'running', 'cancelling')`, id) == 0
	})
}

// openDB is a pool of the installation's database for the statement tests below, closed with the test.
func openDB(t *testing.T, e *denv) *postgres.DB {
	t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "debremote", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// rolledBack runs fn in one transaction of the installation's database and rolls it back.
func rolledBack(t *testing.T, e *denv, fn func(ctx context.Context, tx pgx.Tx) error) {
	t.Helper()
	errRollback := errors.New("rolled back")
	err := openDB(t, e).InTx(context.Background(), func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		if err := fn(context.Background(), ptx); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
}

// orphanByHash is what the housekeeping of the repository removes now: its statement with a grace that every stored file passed.
func orphanByHash(ctx context.Context, tx pgx.Tx, id int64) ([]string, error) {
	return q.New(tx).DebRemoteOrphanByHash(ctx, q.DebRemoteOrphanByHashParams{
		RepoID: id, After: "", Before: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), Batch: 100,
	})
}

// byHashHousekeeping holds the housekeeping's statement against a client's SHA-512 copy in folder, the directory that holds by-hash/
// (formats/debian.md R-DEB-021, Q-DEB-164): while a release the repository remembers lists the copy's file, no by-hash copy is an
// orphan; once the release lists another file at that path (a newer release, the older one forgotten after deb.by_hash_keep), the
// SHA-512 copy is one, and every orphan is a copy of that file. In one transaction that is rolled back. Milliseconds, no request.
func byHashHousekeeping(t *testing.T, e *denv, repo, folder string) {
	t.Helper()
	id := e.repoID(repo)
	copy512 := e.st.Text(`SELECT path FROM items WHERE repo_id = $1 AND parent_path = $2 AND trashed_at IS NULL`, id, folder+"by-hash/SHA512")
	rolledBack(t, e, func(ctx context.Context, tx pgx.Tx) error {
		orphans, err := orphanByHash(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(orphans) != 0 {
			t.Errorf("%s: the housekeeping lists %q while the release lists their files, want none", repo, orphans)
		}
		var blob []byte
		if err := tx.QueryRow(ctx, `SELECT blob_sha256 FROM items WHERE repo_id = $1 AND path = $2`, id, copy512).Scan(&blob); err != nil {
			return err
		}
		newer := sha256.Sum256([]byte("the file of a newer release"))
		tag, err := tx.Exec(ctx, `UPDATE deb_remote_files SET sha256 = $3 WHERE repo_id = $1 AND sha256 = $2`, id, blob, newer[:])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			t.Fatalf("%s: no release row lists the file of %s", repo, copy512)
		}
		if orphans, err = orphanByHash(ctx, tx, id); err != nil {
			return err
		}
		if !slices.Contains(orphans, copy512) {
			t.Errorf("%s: the housekeeping lists %q, want the SHA-512 copy %s of a file no release lists", repo, orphans, copy512)
		}
		for _, p := range orphans {
			var same bool
			if err := tx.QueryRow(ctx, `SELECT blob_sha256 = $3 FROM items WHERE repo_id = $1 AND path = $2`, id, p, blob).Scan(&same); err != nil {
				return err
			}
			if !same {
				t.Errorf("%s: the housekeeping lists %s, a copy of a file the release still lists", repo, p)
			}
		}
		return nil
	})
}

// flatRootByHashStatements holds the two statements that find the by-hash copies of a flat repository to its root, whose by-hash files
// lie at by-hash/SHA256/<hex> and by-hash/SHA512/<hex> with no folder before them (formats/debian.md Q-DEB-162), on the state the flat
// case of R-DEB-021 leaves (TestR_DEB_021_TheFlatDirectoryAndTheFlatRootAreServed): the parse read the flat root's Packages index by its
// SHA-256, and a client read Packages.gz by its SHA-512. In one transaction that is rolled back, without the release's file rows and the
// plain copies: the housekeeping lists both copies as orphans (R-DEB-021, Q-DEB-164), and the cleanup of a removed copy keeps the index's
// rows while its by-hash copy is stored (storage.md R-STOR-045). Milliseconds, no request.
func flatRootByHashStatements(t *testing.T, e *denv) {
	t.Helper()
	id := e.repoID(rFlatRoot)
	digest := e.st.Text(`SELECT encode(sha256, 'hex') FROM deb_remote_indexes WHERE repo_id = $1 AND dir = '' AND path = 'Packages'`, id)
	copyPath := "by-hash/SHA256/" + digest
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, id, copyPath); n != 1 {
		t.Fatalf("the parse's copy %s: %d items", copyPath, n)
	}
	copy512 := e.st.Text(`SELECT path FROM items WHERE repo_id = $1 AND parent_path = 'by-hash/SHA512' AND trashed_at IS NULL`, id)
	rolledBack(t, e, func(ctx context.Context, tx pgx.Tx) error {
		for _, stmt := range []string{`DELETE FROM deb_remote_files WHERE repo_id = $1`, `DELETE FROM remote_cache_entries WHERE repo_id = $1`} {
			if _, err := tx.Exec(ctx, stmt, id); err != nil {
				return err
			}
		}
		orphans, err := orphanByHash(ctx, tx, id)
		if err != nil {
			return err
		}
		if want := []string{copyPath, copy512}; !slices.Equal(orphans, want) {
			t.Errorf("the housekeeping lists %q, want the parse's copy and the client's SHA-512 copy %q", orphans, want)
		}
		sum, err := hex.DecodeString(digest)
		if err != nil {
			return err
		}
		dropped, err := q.New(tx).DebRemoteDropIndexes(ctx, q.DebRemoteDropIndexesParams{
			RepoID: id, Bases: []string{""}, Folders: []string{""}, Sha256s: [][]byte{sum}, Suffixes: rows.IndexSuffixes(),
		})
		if err != nil {
			return err
		}
		if dropped != 0 {
			t.Errorf("the cleanup dropped %d indexes whose by-hash copy %s is stored", dropped, copyPath)
		}
		return nil
	})
}

// sha512CopyKeepsIndexRows holds the cleanup's statement against a client's SHA-512 copy of the index the parse read (storage.md
// R-STOR-045, formats/debian.md Q-DEB-165) in folder, the directory that holds by-hash/, on the state a client's fetch of the index by
// its SHA-512 leaves: the parse read index (a path of deb_remote_indexes) by its SHA-256, and the client fetched the same file by its
// SHA-512. Without the plain copies, the removal of the SHA-256 copy keeps the rows while the SHA-512 copy is stored, and the removal of
// the SHA-512 copy, named by the SHA-256 of its bytes as the hook names it, takes them. In one transaction that is rolled back, the
// copies trashed rather than deleted. Milliseconds, no request.
func sha512CopyKeepsIndexRows(t *testing.T, e *denv, repo, folder, index string) {
	t.Helper()
	id := e.repoID(repo)
	eventually(t, 10*time.Second, repo+": the parsed rows of "+index, func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_remote_indexes WHERE repo_id = $1 AND path = $2`, id, index) == 1
	})
	digest := e.st.Text(`SELECT encode(sha256, 'hex') FROM deb_remote_indexes WHERE repo_id = $1 AND path = $2`, id, index)
	copy256 := folder + "by-hash/SHA256/" + digest
	copy512 := e.st.Text(`SELECT path FROM items WHERE repo_id = $1 AND parent_path = $2 AND trashed_at IS NULL AND encode(blob_sha256, 'hex') = $3`,
		id, folder+"by-hash/SHA512", digest)
	sum, err := hex.DecodeString(digest)
	if err != nil {
		t.Fatal(err)
	}
	rolledBack(t, e, func(ctx context.Context, tx pgx.Tx) error {
		drop := func(copyPath string) (int64, error) {
			if _, err := tx.Exec(ctx, `UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND path = $2`, id, copyPath); err != nil {
				return 0, err
			}
			return q.New(tx).DebRemoteDropIndexes(ctx, q.DebRemoteDropIndexesParams{
				RepoID: id, Bases: []string{""}, Folders: []string{strings.TrimSuffix(folder, "/")}, Sha256s: [][]byte{sum},
				Suffixes: rows.IndexSuffixes(),
			})
		}
		if _, err := tx.Exec(ctx, `DELETE FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata'`, id); err != nil {
			return err
		}
		dropped, err := drop(copy256)
		if err != nil {
			return err
		}
		if dropped != 0 {
			t.Errorf("%s: the removal of %s dropped %d indexes while the SHA-512 copy %s is stored, want none", repo, copy256, dropped, copy512)
		}
		if dropped, err = drop(copy512); err != nil {
			return err
		}
		if dropped != 1 {
			t.Errorf("%s: the removal of the last copy %s dropped %d indexes, want %s", repo, copy512, dropped, index)
		}
		return nil
	})
}

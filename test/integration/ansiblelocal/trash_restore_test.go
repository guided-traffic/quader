//go:build integration

package ansiblelocal

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// captured records the events the data port writes in a test's own transactions (the store of a test has no audit writer of its own).
type captured struct{ got []audit.Event }

func (c *captured) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	c.got = append(c.got, ev)
	return nil
}
func (c *captured) Record(context.Context, audit.Event) {}

// TestR_ANS_012_TheRestoreOfATrashedArchiveBringsItsVersionBack: the removal of a trashed archive deletes the version's row and leaves the
// tombstone, as a deletion does; the restore drops the tombstone of the archive's bytes with ansible.tombstone.cleared and queues the job
// ansible-reindex narrowed to the archives without a row, which writes the row from the archive again and reads no other archive, so
// the version's document answers again (storage.md R-STOR-023, Q-STOR-756, Q-ANS-159); a restore after an administrator cleared the
// tombstone queues it all the same. The store's calls run in the test's
// transactions with the archive's item put into and out of the trash by SQL, as the platform's trash and restore leave it. A third
// version whose archive yields no documentation records an empty set, which the documentation step does not read again (Q-ANS-167).
// Integration, area ansiblelocal, three archives of about a kilobyte; a few seconds with the job.
func TestR_ANS_012_TheRestoreOfATrashedArchiveBringsItsVersionBack(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0")
	e.mustPublish("1.1.0")
	ctx := context.Background()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(ctx, loaded.Config.Database, "ansiblelocal", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	events := &captured{}
	st, err := ansibledata.New(ansibledata.Options{DB: db, Recorder: events, Jobs: e.r.App.Queue()})
	if err != nil {
		t.Fatal(err)
	}
	id, path := e.repoID(), archivePath("1.0.0")
	sum, err := hex.DecodeString(e.st.Text(`SELECT encode(blob_sha256, 'hex') FROM items WHERE repo_id = $1 AND path = $2`, id, path))
	if err != nil || len(sum) != 32 {
		t.Fatalf("the archive's digest: %x %v", sum, err)
	}
	au := rows.Audit{RepoKey: project + "/" + repo, Actor: rows.Actor{}}
	tombstones := func() int64 {
		return e.st.Number(`SELECT count(*) FROM ansible_tombstones WHERE repo_id = $1 AND name = 'acme.tools'`, id)
	}

	e.st.Exec(`UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND path = $2`, id, path)
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		if err := st.RemoveVersion(ctx, tx, id, "acme.tools", "1.0.0", sum, true, au); err != nil {
			return err
		}
		return st.RemoveDocs(ctx, tx, id, "acme.tools", "1.0.0")
	}); err != nil {
		t.Fatal(err)
	}
	if e.versionRows() != 1 || tombstones() != 1 {
		t.Fatalf("after the trash: %d rows, %d tombstones; want one row and one tombstone", e.versionRows(), tombstones())
	}

	e.st.Exec(`UPDATE items SET trashed_at = NULL WHERE repo_id = $1 AND path = $2`, id, path)
	var restored bool
	if err := db.InTx(ctx, func(tx meta.Tx) (err error) {
		restored, err = st.RestoreVersion(ctx, tx, id, "acme.tools", "1.0.0", sum, au)
		return err
	}); err != nil || !restored {
		t.Fatalf("RestoreVersion = %v, %v", restored, err)
	}
	if tombstones() != 0 {
		t.Error("the restore left the tombstone")
	}
	cleared := 0
	for _, ev := range events.got {
		if ev.Type == audit.EventAnsibleTombstoneCleared {
			cleared++
		}
	}
	if cleared != 1 {
		t.Errorf("%d ansible.tombstone.cleared events, want 1", cleared)
	}
	waitFor(t, "the reindex to write the row again", 30*time.Second, func() bool { return e.versionRows() == 2 })
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != 200 {
		t.Errorf("the restored version's document: %d", a.Status)
	}
	// The restore's reindex is the narrowed one: it reads the restored archive and not 1.1.0's, which has its row (Q-ANS-159).
	job := func() string {
		return e.st.Text(`SELECT coalesce((SELECT args::text || ' ' || coalesce(result->>'read', '') FROM job
			WHERE kind = 'ansible-reindex' AND target_key = $1::bigint::text AND finished_at IS NOT NULL ORDER BY finished_at DESC LIMIT 1), '')`, id)
	}
	waitFor(t, "the reindex to finish", 30*time.Second, func() bool { return job() != "" })
	if got := job(); got != `{"missing": true} 1` {
		t.Errorf("the restore's reindex: %q, want the narrowed job that read one archive", got)
	}
	// A restore after an administrator cleared the tombstone writes no clearing and still queues the reindex, which lists the version.
	path11 := archivePath("1.1.0")
	sum11, err := hex.DecodeString(e.st.Text(`SELECT encode(blob_sha256, 'hex') FROM items WHERE repo_id = $1 AND path = $2`, id, path11))
	if err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND path = $2`, id, path11)
	if err := db.InTx(ctx, func(tx meta.Tx) error { return st.RemoveVersion(ctx, tx, id, "acme.tools", "1.1.0", sum11, true, au) }); err != nil {
		t.Fatal(err)
	}
	if found, err := st.ClearTombstone(ctx, id, "acme.tools", "1.1.0", au); err != nil || !found {
		t.Fatalf("the clearing: %v %v", found, err)
	}
	e.st.Exec(`UPDATE items SET trashed_at = NULL WHERE repo_id = $1 AND path = $2`, id, path11)
	if err := db.InTx(ctx, func(tx meta.Tx) (err error) {
		restored, err = st.RestoreVersion(ctx, tx, id, "acme.tools", "1.1.0", sum11, au)
		return err
	}); err != nil || restored {
		t.Fatalf("RestoreVersion after the clearing = %v, %v; want no tombstone cleared", restored, err)
	}
	waitFor(t, "the reindex to list 1.1.0 again", 30*time.Second, func() bool { return e.versionRows() == 2 })
	// An archive that yields no documentation records an empty set of the current generator: the documentation step reads no archive
	// again, and the version has no documentation to serve (Q-ANS-167).
	bare := spec("2.0.0")
	bare.Files = map[string]string{"meta/runtime.yml": "---\nrequires_ansible: '>=2.14.0'\n"}
	if a := e.publish(e.tokA, collectiontest.Build(bare), true); a.Status != 202 {
		t.Fatalf("publish 2.0.0: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1 AND version = '2.0.0' AND generator = $2
		AND entry_count = 0`, id, docgen.Version); n != 1 {
		t.Errorf("%d empty documentation rows of the current generator for 2.0.0, want 1", n)
	}
	reads := &countingDocs{}
	if _, _, err := st.RebuildDocs(ctx, id, reads, ""); err != nil || reads.n != 0 {
		t.Errorf("the documentation step read %d archives (%v), want none: every version was read by the current generator", reads.n, err)
	}
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/2.0.0/docs-blob/"); a.Status != 404 {
		t.Errorf("the docs-blob of a version without documentation: %d", a.Status)
	}
}

// countingDocs counts the archives the documentation step reads, and finds no documentation in any.
type countingDocs struct{ n int }

func (c *countingDocs) ReadArchive(context.Context, rows.ArchiveRef) (rows.ArchiveFacts, error) {
	return rows.ArchiveFacts{}, nil
}

func (c *countingDocs) ReadDocs(context.Context, rows.ArchiveRef) (rows.DocSet, error) {
	c.n++
	return rows.DocSet{}, nil
}

// TestR_ANS_012_ARestoredVersionIsInTheDocumentsWhenTheRestoreAnswers: acme.tools 1.0.0 is deleted into the trash through /files/ and
// restored through the management API on a replica of the role api. When the restore answers, the version's document answers 200 and its
// generated documentation is there: the request wrote the row and the documentation itself once the restore committed, while the
// queued narrowed reindex has not run yet, since it is queued the request's budget later (Q-ANS-166). Integration, area ansiblelocal,
// one archive of about a kilobyte, three replicas; 1.7 to 2.9 s.
func TestR_ANS_012_ARestoredVersionIsInTheDocumentsWhenTheRestoreAnswers(t *testing.T) {
	e := newEnvOpts(t, envOpts{split: true})
	e.mustPublish("1.0.0")
	id, path := e.repoID(), archivePath("1.0.0")
	e.deleteVersion("1.0.0")
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != http.StatusNotFound {
		t.Fatalf("the trashed version's document: %d", a.Status)
	}
	op := e.st.Text(`SELECT trash_operation::text FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NOT NULL`, id, path)
	a := e.st.Do(e.api, http.MethodPost, "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op})
	var res struct{ Restored, Skipped int }
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil || res.Restored != 1 || res.Skipped != 0 {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}

	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != http.StatusOK {
		t.Errorf("the restored version's document as the restore answered: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1 AND name = 'acme.tools' AND version = '1.0.0'
		AND source = 'generated'`, id); n != 1 {
		t.Errorf("%d generated documentation rows of the restored version as the restore answered, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-reindex' AND target_key = $1::bigint::text AND finished_at IS NULL
		AND args->>'missing' = 'true'`, id); n != 1 {
		t.Errorf("%d narrowed reindexes waiting behind the request's, want 1", n)
	}
}

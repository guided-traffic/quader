//go:build integration

package rpmlocal

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// sumsHold fails when a root's sums are not those of its live rows.
func (e *env) sumsHold(after string) {
	e.t.Helper()
	if wrong := e.st.Text(`SELECT coalesce(string_agg(o.root || ' ' || o.packages, ', '), '') FROM rpm_roots o
		JOIN repositories r ON r.id = o.repo_id AND r.key = $1
		CROSS JOIN LATERAL (SELECT count(*) AS n, coalesce(sum(p.primary_bytes), 0) AS a, coalesce(sum(p.filelists_bytes), 0) AS b,
			coalesce(sum(p.other_bytes), 0) AS c, coalesce(sum(p.kept_bytes), 0) AS k, coalesce(sum(octet_length(p.primary_xml)), 0) AS fa,
			coalesce(sum(octet_length(p.filelists_xml)), 0) AS fb, coalesce(sum(octet_length(p.other_xml)), 0) AS fc
			FROM rpm_packages p WHERE p.repo_id = o.repo_id AND p.root = o.root AND p.state = 'live') s
		WHERE (o.packages, o.primary_bytes, o.filelists_bytes, o.other_bytes, o.kept_bytes, o.primary_frame_bytes, o.filelists_frame_bytes, o.other_frame_bytes)
			IS DISTINCT FROM (s.n, s.a, s.b, s.c, s.k, s.fa, s.fb, s.fc)`, repo); wrong != "" {
		e.t.Errorf("after %s the sums of a root are not its rows': %s", after, wrong)
	}
}

// openTx begins a transaction on a connection of its own to the installation's database.
func (e *env) openTx() pgx.Tx {
	e.t.Helper()
	conn, err := pgx.Connect(e.t.Context(), testenv.PgDSN(e.t, e.st.Database()))
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.Begin(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(tx, "SET LOCAL search_path TO quader")
	return tx
}

func (e *env) exec(tx pgx.Tx, sql string, args ...any) {
	e.t.Helper()
	if _, err := tx.Exec(e.t.Context(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) commit(tx pgx.Tx) {
	e.t.Helper()
	if err := tx.Commit(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

// besideInOneFolder changes the two packages of a folder in transactions beside each other: the row of the folder is a transaction's from
// its commit step on, so an open one keeps no other waiting, and one that has reached the step does. What a savepoint takes back counts
// nowhere. Both packages are live again at the end.
func (e *env) besideInOneFolder(one, two string) {
	e.t.Helper()
	const set = `UPDATE rpm_packages SET state = $1 WHERE path = $2`
	open, next := e.openTx(), e.openTx()
	e.exec(open, set, "trashed", one)
	e.exec(next, "SET LOCAL lock_timeout = '1s'")
	e.exec(next, set, "trashed", two)
	e.commit(next)
	e.commit(open)
	e.sumsHold("two transactions beside each other in one folder")

	back := e.openTx()
	e.exec(back, set, "live", one)
	e.exec(back, "SAVEPOINT unit")
	e.exec(back, set, "live", two)
	e.exec(back, "ROLLBACK TO SAVEPOINT unit")
	e.commit(back)
	e.sumsHold("a unit a savepoint took back")
	if e.rows("a.path = $2 AND a.state = 'live'", one) != 1 || e.rows("a.path = $2 AND a.state = 'trashed'", two) != 1 {
		e.t.Error("the savepoint took back another unit")
	}
	e.st.Exec(set, "live", two)
	e.sumsHold("the packages back in the folder")
}

// listBytes is the bound of a list of a root.
var listBytes = repodata.DefaultLimits().Root().ListBytes

// fillTo sizes the package at path so that the list of files of its root is exactly at its bound: the statement and its arguments.
func fillTo(path string) (string, []any) {
	return `UPDATE rpm_packages p SET filelists_bytes = p.filelists_bytes + $3::bigint - o.filelists_bytes - o.packages
		FROM rpm_roots o, repositories r WHERE r.key = $1 AND p.repo_id = r.id AND p.path = $2 AND o.repo_id = p.repo_id AND o.root = p.root`,
		[]any{repo, path, listBytes}
}

// TestR_RPM_009_AFullFolderRefuses: the sums a root keeps are those of its live rows after uploads, a trash, a restore, a deletion for
// good and a change of the folder depth; an upload, one that ran beside the write that filled the folder, a restore and a change of the
// depth that would take the folder's list of files past its bound answer 409 and store nothing, and a restore's replay brings a file back
// all the same. While a change of the depth still moves the packages, an upload is held to what its folder will list (R-RPM-002, R-RPM-009,
// R-RPM-013, Q-RPM-4250, Q-RPM-35380). A row's recorded size fills the folder: no list of that size exists. One installation, seven
// packages of a few hundred bytes, about 4 s.
func TestR_RPM_009_AFullFolderRefuses(t *testing.T) {
	e := newEnv(t)
	path := func(root, name string) string { return root + "/" + name + "-1.0-1.noarch.rpm" }
	const arm = "el10/aarch64"
	put := func(root, name string) {
		t.Helper()
		status(t, e.put(e.tokA, path(root, name), small(name)), http.StatusCreated, "")
	}
	remove := func(p string) {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodDelete, e.api("/items?path=")+url.QueryEscape(p), e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("delete %s = %d %s", p, a.Status, a.Body)
		}
	}
	restore := func() testenv.Answer {
		return e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()})
	}
	depth := func(d int) testenv.Answer {
		return e.st.Do(e.r, http.MethodPatch, e.api(""), e.admin, map[string]any{"rpm": map[string]any{"depth": d}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	fill := func(p string) {
		t.Helper()
		sql, args := fillTo(p)
		e.st.Exec(sql, args...)
	}
	latest := func(event, path string) string {
		t.Helper()
		var entry string
		for _, j := range e.st.Journal(t, event) {
			if strings.Contains(string(j.Raw), path) {
				entry = string(j.Raw)
			}
		}
		if entry == "" {
			t.Fatalf("no %s of %s is journaled", event, path)
		}
		return entry
	}

	put(root, "a")
	put(root, "b")
	put(arm, "c")
	e.sumsHold("the uploads")
	e.besideInOneFolder(path(root, "a"), path(root, "b"))
	remove(path(root, "a"))
	e.sumsHold("a trash")
	first := e.operation()
	if a := restore(); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"restored":1`) {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}
	e.sumsHold("a restore")
	remove(path(arm, "c"))
	if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+url.QueryEscape(e.operation()), e.admin, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the purge: %d %s", a.Status, a.Body)
	}
	e.sumsHold("a deletion for good")
	put(arm, "c")
	for _, d := range []int{1, 0, 2} {
		if a := depth(d); a.Status != http.StatusOK {
			t.Fatalf("depth %d = %d %s", d, a.Status, a.Body)
		}
		e.sumsHold(fmt.Sprintf("the change to the depth %d", d))
	}
	// A job moves the packages after a save, and the next save does not wait for it.
	settled := func(what, where string) {
		t.Helper()
		testenv.WaitFor(t, what, 20*time.Second, func() bool { return e.rows("a.state = 'live' AND "+where) == 3 })
		e.sumsHold(what)
	}
	const apart, joined = "a.root IN ('el10/x86_64', 'el10/aarch64')", "a.root = ''"
	settled("the packages in their roots at the depth 2", apart)

	// While the packages wait for the move, a root counts what will lie in it: of the full root above it only its own packages, of the
	// roots below it all.
	change := func(d int) {
		t.Helper()
		if a := depth(d); a.Status != http.StatusOK {
			t.Fatalf("depth %d = %d %s", d, a.Status, a.Body)
		}
	}
	change(0)
	settled("the packages at the top at the depth 0", joined)
	fill(path(root, "b"))
	release := e.holdRow(path(arm, "c"))
	change(2)
	e.moveWaits()
	status(t, e.put(e.tokA, path(arm, "x"), small("x")), http.StatusCreated, "")
	status(t, e.put(e.tokA, path(root, "longer-than-c"), small("longer-than-c")), http.StatusConflict, "rpm_root_full")
	remove(path(arm, "x"))
	release()
	settled("the packages apart again", apart)
	release = e.holdRow(path(arm, "c"))
	change(0)
	e.moveWaits()
	status(t, e.put(e.tokA, "x-1.0-1.noarch.rpm", small("x")), http.StatusConflict, "rpm_root_full")
	release()
	settled("the packages at the top again", joined)
	change(2)
	settled("the packages apart for the rest", apart)

	// stored is everything a refused upload of d could leave.
	stored := func() string {
		return e.st.Text(`SELECT (SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path LIKE '%/d-%') || ' files, ' ||
			(SELECT count(*) FROM rpm_packages WHERE name = 'd') || ' rows, ' || (SELECT count(*) FROM packages WHERE name = 'd') || ' packages'`, repo)
	}
	const nothing = "0 files, 0 rows, 0 packages"
	refused := func(a testenv.Answer) {
		t.Helper()
		status(t, a, http.StatusConflict, "rpm_root_full")
		if !strings.Contains(string(a.Body), `The folder "el10/x86_64" is full: with this package its list of files would hold `) {
			t.Errorf("the refusal says %s", a.Body)
		}
		if got := stored(); got != nothing {
			t.Errorf("the refused upload left %s", got)
		}
		e.sumsHold("a refused upload")
	}

	// beside runs a write whose own check has passed and which waits in its commit step for the root's row, until the transaction that
	// holds the row has filled the folder.
	beside := func(write func() testenv.Answer) testenv.Answer {
		t.Helper()
		tx := e.openTx()
		sql, args := fillTo(path(root, "b"))
		e.exec(tx, sql, args...)
		e.exec(tx, "SELECT rpm_roots_settle()")
		answer := make(chan testenv.Answer, 1)
		go func() { answer <- write() }()
		testenv.WaitFor(t, "the write at the root's row", 10*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
				AND query LIKE '%rpm_roots_settle%'`) > 0
		})
		e.commit(tx)
		return <-answer
	}
	refused(beside(func() testenv.Answer { return e.put(e.tokA, path(root, "d"), small("d")) }))

	// The folder is at its bound: nothing more goes in, by whichever way.
	seq := e.changeSeq(root)
	refused(e.put(e.tokA, path(root, "d"), small("d")))
	status(t, e.put(e.tokA, path(root, "b"), small("b")), http.StatusOK, "")
	if now := e.changeSeq(root); now != seq {
		t.Errorf("the refused upload raised the root's change mark from %d to %d", seq, now)
	}
	status(t, e.put(e.tokA, path(arm, "e"), small("e")), http.StatusCreated, "")
	if a := depth(1); a.Status != http.StatusConflict || !bytes.Contains(a.Body, []byte("rpm_depth_conflict")) ||
		!bytes.Contains(a.Body, []byte(`would list more than Quader's metadata take of one folder (its list of files)`)) {
		t.Errorf("a depth that joins a full folder with another = %d %s", a.Status, a.Body)
	}
	if n := e.rows("a.root = 'el10'"); n != 0 {
		t.Errorf("the refused change moved %d rows", n)
	}
	// A restore of two packages whose own check has passed: the one of the folder that is full by its commit stays in the trash.
	remove(path(arm, "e"))
	remove(path(root, "a"))
	ids := []int64{}
	for _, p := range []string{path(root, "a"), path(arm, "e")} {
		ids = append(ids, e.st.Number(`SELECT id FROM items WHERE path = $1 AND trashed_at IS NOT NULL ORDER BY trashed_at DESC LIMIT 1`, p))
	}
	if a := beside(func() testenv.Answer {
		return e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"ids": ids})
	}); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "rpm_root_full") || !strings.Contains(string(a.Body), `"restored":1`) {
		t.Errorf("a restore beside the write that fills one of its folders = %d %s", a.Status, a.Body)
	}
	if e.rows("a.path = $2 AND a.state = 'trashed'", path(root, "a")) != 1 || e.rows("a.path = $2 AND a.state = 'live'", path(arm, "e")) != 1 {
		t.Error("the restore did not leave the full folder's package alone in the trash")
	}
	e.sumsHold("a restore beside the write that fills one of its folders")
	seq = e.changeSeq(root)
	if a := restore(); !strings.Contains(string(a.Body), "rpm_root_full") || !strings.Contains(string(a.Body), `"restored":0`) {
		t.Errorf("a restore into the full folder = %d %s", a.Status, a.Body)
	}
	if e.rows("a.path = $2 AND a.state = 'trashed'", path(root, "a")) != 1 || e.changeSeq(root) != seq {
		t.Error("the refused restore changed the package's row or its root")
	}
	e.sumsHold("the refusals")

	// The journal's entry of the first restore, for the deletion that holds the package now: the source took it back, so the replay does.
	entry := strings.ReplaceAll(latest(audit.EventArtifactRestored, path(root, "a")), first, e.operation())
	if res := e.st.Replay(audit.EventArtifactRestored, entry); res.Outcome != journal.Applied {
		t.Errorf("the replay of the restore into the full folder: %q %s", res.Outcome, res.Detail)
	}
	if e.rows("a.path = $2 AND a.state = 'live'", path(root, "a")) != 1 {
		t.Error("the replay left the package in the trash")
	}
	e.sumsHold("the replay")
}

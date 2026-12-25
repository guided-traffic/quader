//go:build integration

package apklocal

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// sumsHold fails when a directory's sums are not those of its live rows.
func (e *env) sumsHold(after string) {
	e.t.Helper()
	if wrong := e.st.Text(`SELECT coalesce(string_agg(d.dir || ' ' || d.packages, ', '), '') FROM apk_index_dirs d
		JOIN repositories r ON r.id = d.repo_id AND r.key = $1
		CROSS JOIN LATERAL (SELECT count(*) AS n, coalesce(sum(p.v2_bytes), 0) AS a, coalesce(sum(p.v2_decoded), 0) AS b,
			coalesce(sum(p.v3_bytes), 0) AS c, coalesce(sum(p.v3_decoded), 0) AS f
			FROM apk_packages p WHERE p.repo_id = d.repo_id AND p.dir = d.dir AND p.state = 'live') s
		WHERE (d.packages, d.v2_bytes, d.v2_decoded, d.v3_bytes, d.v3_decoded) IS DISTINCT FROM (s.n, s.a, s.b, s.c, s.f)`, repo); wrong != "" {
		e.t.Errorf("after %s the sums of a directory are not its rows': %s", after, wrong)
	}
}

// fillTo records so large an entry for the package at path that the v3 index of its directory is exactly at its bound: the statement, which
// takes the directory's row first, and its arguments.
func fillTo(path string) (string, []any) {
	return `WITH d AS (
			SELECT d.repo_id, d.dir, $3::bigint - d.v3_bytes AS room FROM apk_index_dirs d JOIN repositories r ON r.id = d.repo_id
			WHERE r.key = $1 AND $2 LIKE d.dir || '/%' FOR UPDATE OF d
		), p AS (
			UPDATE apk_packages p SET v3_bytes = p.v3_bytes + d.room FROM d WHERE p.repo_id = d.repo_id AND p.path = $2
		) UPDATE apk_index_dirs x SET v3_bytes = x.v3_bytes + d.room FROM d WHERE x.repo_id = d.repo_id AND x.dir = d.dir`,
		[]any{repo, path, dirindex.DefaultBounds().Index}
}

// TestR_APK_009_AFullDirectoryRefuses: the sums a directory keeps are those of its live rows after uploads, a trash, a restore and a
// deletion for good; an upload, one that ran beside the write that filled the directory, and a restore that would take the directory's v3
// index past its bound answer 409 and store nothing, and a restore's replay brings a file back all the same (R-APK-009, R-APK-013,
// R-APK-014, Q-APK-1590). A row's recorded size fills the directory: no index of that size exists. One installation, five packages of
// about 575 bytes.
func TestR_APK_009_AFullDirectoryRefuses(t *testing.T) {
	e := newEnv(t)
	const dir, arm = "v3.25/main/x86_64", "v3.25/main/aarch64"
	path := func(dir, name string) string { return dir + "/" + name + "-1.0-r0.apk" }
	send := func(dir, name string) testenv.Answer {
		return e.put(e.tokA, path(dir, name), apktest.Package(name, "1.0-r0", dirindex.Arch(dir)))
	}
	put := func(dir, name string) {
		t.Helper()
		status(t, send(dir, name), http.StatusCreated, "")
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

	put(dir, "a")
	put(dir, "b")
	put(arm, "c")
	e.sumsHold("the uploads")
	if n := e.rows("a.v2_bytes < 100 OR a.v2_decoded < 900 OR a.v3_bytes < 100 OR a.v3_decoded < 900"); n != 0 {
		t.Errorf("%d packages count less than an entry takes", n)
	}
	remove(path(dir, "a"))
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

	// refused holds the answer to an upload of d, which leaves nothing.
	refused := func(a testenv.Answer) {
		t.Helper()
		status(t, a, http.StatusConflict, "apk_directory_full")
		var p struct {
			Detail, Directory, List string
			Limit                   int64
		}
		if err := json.Unmarshal(a.Body, &p); err != nil || p.Directory != dir || p.List != "v3" || p.Limit != dirindex.DefaultBounds().Index ||
			!strings.HasPrefix(p.Detail, "The directory "+dir+" of this repository is full: its index Packages.adb would take ") {
			t.Errorf("the refusal says %s", a.Body)
		}
		if got := e.st.Text(`SELECT (SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path LIKE '%/d-%') || ' files, ' ||
			(SELECT count(*) FROM apk_packages WHERE name = 'd') || ' rows, ' || (SELECT count(*) FROM packages WHERE name = 'd') || ' packages'`, repo); got != "0 files, 0 rows, 0 packages" {
			t.Errorf("the refused upload left %s", got)
		}
		e.sumsHold("a refused upload")
	}

	// The upload has passed the check before its commit and waits for the directory's row, which another transaction fills.
	conn, err := pgx.Connect(t.Context(), testenv.PgDSN(t, e.st.Database()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	if _, err := conn.Exec(t.Context(), "SET search_path TO quader"); err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sql, args := fillTo(path(dir, "b"))
	if _, err := tx.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
	answer := make(chan testenv.Answer, 1)
	go func() { answer <- send(dir, "d") }()
	testenv.WaitFor(t, "the upload at the directory's row", 10*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			AND query LIKE '%INSERT INTO apk_index_dirs%'`) > 0
	})
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	refused(<-answer)

	// The directory is at its bound: nothing more goes in, by whichever way.
	seq := e.dirSeq(dir)
	refused(send(dir, "d"))
	status(t, send(dir, "b"), http.StatusOK, "")
	if now := e.dirSeq(dir); now != seq {
		t.Errorf("the refused upload raised the directory's change mark from %d to %d", seq, now)
	}
	put(arm, "e")
	remove(path(dir, "a"))
	sql, args = fillTo(path(dir, "b"))
	e.st.Exec(sql, args...)
	seq = e.dirSeq(dir)
	if a := restore(); !strings.Contains(string(a.Body), "apk_directory_full") || !strings.Contains(string(a.Body), `"restored":0`) {
		t.Errorf("a restore into the full directory = %d %s", a.Status, a.Body)
	}
	if e.rows("a.path = $2 AND a.state = 'trashed'", path(dir, "a")) != 1 || e.dirSeq(dir) != seq {
		t.Error("the refused restore changed the package's row or its directory")
	}
	e.sumsHold("the refusals")

	// The journal's entry of the first restore, for the deletion that holds the package now: the source took it back, so the replay does.
	entry := ""
	for _, j := range e.st.Journal(t, audit.EventArtifactRestored) {
		if strings.Contains(string(j.Raw), path(dir, "a")) {
			entry = strings.ReplaceAll(string(j.Raw), first, e.operation())
		}
	}
	if res := e.st.Replay(audit.EventArtifactRestored, entry); res.Outcome != journal.Applied {
		t.Errorf("the replay of the restore into the full directory: %q %s", res.Outcome, res.Detail)
	}
	if e.rows("a.path = $2 AND a.state = 'live'", path(dir, "a")) != 1 {
		t.Error("the replay left the package in the trash")
	}
	e.sumsHold("the replay")
}

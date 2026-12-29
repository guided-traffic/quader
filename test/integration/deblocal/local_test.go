//go:build integration

package deblocal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func codeOf(t *testing.T, body []byte) string {
	t.Helper()
	i := strings.Index(string(body), `"code":"`)
	if i < 0 {
		t.Fatalf("no code in %s", body)
	}
	rest := string(body)[i+len(`"code":"`):]
	return rest[:strings.IndexByte(rest, '"')]
}

// R-DEB-006: a new file answers 201, the same bytes again answer 200 and add coordinates, other bytes for the version answer 409, and the
// rows, the suites' numbers and the item's properties follow.
func TestR_DEB_006_UploadStoresTheFileWithItsCoordinates(t *testing.T) {
	e := newEnv(t)
	body := build(t, "hello", "2.10-3", nil)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 201, []string{"stable"})
	if a["path"] != poolHello || a["package"] != "hello" || a["version"] != "2.10-3" {
		t.Errorf("answer = %v", a)
	}
	if got := e.coordinates(poolHello); got != "stable/main" {
		t.Errorf("coordinates = %q", got)
	}
	if got := e.changeSeq("stable"); got != 1 {
		t.Errorf("change_seq of stable = %d", got)
	}
	if got := e.st.Text(`SELECT COALESCE((SELECT p.value FROM item_properties p JOIN items i ON i.id = p.item_id JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = $2 AND p.key = 'deb.coordinate'), '')`, repo, poolHello); got != "stable/main" {
		t.Errorf("deb.coordinate = %q", got)
	}

	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 200, []string{"testing"}, "main", "contrib")
	if got := e.coordinates(poolHello); got != "stable/main,testing/contrib,testing/main" {
		t.Errorf("coordinates after the second upload = %q", got)
	}
	if got := e.changeSeq("stable"); got != 1 {
		t.Errorf("a suite the second upload did not touch has change_seq %d", got)
	}

	other := build(t, "hello", "2.10-3", func(s *debgen.Spec) { s.Line = "other bytes" })
	if r := e.upload(e.tokA, "hello_2.10-3_amd64.deb", other, []string{"stable"}); r.Status != 409 || codeOf(t, r.Body) != "deb_version_exists" {
		t.Errorf("other bytes = %d %s", r.Status, r.Body)
	}
	if r := e.upload(e.tokA, "hello_2.10-3_amd64.deb", body, nil); r.Status != 400 || codeOf(t, r.Body) != "deb_distribution_required" {
		t.Errorf("no distribution = %d %s", r.Status, r.Body)
	}
	if r := e.upload(e.tokA, "bad.deb", []byte("garbage"), []string{"stable"}); r.Status != 422 || codeOf(t, r.Body) != "deb_invalid_archive" {
		t.Errorf("garbage = %d %s", r.Status, r.Body)
	}
	if r := e.upload(e.tokC, "hello_2.11-1_amd64.deb", build(t, "hello", "2.11-1", nil), []string{"stable"}); r.Status != 403 {
		t.Errorf("a reader's upload = %d %s", r.Status, r.Body)
	}
	if r := e.st.Do(e.r, "GET", "/api/deb/"+project+"/"+repo+"/"+poolHello, e.tokC, nil); r.Status != 200 || string(r.Body) != string(body) {
		t.Errorf("download = %d, %d bytes", r.Status, len(r.Body))
	}
}

// R-DEB-009: PUT .../deb/coordinates replaces the coordinates; an added one needs deploy, a removed one delete, and every change is recorded.
func TestR_DEB_009_CoordinatesChangeNeedsDeployAndDelete(t *testing.T) {
	e := newEnv(t)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})

	// bob may deploy, not delete: adding a coordinate is allowed, removing one is not.
	if a := e.setCoordinates(e.tokB, poolHello, [2]string{"stable", "main"}, [2]string{"testing", "main"}); a.Status != 200 {
		t.Fatalf("add = %d %s", a.Status, a.Body)
	}
	if got := e.coordinates(poolHello); got != "stable/main,testing/main" {
		t.Errorf("coordinates = %q", got)
	}
	if a := e.setCoordinates(e.tokB, poolHello, [2]string{"testing", "main"}); a.Status != 403 {
		t.Errorf("a removal by a deployer = %d %s", a.Status, a.Body)
	}
	if a := e.setCoordinates(e.tokC, poolHello, [2]string{"stable", "main"}, [2]string{"testing", "main"}, [2]string{"unstable", "main"}); a.Status != 403 {
		t.Errorf("a change by a reader = %d %s", a.Status, a.Body)
	}
	if got := e.coordinates(poolHello); got != "stable/main,testing/main" {
		t.Errorf("a refused change altered the coordinates: %q", got)
	}

	seqBefore := e.changeSeq("stable")
	a := e.setCoordinates(e.tokA, poolHello, [2]string{"testing", "main"})
	if a.Status != 200 {
		t.Fatalf("move = %d %s", a.Status, a.Body)
	}
	if got := e.coordinates(poolHello); got != "testing/main" {
		t.Errorf("coordinates after the move = %q", got)
	}
	if e.changeSeq("stable") <= seqBefore {
		t.Error("the suite the file left was not raised")
	}
	if n := e.events("deb.coordinates.changed"); n != 2 {
		t.Errorf("deb.coordinates.changed events = %d, want one per change", n)
	}

	if a := e.setCoordinates(e.tokA, poolHello); a.Status != 422 {
		t.Errorf("an empty list = %d %s", a.Status, a.Body)
	}
	if a := e.setCoordinates(e.tokA, poolHello, [2]string{"Bad Suite", "main"}); a.Status != 400 {
		t.Errorf("a suite outside the grammar = %d %s", a.Status, a.Body)
	}
	if a := e.setCoordinates(e.tokA, "pool/h/hello/missing_1.0-1_amd64.deb", [2]string{"stable", "main"}); a.Status != 404 {
		t.Errorf("a missing file = %d %s", a.Status, a.Body)
	}
}

// R-DEB-009: 64 suites per repository, 32 components per suite, 32 coordinates per file; more answers 422.
func TestR_DEB_009_BoundsAnswer422(t *testing.T) {
	e := newEnv(t)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"s0"})
	for n := 1; n < 64; n++ {
		a := e.setCoordinates(e.tokA, poolHello, [2]string{"s0", "main"}, [2]string{suiteName(n), "main"})
		if a.Status != 200 {
			t.Fatalf("suite %d = %d %s", n, a.Status, a.Body)
		}
	}
	a := e.setCoordinates(e.tokA, poolHello, [2]string{"s0", "main"}, [2]string{"one-too-many", "main"})
	if a.Status != 422 {
		t.Errorf("the 65th suite = %d %s", a.Status, a.Body)
	}
	if got := e.st.Number(`SELECT count(*) FROM deb_suites s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1`, repo); got != 64 {
		t.Errorf("suites = %d", got)
	}
}

func suiteName(n int) string { return "s" + string(rune('a'+n/26)) + string(rune('a'+n%26)) }

// R-DEB-013: deleting a file through its route needs delete, moves it to the trash can with its rows kept, raises the suites and writes
// deb.package.deleted; the same file is refused while it is in the trash, and its permanent removal frees it (R-STOR-022).
func TestR_DEB_013_DeleteRemovesTheFileAndRecordsIt(t *testing.T) {
	e := newEnv(t)
	body := build(t, "hello", "2.10-3", nil)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 201, []string{"stable"})
	path := "/api/deb/" + project + "/" + repo + "/" + poolHello
	if a := e.st.Do(e.r, "DELETE", path, e.tokB, nil); a.Status != 403 {
		t.Errorf("a deployer's delete = %d %s", a.Status, a.Body)
	}
	seq := e.changeSeq("stable")
	if a := e.st.Do(e.r, "DELETE", path, e.tokA, nil); a.Status != 204 {
		t.Fatalf("delete = %d %s", a.Status, a.Body)
	}
	if got := e.st.Number(`SELECT count(*) FROM deb_binaries b JOIN repositories r ON r.id = b.repo_id JOIN items i ON i.id = b.item_id
		WHERE r.key = $1 AND i.trashed_at IS NULL`, repo); got != 0 {
		t.Errorf("live rows left = %d", got)
	}
	if e.changeSeq("stable") <= seq {
		t.Error("the suite was not raised by the deletion")
	}
	if e.events("deb.package.deleted") != 1 {
		t.Errorf("deb.package.deleted events = %d", e.events("deb.package.deleted"))
	}
	if a := e.st.Do(e.r, "GET", path, e.tokA, nil); a.Status != 404 {
		t.Errorf("get after delete = %d", a.Status)
	}
	// The trash holds the number; once the file is removed for good the bytes can be uploaded again as a new file.
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 409, []string{"stable"})
	e.st.Exec(`UPDATE storage_settings SET trash_retention_days = 0 WHERE id = 1`)
	if res, err := e.r.App.Items().PurgeExpiredTrash(t.Context(), false); err != nil || res.Err() != nil {
		t.Fatal(err, res.Err())
	}
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 201, []string{"stable"})
}

// R-API-086: a version whose two architectures depend on different names depends on both; deleting one architecture's file leaves the
// relations of the other, in the removing transaction. Integration, area deblocal, two generated packages of a few hundred bytes; about
// one second.
func TestR_API_086_AnArchitecturesFileThatGoesTakesItsRelationsAlong(t *testing.T) {
	e := newEnv(t)
	for arch, dep := range map[string]string{"amd64": "libfoo1", "arm64": "libbar1"} {
		e.mustUpload(e.tokA, "hello_2.10-3_"+arch+".deb", build(t, "hello", "2.10-3", func(s *debgen.Spec) {
			s.Architecture, s.Depends = arch, dep
		}), 201, []string{"stable"})
	}
	names := func() string {
		t.Helper()
		return e.st.Text(`SELECT COALESCE(string_agg(d.name, ',' ORDER BY d.name), '') FROM package_dependencies d
			JOIN package_versions pv ON pv.id = d.version_id JOIN packages p ON p.id = pv.package_id
			JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = 'hello' AND NOT d.provides`, repo)
	}
	if got := names(); got != "libbar1,libfoo1" {
		t.Fatalf("the version's relations = %q", got)
	}
	if a := e.st.Do(e.r, "DELETE", "/api/deb/"+project+"/"+repo+"/pool/h/hello/hello_2.10-3_arm64.deb", e.tokA, nil); a.Status != 204 {
		t.Fatalf("delete = %d %s", a.Status, a.Body)
	}
	if got := names(); got != "libfoo1" {
		t.Errorf("after the arm64 file went, the version's relations = %q", got)
	}
}

// TestR_API_086_AProvidedNameHoldsTheVersionItsProvidesNames: "Used by" of a Debian version marks a relation on a name it provides
// against the version its Provides names (Q-API-490, Debian Policy 7.5): a versioned Provides holds a constraint its version meets, a
// name provided without a version holds no constraint, and a constraint on the package's own name is held against the version itself;
// a version the reader may not read answers 404. Integration, area deblocal, two generated packages of a few hundred bytes; about one
// second.
func TestR_API_086_AProvidedNameHoldsTheVersionItsProvidesNames(t *testing.T) {
	e := newEnv(t)
	e.mustUpload(e.tokA, "quader-mta_2.1-1_amd64.deb", build(t, "quader-mta", "2.1-1", func(s *debgen.Spec) {
		s.Provides = "mail-transport-agent (= 2.1), smtp-server"
	}), 201, []string{"stable"})
	e.mustUpload(e.tokA, "quader-mailer_1.0_amd64.deb", build(t, "quader-mailer", "1.0", func(s *debgen.Spec) {
		s.Depends = "mail-transport-agent (>= 2.0), smtp-server (>= 1.0), quader-mta (>= 3)"
	}), 201, []string{"stable"})
	id := view.ID("deb", "quader-mta")
	a := e.st.Do(e.r, "GET", "/api/v1/packages/"+url.PathEscape(id)+"/versions/2.1-1/dependents", e.tokC, nil)
	var got []string
	items, _ := a.JSON(t)["items"].([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		rels, _ := m["relations"].([]any)
		for _, r := range rels {
			rel, _ := r.(map[string]any)
			got = append(got, fmt.Sprintf("%v@%v %v %v %v", m["name"], m["version"], rel["via"], rel["range"], rel["holds"]))
		}
	}
	want := "quader-mailer@1.0 mail-transport-agent >= 2.0 yes; quader-mailer@1.0 quader-mta >= 3 no; quader-mailer@1.0 smtp-server >= 1.0 no"
	if a.Status != http.StatusOK || strings.Join(got, "; ") != want {
		t.Errorf("the users of quader-mta 2.1-1: %d %q\nwant %q", a.Status, got, want)
	}
	if a := e.st.Do(e.r, "GET", "/api/v1/packages/"+url.PathEscape(id)+"/versions/9.9/dependents", e.tokC, nil); a.Status != http.StatusNotFound {
		t.Errorf("a version the repository does not hold: %d %s", a.Status, a.Body)
	}
}

// R-AUTHZ-018: the ownership of a name is claimed by the first upload; another deployer cannot add a version or move the file.
func TestR_AUTHZ_018_OwnershipHoldsForUploadAndCoordinates(t *testing.T) {
	e := newOwnedEnv(t)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	if a := e.upload(e.tokB, "hello_2.11-1_amd64.deb", build(t, "hello", "2.11-1", nil), []string{"stable"}); a.Status != 403 || codeOf(t, a.Body) != "package_owned_by_other_owner" {
		t.Errorf("a version by another deployer = %d %s", a.Status, a.Body)
	}
	if a := e.setCoordinates(e.tokB, poolHello, [2]string{"stable", "main"}, [2]string{"testing", "main"}); a.Status != 403 {
		t.Errorf("coordinates by another deployer = %d %s", a.Status, a.Body)
	}
	if got := e.coordinates(poolHello); got != "stable/main" {
		t.Errorf("coordinates = %q", got)
	}
	t.Run("R-DEB-009 a change of the coordinates takes the repository's row before the name's", func(t *testing.T) {
		e := e.at(t)
		e.coordinatesTakeTheRepositoryFirst()
	})
}

// coordinatesTakeTheRepositoryFirst changes the coordinates into a suite the repository does not have while another transaction holds the
// repository's row: the change waits with the ownership row of its name free, and answers 404 once the repository has gone. It removes
// the repository.
func (e *env) coordinatesTakeTheRepositoryFirst() {
	e.t.Helper()
	ctx := e.t.Context()
	conn, err := pgx.Connect(ctx, testenv.PgDSN(e.t, e.st.Database()))
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	var id int64
	if err := tx.QueryRow(ctx, `SELECT id FROM quader.repositories WHERE key = $1 FOR UPDATE`, repo).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	answer := make(chan testenv.Answer, 1)
	go func() {
		answer <- e.setCoordinates(e.tokA, poolHello, [2]string{"stable", "main"}, [2]string{"fresh", "main"})
	}()
	// The statement tells the change from a job of the repository that waits for the same row.
	testenv.WaitFor(e.t, "the change of the coordinates waiting for the repository's row", 20*time.Second, func() bool {
		return len(answer) > 0 || e.st.Number(`SELECT count(*) FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE NOT l.granted AND $1::int = ANY(pg_blocking_pids(l.pid)) AND a.query ~ 'RepositoryKeyShare|DebEnsureSuite'`, conn.PgConn().PID()) > 0
	})
	if len(answer) > 0 {
		a := <-answer
		e.t.Fatalf("the change did not wait for the repository's row: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`WITH name AS (SELECT 1 FROM package_ownership WHERE domain = 'repo:' || $1::bigint AND package_name = 'hello' FOR UPDATE NOWAIT)
		SELECT count(*) FROM name`, id); n != 1 {
		e.t.Fatalf("%d ownership rows of the package, want 1", n)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM quader.repositories WHERE id = $1`, id); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
	if a := <-answer; a.Status != 404 || codeOf(e.t, a.Body) != "repository_not_found" {
		e.t.Errorf("a change whose repository has gone = %d %s", a.Status, a.Body)
	}
}

// R-DEB-009: the architectures of a suite are the configured ones and those of its files, at most 32. An upload of one more answers 422
// and stores nothing, a change of the settings that would make one more answers 422 as well, and the suite's index builds throughout.
// Three packages of a few hundred bytes, the rest of the bound is configured; the rows of a fourth upload are stored without its file.
func TestR_DEB_009_ASuitesArchitecturesAreBounded(t *testing.T) {
	names := []string{"amd64"}
	for i := len(names); i < 32; i++ {
		names = append(names, fmt.Sprintf("arch%d", i))
	}
	member := func(archs []string) map[string]any {
		return map[string]any{"local": map[string]any{"packageOwnership": "off"}, "deb": map[string]any{"architectures": archs}}
	}
	cfg, err := json.Marshal(member(names))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnvWith(t, string(cfg))
	arch := func(a string) []byte { return build(t, "tool", "1.0-1", func(s *debgen.Spec) { s.Architecture = a }) }
	configure := func(archs []string) testenv.Answer {
		return e.st.Do(e.r, "PATCH", "/api/v1/projects/"+project+"/repositories/"+repo, e.tokAdmin, member(archs),
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	refused := func(what string, a testenv.Answer, pointer string) {
		t.Helper()
		if a.Status != 422 || codeOf(t, a.Body) != "validation_failed" || !strings.Contains(string(a.Body), "out_of_range") ||
			!strings.Contains(string(a.Body), "at most 32 architectures") || !strings.Contains(string(a.Body), `"`+pointer+`"`) {
			t.Errorf("%s = %d %s", what, a.Status, a.Body)
		}
	}

	seq := seqOf(e, e.mustUpload(e.tokA, "tool_1.0-1_amd64.deb", arch("amd64"), 201, []string{"stable"}), "stable")
	if s := e.waitIndex("stable", seq); s.State != "current" {
		t.Fatalf("the suite at the bound is %s %s", s.State, s.Reason)
	}
	refused("one architecture more", e.upload(e.tokA, "tool_1.0-1_arm64.deb", arch("arm64"), []string{"stable"}), "/coordinates")
	if n := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE '%arm64.deb'`); n != 0 {
		t.Errorf("the refused upload left %d files", n)
	}
	seq = seqOf(e, e.mustUpload(e.tokA, "tool_1.0-1_all.deb", arch("all"), 201, []string{"stable"}), "stable")

	// The settings give up one name, a package takes it, and the settings cannot have it back.
	if a := configure(names[:31]); a.Status != 200 {
		t.Fatalf("one name less = %d %s", a.Status, a.Body)
	}
	if now := e.changeSeq("stable"); now <= seq {
		t.Errorf("the change of the architectures left the suite at %d", now)
	}
	e.mustUpload(e.tokA, "tool_1.0-1_arm64.deb", arch("arm64"), 201, []string{"stable"})
	refused("settings with one architecture more", configure(names), "/deb/architectures")
	if s := e.waitIndex("stable", e.changeSeq("stable")); s.State != "current" {
		t.Errorf("the suite is %s %s", s.State, s.Reason)
	}

	// An upload whose suite is new to the repository and not yet committed counts as well: the change waits for it, and does not hold the lock
	// of the repository's settings meanwhile, which a first publish takes before its commit (architecture.md Q-ARCH-97070). The new list
	// fits the suite stable and not the new one, whose files have two architectures outside it.
	next := append(slices.Clone(names[:30]), "archnew")
	a := e.besideAnUploadIntoANewSuite("testing", []string{"arm64", names[30]}, func() testenv.Answer { return configure(next) })
	refused("settings that do not fit a suite just created", a, "/deb/architectures")
	if n := e.st.Number(`SELECT count(*) FROM repositories WHERE key = $1 AND config #> '{deb,architectures}' = to_jsonb($2::text[])`,
		repo, names[:31]); n != 1 {
		t.Error("the refused change left another list than the one before it")
	}
}

// besideAnUploadIntoANewSuite makes a change of the architectures while another transaction has stored the rows of an upload into a suite
// the repository did not have, whose files have the architectures archs.
func (e *env) besideAnUploadIntoANewSuite(suite string, archs []string, change func() testenv.Answer) testenv.Answer {
	e.t.Helper()
	ctx := e.t.Context()
	conn, err := pgx.Connect(ctx, testenv.PgDSN(e.t, e.st.Database()))
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = conn.Close(context.Background()) })
	id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
	tx, err := conn.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO quader.deb_suites (repo_id, suite) VALUES ($1, $2)`, id, suite); err != nil {
		e.t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO quader.deb_index_sums (repo_id, suite, component, architecture, paragraphs, bytes)
		SELECT $1, $2, 'main', a, 1, 1 FROM unnest($3::text[]) a`, id, suite, archs); err != nil {
		e.t.Fatal(err)
	}
	answer := make(chan testenv.Answer, 1)
	go func() { answer <- change() }()
	testenv.WaitFor(e.t, "the change of the architectures waiting for the open upload", 20*time.Second, func() bool {
		return len(answer) > 0 || e.st.Number(`SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype IN ('transactionid', 'tuple')`) > 0
	})
	if len(answer) > 0 {
		a := <-answer
		e.t.Fatalf("the change of the architectures did not wait for the open upload: %d %s", a.Status, a.Body)
	}
	var free bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock_shared(9, $1::int)`, id).Scan(&free); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
	if !free {
		e.t.Error("the change of the architectures holds the lock of the settings while it waits for an open upload, whose commit takes it")
	}
	return <-answer
}

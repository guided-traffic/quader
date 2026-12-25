//go:build integration

package deblocal

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// sumsWrong lists the indexes whose kept sums are not those of the files listed in them.
const sumsWrong = `SELECT coalesce(string_agg(concat_ws(' ', suite, component, architecture, s.paragraphs, s.bytes, 'and not', n.paragraphs, n.bytes), ', '), '')
	FROM quader.deb_index_sums s FULL JOIN (
		SELECT c.repo_id, c.suite, c.component, b.architecture, count(*) AS paragraphs, sum(b.index_bytes) AS bytes
		  FROM quader.deb_coordinates c JOIN quader.deb_binaries b ON b.item_id = c.item_id GROUP BY 1, 2, 3, 4) n USING (repo_id, suite, component, architecture)
	WHERE (s.paragraphs, s.bytes) IS DISTINCT FROM (n.paragraphs, n.bytes)`

// sumsHold fails when the sums in one of the databases are not a recount of the rows.
func (e *env) sumsHold(after, database string) {
	e.t.Helper()
	conn, err := pgx.Connect(e.t.Context(), testenv.PgDSN(e.t, database))
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = conn.Close(e.t.Context()) }()
	var wrong string
	var kept int
	if err := conn.QueryRow(e.t.Context(), sumsWrong).Scan(&wrong); err != nil {
		e.t.Fatal(err)
	}
	if err := conn.QueryRow(e.t.Context(), `SELECT count(*) FROM quader.deb_index_sums`).Scan(&kept); err != nil {
		e.t.Fatal(err)
	}
	if wrong != "" || kept == 0 {
		e.t.Errorf("after %s the sums of %d indexes are not their files': %s", after, kept, wrong)
	}
}

// TestR_DEB_009_AFullIndexRefuses: a write that would take an index past what Quader's readers take of one answers 409 with the index and
// the bound and stores nothing: an upload, one of the architecture all, a change of a file's suites, which only the commit refuses, and a
// copy, which names the file. Other indexes of the repository take the file, one removed for good makes room, and a restore's replay
// repeats what the source took. The index's own sums say that it is full: no index of that size exists. One installation, five package
// files of a few hundred bytes.
func TestR_DEB_009_AFullIndexRefuses(t *testing.T) {
	const source = "deb-source"
	e := newEnvOpts(t, envOpts{seed: func(e *env) {
		e.st.Repository(source, "local", "deb", "{}")
		e.st.Policy("deb-source-writers", []string{"read", "deploy", "delete"}, []string{source}, e.alice)
	}})
	pkg := func(name, arch string) []byte {
		return build(t, name, "1.0-1", func(s *debgen.Spec) { s.Architecture = arch })
	}
	put := func(name, arch string, want int, suites ...string) {
		t.Helper()
		e.mustUpload(e.tokA, name+"_1.0-1_"+arch+".deb", pkg(name, arch), want, suites)
	}
	path := func(name string) string { return "pool/" + name[:1] + "/" + name + "/" + name + "_1.0-1_amd64.deb" }
	put("first", "amd64", 201, "stable")
	put("mover", "amd64", 201, "stable", "testing")
	if a := e.setCoordinates(e.tokA, path("mover"), [2]string{"testing", "main"}); a.Status != 200 {
		t.Fatalf("mover leaves stable: %d %s", a.Status, a.Body)
	}
	e.sumsHold("the uploads and the change", e.st.Database())

	const limit = index.MaxMergedParagraphs / 2
	e.st.Exec(`UPDATE deb_index_sums s SET paragraphs = $2 FROM repositories r WHERE r.id = s.repo_id AND r.key = $1 AND s.suite = 'stable' AND s.architecture = 'amd64'`, repo, limit)
	state := func() string {
		return e.st.Text(`SELECT concat_ws(' ', (SELECT count(*) FROM items i WHERE i.repo_id = r.id AND i.path LIKE 'pool/%'), (SELECT count(*) FROM deb_binaries b WHERE b.repo_id = r.id),
			(SELECT count(*) FROM packages p WHERE p.repo_id = r.id), (SELECT string_agg(suite || change_seq, ' ' ORDER BY suite) FROM deb_suites s WHERE s.repo_id = r.id),
			(SELECT string_agg(concat_ws(' ', suite, component, architecture, paragraphs, bytes), ' ' ORDER BY suite, component, architecture) FROM deb_index_sums s WHERE s.repo_id = r.id))
			FROM repositories r WHERE r.key = $1`, repo)
	}
	before := state()
	refused := func(what string, a testenv.Answer) {
		t.Helper()
		var p struct {
			Code, Detail, Suite, Component, Architecture, Bound string
			Limit                                               int64
		}
		if err := json.Unmarshal(a.Body, &p); err != nil || a.Status != http.StatusConflict || p.Code != "deb_index_full" || p.Suite != "stable" || p.Component != "main" ||
			p.Architecture != "amd64" || p.Bound != "paragraphs" || p.Limit != limit || !strings.HasPrefix(p.Detail, "The index of stable/main for amd64 is full") {
			t.Errorf("%s = %d %s", what, a.Status, a.Body)
		}
		if now := state(); now != before {
			t.Errorf("%s left\n%s\nbefore it was\n%s", what, now, before)
		}
	}
	refused("an upload", e.upload(e.tokA, "more_1.0-1_amd64.deb", pkg("more", "amd64"), []string{"stable"}))
	refused("an upload of all", e.upload(e.tokA, "more_1.0-1_all.deb", pkg("more", "all"), []string{"testing", "stable"}))
	refused("a second suite for stored bytes", e.upload(e.tokA, "mover_1.0-1_amd64.deb", pkg("mover", "amd64"), []string{"stable"}))
	refused("a change of the suites", e.setCoordinates(e.tokA, path("mover"), [2]string{"stable", "main"}, [2]string{"testing", "main"}))

	if a := e.st.Do(e.r, "PUT", strings.Replace(uploadPath("more_1.0-1_amd64.deb", []string{"stable"}), "/"+repo+"/", "/"+source+"/", 1), e.tokA, pkg("more", "amd64"), "Content-Type", debMedia); a.Status != 201 {
		t.Fatalf("the source's upload: %d %s", a.Status, a.Body)
	}
	a := e.st.Do(e.r, "POST", "/api/v1/projects/"+project+"/repositories/"+source+"/packages/more/versions/1.0-1/copy", e.tokA, map[string]any{"target": project + "/" + repo})
	if !strings.Contains(string(a.Body), "deb_index_full") || state() != before {
		t.Errorf("a copy = %d %s", a.Status, a.Body)
	}

	put("more", "arm64", 201, "stable")

	// A file in the trash can counts, so it always comes back; one removed for good makes room.
	e.history("first", "D1 R1 D1")
	before = state()
	refused("an upload beside a file in the trash", e.upload(e.tokA, "more_1.0-1_amd64.deb", pkg("more", "amd64"), []string{"stable"}))
	e.history("first", "U1")
	put("more", "amd64", 201, "stable")

	// The source had the file in stable once more after the backup, so the replay lists it there.
	var entry map[string]any
	for _, j := range e.st.Journal(t, audit.EventDebCoordinatesChanged) {
		if strings.Contains(string(j.Raw), path("mover")) {
			if err := json.Unmarshal(j.Raw, &entry); err != nil {
				t.Fatal(err)
			}
		}
	}
	if entry == nil {
		t.Fatal("no change of mover's suites is journaled")
	}
	entry["coordinates"] = []map[string]string{{"distribution": "stable", "component": "main"}}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if res := e.st.Replay(audit.EventDebCoordinatesChanged, string(raw)); res.Outcome != journal.Applied {
		t.Errorf("the replay into the full index: %q %s", res.Outcome, res.Detail)
	}
	if got := e.coordinates(path("mover")); got != "stable/main" {
		t.Errorf("the replay lists mover at %q", got)
	}
}

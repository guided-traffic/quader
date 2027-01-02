//go:build integration

package conanlocal

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// removals is the lifecycle of a version's revisions (R-CONAN-015) over the item store's trash, its restore, its purge and its copies, and
// the mark of a signing plugin's file (R-CONAN-029): what rests on PostgreSQL's rows. What each delete, restore and copy takes or refuses is
// the unit tests'. Three recipe revisions and three package revisions of a few hundred bytes, about 60 requests.
func (e *env) removals() {
	e.base = "/api/conan/" + project + "/" + removed + "/"
	one, two, three := conantest.Recipe("acme-core/1.0.0", "one"), conantest.Recipe("acme-core/1.0.0", "two"), conantest.Recipe("acme-core/1.0.0", "three")
	linux, rebuilt, windows := conantest.Binary(one, "Linux", "one"), conantest.Binary(one, "Linux", "two"), conantest.Binary(one, "Windows", "one")
	for _, r := range []conantest.Revision{one, linux, rebuilt, windows, two} {
		e.upload(r)
	}
	ref, inRelease := "v2/conans/acme-core/1.0.0/_/_", "/api/conan/"+project+"/"+release+"/"
	before := e.revisions(ref)

	e.t.Run("conan remove", func(t *testing.T) {
		e := e.at(t)
		refused(t, e.send(http.MethodDelete, e.base+rebuilt.Dir(), e.carol, nil), http.StatusForbidden, "forbidden", "")
		pkg := one.Dir() + "/packages/" + linux.PkgID
		e.remove(rebuilt.Dir())
		if got := e.revisions(pkg); len(got) != 1 || got[0].Revision != linux.PRev {
			t.Fatalf("the binary after its newer revision went: %+v", got)
		}
		e.remove(one.Dir() + "/packages")
		refused(t, e.get(e.carol, pkg+"/latest"), http.StatusNotFound, "not_found", "")
		e.remove(two.Dir())
		if got := e.revisions(ref); len(got) != 1 || got[0] != before[1] {
			t.Fatalf("the recipe revisions: %+v, want %+v", got, before[1:])
		}
		// The trash can names each deletion by the time of its revision (Q-UI-2432): a binary by its package revision's, every binary of a
		// recipe revision and the recipe revision itself by the recipe revision's.
		for _, c := range []struct{ deleted, timed conantest.Revision }{{rebuilt, rebuilt}, {linux, one}, {two, two}} {
			if got, want := e.revisedAt(c.deleted), e.revisionTime(c.timed); !got.Equal(want) {
				t.Errorf("the trash can's time of %s: %v, want %v", c.deleted.Dir(), got, want)
			}
			// Its files each carry the time of their own revision (R-UI-283).
			if got, want := e.fileRevisedAt(c.deleted), e.revisionTime(c.deleted); !got.Equal(want) {
				t.Errorf("the time of the manifest of %s: %v, want %v", c.deleted.Dir(), got, want)
			}
		}
		e.remove(one.Dir())
		refused(t, e.get(e.carol, ref+"/latest"), http.StatusNotFound, "not_found", "")
		refused(t, e.send(http.MethodDelete, e.base+one.Dir(), e.alice, nil), http.StatusNotFound, "not_found", "")
		if n := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND v.trashed_at IS NULL`, removed); n != 0 {
			t.Fatal("the version stays without a recipe revision")
		}
	})

	e.t.Run("restored beside what was uploaded since", func(t *testing.T) {
		e := e.at(t)
		e.upload(three) // the version anew
		if a := e.restore(linux); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"conan_recipe_missing"`)) {
			t.Fatalf("a binary without its recipe: %d %s", a.Status, a.Body)
		}
		for _, r := range []conantest.Revision{one, linux} {
			if a := e.restore(r); a.Status != http.StatusOK || bytes.Contains(a.Body, []byte(`"restored":0`)) {
				t.Fatalf("the restore: %d %s", a.Status, a.Body)
			}
		}
		// At its old time: three stays the latest.
		if got := e.revisions(ref); len(got) != 2 || got[0].Revision != three.RRev || got[1] != before[1] {
			t.Fatalf("the recipe revisions: %+v, want %s and %+v", got, three.RRev, before[1])
		}
		if got := string(e.json(one.Dir()+"/search", nil)); !strings.Contains(got, linux.PkgID) || !strings.Contains(got, windows.PkgID) {
			t.Fatalf("the binaries: %s", got)
		}
		if a := e.get(e.carol, linux.Path("conan_package.tgz")); a.Status != http.StatusOK || !bytes.Equal(a.Body, linux.File("conan_package.tgz").Data) {
			t.Fatalf("a restored archive: %d", a.Status)
		}
		// One version holds every live file, and the trashed row it replaced is gone with the last file that named it.
		if got := e.st.Text(`SELECT count(DISTINCT i.version_id) || ' ' || count(*) FILTER (WHERE i.version_id IS NULL) || ' ' ||
			(SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id WHERE p.repo_id = r.id)
			FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.kind = 'file' GROUP BY r.id`, removed); got != "1 0 1" {
			t.Fatalf("versions named, files without one, version rows: %s", got)
		}
	})

	e.t.Run("purged", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+e.operation(two), e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the purge: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM conan_revisions WHERE rrev = $1 AND repo_id = (SELECT id FROM repositories WHERE key = $2)`, two.RRev, removed); n != 0 {
			t.Fatalf("%d rows of a purged revision", n)
		}
	})

	e.t.Run("a signing plugin's file", func(t *testing.T) {
		e := e.at(t)
		if a := e.put(e.alice, one, conantest.File{Name: "metadata/sign/pkgsign-signatures.json", Data: []byte(
			`{"signatures": [{"method": "openssl-dgst", "provider": "acme", "sign_artifacts": {"signature": "pkgsign-manifest.json.sig"}}]}`)}); a.Status != http.StatusCreated {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		e.st.WaitJobsOfKind(t, "signature-verify")
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("conan", "acme-core")+"/versions/1.0.0/signatures?repository="+
			url.QueryEscape(project+"/"+removed), e.carol, nil)
		var got struct {
			Repositories []struct {
				State      string
				Signatures []struct{ State, Reason, Role, SchemeName, Location string }
			}
		}
		if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusOK || len(got.Repositories) != 1 || len(got.Repositories[0].Signatures) != 1 {
			t.Fatalf("the signatures: %d %s", a.Status, a.Body)
		}
		if s := got.Repositories[0].Signatures[0]; s.State != "unsupported" || s.Reason != "scheme_unknown" || s.Role != "publisher" || s.SchemeName != "openssl-dgst (acme)" {
			t.Fatalf("the mark: %s", a.Body)
		}
	})

	e.t.Run("copied and moved", func(t *testing.T) {
		e := e.at(t)
		path := strings.TrimSuffix(one.Stored(""), "/export/")
		transfer := func(act, path string) testenv.Answer {
			t.Helper()
			return e.st.Do(e.r, http.MethodPost, "/api/v1/content/"+act, e.alice, map[string]any{
				"source": map[string]string{"repository": project + "/" + removed, "path": path},
				"target": map[string]string{"repository": project + "/" + release, "path": path},
			})
		}
		there := *e
		there.base = inRelease
		binary := strings.TrimSuffix(windows.Stored(""), "/")
		if a := transfer("copy", binary); !bytes.Contains(a.Body, []byte(`"conan_recipe_missing"`)) {
			t.Fatalf("a binary into a repository without its recipe: %d %s", a.Status, a.Body)
		}
		// Two recipe files and the manifest, the plugin's file, two binaries of three files.
		if a := transfer("copy", path); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":10`)) {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		if got := there.revisions(ref); len(got) != 1 || got[0].Revision != one.RRev || !got[0].at(t).After(before[0].at(t)) {
			t.Fatalf("the target's recipe revisions: %+v", got)
		}
		if got := string(there.json(one.Dir()+"/search", nil)); !strings.Contains(got, linux.PkgID) || !strings.Contains(got, windows.PkgID) || !strings.Contains(got, "os=Windows") {
			t.Fatalf("the target's binaries: %s", got)
		}
		if a := there.get(e.carol, windows.Path("conan_package.tgz")); !bytes.Equal(a.Body, windows.File("conan_package.tgz").Data) {
			t.Fatalf("the target's archive: %d", a.Status)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+release, project+"/"+removed); n != 3 {
			t.Errorf("%d package.published events of the copy", n)
		}
		// The target holds three packed another time: the move takes the other revision and leaves three where it is (Q-CONAN-55).
		there.upload(three.With("conan_sources.tgz", repacked(t, three.File("conan_sources.tgz").Data)))
		if a := transfer("move", strings.TrimSuffix(path, "/"+one.RRev)); a.Status != http.StatusOK {
			t.Fatalf("the move: %d %s", a.Status, a.Body)
		}
		if got := there.revisions(ref); len(got) != 2 || got[0].Revision != three.RRev || got[1].Revision != one.RRev {
			t.Fatalf("the target after the move: %+v", got)
		}
		if got := e.revisions(ref); len(got) != 1 || got[0].Revision != three.RRev {
			t.Fatalf("the source after the move: %+v", got)
		}
	})
}

// revisions are the revisions of a reference, or of a binary by its path, as carol lists them.
func (e *env) revisions(p string) []dated {
	e.t.Helper()
	var list struct{ Revisions []dated }
	e.json(p+"/revisions", &list)
	return list.Revisions
}

// remove is a delete of conan remove: 200 with an empty body.
func (e *env) remove(p string) {
	e.t.Helper()
	if a := e.send(http.MethodDelete, e.base+p, e.alice, nil); a.Status != http.StatusOK || len(a.Body) != 0 {
		e.t.Fatalf("DELETE %s: %d %s", p, a.Status, a.Body)
	}
}

// operation is the entry of the trash can that holds a revision's manifest.
func (e *env) operation(r conantest.Revision) string {
	e.t.Helper()
	return e.st.Text(`SELECT i.trash_operation::text FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NOT NULL`, removed, r.Stored("conanmanifest.txt"))
}

// revisedAt is the time the trash can's list names the entry that holds a revision's manifest by.
func (e *env) revisedAt(r conantest.Revision) time.Time {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/trash-can/operations?repository="+url.QueryEscape(project+"/"+removed), e.admin, nil)
	var list struct {
		Items []struct {
			ID        string     `json:"id"`
			RevisedAt *time.Time `json:"revisedAt"`
		} `json:"items"`
	}
	if err := json.Unmarshal(a.Body, &list); a.Status != http.StatusOK || err != nil {
		e.t.Fatalf("the trash can: %d %s (%v)", a.Status, a.Body, err)
	}
	id := e.operation(r)
	for _, op := range list.Items {
		if op.ID == id && op.RevisedAt != nil {
			return *op.RevisedAt
		}
	}
	e.t.Fatalf("no time for the entry %s of %s: %s", id, r.Dir(), a.Body)
	return time.Time{}
}

// fileRevisedAt is the time the files of the entry that holds a revision's manifest say of the manifest.
func (e *env) fileRevisedAt(r conantest.Revision) time.Time {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/trash-can/items?operationId="+e.operation(r), e.admin, nil)
	var list struct {
		Items []struct {
			Path      string    `json:"path"`
			RevisedAt time.Time `json:"revisedAt"`
		} `json:"items"`
	}
	if err := json.Unmarshal(a.Body, &list); a.Status != http.StatusOK || err != nil {
		e.t.Fatalf("the files of the entry: %d %s (%v)", a.Status, a.Body, err)
	}
	for _, f := range list.Items {
		if f.Path == r.Stored("conanmanifest.txt") {
			return f.RevisedAt
		}
	}
	e.t.Fatalf("no manifest of %s: %s", r.Dir(), a.Body)
	return time.Time{}
}

// revisionTime is the time of a revision's row.
func (e *env) revisionTime(r conantest.Revision) time.Time {
	e.t.Helper()
	at, err := time.Parse(time.RFC3339Nano, e.st.Text(`SELECT to_char(revised_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM conan_revisions
		WHERE repo_id = (SELECT id FROM repositories WHERE key = $1) AND rrev = $2 AND package_id = $3 AND prev = $4`, removed, r.RRev, r.PkgID, r.PRev))
	if err != nil {
		e.t.Fatal(err)
	}
	return at
}

func (e *env) restore(r conantest.Revision) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation(r)})
}

// repacked is a gzip of the same content in other bytes.
func repacked(t *testing.T, data []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w, _ := gzip.NewWriterLevel(&out, gzip.NoCompression)
	if _, err := io.Copy(w, r); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

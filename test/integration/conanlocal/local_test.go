//go:build integration

package conanlocal

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_CONAN_002_To_R_CONAN_016_ARepositoryOfConanRecipes: the ping and the login; a recipe and a binary uploaded in Conan's order, a
// second revision of each, the rows, the version and its lead file; each refusal that rests on the stack and an upload repeated after one;
// the challenge; the paths that are no route, the raw write and the reindex; then the reads (reads_test.go) and the removals, the restore
// and the copies (delete_test.go). One installation, about 240 requests with files of a few hundred bytes.
func TestR_CONAN_002_To_R_CONAN_016_ARepositoryOfConanRecipes(t *testing.T) {
	e := newEnv(t)
	one, two := conantest.Recipe("acme-core/1.0.0", "one"), conantest.Recipe("acme-core/1.0.0", "two")
	binary, rebuilt := conantest.Binary(one, "Linux", "one"), conantest.Binary(one, "Linux", "two")
	challenged := func(t *testing.T, a testenv.Answer) {
		t.Helper()
		code, _, _ := strings.Cut(string(a.Body), ":")
		refused(t, a, http.StatusUnauthorized, code, "")
		if got := a.Header.Get("WWW-Authenticate"); got != `Basic realm="quader"` {
			t.Fatalf("the challenge %q", got)
		}
	}

	t.Run("the ping and the login", func(t *testing.T) {
		e := e.at(t)
		ping := func(a testenv.Answer) {
			t.Helper()
			if a.Status != http.StatusOK || a.Header.Get("X-Conan-Server-Capabilities") != "revisions" || len(a.Body) != 0 {
				t.Fatalf("the ping: %d %v", a.Status, a.Header)
			}
		}
		ping(e.get(e.carol, "v1/ping"))
		ping(e.send(http.MethodGet, "/api/conan/"+project+"/"+public+"/v1/ping", "", nil))
		challenged(t, e.get("", "v1/ping"))
		basic := func(p, password string) testenv.Answer {
			return e.get("", p, "Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("anyone:"+password)))
		}
		if a := basic("v2/users/authenticate", e.carol); a.Status != http.StatusOK || string(a.Body) != e.carol || a.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("authenticate: %d %v", a.Status, a.Header)
		}
		// A repository the token does not see answers as one that does not exist.
		authenticate := func(key, password string) testenv.Answer {
			return e.send(http.MethodGet, "/api/conan/"+project+"/"+key+"/v2/users/authenticate", "", nil,
				"Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("anyone:"+password)))
		}
		if hidden, missing := authenticate(repo, e.dave), authenticate("no-such", e.dave); hidden.Status != http.StatusNotFound || missing.Status != http.StatusNotFound ||
			string(hidden.Body) != string(missing.Body) {
			t.Fatalf("authenticate: hidden %d %s, missing %d %s", hidden.Status, hidden.Body, missing.Status, missing.Body)
		}
		for name, a := range map[string]testenv.Answer{
			"a wrong password": basic("v2/users/authenticate", "wrong"), "no credentials": e.get("", "v2/users/authenticate"),
			"no one asks": e.send(http.MethodGet, "/api/conan/"+project+"/"+public+"/v2/users/check_credentials", "", nil),
		} {
			t.Run(name, func(t *testing.T) { challenged(t, a) })
		}
		for how, a := range map[string]testenv.Answer{
			"Bearer": e.get(e.carol, "v2/users/check_credentials"), "Basic": basic("v2/users/check_credentials", e.carol),
		} {
			if a.Status != http.StatusOK || string(a.Body) != "carol" {
				t.Fatalf("check_credentials with %s: %d %s", how, a.Status, a.Body)
			}
		}
		// A CI identity's token, on an installation whose switch of npm's legacy login is off: it logs in and is named
		// where everybody reads.
		pipe := testenv.StartPipeline(t)
		pipe.Issuer(e.st, e.r, e.admin, "gitlab")
		pipe.Choose(e.st, e.r, e.admin, "gitlab", "build")
		job := pipe.Token(e.st, e.r)
		if a := authenticate(public, job); a.Status != http.StatusOK || string(a.Body) != job {
			t.Fatalf("authenticate with a CI identity's token: %d %s", a.Status, a.Body)
		}
		a := e.send(http.MethodGet, "/api/conan/"+project+"/"+public+"/v2/users/check_credentials", job, nil)
		if a.Status != http.StatusOK || string(a.Body) != "ci:gitlab/provisioning:build" {
			t.Fatalf("check_credentials with a CI identity's token: %d %s", a.Status, a.Body)
		}
	})

	t.Run("uploads in Conan's order", func(t *testing.T) {
		e := e.at(t)
		// What conan upload asks first: a revision that is absent is sent.
		refused(t, e.get(e.alice, "v2/conans/acme-core/1.0.0/_/_/revisions"), http.StatusNotFound, "not_found", "")
		e.upload(one)
		e.upload(binary)
		e.upload(rebuilt)
		if got := e.lead(); got != one.Stored("conanfile.py") {
			t.Fatalf("the lead file %q", got)
		}
		e.upload(two)
		if got := e.lead(); got != two.Stored("conanfile.py") {
			t.Fatalf("the lead file after a newer recipe revision %q", got)
		}
		want := []string{one.RRev + " ", one.RRev + " " + binary.PRev, one.RRev + " " + rebuilt.PRev, two.RRev + " "}
		if got := e.st.Text(`SELECT string_agg(rrev || ' ' || prev, ',' ORDER BY revised_at) FROM conan_revisions WHERE state = 'complete'`); got != strings.Join(want, ",") {
			t.Fatalf("the revisions by their time: %s", got)
		}
		if n := e.st.Number(`SELECT count(*) FROM conan_revisions WHERE (conaninfo IS NOT NULL) <> (package_id <> '') OR revised_at > clock_timestamp()`); n != 0 {
			t.Fatalf("%d revisions without their facts", n)
		}
		// The stored paths, `_` for the missing user and channel (R-CONAN-005, R-CONAN-016).
		var paths []string
		for _, r := range []conantest.Revision{one, binary, rebuilt, two} {
			for _, f := range r.Files {
				paths = append(paths, r.Stored(f.Name))
			}
		}
		slices.Sort(paths)
		if got := e.paths(); got != strings.Join(paths, "\n") {
			t.Fatalf("the stored paths\n%s\nwant\n%s", got, strings.Join(paths, "\n"))
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN package_versions v ON v.id = i.version_id WHERE v.version = '1.0.0'`); n != int64(len(paths)) {
			t.Fatalf("%d files linked to the version, want %d", n, len(paths))
		}
	})

	t.Run("a complete revision", func(t *testing.T) {
		e := e.at(t)
		before := e.st.Number(`SELECT count(*) FROM items WHERE kind = 'file'`)
		e.upload(one) // the same bytes
		refused(t, e.put(e.alice, one, conantest.File{Name: "conanfile.py", Data: []byte("x")}), http.StatusBadRequest, "conan_revision_complete",
			"The revision "+one.RRev+" is complete; new content is a new revision.")
		if n := e.st.Number(`SELECT count(*) FROM items WHERE kind = 'file'`); n != before {
			t.Fatalf("%d files, %d before the repeated upload", n, before)
		}
		log := conantest.File{Name: "metadata/logs/build.log", Data: []byte("built\n")}
		if a := e.put(e.alice, one, log); a.Status != http.StatusCreated {
			t.Fatalf("a metadata file: %d %s", a.Status, a.Body)
		}
	})

	t.Run("the refusals of an upload", func(t *testing.T) {
		e := e.at(t)
		refused(t, e.put(e.carol, one, one.Files[0]), http.StatusForbidden, "forbidden", "")
		a := e.send(http.MethodPut, "/api/conan/"+project+"/"+public+"/"+one.Path("conanfile.py"), "", []byte("x"))
		challenged(t, a)
		other := conantest.Recipe("acme-net/2.0.0@acme/stable", "one")
		refused(t, e.put(e.alice, other, conantest.File{Name: "notes.txt"}), http.StatusBadRequest, "conan_invalid_upload", "notes.txt")
		refused(t, e.send(http.MethodPut, base+other.Path("conanfile.py"), e.alice, []byte("x"), "X-Checksum-Sha1", one.Files[0].SHA1()),
			http.StatusBadRequest, "conan_invalid_upload", "arrived damaged")
		orphan := conantest.Binary(other, "Linux", "one")
		refused(t, e.put(e.alice, orphan, orphan.Files[0]), http.StatusBadRequest, "conan_invalid_upload", "upload the recipe first")

		// A recipe whose conanfile.py is not the manifest's: refused at the manifest, in no list, its file not served, and the same
		// revision uploaded again completes.
		bad := other.With("conanfile.py", []byte("# other\n"))
		for _, f := range bad.Files {
			a := e.put(e.alice, bad, f)
			if f.Name != "conanmanifest.txt" {
				if a.Status != http.StatusCreated {
					t.Fatalf("%s: %d %s", f.Name, a.Status, a.Body)
				}
				continue
			}
			refused(t, a, http.StatusBadRequest, "conan_revision_mismatch", "The manifest names conanfile.py with another MD5.")
		}
		if n := e.st.Number(`SELECT count(*) FROM packages WHERE name = 'acme-net'`); n != 0 {
			t.Fatal("an unfinished revision makes a package")
		}
		raw := "/files/" + project + "/" + repo + "/" + other.Stored("conanfile.py")
		if a := e.send(http.MethodGet, raw, e.alice, nil); a.Status != http.StatusNotFound {
			t.Fatalf("a file of an unfinished revision: %d", a.Status)
		}
		e.upload(other)
		if a := e.send(http.MethodGet, raw, e.alice, nil); a.Status != http.StatusOK || string(a.Body) != string(other.File("conanfile.py").Data) {
			t.Fatalf("a file of a complete revision: %d", a.Status)
		}

		// A package with one file under two names, which its archive holds as a hard link (Q-ARCH-10800): complete, and served as sent.
		lib := "lib/libacme-net.a"
		hard := conantest.BinaryOf(other, "Linux", map[string]string{lib: "one", "lib/b.a": "one"},
			conantest.Member{Name: lib, Body: "one"}, conantest.Member{Name: "lib/b.a", Hard: lib})
		e.upload(hard)
		raw = "/files/" + project + "/" + repo + "/" + hard.Stored("conan_package.tgz")
		if a := e.send(http.MethodGet, raw, e.alice, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, hard.File("conan_package.tgz").Data) {
			t.Fatalf("a package with a hard link: %d", a.Status)
		}
	})

	t.Run("the paths that are no route, a raw write and the reindex", func(t *testing.T) {
		e := e.at(t)
		refused(t, e.get(e.alice, "v1/conans/acme-core/1.0.0/_/_"), http.StatusNotFound, "not_found", "")
		refused(t, e.get(e.alice, "v2/conans/Acme/1.0.0/_/_/latest"), http.StatusBadRequest, "conan_invalid_reference", "")
		// The raw path serves what is stored and takes no upload (Q-CONAN-14).
		raw := "/files/" + project + "/" + repo + "/" + one.Stored("conanfile.py")
		if a := e.send(http.MethodPut, raw, e.alice, []byte("x")); a.Status != http.StatusConflict || !strings.Contains(string(a.Body), base) {
			t.Fatalf("a raw PUT: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.alice, nil); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("the reindex: %d %s", a.Status, a.Body)
		}
	})

	t.Run("the reads", func(t *testing.T) {
		e := e.at(t)
		e.reads()
	})

	t.Run("removed, restored, copied and moved", func(t *testing.T) {
		e := e.at(t)
		e.removals()
	})

	t.Run("unfinished uploads are swept", func(t *testing.T) {
		e := e.at(t)
		e.unfinishedUploads()
	})
	t.Run("a cleanup rule keeps the newest revisions", func(t *testing.T) {
		e := e.at(t)
		e.newestRevisions()
	})
}

// lead is the path of the lead file of acme-core 1.0.0.
func (e *env) lead() string {
	e.t.Helper()
	return e.st.Text(`SELECT i.path FROM package_versions v JOIN items i ON i.id = v.lead_item_id JOIN packages p ON p.id = v.package_id
		WHERE p.name = 'acme-core' AND v.version = '1.0.0'`)
}

// paths are the stored files of the private repository in the order of their bytes, a path a line.
func (e *env) paths() string {
	e.t.Helper()
	return e.st.Text(`SELECT string_agg(i.path, E'\n' ORDER BY i.path COLLATE "C") FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.kind = 'file' AND i.trashed_at IS NULL`, repo)
}

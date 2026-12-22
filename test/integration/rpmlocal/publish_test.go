//go:build integration

package rpmlocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore: an anonymous upload is challenged with Basic and a reader's refused; a package is
// stored with its row, its properties and its root's change mark and read back; the same bytes again answer 200, other bytes 409
// rpm_package_exists, the same <NEVRA> elsewhere in its root 409 rpm_nevra_exists and in another root 201; /files/ deploys nothing
// into the repository (R-STOR-007); a delete trashes the file, its row and its version and marks the root, the restore brings them back, the purge drops the
// row by the item's cascade so the path takes other bytes, and the replay of a delete after a restore trashes the file again and queues
// the build (R-RPM-009, R-RPM-010, R-RPM-013, R-RPM-024, Q-STOR-792). The metadata that list the package are RPM-5's. One installation,
// about twenty requests of packages of a few hundred bytes.
func TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore(t *testing.T) {
	e := newEnv(t)
	const root = "el10/x86_64"
	p := root + "/hello-1.0-1.el10.x86_64.rpm"
	hello := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Arch: "x86_64", Summary: "hello", SourceRPM: "hello-1.0-1.el10.src.rpm"})

	t.Run("an anonymous upload is challenged with Basic, a reader's refused", func(t *testing.T) {
		e := e.at(t)
		a := e.put("", p, hello)
		status(t, a, http.StatusUnauthorized, "")
		if c := a.Header.Get("WWW-Authenticate"); !strings.HasPrefix(c, "Basic ") {
			t.Fatalf("the challenge is %q, want Basic", c)
		}
		status(t, e.put(e.tokC, p, hello), http.StatusForbidden, "")
	})

	t.Run("a package is stored with its row, its properties and its root's mark", func(t *testing.T) {
		e := e.at(t)
		a := e.put(e.tokA, p, hello)
		status(t, a, http.StatusCreated, "")
		var ans struct{ Path, Root, NEVRA, EVR string }
		if err := json.Unmarshal(a.Body, &ans); err != nil || ans.Root != root || ans.NEVRA != "hello-0:1.0-1.el10.x86_64" || ans.EVR != "1.0-1.el10" {
			t.Fatalf("the answer is %s", a.Body)
		}
		if n := e.rows("a.root = $2 AND a.state = 'live' AND a.nevra = $3 AND length(a.primary_xml) > 0 AND a.version_id IS NOT NULL", root, ans.NEVRA); n != 1 {
			t.Fatalf("%d live rows of hello in %s, want 1", n, root)
		}
		if s := e.changeSeq(root); s < 1 {
			t.Fatalf("the root's change mark is %d after the upload", s)
		}
		props := e.st.Text(`SELECT string_agg(p.key || '=' || p.value, ',' ORDER BY p.key) FROM item_properties p JOIN items i ON i.id = p.item_id
			JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, p)
		if props != "rpm.arch=x86_64,rpm.evr=1.0-1.el10,rpm.name=hello,rpm.sourceRpm=hello-1.0-1.el10.src.rpm" {
			t.Fatalf("the properties are %s", props)
		}
		a = e.get(e.tokC, p)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, hello) || a.Header.Get("Content-Type") != "application/x-rpm" {
			t.Fatalf("the read: %d %s", a.Status, a.Header.Get("Content-Type"))
		}
	})

	t.Run("a package once per root", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, p, hello), http.StatusOK, "")
		other := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Arch: "x86_64", Summary: "other bytes"})
		status(t, e.put(e.tokA, p, other), http.StatusConflict, "rpm_package_exists")
		status(t, e.put(e.tokA, root+"/sub/hello-1.0-1.el10.x86_64.rpm", other), http.StatusConflict, "rpm_nevra_exists")
		status(t, e.put(e.tokA, "el10/aarch64/hello-1.0-1.el10.x86_64.rpm", other), http.StatusCreated, "")
		if n := e.rows("a.nevra = 'hello-0:1.0-1.el10.x86_64' AND a.state = 'live'"); n != 2 {
			t.Fatalf("hello has %d live rows, want one per root", n)
		}
	})

	t.Run("/files/ deploys nothing into the repository", func(t *testing.T) {
		e := e.at(t)
		world := rpmtest.Build(rpmtest.Spec{Name: "world", Version: "2.0", Release: "1", Arch: "noarch"})
		status(t, e.send(http.MethodPut, files+root+"/world-2.0-1.noarch.rpm", e.tokA, world), http.StatusConflict, "")
		if n := e.rows("a.name = 'world'"); n != 0 {
			t.Fatalf("world has %d rows, want none", n)
		}
	})

	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="

	t.Run("a delete trashes the file, its row and its version; the restore brings them back", func(t *testing.T) {
		e := e.at(t)
		before := e.changeSeq(root)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(p), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		status(t, e.get(e.tokC, p), http.StatusNotFound, "not_found")
		if e.rows("a.path = $2 AND a.state = 'trashed'", p) != 1 || e.changeSeq(root) <= before {
			t.Fatalf("after the delete: %d trashed rows, the root's mark %d after %d", e.rows("a.path = $2 AND a.state = 'trashed'", p), e.changeSeq(root), before)
		}
		// The version keeps the file of the other root.
		if e.versions() != 1 {
			t.Fatalf("after the delete: %d live versions, want 1", e.versions())
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK ||
			!strings.Contains(string(a.Body), `"restored":1`) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		status(t, e.get(e.tokC, p), http.StatusOK, "")
		if e.rows("a.path = $2 AND a.state = 'live'", p) != 1 {
			t.Fatalf("after the restore: %d live rows", e.rows("a.path = $2 AND a.state = 'live'", p))
		}
	})

	t.Run("a purged package's path takes other bytes", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(p), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+e.operation(), e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the purge: %d %s", a.Status, a.Body)
		}
		if n := e.rows("a.path = $2", p); n != 0 {
			t.Fatalf("%d rows of the purged package", n)
		}
		rebuilt := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Arch: "x86_64", Summary: "rebuilt"})
		status(t, e.put(e.tokA, p, rebuilt), http.StatusCreated, "")
	})

	t.Run("a route's delete removes the package", func(t *testing.T) {
		e := e.at(t)
		status(t, e.send(http.MethodDelete, base+"el10/aarch64/hello-1.0-1.el10.x86_64.rpm", e.tokC, nil), http.StatusForbidden, "")
		status(t, e.send(http.MethodDelete, base+"el10/aarch64/hello-1.0-1.el10.x86_64.rpm", e.tokA, nil), http.StatusNoContent, "")
		status(t, e.get(e.tokC, "el10/aarch64/hello-1.0-1.el10.x86_64.rpm"), http.StatusNotFound, "not_found")
	})

	// The replay of a restore from before the delete (Q-STOR-792) takes the file out again through the replay's item store, whose job queue
	// writes the build of the marked root in the entry's transaction (Q-ARCH-1512); the restoration from the trash stands for the restore.
	t.Run("the replay of the delete trashes the restored file again and queues the build", func(t *testing.T) {
		e := e.at(t)
		const gone = "el10/aarch64/hello-1.0-1.el10.x86_64.rpm"
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK {
			t.Fatalf("the restoration: %d %s", a.Status, a.Body)
		}
		var entry string
		for _, j := range e.st.Journal(t, audit.EventArtifactDeleted) {
			if strings.Contains(string(j.Raw), gone) {
				entry = string(j.Raw)
			}
		}
		if entry == "" {
			t.Fatal("the route's delete journaled no artifact.deleted")
		}
		// The build the restoration queued has run, so a build of the replay is a row of its own.
		repoID := e.st.Text(`SELECT id::text FROM repositories WHERE key = $1`, repo)
		builds := func(since string) int64 {
			return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'rpm-index' AND target_key = $1 AND created_at > $2::timestamptz`, repoID, since)
		}
		for deadline := time.Now().Add(15 * time.Second); e.st.Number(`SELECT count(*) FROM job WHERE kind = 'rpm-index' AND state IN ('queued', 'running')`) > 0; {
			if time.Now().After(deadline) {
				t.Fatal("the restoration's build did not run")
			}
			time.Sleep(50 * time.Millisecond)
		}
		since := e.st.Text(`SELECT now()::text`)
		if res := e.st.Replay(audit.EventArtifactDeleted, entry); res.Outcome != journal.Applied {
			t.Fatalf("the replay: %q %s", res.Outcome, res.Detail)
		}
		status(t, e.get(e.tokC, gone), http.StatusNotFound, "not_found")
		if n := builds(since); n != 1 {
			t.Errorf("%d builds queued by the replay, want 1", n)
		}
	})
}

// TestR_RPM_007_TheKeyFilesServeTheRepositorysKey: without a key the key files answer 404; once the repository has its primary key,
// signing-key.asc and every root's repomd.xml.key serve the same public block, the management API lists that one key, and the key's
// change marks every root the repository has, so the next build signs with it (R-RPM-006, R-RPM-007). One installation, a handful of
// requests.
func TestR_RPM_007_TheKeyFilesServeTheRepositorysKey(t *testing.T) {
	e := newEnv(t)
	status(t, e.get(e.tokC, "signing-key.asc"), http.StatusNotFound, "not_found")
	status(t, e.put(e.tokA, "el10/x86_64/hello-1.0-1.noarch.rpm", rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1", Arch: "noarch"})), http.StatusCreated, "")
	before := e.changeSeq("el10/x86_64")
	e.primaryKey()
	if after := e.changeSeq("el10/x86_64"); after <= before {
		t.Fatalf("the root's change mark is %d after the key, %d before", after, before)
	}
	block := e.get(e.tokC, "signing-key.asc")
	status(t, block, http.StatusOK, "")
	if !strings.HasPrefix(string(block.Body), "-----BEGIN PGP PUBLIC KEY BLOCK-----") || block.Header.Get("ETag") == "" {
		t.Fatalf("signing-key.asc: %q, ETag %q", block.Body, block.Header.Get("ETag"))
	}
	for _, p := range []string{"el10/x86_64/repodata/repomd.xml.key", "el10/aarch64/repodata/repomd.xml.key"} {
		if a := e.get(e.tokC, p); a.Status != http.StatusOK || !bytes.Equal(a.Body, block.Body) {
			t.Fatalf("%s: %d, the same block %v", p, a.Status, bytes.Equal(a.Body, block.Body))
		}
	}
	a := e.st.Do(e.r, http.MethodGet, keys, e.tokC, nil)
	if a.Status != http.StatusOK || strings.Count(string(a.Body), `"fingerprint"`) != 1 {
		t.Fatalf("the key list: %d %s", a.Status, a.Body)
	}
	// The metadata are RPM-5's; a path that is none of the repository's is the format's own 404 (R-RPM-014).
	status(t, e.get(e.tokC, "el10/x86_64/repodata/repomd.xml"), http.StatusNotFound, "not_found")
	status(t, e.get(e.tokC, "media.1/media"), http.StatusNotFound, "rpm_not_found")
}

//go:build integration

package publocal

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_PUB_010_And_R_PUB_013_DeleteRestoreCopyAndMove: a delete leaves the version out of the listing, refuses its publish naming the
// trash, and the trash's restore brings it back with the same archive_sha256 and publish time; a delete for good leaves the tombstone,
// which refuses other bytes and takes the same bytes again; a copy to a second local serves the same bytes with the same archive_sha256,
// and is refused where the target holds the version with other bytes; a copy is found in the target by its description and by what it
// depends on (R-PUB-021); a move leaves the source the tombstone (R-PUB-010, R-PUB-013). One installation, about thirty-five requests,
// archives of about a kilobyte.
func TestR_PUB_010_And_R_PUB_013_DeleteRestoreCopyAndMove(t *testing.T) {
	e := newEnv(t)
	spec := func(v string) pubtest.Spec { return pubtest.Spec{Name: "acme_core", Version: v} }
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0", "3.0.0"} {
		e.mustPublish(repo, e.tokA, spec(v))
	}
	row := func(key, v string) string {
		t.Helper()
		return e.st.Text(`SELECT coalesce((SELECT v.state FROM pub_versions v JOIN repositories r ON r.id = v.repo_id
			WHERE r.key = $1 AND v.name_fold = 'acme_core' AND v.version = $2), 'none')`, key, v)
	}
	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="

	t.Run("a delete leaves the version out, the restore brings it back", func(t *testing.T) {
		e := e.at(t)
		_, before := e.listingOf(repo, "acme_core")
		archive := pubtest.Path(spec("1.0.0"))
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(archive), e.tokC, nil); a.Status != http.StatusForbidden {
			t.Fatalf("a delete by a reader: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(archive), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if _, l := e.listingOf(repo, "acme_core"); versionsOf(l) != "1.1.0 2.0.0 3.0.0" {
			t.Fatalf("after the delete the listing names %q", versionsOf(l))
		}
		refused(t, e.get(e.tokC, archive), http.StatusNotFound, "not_found")
		if s := row(repo, "1.0.0"); s != "trashed" {
			t.Fatalf("after the delete the row is %q", s)
		}
		again, _ := e.publish(repo, e.tokA, spec("1.0.0"))
		refused(t, again, http.StatusConflict, "pub_version_exists")
		if !bytes.Contains(again.Body, []byte("in the trash")) {
			t.Errorf("the publish of a version in the trash: %s", again.Body)
		}
		op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK ||
			!bytes.Contains(a.Body, []byte(`"restored":1`)) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if _, after := e.listingOf(repo, "acme_core"); versionsOf(after) != "1.0.0 1.1.0 2.0.0 3.0.0" || after.Versions[0] != before.Versions[0] {
			t.Fatalf("after the restore the listing names %+v, before %+v", after.Versions, before.Versions)
		}
		if a := e.get(e.tokC, archive); a.Status != http.StatusOK || !bytes.Equal(a.Body, pubtest.Archive(spec("1.0.0"))) {
			t.Fatalf("the restored archive: %d", a.Status)
		}
	})

	t.Run("a delete for good leaves the tombstone", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(pubtest.Path(spec("1.0.0"))), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete for good: %d %s", a.Status, a.Body)
		}
		if s := row(repo, "1.0.0"); s != "deleted" {
			t.Fatalf("after the delete for good the row is %q", s)
		}
		other, _ := e.publish(repo, e.tokA, pubtest.Spec{Name: "acme_core", Version: "1.0.0", Readme: "other bytes\n"})
		refused(t, other, http.StatusConflict, "pub_version_exists")
		e.mustPublish(repo, e.tokA, spec("1.0.0"))
		if s := row(repo, "1.0.0"); s != "live" {
			t.Fatalf("after the same bytes again the row is %q", s)
		}
	})

	t.Run("a copy serves the same bytes, and other bytes in the target refuse it", func(t *testing.T) {
		e := e.at(t)
		copyTo := func(v string, overwrite bool) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/acme_core/versions/"+v+"/copy",
				e.tokA, map[string]any{"target": project + "/" + release, "overwrite": overwrite})
		}
		if a := copyTo("1.1.0", false); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":1`)) {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		_, src := e.listingOf(repo, "acme_core")
		_, dst := e.listingOf(release, "acme_core")
		if versionsOf(dst) != "1.1.0" || dst.Versions[0].SHA256 != src.Versions[1].SHA256 || dst.Versions[0].Published != src.Versions[1].Published {
			t.Fatalf("the target's listing %+v, the source's %+v", dst.Versions, src.Versions)
		}
		if a := e.send(http.MethodGet, "/api/pub/"+project+"/"+release+"/"+pubtest.Path(spec("1.1.0")), e.tokC, nil); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, pubtest.Archive(spec("1.1.0"))) {
			t.Fatalf("the target's archive: %d", a.Status)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+release, project+"/"+repo); n != 1 {
			t.Errorf("%d package.published events of the copy", n)
		}
		e.mustPublish(release, e.tokA, pubtest.Spec{Name: "acme_core", Version: "2.0.0", Readme: "other bytes\n"})
		// The item store refuses other bytes at the path; with overwrite the format refuses the version, which a version keeps once.
		if a := copyTo("2.0.0", false); !bytes.Contains(a.Body, []byte(`"outcome":"refused"`)) || !bytes.Contains(a.Body, []byte(`"code":"exists"`)) {
			t.Fatalf("the copy onto other bytes: %d %s", a.Status, a.Body)
		}
		if a := copyTo("2.0.0", true); !bytes.Contains(a.Body, []byte(`"outcome":"refused"`)) || !bytes.Contains(a.Body, []byte("pub_version_exists")) {
			t.Fatalf("the copy onto other bytes with overwrite: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodGet, "/api/pub/"+project+"/"+release+"/"+pubtest.Path(spec("2.0.0")), e.tokC, nil); a.Status != http.StatusOK ||
			bytes.Equal(a.Body, pubtest.Archive(spec("2.0.0"))) {
			t.Fatalf("the target's archive after the refused copies: %d", a.Status)
		}
		if _, dst := e.listingOf(release, "acme_core"); versionsOf(dst) != "1.1.0 2.0.0" ||
			dst.Versions[1].SHA256 != pubtest.SHA256(pubtest.Archive(pubtest.Spec{Name: "acme_core", Version: "2.0.0", Readme: "other bytes\n"})) {
			t.Fatalf("after the refused copy the target's listing %+v", dst.Versions)
		}
	})

	t.Run("a copy is found by its description and depends on what its source depends on", func(t *testing.T) {
		e := e.at(t)
		web := pubtest.Spec{Name: "acme_web", Version: "1.0.0", Pubspec: []string{"dependencies:", "  acme_core: ^1.0.0"}}
		e.mustPublish(repo, e.tokA, web)
		op := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme_web/versions/1.0.0/copy"
		if a := e.st.Do(e.r, http.MethodPost, op, e.tokA, map[string]any{"target": project + "/" + release}); a.Status != http.StatusOK {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		in := "/api/v1/packages?format=pub&repository=" + url.QueryEscape(project+"/"+release) + "&"
		for _, q := range []string{"q=" + url.QueryEscape("acme_web of the tests"), "dependsOn=acme_core"} {
			if l := e.st.Do(e.r, http.MethodGet, in+q, e.tokC, nil); l.Status != http.StatusOK || !bytes.Contains(l.Body, []byte(`"name":"acme_web"`)) {
				t.Errorf("the target's packages by %s: %d %s", q, l.Status, l.Body)
			}
		}
	})

	t.Run("a move leaves the source its tombstone", func(t *testing.T) {
		e := e.at(t)
		archive := pubtest.Path(spec("3.0.0"))
		mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": archive},
			"target": map[string]string{"repository": project + "/" + release, "path": archive},
		})
		if mv.Status != http.StatusOK || row(repo, "3.0.0") != "deleted" || row(release, "3.0.0") != "live" {
			t.Fatalf("the move: %d %s, the rows %q and %q", mv.Status, mv.Body, row(repo, "3.0.0"), row(release, "3.0.0"))
		}
		if _, l := e.listingOf(repo, "acme_core"); strings.Contains(versionsOf(l), "3.0.0") {
			t.Errorf("the source lists %q after the move", versionsOf(l))
		}
		if _, l := e.listingOf(release, "acme_core"); versionsOf(l) != "1.1.0 2.0.0 3.0.0" {
			t.Errorf("the target lists %q after the move", versionsOf(l))
		}
	})
}

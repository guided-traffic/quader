//go:build integration

package vsxlocal

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// TestR_VSX_029_UnpublishRestoreCopyAndMove: ovsx unpublish of one platform, of a version and of an extension, whose .vsix files go to the
// trash and leave every answer, and of what is not there; the restore; a publish of a trashed version and of one purged; a copy of a
// version with its platforms, repeated, refused by other bytes in the target, and a move. The purge of two
// platforms deleted apart. One installation, about thirty-five requests.
func TestR_VSX_029_UnpublishRestoreCopyAndMove(t *testing.T) {
	e := newEnv(t)
	e.publish(repo, hello("1.0.0", ""), hello("1.0.0", "linux-x64"), hello("1.1.0", ""))
	unpublish := func(e *env, token, query, body string) (int, string) {
		e.t.Helper()
		a := e.st.Do(e.r, http.MethodPost, at(repo, "api/acme/hello/delete"+query), token, []byte(body))
		return a.Status, string(a.Body)
	}
	wants := func(e *env, key, want string) {
		e.t.Helper()
		if got := e.versions(key, "acme.hello"); got != want {
			e.t.Errorf("%s holds %q, want %q", key, got, want)
		}
	}
	restore := func(e *env) {
		e.t.Helper()
		op := e.st.Text(`SELECT id::text FROM trash_operations ORDER BY trashed_at DESC LIMIT 1`)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.alice, map[string]any{"operationId": op}); a.Status != http.StatusOK {
			e.t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
	}

	t.Run("ovsx unpublish", func(t *testing.T) {
		e := e.at(t)
		wants(e, repo, "1.1.0@universal 1.0.0@universal 1.0.0@linux-x64")
		if code, body := unpublish(e, e.carol, "?allVersions=true", ""); code != http.StatusForbidden {
			t.Fatalf("an unpublish of a reader: %d %s", code, body)
		}
		one := `[{"version":"1.0.0","targetPlatform":"linux-x64"}]`
		if code, body := unpublish(e, e.alice, "", one); code != http.StatusOK || body != `{"success":"Deleted acme.hello 1.0.0@linux-x64"}` {
			t.Fatalf("the unpublish of a platform: %d %s", code, body)
		}
		wants(e, repo, "1.1.0@universal 1.0.0@universal")
		if code, body := unpublish(e, e.alice, "", one); code != http.StatusOK || body != `{"success":""}` {
			t.Errorf("the unpublish of what is gone: %d %s", code, body)
		}
		if a := e.get(repo, hello("1.0.0", "linux-x64").VSIXPath(), e.alice); a.Status != http.StatusNotFound {
			t.Errorf("the .vsix in the trash answers %d", a.Status)
		}
		restore(e)
		wants(e, repo, "1.1.0@universal 1.0.0@universal 1.0.0@linux-x64")
		if code, body := unpublish(e, e.alice, "?allVersions=true", ""); code != http.StatusOK ||
			body != `{"success":"Deleted acme.hello 1.0.0@linux-x64\nDeleted acme.hello 1.0.0\nDeleted acme.hello 1.1.0"}` {
			t.Fatalf("the unpublish of the extension: %d %s", code, body)
		}
		wants(e, repo, "")
		if a := e.get(repo, "api/acme/hello", e.alice); a.Status != http.StatusNotFound {
			t.Errorf("the document of an unpublished extension: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a version in the trash keeps its place, a purged one is free", func(t *testing.T) {
		e := e.at(t)
		e.refused(e.chunked(at(repo, "api/-/publish"), e.alice, vsxtest.VSIX(hello("1.0.0", ""))), "a publish of a trashed version",
			http.StatusConflict, "vsx_version_exists", "lies in the repository's trash")
		restore(e)
		wants(e, repo, "1.1.0@universal 1.0.0@universal 1.0.0@linux-x64")
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		if code, body := unpublish(e, e.alice, "", `[{"version":"1.1.0"}]`); code != http.StatusOK {
			t.Fatalf("the delete for good: %d %s", code, body)
		}
		if n := e.st.Number(`SELECT count(*) FROM vsx_versions WHERE version = '1.1.0'`); n != 0 {
			t.Errorf("%d rows of a version deleted for good", n)
		}
		if a := e.chunked(at(repo, "api/-/publish"), e.alice, vsxtest.VSIXWith(hello("1.1.0", ""), []byte("other"))); a.Status != http.StatusCreated {
			t.Errorf("other bytes of a version deleted for good: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-STOR-022 the purge takes two platforms of a version that were deleted apart", func(t *testing.T) {
		e := e.at(t)
		days := e.st.Number(`SELECT trash_retention_days FROM storage_settings WHERE id = 1`)
		for _, platform := range []string{"linux-x64", "universal"} {
			if code, body := unpublish(e, e.alice, "", `[{"version":"1.0.0","targetPlatform":"`+platform+`"}]`); code != http.StatusOK {
				t.Fatalf("the unpublish of %s: %d %s", platform, code, body)
			}
		}
		e.st.Exec(`UPDATE storage_settings SET trash_retention_days = 0 WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_retention_days = $1 WHERE id = 1`, days)
		if res, err := e.r.App.Items().PurgeExpiredTrash(t.Context(), false); err != nil || res.Err() != nil {
			t.Fatalf("the purge: %v, %v", err, res.Err())
		}
		if n := e.st.Number(`SELECT count(*) FROM items WHERE trashed_at IS NOT NULL`) + e.st.Number(`SELECT count(*) FROM package_versions WHERE trashed_at IS NOT NULL`); n != 0 {
			t.Errorf("%d files and versions left in the trash can", n)
		}
		e.publish(repo, hello("1.0.0", ""), hello("1.0.0", "linux-x64"))
		wants(e, repo, "1.1.0@universal 1.0.0@universal 1.0.0@linux-x64")
	})

	t.Run("a copy and a move", func(t *testing.T) {
		e := e.at(t)
		copyTo := func(version string) (int, []byte) {
			a := e.st.Do(e.r, http.MethodPost, items+repo+"/packages/acme.hello/versions/"+version+"/copy", e.alice, map[string]any{"target": project + "/" + other})
			return a.Status, a.Body
		}
		for range 2 {
			if code, body := copyTo("1.0.0"); code != http.StatusOK || bytes.Contains(body, []byte(`"outcome":"refused"`)) {
				t.Fatalf("the copy: %d %s", code, body)
			}
			wants(e, other, "1.0.0@universal 1.0.0@linux-x64")
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+other, project+"/"+repo); n != 2 {
			t.Errorf("%d events of the copy, want one per .vsix", n)
		}
		e.publish(other, hello("1.1.0", "")) // the source holds other bytes of it
		if code, body := copyTo("1.1.0"); code != http.StatusOK || !bytes.Contains(body, []byte(`"outcome":"refused"`)) {
			t.Errorf("a copy onto other bytes: %d %s", code, body)
		}
		moved := hello("3.0.0", "")
		e.publish(repo, moved)
		p := e.st.Text(`SELECT i.path FROM items i JOIN vsx_files f ON f.item_id = i.id WHERE f.version = '3.0.0'`)
		mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.alice, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": p}, "target": map[string]string{"repository": project + "/" + other, "path": p},
		})
		if mv.Status != http.StatusOK {
			t.Fatalf("the move: %d %s", mv.Status, mv.Body)
		}
		wants(e, repo, "1.1.0@universal 1.0.0@universal 1.0.0@linux-x64")
		wants(e, other, "3.0.0@universal 1.1.0@universal 1.0.0@universal 1.0.0@linux-x64")
	})
}

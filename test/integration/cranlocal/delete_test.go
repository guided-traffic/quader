//go:build integration

package cranlocal

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// lists reports whether the index of a directory of a repository names the version of a package, as R reads PACKAGES.
func (e *env) lists(key, dir, name, version string) bool {
	e.t.Helper()
	a := e.send(http.MethodGet, "/api/cran/"+project+"/"+key+"/"+dir+"/PACKAGES", e.alice, false, nil, 0)
	if a.Status != http.StatusOK {
		e.t.Fatalf("%s/PACKAGES of %s: %d %s", dir, key, a.Status, a.Body)
	}
	return strings.Contains(string(a.Body), "Package: "+name+"\nVersion: "+version+"\n")
}

// fileState is the state of the row of a file in a repository, "" for none.
func (e *env) fileState(key, dir, file string) string {
	e.t.Helper()
	got, _ := e.st.TryText(`SELECT c.state FROM cran_files c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.dir = $2 AND c.file = $3`,
		key, dir, file)
	return got
}

// TestR_CRAN_013_R_CRAN_014_TheScreensUploadDeleteRestoreCopyAndMove: the screen's upload token puts a package of each kind at the path
// the dialog proposes for it below /files/, indexed at once, and an R version that does not fit the file is answered with the one that does
// (R-CRAN-013); the delete of a binary leaves it out of its directory's index and refuses its upload naming the trash, the restore brings
// it back; a delete for good frees the version for other bytes (R-CRAN-012); a copy of a version of two directories serves both files at
// the target, listed with the same bytes and the source recorded; a copy onto a version R holds equal that the target keeps under another
// file is refused by the format and changes nothing; a move leaves the source without the file (R-CRAN-014). One installation, about forty requests of packages below 1 KB.
func TestR_CRAN_013_R_CRAN_014_TheScreensUploadDeleteRestoreCopyAndMove(t *testing.T) {
	e := newEnv(t)
	items := "/api/v1/projects/" + project + "/repositories/"
	del := func(key, p string) testenv.Answer {
		return e.st.Do(e.r, http.MethodDelete, items+key+"/items?path="+url.QueryEscape(p), e.alice, nil)
	}
	src := crantest.Source("acmescreen", "1.0.0")
	win := crantest.Windows("acmescreen", "1.0.0", "4.6.2")

	t.Run("the screen's upload at the proposed path of each kind", func(t *testing.T) {
		e := e.at(t)
		b := e.st.BrowserSession(e.alicePerson)
		m := e.st.Do(e.r, http.MethodPost, items+repo+"/upload-tokens", "", nil, b.Headers()...)
		publish, _ := m.JSON(t)["publishPath"].(string)
		tok, _ := m.JSON(t)["token"].(string)
		if m.Status != http.StatusCreated || publish != files {
			t.Fatalf("the upload token: %d %s", m.Status, m.Body)
		}
		// The paths the dialog proposes: the source below src/contrib, each binary below its platform's directory for its R version.
		for dir, s := range map[string]crantest.Spec{
			"src/contrib":                         src,
			"bin/windows/contrib/4.6":             win,
			"bin/macosx/sonoma-arm64/contrib/4.6": crantest.MacOS("acmescreen", "1.0.0", "4.6.2"),
			"bin/linux/noble-x86_64/contrib/4.6":  crantest.Linux("acmescreen", "1.0.0", "4.6.2"),
		} {
			a := e.st.Do(e.r, http.MethodPut, publish+dir+"/"+crantest.File(s), tok, crantest.Build(s))
			if a.Status != http.StatusCreated || !e.lists(repo, dir, "acmescreen", "1.0.0") {
				t.Fatalf("the screen's upload to %s: %d %s", dir, a.Status, a.Body)
			}
		}
		// A path the dialog left open and the user changed: the R version the file was not built for is answered with the right one.
		mac := crantest.MacOS("acmeplaced", "1.0.0", "4.6.2")
		a := e.st.Do(e.r, http.MethodPut, publish+"bin/macosx/sonoma-arm64/contrib/4.5/"+crantest.File(mac), tok, crantest.Build(mac))
		if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), "bin/macosx/sonoma-arm64/contrib/4.6/") {
			t.Fatalf("a binary for R 4.6 below 4.5: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a delete leaves the binary out, the restore brings it back", func(t *testing.T) {
		e := e.at(t)
		winPath := "bin/windows/contrib/4.6/" + crantest.File(win)
		if a := del(repo, winPath); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if e.lists(repo, "bin/windows/contrib/4.6", "acmescreen", "1.0.0") || !e.lists(repo, "src/contrib", "acmescreen", "1.0.0") {
			t.Fatal("after the delete the indexes are not the source's alone")
		}
		if s := e.fileState(repo, "bin/windows/contrib/4.6", crantest.File(win)); s != "trashed" {
			t.Fatalf("after the delete the row is %q", s)
		}
		if a := e.put(e.alice, winPath, crantest.Build(win)); a.Status != http.StatusConflict || !strings.Contains(string(a.Body), "trash") {
			t.Fatalf("the upload of a trashed file: %d %s", a.Status, a.Body)
		}
		op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.alice, map[string]any{"operationId": op}); a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if !e.lists(repo, "bin/windows/contrib/4.6", "acmescreen", "1.0.0") {
			t.Fatal("after the restore the binary is not listed")
		}
		if a := e.get(e.carol, winPath); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(win)) {
			t.Fatalf("the restored binary: %d, %d bytes", a.Status, len(a.Body))
		}
	})

	t.Run("a delete for good frees the version", func(t *testing.T) {
		e := e.at(t)
		gone := crantest.Source("acmegone", "1.0.0")
		p := "src/contrib/" + crantest.File(gone)
		uploaded(t, e.put(e.alice, p, crantest.Build(gone)), "acmegone 1.0.0 is in "+repo+" at "+p+".")
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		if a := del(repo, p); a.Status != http.StatusNoContent || e.fileState(repo, "src/contrib", crantest.File(gone)) != "" {
			t.Fatalf("the delete for good: %d %s, row %q", a.Status, a.Body, e.fileState(repo, "src/contrib", crantest.File(gone)))
		}
		if n := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND p.name = 'acmegone' AND v.trashed_at IS NULL`, repo); n != 0 {
			t.Errorf("%d versions of acmegone after the delete for good", n)
		}
		gone.Note = "other bytes"
		uploaded(t, e.put(e.alice, p, crantest.Build(gone)), "acmegone 1.0.0 is in "+repo+" at "+p+".")
	})

	t.Run("a copy of a version of two directories", func(t *testing.T) {
		e := e.at(t)
		op := items + repo + "/packages/acmescreen/versions/1.0.0/copy"
		a := e.st.Do(e.r, http.MethodPost, op, e.alice, map[string]any{"target": project + "/" + public})
		if a.Status != http.StatusOK {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		for dir, s := range map[string]crantest.Spec{"src/contrib": src, "bin/windows/contrib/4.6": win} {
			got := e.send(http.MethodGet, "/api/cran/"+project+"/"+public+"/"+dir+"/"+crantest.File(s), "", false, nil, 0)
			if !e.lists(public, dir, "acmescreen", "1.0.0") || got.Status != http.StatusOK || !bytes.Equal(got.Body, crantest.Build(s)) {
				t.Fatalf("the target's %s: listed %t, %d, %d bytes", dir, e.lists(public, dir, "acmescreen", "1.0.0"), got.Status, len(got.Body))
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+public, project+"/"+repo); n < 2 {
			t.Errorf("%d package.published events of the copy", n)
		}
	})

	t.Run("a copy onto a version the target holds under another file is refused", func(t *testing.T) {
		e := e.at(t)
		// R holds 1.0-0 and 1.0.0 equal (R-CRAN-003): the target's 1.0-0 is the version the copy brings, with other bytes.
		mine, theirs := crantest.Source("acmeclash", "1.0.0"), crantest.Source("acmeclash", "1.0-0")
		p, held := "src/contrib/"+crantest.File(mine), "src/contrib/"+crantest.File(theirs)
		uploaded(t, e.put(e.alice, p, crantest.Build(mine)), "acmeclash 1.0.0 is in "+repo+" at "+p+".")
		uploaded(t, e.send(http.MethodPut, "/api/cran/"+project+"/"+public+"/"+held, e.alice, false, crantest.Build(theirs), 0),
			"acmeclash 1.0-0 is in "+public+" at "+held+".")
		a := e.st.Do(e.r, http.MethodPost, items+repo+"/packages/acmeclash/versions/1.0.0/copy", e.alice, map[string]any{"target": project + "/" + public})
		if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"outcome":"refused"`)) || !bytes.Contains(a.Body, []byte("cran_version_exists")) {
			t.Fatalf("the copy onto 1.0-0: %d %s", a.Status, a.Body)
		}
		got := e.send(http.MethodGet, "/api/cran/"+project+"/"+public+"/"+p, "", false, nil, 0)
		if got.Status != http.StatusNotFound || !e.lists(public, "src/contrib", "acmeclash", "1.0-0") {
			t.Fatalf("the target after the refused copy: %s %d", p, got.Status)
		}
	})

	t.Run("a move leaves the source without the file", func(t *testing.T) {
		e := e.at(t)
		moved := crantest.Source("acmemoved", "1.0.0")
		p := "src/contrib/" + crantest.File(moved)
		uploaded(t, e.put(e.alice, p, crantest.Build(moved)), "acmemoved 1.0.0 is in "+repo+" at "+p+".")
		mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.alice, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": p},
			"target": map[string]string{"repository": project + "/" + public, "path": p},
		})
		if mv.Status != http.StatusOK || e.lists(repo, "src/contrib", "acmemoved", "1.0.0") || !e.lists(public, "src/contrib", "acmemoved", "1.0.0") {
			t.Fatalf("the move: %d %s; source row %q, target row %q", mv.Status, mv.Body, e.fileState(repo, "src/contrib", crantest.File(moved)),
				e.fileState(public, "src/contrib", crantest.File(moved)))
		}
	})
}

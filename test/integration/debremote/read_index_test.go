//go:build integration

package debremote

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_036_ReadTheIndexMakesTheLongDescriptionsSearchable: Read the index of a suite (remote-curation.md Q-CUR-270) is a row of the
// download queue that names the level, with no version; its run reads the release, the suite's Packages indexes of
// deb.mirror.components and deb.mirror.architectures and each component's English translation through the upstream before any client
// asked, so that the catalogue's search finds a package by a word only its long description holds, from either place an archive gives
// it (Q-CUR-269): inline in the Packages record (quader-hello, as third-party archives do) or only in main/i18n/Translation-en under
// the Description-md5 the record names (quader-tools of the stub's testing suite, as Debian's archive does). Names only finds neither,
// and a level the format reads no index of answers 422. The suite lists the components its release names, unread until the read, and
// after it the one the mirror did not read still unread (Q-CUR-272), so the catalogue's cache kept no page that named an unread level.
// A lookup before the read asks the upstream nothing and answers 404 catalogue_not_indexed with the suite a first read takes, the first
// of deb.mirror.suites (R-CUR-007, Q-CUR-297, Q-CUR-298); after the read the lookup finds the package from the parsed rows, again without
// a request to the upstream. Integration tier, about 2 s, the stub's testing suite (a few KB, its translation 0.2 KB).
func TestR_DEB_036_R_CUR_007_ReadTheIndexMakesTheLongDescriptionsSearchableAndALookupFindsThePackage(t *testing.T) {
	e := newEnv(t)
	repo := "deb-first"
	if st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": repo, "class": "remote", "format": "deb", "remote": map[string]any{"url": e.srv.URL + "/debian/"},
		"deb": map[string]any{"upstreamKeys": e.keyA, "mirror": map[string]any{"suites": []string{"testing"}}},
	}); st != http.StatusCreated {
		t.Fatalf("create %s: %d %s", repo, st, raw)
	}
	base := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + repo
	lookup := func() testenv.Answer {
		t.Helper()
		before := e.stub.Counts().Total()
		a := e.st.Do(e.r, http.MethodGet, base+"/upstream/package?name=quader-hello", e.admin, nil)
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("the lookup sent %d requests to the upstream, want none: it answers from the indexes Quader read", n)
		}
		return a
	}
	if a := lookup(); a.Status != http.StatusNotFound {
		t.Fatalf("the lookup before the read: %d %s, want 404", a.Status, a.Body)
	} else if p := a.JSON(t); p["code"] != "catalogue_not_indexed" || p["indexesRead"] != false || p["index"] != "testing" {
		t.Fatalf("the lookup before the read: %s, want catalogue_not_indexed, indexesRead false and the index testing", a.Body)
	}
	found := func(name, q string, namesOnly bool) bool {
		t.Helper()
		u := base + "/upstream/search?q=" + url.QueryEscape(q)
		if namesOnly {
			u += "&namesOnly=true"
		}
		a := e.st.Do(e.r, http.MethodGet, u, e.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("search %q: %d %s", q, a.Status, a.Body)
		}
		hits, _ := a.JSON(t)["hits"].([]any)
		for _, h := range hits {
			if h.(map[string]any)["name"] == name {
				return true
			}
		}
		return false
	}
	level := func(path string) string {
		t.Helper()
		a := e.st.Do(e.r, http.MethodGet, base+"/upstream/levels?level="+url.QueryEscape(path), e.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("level %s: %d %s", path, a.Status, a.Body)
		}
		p := a.JSON(t)
		return fmt.Sprint(p["levels"], " unread ", p["unread"])
	}
	// The stub's release of testing names main and contrib, all, amd64 and arm64; nothing is read yet.
	if got := level("testing"); got != "[contrib main] unread [contrib main]" {
		t.Fatalf("testing before the read: %s", got)
	}
	// "script" is a word of quader-hello's long description only, inline in its Packages record; its short description is "prints a
	// fixed line". "helpers" is a word of quader-tools' long description, which only the translation holds.
	words := []struct{ name, word, where string }{
		{"quader-hello", "script", "inline in its Packages record"},
		{"quader-tools", "helpers", "in main/i18n/Translation-en only"},
	}
	for _, w := range words {
		if found(w.name, w.word, false) {
			t.Fatalf("the search finds %s by %q before the index was read", w.name, w.word)
		}
	}
	if a := e.st.Do(e.r, http.MethodPost, base+"/downloads", e.admin,
		map[string]any{"level": "index", "section": "testing/main/amd64/extra"}); a.Status != http.StatusUnprocessableEntity {
		t.Fatalf("a read of a level below an architecture: %d %s, want 422", a.Status, a.Body)
	}
	a := e.st.Do(e.r, http.MethodPost, base+"/downloads", e.admin, map[string]any{"level": "index", "section": "testing"})
	if a.Status != http.StatusAccepted {
		t.Fatalf("Read the index: %d %s", a.Status, a.Body)
	}
	row := a.JSON(t)["download"].(map[string]any)
	if row["index"] != true || row["name"] != "testing" || row["version"] != "" || row["delivery"] != "delivered" {
		t.Fatalf("the row of the read: %v", row)
	}
	id := row["id"].(string)
	eventually(t, 60*time.Second, "the read done", func() bool {
		row = e.st.Do(e.r, http.MethodGet, base+"/downloads/"+id, e.admin, nil).JSON(t)
		return row["state"] == "done" || row["state"] == "failed"
	})
	if row["state"] != "done" || row["outcome"] != "completed" || row["files"].(float64) < 1 || row["stored"].(float64) < 1 {
		t.Fatalf("the read: %v", row)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_descriptions WHERE repo_id = $1 AND index_path LIKE 'main/i18n/Translation-en%'`,
		e.repoID(repo)); n != 1 {
		t.Errorf("the read kept %d long descriptions of the translation, want quader-tools' one", n)
	}
	// The read took the mirror's main with amd64 and all: contrib and arm64 stay unread, each with its own Read the index.
	if got := level("testing"); got != "[contrib main] unread [contrib]" {
		t.Errorf("testing after the read: %s", got)
	}
	if got := level("testing/main"); got != "[all amd64 arm64] unread [arm64]" {
		t.Errorf("testing/main after the read: %s", got)
	}
	for _, w := range words {
		if !found(w.name, w.word, false) {
			t.Errorf("the search by %q, a word of %s's long description %s, does not find it after the read", w.word, w.name, w.where)
		}
		if found(w.name, w.word, true) {
			t.Errorf("names only finds %s by %q, a word of its long description", w.name, w.word)
		}
	}
	if a := lookup(); a.Status != http.StatusOK {
		t.Errorf("the lookup after the read: %d %s, want the package", a.Status, a.Body)
	} else if vs, _ := a.JSON(t)["versions"].([]any); len(vs) == 0 {
		t.Errorf("the lookup after the read lists no version: %s", a.Body)
	}
}

//go:build integration

package debremote

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_036_ReadTheIndexMakesTheLongDescriptionsSearchable: Read the index of a suite (remote-curation.md Q-CUR-270) is a row of the
// download queue that names the level, with no version; its run reads the release and the suite's Packages indexes of
// deb.mirror.components and deb.mirror.architectures through the upstream before any client asked, so that the catalogue's search
// finds a package by a word only its long description holds (Q-CUR-269: the stub's archive carries it inline in the Packages record,
// as third-party archives do), and names only does not. A level the format reads no index of answers 422. Integration tier, about
// 2 s, the stub's stable suite (a few KB).
func TestR_DEB_036_ReadTheIndexMakesTheLongDescriptionsSearchable(t *testing.T) {
	e := newEnv(t)
	repo := e.fresh(true)
	base := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + repo
	found := func(q string, namesOnly bool) bool {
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
			if h.(map[string]any)["name"] == "quader-hello" {
				return true
			}
		}
		return false
	}
	// "script" is a word of quader-hello's long description only; its short description is "prints a fixed line".
	if found("script", false) {
		t.Fatal("the search finds quader-hello before the index was read")
	}
	if a := e.st.Do(e.r, http.MethodPost, base+"/downloads", e.admin,
		map[string]any{"level": "index", "section": "stable/main/amd64/extra"}); a.Status != http.StatusUnprocessableEntity {
		t.Fatalf("a read of a level below an architecture: %d %s, want 422", a.Status, a.Body)
	}
	a := e.st.Do(e.r, http.MethodPost, base+"/downloads", e.admin, map[string]any{"level": "index", "section": "stable"})
	if a.Status != http.StatusAccepted {
		t.Fatalf("Read the index: %d %s", a.Status, a.Body)
	}
	row := a.JSON(t)["download"].(map[string]any)
	if row["index"] != true || row["name"] != "stable" || row["version"] != "" || row["delivery"] != "delivered" {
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
	if n := e.rows("deb_remote_descriptions", repo); n < 1 {
		t.Fatalf("the read kept %d long descriptions", n)
	}
	if !found("script", false) {
		t.Error("the search by a word of quader-hello's long description does not find it after the read")
	}
	if found("script", true) {
		t.Error("names only finds quader-hello by a word of its long description")
	}
}

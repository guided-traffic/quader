//go:build integration

package huggingfaceremote

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/hfstub"
)

// TestR_HF_014_AModelsLatestIsTheCommitItsDefaultBranchNames: a remote stores a file of t/tiny through main, the stub moves main to a
// new commit whose hash sorts before the first's, and after the metadata period (1 s) the remote stores a file of the new commit. The
// package's page, the package list and the search name the new commit as the model's Latest, by its branch main; the first commit,
// "formerly main", which the order of the versions would choose, is not it (formats/huggingface.md R-HF-014, Q-HF-53). Integration,
// shard c; two files of a few hundred bytes, about 2 s beside the stack's start, 1.3 s of it the period.
func TestR_HF_014_AModelsLatestIsTheCommitItsDefaultBranchNames(t *testing.T) {
	e := newEnv(t, cacheWith(1))
	r := e.start()
	repo := e.fresh()
	first := e.commit(hfstub.ModelTiny, "main").SHA
	if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/main/config.json"); a.Status != http.StatusOK {
		t.Fatalf("the first commit's file: %d %s", a.Status, a.Body)
	}
	fetched := time.Now()
	second, err := e.stub.MoveBranch(hfstub.ModelTiny, "main")
	if err != nil {
		t.Fatal(err)
	}
	if second >= first {
		t.Fatalf("the stub's commits %s and %s: the case needs the default branch's hash to sort first", second, first)
	}
	time.Sleep(time.Until(fetched.Add(1300 * time.Millisecond)))
	if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/main/config.json"); a.Status != http.StatusOK || a.Header.Get("X-Repo-Commit") != second {
		t.Fatalf("the second commit's file: %d %s, commit %s", a.Status, a.Body, a.Header.Get("X-Repo-Commit"))
	}

	id := view.ID("huggingface", hfstub.ModelTiny)
	isMain := func(where string, p map[string]any) {
		t.Helper()
		refs, _ := p["latestRefs"].([]any)
		ref, _ := firstOf(refs).(map[string]any)
		if p["latestVersion"] != second || ref["name"] != "main" || ref["kind"] != "branch" {
			t.Errorf("%s: latest %v named %v, want %s named main", where, p["latestVersion"], p["latestRefs"], second)
		}
	}
	page := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id, e.admin, nil)
	if page.Status != http.StatusOK {
		t.Fatalf("the package: %d %s", page.Status, page.Body)
	}
	isMain("the package's page", page.JSON(t))
	for where, path := range map[string]string{
		"the package list": "/api/v1/packages?format=huggingface",
		"the search":       "/api/v1/packages?q=" + url.QueryEscape("tiny"),
	} {
		a := e.st.Do(r, http.MethodGet, path, e.admin, nil)
		items, _ := a.JSON(t)["items"].([]any)
		found := false
		for _, it := range items {
			if p, _ := it.(map[string]any); p["id"] == id {
				found = true
				isMain(where, p)
			}
		}
		if a.Status != http.StatusOK || !found {
			t.Errorf("%s: %d, the model listed %v: %s", where, a.Status, found, a.Body)
		}
	}
}

// firstOf is the first element of a JSON array, nil for an empty one.
func firstOf(l []any) any {
	if len(l) == 0 {
		return nil
	}
	return l[0]
}

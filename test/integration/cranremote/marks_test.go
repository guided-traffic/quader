//go:build integration

package cranremote

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/cranstub"
)

// rootMarks is the upstream of the remote whose versions the screens mark: acmemark 1.1.0 current, 1.0.0 in its archive.
const rootMarks = "marks"

var (
	mark09 = crantest.Source("acmemark", "0.9.0")
	mark10 = crantest.Source("acmemark", "1.0.0")
	mark11 = crantest.Source("acmemark", "1.1.0")
)

// markRepos writes the remote, a local and the virtual over the two, the remote first.
func markRepos(e *tenv) {
	e.t.Helper()
	e.stub.SetRoot(rootMarks, cranstub.Options{}, cranstub.Root{Current: []crantest.Spec{mark11}, Archived: []crantest.Spec{mark10}})
	e.repo("marks-remote", rootMarks)
	e.st.Repository("marks-local", "local", "cran", "")
	e.st.Repository("marks-v", "virtual", "cran", "")
	for i, m := range []string{"marks-remote", "marks-local"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "marks-v", i, m)
	}
}

// states are the states of the versions of acmemark a repository lists, "" for none.
func (e *tenv) states(repo, include string) map[string]string {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("cran", mark10.Name)+"/versions?repository="+
		url.QueryEscape(project+"/"+repo)+include, e.admin, nil)
	var page struct {
		Items []struct{ Version, State string }
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &page) != nil {
		e.t.Fatalf("the versions of %s: %d %s", repo, a.Status, snippet(a.Body))
	}
	out := map[string]string{}
	for _, v := range page.Items {
		out[v.Version] = v.State
	}
	return out
}

// currentIn are the repositories that each current version of acmemark names in the list over every repository the caller reads, where
// a local and a remote may each mark another version Current (formats/cran.md H-4660, api-and-ui.md Q-UI-2576).
func (e *tenv) currentIn() map[string][]string {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("cran", mark10.Name)+"/versions?include=state", e.admin, nil)
	var page struct {
		Items []struct {
			Version, State string
			CurrentIn      []string
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &page) != nil {
		e.t.Fatalf("the versions over every repository: %d %s", a.Status, snippet(a.Body))
	}
	out := map[string][]string{}
	for _, v := range page.Items {
		if v.State == view.StateCurrent || v.CurrentIn != nil {
			out[v.Version] = v.CurrentIn
		}
	}
	return out
}

// markCase is the version list's marks over the statements of the read model and the index a remote stores (R-CRAN-024, Q-CRAN-120):
// four packages of about 300 bytes, no request to the stub for a mark; over every repository each Current names its repository (H-4660). Which copy says what is the unit tests' (internal/packages/view).
func markCase(t *testing.T, e *tenv) {
	t.Run("R-CRAN-024 the version list marks what R installs of each repository", func(t *testing.T) {
		e := e.at(t)
		want := func(what, repo string, want map[string]string) {
			t.Helper()
			if got := e.states(repo, "&include=state"); !maps.Equal(got, want) {
				t.Errorf("%s: %s lists %v, want %v", what, repo, got, want)
			}
		}
		fetch := func(p string) {
			t.Helper()
			if a := e.get("marks-remote", p); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %s", p, a.Status, snippet(a.Body))
			}
		}
		fetch(src + "/PACKAGES")
		fetch(src + "/Archive/acmemark/" + crantest.SourceFile(mark10))
		asked := e.requests(cranstub.KindIndex, "")
		want("only the archived version is held", "marks-remote", map[string]string{"1.0.0": ""})
		fetch(src + "/" + crantest.SourceFile(mark11))
		want("the listed version is held too", "marks-remote", map[string]string{"1.1.0": view.StateCurrent, "1.0.0": ""})
		want("no local member holds the name", "marks-v", map[string]string{"1.1.0": view.StateCurrent, "1.0.0": ""})
		for _, s := range []crantest.Spec{mark09, crantest.Source("acmemark", "0.8.0")} {
			if a := e.st.Do(e.r, http.MethodPut, "/api/cran/"+project+"/marks-local/"+src+"/"+crantest.SourceFile(s), e.admin, crantest.Build(s)); a.Status != http.StatusCreated {
				t.Fatalf("the upload of %s: %d %s", s.Version, a.Status, snippet(a.Body))
			}
		}
		want("a local's highest and its older one", "marks-local", map[string]string{"0.9.0": view.StateCurrent, "0.8.0": view.StateArchived})
		want("the local member holds the name", "marks-v",
			map[string]string{"1.1.0": "", "1.0.0": "", "0.9.0": view.StateCurrent, "0.8.0": view.StateArchived})
		wantIn := map[string][]string{"1.1.0": {project + "/marks-remote"}, "0.9.0": {project + "/marks-local"}}
		if got := e.currentIn(); !maps.EqualFunc(got, wantIn, slices.Equal[[]string]) {
			t.Errorf("over every repository the current versions name %v, want %v", got, wantIn)
		}
		if got := e.states("marks-local", ""); !maps.Equal(got, map[string]string{"0.9.0": "", "0.8.0": ""}) {
			t.Errorf("without include=state: %v, want no state", got)
		}
		if n := e.requests(cranstub.KindIndex, ""); n != asked {
			t.Errorf("the lists asked the upstream %d times, want never", n-asked)
		}
	})
}

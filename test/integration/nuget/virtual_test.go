//go:build integration

package nuget

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The virtual class (R-NUGET-017, R-NUGET-018, R-NUGET-019) against PostgreSQL, through the whole stack: the
// virtual engine, its merged-metadata cache and the decision point. The members are local; remote
// members are the subject of the remote class's tests (they need the upstream stub).

const (
	vA, vB, vC = "nuget-a", "nuget-b", "nuget-c"
	// vAll merges a and b and deploys to a; vRO has the same members and no deployment target; vPin
	// pins acme.pinned to b; vClaim contains c, which auto-claims what it receives.
	vAll, vRO, vPin, vClaim = "nuget-all", "nuget-ro", "nuget-pin", "nuget-claim"
)

type venv struct {
	*wenv
	tokPartial string
}

// at is the venv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *venv) at(t *testing.T) *venv {
	if e == nil {
		return nil
	}
	c := *e
	c.wenv = e.wenv.at(t)
	return &c
}

func newVirtualEnv(t *testing.T) *venv {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "nugetv"})
	e := &wenv{t: t, st: st}
	rita, dev, partial, nobody := st.User("rita"), st.User("dev"), st.User("partial"), st.User("nobody")
	st.Bind("admin", rita)
	e.devID = dev.ID
	e.tokAdmin = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	e.tokDev = st.Token(dev, scope.Default())
	e.tokNobody = st.Token(nobody, scope.Default())
	v := &venv{wenv: e, tokPartial: st.Token(partial, scope.Default())}

	st.Repository(vA, "local", "nuget", `{"local":{"autoClaim":false}}`)
	st.Repository(vB, "local", "nuget", `{"local":{"autoClaim":false}}`)
	st.Repository(vC, "local", "nuget", `{"local":{"autoClaim":true}}`)
	virtual := func(key, target string, members ...string) {
		st.Repository(key, "virtual", "nuget", `{}`)
		for i, m := range members {
			st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, key, i, m)
		}
		if target != "" {
			st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
				SELECT v.id, t.id FROM repositories v, repositories t WHERE v.key = $1 AND t.key = $2`, key, target)
		}
	}
	virtual(vAll, vA, vA, vB)
	virtual(vRO, "", vA, vB)
	virtual(vPin, vA, vA, vB)
	virtual(vClaim, vC, vC, vB)
	st.Exec(`INSERT INTO virtual_pin_rules (virtual_id, position, package_patterns) SELECT id, 0, ARRAY['acme.pinned'] FROM repositories WHERE key = $1`, vPin)
	st.Exec(`INSERT INTO virtual_pin_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, vPin, vB)

	all := []string{vA, vB, vC, vAll, vRO, vPin, vClaim}
	st.Policy("devs", []string{"read", "deploy", "delete"}, all, dev)
	// partial reads the virtual repository and one of its two members.
	st.Policy("partial", []string{"read"}, []string{vAll, vA}, partial)
	return v
}

// vfeed is the v3 root of a repository.
func vfeed(repo string) string { return "/api/nuget/it/" + repo + "/v3/" }

// feedGet is a GET below the v3 root of a virtual repository.
func (e *venv) feedGet(r *testenv.Replica, repo, path, token string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(r, "GET", vfeed(repo)+path, token, nil, hdr...)
}

// flat returns the version list of an ID through a repository.
func (e *venv) flat(r *testenv.Replica, repo, id, token string) ([]string, int) {
	e.t.Helper()
	ans := e.feedGet(r, repo, "flatcontainer/"+id+"/index.json", token)
	if ans.Status != 200 {
		return nil, ans.Status
	}
	return strs(decode(e.t, ans)["versions"]), ans.Status
}

func (e *venv) mustFlat(r *testenv.Replica, repo, id, token string, want ...string) {
	e.t.Helper()
	got, status := e.flat(r, repo, id, token)
	if status != 200 || !slices.Equal(got, want) {
		e.t.Fatalf("%s %s: status %d, versions %v, want %v", repo, id, status, got, want)
	}
}

// TestR_NUGET_017_APushToAMemberIsVisibleThroughTheVirtualRepositoryAtOnce: the merged documents are
// checked against the revision of every local member on each hit, so a push through the virtual
// repository on one replica shows on the other with no wait, and a validator from before the push
// answers 200.
func TestR_NUGET_017_APushToAMemberIsVisibleThroughTheVirtualRepositoryAtOnce(t *testing.T) {
	e := newVirtualEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	e.mustPush(a, vA, e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	e.mustFlat(b, vAll, "acme.widgets", e.tokDev, "1.0.0")
	before := e.feedGet(b, vAll, "registration-gz/acme.widgets/index.json", e.tokDev).Header.Get("ETag")
	if before == "" {
		t.Fatal("no validator")
	}

	// A push straight to the other member, on the other replica.
	e.mustPush(b, vB, e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.1.0"}))
	e.mustFlat(a, vAll, "acme.widgets", e.tokDev, "1.0.0", "1.1.0")
	ans := e.feedGet(a, vAll, "registration-gz/acme.widgets/index.json", e.tokDev, "If-None-Match", before)
	if ans.Status != 200 || ans.Header.Get("ETag") == before || !strings.Contains(string(gunzipIfNeeded(t, ans)), "1.1.0") {
		t.Fatalf("after a push: %d, ETag %q", ans.Status, ans.Header.Get("ETag"))
	}
	if again := e.feedGet(b, vAll, "registration-gz/acme.widgets/index.json", e.tokDev, "If-None-Match", ans.Header.Get("ETag")); again.Status != 304 {
		t.Errorf("the new validator on the other replica: %d", again.Status)
	}
}

func gunzipIfNeeded(t *testing.T, a testenv.Answer) []byte {
	t.Helper()
	if a.Header.Get("Content-Encoding") == "gzip" {
		return gunzip(t, a.Body)
	}
	return a.Body
}

// vSearch is what the tests read of the search document.
type vSearch struct {
	TotalHits int `json:"totalHits"`
	Data      []struct {
		Registration string `json:"registration"`
		ID           string `json:"id"`
		Version      string `json:"version"`
		Versions     []struct {
			Version string `json:"version"`
		} `json:"versions"`
	} `json:"data"`
}

func (e *venv) search(r *testenv.Replica, repo, query, token string) vSearch {
	e.t.Helper()
	ans := e.feedGet(r, repo, "search?"+query, token)
	if ans.Status != 200 {
		e.t.Fatalf("search %s %s: %d %s", repo, query, ans.Status, ans.Body)
	}
	var out vSearch
	if err := json.Unmarshal(ans.Body, &out); err != nil {
		e.t.Fatalf("search body: %v: %s", err, ans.Body)
	}
	return out
}

func (s vSearch) ids() []string {
	var out []string
	for _, d := range s.Data {
		out = append(out, d.ID)
	}
	return out
}

// TestR_NUGET_018_SearchMergesTheLocalMembers: a package found in two members is one result with the
// union of the versions, the other packages follow in member order, an ID named exactly comes
// first, the links point at the virtual repository, a caller sees what the members it may read
// hold, and a page at or beyond virtual_merge_window is empty.
func TestR_NUGET_018_SearchMergesTheLocalMembers(t *testing.T) {
	e := newVirtualEnv(t)
	a := e.replica("web-a", "QUADER_NUGET_SEARCH_VIRTUAL_MERGE_WINDOW=4")
	for _, p := range []struct {
		repo, id, version string
	}{
		{vA, "Acme.Alpha", "1.0.0"},
		{vA, "Acme.Widgets", "1.0.0"},
		{vA, "Acme.Widgets", "1.5.0"},
		{vB, "Acme.Widgets", "1.5.0"},
		{vB, "Acme.Widgets", "2.0.0"},
		{vB, "Acme.Zeta", "3.0.0"},
		{vB, "Other.Thing", "1.0.0"},
	} {
		e.mustPush(a, p.repo, e.tokDev, nupkg(t, pkgSpec{id: p.id, version: p.version}))
	}

	t.Run("one result per package with the union of the versions", func(t *testing.T) {
		e := e.at(t)
		got := e.search(a, vAll, "q=id:acme&take=20", e.tokDev)
		if want := []string{"Acme.Alpha", "Acme.Widgets", "Acme.Zeta"}; !slices.Equal(got.ids(), want) {
			t.Fatalf("results = %v, want %v", got.ids(), want)
		}
		if got.TotalHits != 3 {
			t.Errorf("totalHits = %d, want 3 (Acme.Widgets is in two members)", got.TotalHits)
		}
		w := got.Data[1]
		var versions []string
		for _, v := range w.Versions {
			versions = append(versions, v.Version)
		}
		if w.Version != "2.0.0" || !slices.Equal(versions, []string{"1.0.0", "1.5.0", "2.0.0"}) {
			t.Errorf("Acme.Widgets = %s %v", w.Version, versions)
		}
		if want := feedBase + vfeed(vAll) + "registration/acme.widgets/index.json"; w.Registration != want {
			t.Errorf("registration = %q, want %q", w.Registration, want)
		}
	})

	t.Run("an ID named exactly comes first", func(t *testing.T) {
		e := e.at(t)
		got := e.search(a, vAll, "q=packageid:acme.zeta", e.tokDev)
		if !slices.Equal(got.ids(), []string{"Acme.Zeta"}) {
			t.Errorf("results = %v", got.ids())
		}
	})

	t.Run("a caller sees what the members it may read hold", func(t *testing.T) {
		e := e.at(t)
		got := e.search(a, vAll, "q=id:acme", e.tokPartial)
		if want := []string{"Acme.Alpha", "Acme.Widgets"}; !slices.Equal(got.ids(), want) || got.Data[1].Version != "1.5.0" || got.TotalHits != 2 {
			t.Errorf("results = %v, widgets %s, totalHits %d", got.ids(), got.Data[1].Version, got.TotalHits)
		}
	})

	t.Run("paging cuts the merge and the window ends it", func(t *testing.T) {
		e := e.at(t)
		if got := e.search(a, vAll, "q=&skip=1&take=1", e.tokDev); len(got.Data) != 1 || got.Data[0].ID != "Acme.Widgets" {
			t.Errorf("page 2 = %v", got.ids())
		}
		beyond := e.search(a, vAll, "q=&skip=4&take=20", e.tokDev)
		if len(beyond.Data) != 0 || beyond.TotalHits == 0 {
			t.Errorf("a page at the window: %d results, totalHits %d", len(beyond.Data), beyond.TotalHits)
		}
	})

	t.Run("a caller without a grant learns nothing", func(t *testing.T) {
		e := e.at(t)
		if ans := e.feedGet(a, vAll, "search?q=id:acme", e.tokNobody); ans.Status != 403 && ans.Status != 404 {
			t.Errorf("%d %s", ans.Status, ans.Body)
		}
	})
}

// TestR_NUGET_001_AVirtualRepositoryOfTheFormatCanBeCreatedThroughTheManagementAPI: the class is
// registered with the format, the create form's enum offers it, and a virtual repository created
// through the API serves the service index with the publish resources of its deployment target.
func TestR_NUGET_001_AVirtualRepositoryOfTheFormatCanBeCreatedThroughTheManagementAPI(t *testing.T) {
	e := newVirtualEnv(t)
	a := e.replica("web-a")
	create := e.st.Do(a, "POST", "/api/v1/projects/it/repositories", e.tokAdmin, map[string]any{
		"key": "nuget-made", "class": "virtual", "format": "nuget",
		"virtual": map[string]any{"members": []string{vA, vB}, "deployTarget": vA},
	})
	if create.Status != 201 {
		t.Fatalf("create: %d %s", create.Status, create.Body)
	}
	idx := e.st.Do(a, "GET", vfeed("nuget-made")+"index.json", e.tokAdmin, nil)
	if idx.Status != 200 || !strings.Contains(string(idx.Body), feedBase+vfeed("nuget-made")+"package") {
		t.Errorf("index %d %s", idx.Status, idx.Body)
	}
	if bad := e.st.Do(a, "POST", "/api/v1/projects/it/repositories", e.tokAdmin, map[string]any{
		"key": "nuget-bad", "class": "virtual", "format": "nuget", "nuget": map[string]any{"deleteMode": "delete"},
		"virtual": map[string]any{"members": []string{vA}},
	}); bad.Status != 422 {
		t.Errorf("deleteMode on a virtual repository: %d %s", bad.Status, bad.Body)
	}
}

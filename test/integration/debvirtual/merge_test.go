//go:build integration

package debvirtual

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-DEB-025, R-DEB-026: the virtual repository's index lists the paragraphs of its local member and of its remote member, in member order,
// each with the member path as its Filename, and it is signed with the virtual repository's own key; a suite no member has contributes
// nothing and is no failure. The remote member is merged into the suites the settings name alone.
func TestR_DEB_025_TheIndexMergesTheMembersAndIsSignedWithItsOwnKey(t *testing.T) {
	e := newEnv(t, options{})
	if a := e.upload(rLocal, e.admin, "local-tool", "1.0-1", "stable", "testing"); a.Status != 201 {
		t.Fatalf("upload = %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the virtual index to list the local package", hung, func() bool {
		s, ok := e.suite(rApt, "stable")
		if !ok || s.Generation == 0 {
			return false
		}
		_, found := find(e.packages(rApt, "stable", e.admin), "local-tool", "1.0-1")
		return found
	})

	list := e.packages(rApt, "stable", e.admin)
	lp, _ := find(list, "local-tool", "1.0-1")
	if got := lp.Value("Filename"); got != e.below(rLocal)+"pool/l/local-tool/local-tool_1.0-1_amd64.deb" {
		t.Errorf("the local member's Filename = %q", got)
	}
	hello, ok := find(list, "quader-hello", "")
	if !ok {
		t.Fatalf("the stub's quader-hello is not listed; %d paragraphs", len(list))
	}
	if !strings.HasPrefix(hello.Value("Filename"), e.below(rRemote)+"pool/") || hello.Value("SHA256") == "" {
		t.Errorf("the remote member's paragraph = %v", hello.Fields)
	}
	// Member order: the local member's paragraphs come before the remote's.
	firstRemote, lastLocal := -1, -1
	belowLocal, belowRemote := e.below(rLocal), e.below(rRemote)
	for i, p := range list {
		switch {
		case strings.HasPrefix(p.Value("Filename"), belowLocal):
			lastLocal = i
		case strings.HasPrefix(p.Value("Filename"), belowRemote) && firstRemote < 0:
			firstRemote = i
		}
	}
	if lastLocal < 0 || firstRemote < 0 || lastLocal > firstRemote {
		t.Errorf("the members are not in member order: last local %d, first remote %d", lastLocal, firstRemote)
	}

	rel := e.verifies(rApt, "stable")
	if rel.Value("Suite") != "stable" || rel.Value("Components") != "main" || rel.Value("Architectures") != "amd64" || rel.Value("Acquire-By-Hash") != "yes" {
		t.Errorf("the Release = %v", rel.Fields)
	}
	if _, has := rel.Get("Valid-Until"); has {
		t.Error("the Release has a Valid-Until although no member release has one")
	}
	// The virtual repository's key is its own: the local member's key does not verify its release.
	if s, ok := e.suite(rApt, "stable"); !ok || s.State != "current" {
		t.Errorf("state = %+v", s)
	}

	// H-727: the index state names, to a configuration reader, the Date of the release the build merged from the remote member, which
	// is the release the remote stored; the local member has none, and a reader of the repository alone is told no member.
	want := e.st.Number(`SELECT extract(epoch FROM max(r.release_date))::bigint FROM deb_remote_releases r JOIN repositories p ON p.id = r.repo_id
		WHERE p.key = $1 AND r.dir = 'dists/stable'`, rRemote)
	rels, has := e.memberReleases(rApt, "stable", e.admin)
	if !has || len(rels) != 1 || rels[0].Member != rRemote || rels[0].Date.Unix() != want {
		t.Errorf("the member releases of %s = %+v (listed %v), want %s dated %d", rApt, rels, has, rRemote, want)
	}
	if rels, has := e.memberReleases(rApt, "stable", e.carol); has {
		t.Errorf("a reader of %s alone is told its members: %+v", rApt, rels)
	}
	t.Run("a suite the settings do not name", func(t *testing.T) {
		e := e.at(t)
		e.suitesOfTheLocalMember()
	})
}

// suitesOfTheLocalMember creates a virtual repository of both members without a setting: the local member's suites hold its packages alone
// and the upstream is asked for none of them, until a suite is named; the build of that change merges the remote member into it.
func (e *venv) suitesOfTheLocalMember() {
	e.t.Helper()
	const plain = "apt-plain"
	repo := "/api/v1/projects/" + project + "/repositories"
	if a := e.st.Do(e.r, "POST", repo, e.admin, map[string]any{
		"key": plain, "class": "virtual", "format": "deb", "virtual": map[string]any{"members": []string{rLocal, rRemote}},
	}); a.Status != 201 {
		e.t.Fatalf("create %s: %d %s", plain, a.Status, a.Body)
	}
	for _, suite := range []string{"stable", "testing"} {
		e.published(plain, suite, hung, nil)
		if list := e.packages(plain, suite, e.admin); len(list) != 1 || list[0].Value("Package") != "local-tool" {
			e.t.Errorf("%s of %s lists %d packages, want local-tool alone", suite, plain, len(list))
		}
	}
	// No repository of the installation names testing, so no build asked the upstream for it.
	if n := e.stub.Counts().Prefixed(debstub.ArchiveBase+"/dists/testing/", ""); n != 0 {
		e.t.Errorf("the upstream was asked %d times below dists/testing/, want never", n)
	}
	gen, _ := e.suite(plain, "stable")
	if a := e.nameSuites(repo+"/"+plain, "stable"); a.Status != 200 {
		e.t.Fatalf("name stable in %s: %d %s", plain, a.Status, a.Body)
	}
	e.published(plain, "stable", hung, func(s suiteState) bool { return s.Generation > gen.Generation })
	list := e.packages(plain, "stable", e.admin)
	if _, ok := find(list, "quader-hello", ""); !ok {
		e.t.Errorf("stable of %s, now named, lists no package of the remote member: %d packages", plain, len(list))
	}
	e.t.Run("R-REPO-048 a suite more asks about the names of the local member", func(t *testing.T) {
		e := e.at(t)
		e.asksForAWiderScope(repo + "/" + plain)
	})
}

// asksForAWiderScope names testing in the virtual repository at path beside stable, whose local member holds a package of each kind: one the
// remote member serves in both suites, one it has in testing alone and one it lacks. The second alone is asked about; confirmed, the suite is
// stored, and what narrows the scope again asks nothing (Q-REPO-205360).
func (e *venv) asksForAWiderScope(path string) {
	e.t.Helper()
	for _, name := range []string{"quader-hello", "quader-newpkg"} {
		if a := e.upload(rLocal, e.admin, name, "9.0-1", "stable"); a.Status != 201 {
			e.t.Fatalf("upload %s = %d %s", name, a.Status, a.Body)
		}
	}
	var got struct {
		Code                string
		Shadowed, Unchecked []string
		Confirmation        string
	}
	a := e.nameSuites(path, "stable", "testing")
	if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != 409 || got.Code != "shadowing_unconfirmed" ||
		!slices.Equal(got.Shadowed, []string{"quader-newpkg"}) || len(got.Unchecked) != 0 {
		e.t.Fatalf("name testing: %d %s, want 409 shadowing_unconfirmed for quader-newpkg alone", a.Status, a.Body)
	}
	if a := e.nameSuites(path+"?confirmShadowing="+url.QueryEscape(got.Confirmation), "stable", "testing"); a.Status != 200 {
		e.t.Fatalf("name testing, confirmed: %d %s", a.Status, a.Body)
	}
	if a := e.nameSuites(path, "stable"); a.Status != 200 {
		e.t.Errorf("name stable alone again: %d %s", a.Status, a.Body)
	}
}

// nameSuites names the suites of the virtual repository at path. The check of the change waits a bounded time for the index of the remote
// member, whose parse waits in the queue the builds run in: while the answer counts a name whose check had not ended, the change is sent
// again, as its caller would, for at most hung.
func (e *venv) nameSuites(path string, suites ...string) testenv.Answer {
	e.t.Helper()
	for deadline := time.Now().Add(hung); ; time.Sleep(200 * time.Millisecond) {
		a := e.st.Do(e.r, "PATCH", path, e.admin, map[string]any{"deb": map[string]any{"suites": suites}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		var got struct{ UncheckedUnsettled int }
		if a.Status != 409 || json.Unmarshal(a.Body, &got) != nil || got.UncheckedUnsettled == 0 || time.Now().After(deadline) {
			return a
		}
	}
}

type memberRelease struct {
	Member string    `json:"member"`
	Date   time.Time `json:"date"`
}

// memberReleases reads the release dates the index state names for a suite's members; has is false when the answer names none.
func (e *venv) memberReleases(repo, suite, token string) (list []memberRelease, has bool) {
	e.t.Helper()
	a := e.st.Do(e.r, "GET", "/api/v1/projects/"+project+"/repositories/"+repo+"/index", token, nil)
	if a.Status != 200 {
		e.t.Fatalf("index state of %s = %d %s", repo, a.Status, a.Body)
	}
	var body struct {
		Suites []struct {
			Distribution string `json:"unit"`
			Deb          struct {
				MemberReleases *[]memberRelease `json:"memberReleases"`
			} `json:"deb"`
		} `json:"units"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		e.t.Fatal(err)
	}
	for _, s := range body.Suites {
		if s.Distribution == suite && s.Deb.MemberReleases != nil {
			return *s.Deb.MemberReleases, true
		}
	}
	return nil, false
}

// R-DEB-025 (Q-DEB-110, F-118): a remote member whose upstream lists its architecture all packages in binary-all only (the stub does)
// is carried whole: the virtual repository lists them in binary-all and in the index of every architecture, as a local repository does and
// as the archives of Debian do, so a client of one architecture finds the dependencies of its packages that are architecture all.
func TestR_DEB_025_ThePackagesOfArchitectureAllOfARemoteMemberAreInEveryArchitectureIndex(t *testing.T) {
	e := newEnv(t, options{})
	testenv.WaitFor(t, "the virtual index to list the stub's packages", hung, func() bool {
		s, ok := e.suite(rApt, "stable")
		if !ok || s.Generation == 0 {
			return false
		}
		_, found := find(e.packages(rApt, "stable", e.admin), "quader-hello", "")
		return found
	})
	for _, arch := range []string{"all", "amd64"} {
		list := e.packagesOf(rApt, "stable", arch, e.admin)
		cfg, ok := find(list, "quader-config", "1.0-1")
		if !ok {
			t.Errorf("binary-%s of the virtual repository does not list quader-config (architecture all, in the stub's binary-all only); %d paragraphs", arch, len(list))
			continue
		}
		if cfg.Value("Architecture") != "all" || !strings.HasPrefix(cfg.Value("Filename"), e.below(rRemote)+"pool/") {
			t.Errorf("binary-%s: the paragraph of quader-config = %v", arch, cfg.Fields)
		}
		n := 0
		for _, p := range list {
			if p.Value("Package") == "quader-config" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("binary-%s lists quader-config %d times, want once", arch, n)
		}
	}
	if _, ok := find(e.packagesOf(rApt, "stable", "amd64", e.admin), "libquader1", ""); !ok {
		t.Error("binary-amd64 lost the architecture packages of the member")
	}
}

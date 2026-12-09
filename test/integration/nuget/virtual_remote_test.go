//go:build integration

package nuget

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// mixedVirtual creates the virtual repository key with the configuration cfg and the members
// given, in order, and the first one as its deployment target.
func (e *renv) mixedVirtual(key, cfg string, members ...string) {
	e.t.Helper()
	e.st.Repository(key, "virtual", "nuget", cfg)
	for i, m := range members {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, key, i, m)
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, t.id FROM repositories v, repositories t WHERE v.key = $1 AND t.key = $2`, key, members[0])
}

// TestR_AUTHZ_008_AVersionWhoseOnlyCachedFileIsItsNuspecIsNotListedToACallerWhoMayNotFill
// (Q-NUGET-82): a caller who may read but not fill a remote member sees, through a virtual
// repository, only the versions whose package the member has cached, so that every listed version
// can be downloaded. A cached .nuspec is no package; before, any cached file of a version listed it.
func TestR_AUTHZ_008_AVersionWhoseOnlyCachedFileIsItsNuspecIsNotListedToACallerWhoMayNotFill(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	const guarded, deployOnly = "nuget-guarded", "nuget-deploy-fill"
	content := []any{map[string]any{"pattern": "localhost", "sendCredentials": false}}
	e.st.Repository(deployOnly, "remote", "nuget", strings.Replace(e.remoteConfig(300, content), `"cacheFillAction":"read"`, `"cacheFillAction":"deploy"`, 1))
	// No merged-metadata cache, so that the viewer's second request merges what is cached then.
	e.mixedVirtual(guarded, `{"virtual":{"mergedMetadataTtlSeconds":0}}`, deployOnly)
	viewer := e.st.User("viewer")
	e.st.Policy("nuget-viewers", []string{"read"}, []string{deployOnly, guarded}, viewer)
	tokViewer := e.st.Token(viewer, scope.Default())
	a := e.start(1)[0]
	as := func(tok, repo, path string) testenv.Answer {
		return e.st.Do(a, "GET", "/api/nuget/it/"+repo+"/"+path, tok, nil)
	}

	// The administrator, who may fill, brings the version list (through the virtual repository,
	// which asks the member for its own variant of it) and the .nuspec of 13.0.3 into the member's
	// cache, and no package.
	if r := as(e.tokAdmin, guarded, "v3/flatcontainer/newtonsoft.json/index.json"); r.Status != 200 {
		t.Fatalf("version list: %d %s", r.Status, r.Body)
	}
	if r := as(e.tokAdmin, deployOnly, "v3/flatcontainer/newtonsoft.json/13.0.3/newtonsoft.json.nuspec"); r.Status != 200 {
		t.Fatalf(".nuspec: %d %s", r.Status, r.Body)
	}
	if r := as(tokViewer, deployOnly, "v3/flatcontainer/newtonsoft.json/13.0.3/newtonsoft.json.13.0.3.nupkg"); r.Status != 403 {
		t.Fatalf("the viewer filled the package: %d %s", r.Status, r.Body)
	}
	if r := as(tokViewer, guarded, "v3/flatcontainer/newtonsoft.json/index.json"); r.Status != 404 {
		t.Errorf("a version whose .nuspec alone is cached is listed: %d %s, want 404 (no version can be downloaded)", r.Status, r.Body)
	}
	if r := as(e.tokAdmin, deployOnly, "v3/flatcontainer/newtonsoft.json/13.0.1/newtonsoft.json.13.0.1.nupkg"); r.Status != 200 {
		t.Fatalf("package: %d %s", r.Status, r.Body)
	}
	r := as(tokViewer, guarded, "v3/flatcontainer/newtonsoft.json/index.json")
	if r.Status != 200 || !slices.Equal(versionsOf(t, r), []string{"13.0.1"}) {
		t.Errorf("after the package of 13.0.1 was cached: %d %s, want 13.0.1 alone", r.Status, r.Body)
	}
}

// TestR_NUGET_015_TheFirstAnswerOfACacheMissCarriesTheHeadersOfAStoredAnswer (Q-NUGET-86, E3.6): a file
// that fits in the withheld tail, as a .nuspec does, is answered from the stored entry on the
// request that fetched it, with the validator and the headers every later answer carries; before,
// the first answer streamed the upstream's response without ETag, Accept-Ranges or Cache-Control,
// directly and through a virtual repository.
func TestR_NUGET_015_TheFirstAnswerOfACacheMissCarriesTheHeadersOfAStoredAnswer(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	const mixed = "nuget-mixed"
	e.mixedVirtual(mixed, `{}`, rLocal, rRemote)
	rep := e.start(1)[0]
	for repo, id := range map[string]string{rRemote: "newtonsoft.json", mixed: "contoso.util"} {
		v := "13.0.3"
		if id == "contoso.util" {
			v = "2.1.0"
		}
		path := "/api/nuget/it/" + repo + "/v3/flatcontainer/" + id + "/" + v + "/" + id + ".nuspec"
		first, second := e.st.Do(rep, "GET", path, e.tokAdmin, nil), e.st.Do(rep, "GET", path, e.tokAdmin, nil)
		if first.Status != 200 || second.Status != 200 {
			t.Fatalf("%s: %d %d", repo, first.Status, second.Status)
		}
		if !strings.Contains(first.Header.Get("Cache-Status"), "fwd=uri-miss") {
			t.Fatalf("%s: the first request did not fill: %q", repo, first.Header.Get("Cache-Status"))
		}
		for _, h := range []string{"ETag", "Accept-Ranges", "Cache-Control", "Last-Modified", "Content-Type", "Content-Disposition"} {
			if first.Header.Get(h) == "" || first.Header.Get(h) != second.Header.Get(h) {
				t.Errorf("%s %s: first %q, stored %q", repo, h, first.Header.Get(h), second.Header.Get(h))
			}
		}
	}
}

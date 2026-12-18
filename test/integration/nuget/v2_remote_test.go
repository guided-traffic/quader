//go:build integration

package nuget

import (
	"crypto/sha512"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/nugetstub"
)

// TestR_NUGET_045_ARemoteOfAV2Upstream: a remote whose URL is the root of the stub's v2 feed serves the v3 routes from it. The
// version list of ManyVersionsID holds its 200 versions, read from five pages of 40 joined by skiptoken next links, each asked once;
// the registration is rendered from the same pages without another request. A package comes from the address its entry names,
// whose 302 leads to the second host, and is stored once with the bytes the entry's SHA-512 names; a package whose entry announces
// another SHA-512 is refused with 502 and nothing is stored (Q-NUGET-224). One replica, about 200 entries and two packages of a
// few hundred bytes; a few seconds.
func TestR_NUGET_045_ARemoteOfAV2Upstream(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true})
	rep := e.start(1)[0]
	id := strings.ToLower(nugetstub.ManyVersionsID)

	l := e.get(rep, rRemote, "v3/flatcontainer/"+id+"/index.json")
	if l.Status != 200 {
		t.Fatalf("version list: %d %.300s", l.Status, l.Body)
	}
	versions := versionsOf(t, l)
	if len(versions) != nugetstub.ManyVersions || versions[0] != "1.0.0" || !slices.Contains(versions, "1.199.0") {
		t.Fatalf("%d versions, want %d: %v", len(versions), nugetstub.ManyVersions, versions[:min(3, len(versions))])
	}
	pages := (nugetstub.ManyVersions + nugetstub.V2PageSize - 1) / nugetstub.V2PageSize
	if got := e.stub.Counts().V2Feeds(id); got != pages {
		t.Errorf("%d feed requests, want %d (one per page)", got, pages)
	}

	r := e.get(rep, rRemote, "v3/registration-semver2/"+id+"/index.json")
	if r.Status != 200 {
		t.Fatalf("registration: %d %.300s", r.Status, r.Body)
	}
	if d := registrationOf(t, r); d.Count != 4 {
		t.Errorf("%d registration pages, want 4 (200 versions in pages of 64)", d.Count)
	}
	if got := e.stub.Counts().V2Feeds(id); got != pages {
		t.Errorf("%d feed requests after the registration, want %d", got, pages)
	}

	corpus := nugetstub.Default()
	pkg, _ := corpus.Get(nugetstub.ManyVersionsID)
	want := sha512.Sum512(nugetstub.Nupkg(pkg, pkg.Versions[0]))
	a := e.get(rep, rRemote, nupkgPath(id, "1.0.0"))
	if a.Status != 200 || sha512.Sum512(a.Body) != want {
		t.Fatalf("package: %d %.300s", a.Status, a.Body)
	}
	c := e.stub.Counts()
	if c.V2Packages(id) != 1 || c.Nupkg(id, "1.0.0") != 1 || !slices.Contains(c.Hosts(), "localhost"+strings.TrimPrefix(e.srv.URL, "https://127.0.0.1")) {
		t.Errorf("the package was not fetched through the entry's address and its redirect: %s, hosts %v", c.Summary(), c.Hosts())
	}
	if got := e.itemCount(rRemote, id+"/1.0.0/"); got != 1 {
		t.Errorf("%d items of the package, want 1", got)
	}

	if err := e.stub.SetMode(nugetstub.Mode{BadDigest: []string{nugetstub.NewtonsoftID}}); err != nil {
		t.Fatal(err)
	}
	if b := e.get(rep, rRemote, nupkgPath(newtonsoft, "13.0.3")); b.Status != 502 || !strings.Contains(string(b.Body), "upstream_integrity_mismatch") {
		t.Errorf("a package whose bytes differ from the announced SHA-512: %d %.300s, want 502", b.Status, b.Body)
	}
	if got := e.itemCount(rRemote, newtonsoft+"/"); got != 0 {
		t.Errorf("%d items of a refused package, want 0", got)
	}
}

// TestR_NUGET_045_AV2UpstreamShadowsAFirstPush: a local repository and a remote of the stub's v2 feed are members of a virtual
// repository. The shadowing probe of the remote reads the first page of the ID's feed (Q-NUGET-239), so a first push without `manage`
// of an ID the upstream serves answers 403 shadows_remote_package and stores nothing, and one of an ID the upstream does not have (an
// empty feed) is admitted. One replica, two packages of a few hundred bytes; a few seconds.
func TestR_NUGET_045_AV2UpstreamShadowsAFirstPush(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true})
	e.mixedVirtual("nuget-v2-all", `{}`, rLocal, rRemote)
	pusher := e.st.User("pusher")
	e.st.Policy("nuget-pushers", []string{"read", "deploy"}, []string{rLocal, "nuget-v2-all"}, pusher)
	tok := e.st.Token(pusher, scope.Default())
	rep := e.start(1)[0]
	push := func(id string) testenv.Answer {
		body, ct := form(t, nupkg(t, pkgSpec{id: id, version: "99.0.0"}))
		return e.st.Do(rep, "PUT", "/api/nuget/it/"+rLocal+"/v3/package", tok, body, "Content-Type", ct)
	}

	if a := push(nugetstub.NewtonsoftID); a.Status != 403 || code(t, a) != "shadows_remote_package" {
		t.Errorf("a push of an ID the v2 upstream serves: %d %s, want 403 shadows_remote_package", a.Status, a.Body)
	}
	if got := e.itemCount(rLocal, newtonsoft+"/"); got != 0 {
		t.Errorf("%d items of the refused push, want 0", got)
	}
	if got := e.stub.Counts().V2Feeds(newtonsoft); got != 1 {
		t.Errorf("%d feed requests for the probe, want 1", got)
	}
	if a := push("Acme.NotUpstream"); a.Status != 201 {
		t.Errorf("a push of an ID the v2 upstream does not have: %d %s, want 201", a.Status, a.Body)
	}
}

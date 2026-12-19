//go:build integration

package nuget

import (
	"crypto/sha512"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/nugetstub"
)

// TestR_NUGET_045_ARemoteOfAV2Upstream: a remote whose URL is the root of the stub's v2 feed serves the v3 routes from it. The
// version list of ManyVersionsID holds its 200 versions, read from five pages of 40 joined by skiptoken next links, each asked once;
// the registration is rendered from the same pages without another request, and so is the remote's own v2 FindPackagesById. A
// package comes from the address its entry names, whose 302 leads to the second host, and is stored once with the bytes the entry's
// SHA-512 names, served again through the v2 address; a package whose entry announces another SHA-512 is refused with 502 and
// nothing is stored (Q-NUGET-224). A v2 search is passed through to the upstream's Search(), one upstream request for a page the
// upstream answers whole and two for one past its cap of 40. A held version the upstream withdraws is marked as no longer offered
// once the five pages are read again (R-REPO-079). One replica, about 500 entries and two packages of a few hundred bytes; a few
// seconds.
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

	d := readV2(t, e.get(rep, rRemote, "v2/FindPackagesById()?id='"+nugetstub.ManyVersionsID+"'&semVerLevel=2.0.0&$inlinecount=allpages").Body)
	if len(d.entries) != 100 || d.count != "200" || d.entries[0]["Version"] != "1.199.0" || !strings.Contains(d.next, "$skip=100") ||
		d.entries[0]["@src"] != feedBase+"/api/nuget/it/"+rRemote+"/v2/package/"+nugetstub.ManyVersionsID+"/1.199.0" {
		t.Errorf("v2 FindPackagesById: %d entries, count %q, next %q, first %v", len(d.entries), d.count, d.next, d.entries[:min(1, len(d.entries))])
	}
	if got := e.stub.Counts().V2Feeds(id); got != pages {
		t.Errorf("%d feed requests after the v2 read, want %d", got, pages)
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
	if v := e.get(rep, rRemote, "v2/package/"+nugetstub.ManyVersionsID+"/1.0.0"); v.Status != 200 || sha512.Sum512(v.Body) != want {
		t.Errorf("the package through the v2 address: %d %.300s", v.Status, v.Body)
	}

	s := readV2(t, e.get(rep, rRemote, "v2/Search()?searchTerm='contoso.core'&$skip=5&$top=10&$inlinecount=allpages").Body)
	if len(s.entries) != 10 || s.count != "18" || e.stub.Counts().V2Searches() != 1 ||
		!strings.HasPrefix(s.entries[0]["@src"], feedBase+"/api/nuget/it/"+rRemote+"/v2/package/Contoso.Core.") {
		t.Errorf("a search: %d entries, count %q, %d upstream searches, first %v", len(s.entries), s.count, e.stub.Counts().V2Searches(), s.entries[:min(1, len(s.entries))])
	}
	s = readV2(t, e.get(rep, rRemote, "v2/Search()?searchTerm='contoso'&$top=50").Body)
	seen := map[string]bool{}
	for _, en := range s.entries {
		seen[en["Id"]] = true
	}
	if len(s.entries) != 50 || len(seen) != 50 || s.next != "" || e.stub.Counts().V2Searches() != 3 {
		t.Errorf("a page past the upstream's cap: %d entries, %d IDs, next %q, %d upstream searches", len(s.entries), len(seen), s.next, e.stub.Counts().V2Searches())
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

	// The upstream withdraws the held 1.0.0: once its pages are read again, the feed of five pages is every version the upstream
	// offers, and the held version is marked as no longer offered (R-REPO-079).
	if err := e.stub.Drop(nugetstub.ManyVersionsID, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`UPDATE remote_cache_entries c SET expires_at = now() - interval '1 second' FROM repositories r
		WHERE r.id = c.repo_id AND r.key = $1 AND c.path LIKE $2`, rRemote, id+"/.v2/%")
	if l := e.get(rep, rRemote, "v3/flatcontainer/"+id+"/index.json"); l.Status != 200 {
		t.Fatalf("version list after the withdrawal: %d %.300s", l.Status, l.Body)
	}
	gone := func(version string) int64 {
		return e.st.Number(`SELECT count(*) FROM version_upstream_gone g JOIN packages p ON p.id = g.package_id
			JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = $2 AND g.version = $3`, rRemote, id, version)
	}
	if gone("1.0.0") != 1 {
		t.Errorf("the withdrawn held version is not marked as no longer offered")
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

// TestR_NUGET_045_TheV2FeedOfARemoteOfAV3Upstream: a remote of the stub's v3 service index answers its v2 feed too (Q-NUGET-218): an
// ID's versions from the registration it reads as its v3 routes do, the package through the v2 address, and a v2 search from what the
// remote holds, never passed to the upstream's v3 search (Q-NUGET-232); a push through its v2 feed answers 405 as one through v3
// (R-NUGET-043). One replica, two packages of a few hundred bytes; a few seconds.
func TestR_NUGET_045_TheV2FeedOfARemoteOfAV3Upstream(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]

	d := readV2(t, e.get(rep, rRemote, "v2/FindPackagesById()?id='"+nugetstub.NewtonsoftID+"'&semVerLevel=2.0.0").Body)
	if got := entriesOf(d); strings.Join(got, ",") != nugetstub.NewtonsoftID+" 13.0.3,"+nugetstub.NewtonsoftID+" "+nugetstub.DeprecatedVersion {
		t.Fatalf("v2 FindPackagesById of a v3 upstream: %v", got)
	}
	pkg, _ := nugetstub.Default().Get(nugetstub.NewtonsoftID)
	want := sha512.Sum512(nugetstub.Nupkg(pkg, pkg.Versions[len(pkg.Versions)-1]))
	if a := e.get(rep, rRemote, "v2/package/"+nugetstub.NewtonsoftID+"/13.0.3"); a.Status != 200 || sha512.Sum512(a.Body) != want {
		t.Fatalf("the package through the v2 address: %d %.300s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the cached package in the v2 search", 10*time.Second, func() bool {
		s := readV2(t, e.get(rep, rRemote, "v2/Search()?searchTerm='newtonsoft'").Body)
		return strings.Join(entriesOf(s), ",") == nugetstub.NewtonsoftID+" 13.0.3"
	})
	if got := e.stub.Counts().Searches(); got != 0 {
		t.Errorf("%d v3 searches asked of the upstream, want 0", got)
	}
	body, ct := form(t, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	if a := e.st.Do(rep, "PUT", "/api/nuget/it/"+rRemote+"/v2/package", "", body, "Content-Type", ct, "X-NuGet-ApiKey", e.tokAdmin); a.Status != 405 {
		t.Errorf("a push through the remote's v2 feed: %d %.300s, want 405", a.Status, a.Body)
	}
}

// TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds: once a client's read stored the five pages of ManyVersionsID, the
// tab Upstream's lookup of the ID reads them from the store and asks the stub nothing; with a block rule on the package the search
// guard withholds the lookup, which answers the 200 versions the remote holds, marked guarded (Q-NUGET-255, H-4266 closed). One
// replica, the stub's five pages of 40 tiny entries; a few seconds.
func TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true})
	rep := e.start(1)[0]
	id := strings.ToLower(nugetstub.ManyVersionsID)
	pages := (nugetstub.ManyVersions + nugetstub.V2PageSize - 1) / nugetstub.V2PageSize
	if l := e.get(rep, rRemote, "v3/flatcontainer/"+id+"/index.json"); l.Status != 200 || e.stub.Counts().V2Feeds(id) != pages {
		t.Fatalf("version list: %d, %d feed requests, want %d", l.Status, e.stub.Counts().V2Feeds(id), pages)
	}
	lookup := func(want any) {
		t.Helper()
		a := e.st.Do(rep, "GET", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+rRemote+"/upstream/package?name="+id+"&limit=50",
			e.tokReader, nil)
		m := a.JSON(t)
		versions, _ := m["versions"].([]any)
		if a.Status != 200 || m["total"] != float64(nugetstub.ManyVersions) || len(versions) != 50 || m["note"] != want {
			t.Errorf("the lookup: %d, total %v, %d versions, note %v, want %v: %.300s", a.Status, m["total"], len(versions), m["note"], want, a.Body)
		}
		if got := e.stub.Counts().V2Feeds(id); got != pages {
			t.Errorf("%d feed requests after the lookup, want %d: the held pages are read from the store", got, pages)
		}
	}
	lookup(nil)
	e.st.MustPutDeliveryRule(rep, e.tokAdmin, rRemote, testenv.PackageRule(id, "block"))
	lookup("guarded")
}

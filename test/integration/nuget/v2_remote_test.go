//go:build integration

package nuget

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/nugetstub"
)

// TestR_NUGET_045_ARemoteOfAV2Upstream: a remote whose URL is the root of the stub's v2 feed serves the v3 routes from it. A
// package fetched before anything else costs the upstream the entry of its version and no page of the feed, and a question about
// that version then nothing (Q-NUGET-66240). The version list of ManyVersionsID holds its 200 versions, read from five pages of 40
// joined by skiptoken next links, each asked once; the registration is rendered from the same pages without another request, and so
// is the remote's own v2 FindPackagesById. A package comes from the address its entry names, whose 302 leads to the second host,
// and is stored once with the bytes the entry's SHA-512 names, served again through the v2 address; a package whose entry announces
// another SHA-512 is refused with 502 and nothing is stored (Q-NUGET-224). A v2 search is passed through to the upstream's
// Search(), one upstream request for a page the upstream answers whole and two for one past its cap of 40. A held version the
// upstream withdraws is marked as no longer offered once the five pages are read again (R-REPO-079). A version published after that read
// answers at once, and it and one nobody has cost the upstream one request each, however often they are asked (Q-NUGET-66240). One replica, about 500 entries
// and two packages of a few hundred bytes; a few seconds.
func TestR_NUGET_045_ARemoteOfAV2Upstream(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true})
	rep := e.start(1)[0]
	id := strings.ToLower(nugetstub.ManyVersionsID)

	if a := e.get(rep, rRemote, nupkgPath(id, "1.150.0")); a.Status != 200 {
		t.Fatalf("a package before the feed is read: %d %.300s", a.Status, a.Body)
	}
	one := e.get(rep, rRemote, "v2/Packages(Id='"+nugetstub.ManyVersionsID+"',Version='1.150.0')")
	if one.Status != 200 || !strings.Contains(string(one.Body), "<d:Version>1.150.0</d:Version>") {
		t.Errorf("the entry of one version: %d %.300s", one.Status, one.Body)
	}
	if c := e.stub.Counts(); c.V2Entries(id) != 1 || c.V2Feeds(id) != 0 || c.V2Packages(id) != 1 || e.itemCount(rRemote, id+"/1.150.0/") != 1 {
		t.Errorf("one package cost the upstream more than its entry and its bytes: %s", c.Summary())
	}
	e.stub.Reset()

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
	if c := e.stub.Counts(); c.V2Entries(newtonsoft) != 1 || c.V2Feeds(newtonsoft) != 0 {
		t.Errorf("the refused package's digest was not read from its entry alone: %s", c.Summary())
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

	// The feed is held within its period: a version it does not name is asked of the upstream once, the entry or its 404 kept.
	if err := e.stub.Publish(nugetstub.ManyVersionsID, "1.200.0", nil); err != nil {
		t.Fatal(err)
	}
	e.stub.Reset()
	for version, want := range map[string]int{"1.200.0": 200, "9.9.9": 404} {
		for range 3 {
			if a := e.get(rep, rRemote, "v2/Packages(Id='"+nugetstub.ManyVersionsID+"',Version='"+version+"')"); a.Status != want {
				t.Errorf("%s, which the held feed does not name: %d %.300s, want %d", version, a.Status, a.Body, want)
			}
		}
	}
	if c := e.stub.Counts(); c.V2Entries(id) != 2 || c.V2Feeds(id) != 0 {
		t.Errorf("two versions the held feed does not name cost the upstream more than an entry each: %s", c.Summary())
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
// guard withholds the lookup, which answers the 200 versions the remote holds, marked guarded (Q-NUGET-255). Once the store lacks the
// third page, the withheld lookup answers the 80 versions of the two before it, marked guardedPart, and still asks nothing
// (Q-NUGET-42900). One replica, the stub's five pages of 40 tiny entries; a few seconds.
func TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true})
	rep := e.start(1)[0]
	id := strings.ToLower(nugetstub.ManyVersionsID)
	pages := (nugetstub.ManyVersions + nugetstub.V2PageSize - 1) / nugetstub.V2PageSize
	if l := e.get(rep, rRemote, "v3/flatcontainer/"+id+"/index.json"); l.Status != 200 || e.stub.Counts().V2Feeds(id) != pages {
		t.Fatalf("version list: %d, %d feed requests, want %d", l.Status, e.stub.Counts().V2Feeds(id), pages)
	}
	// Every lookup has its own limit, so that the catalogue's cache answers none of them.
	lookup := func(limit, total int, want any) {
		t.Helper()
		a := e.st.Do(rep, "GET", fmt.Sprintf("/api/v1/projects/%s/repositories/%s/upstream/package?name=%s&limit=%d",
			testenv.DefaultProject, rRemote, id, limit), e.tokReader, nil)
		m := a.JSON(t)
		versions, _ := m["versions"].([]any)
		if a.Status != 200 || m["total"] != float64(total) || len(versions) != limit || m["note"] != want {
			t.Errorf("the lookup: %d, total %v, %d versions, note %v, want %v: %.300s", a.Status, m["total"], len(versions), m["note"], want, a.Body)
		}
		if got := e.stub.Counts().V2Feeds(id); got != pages {
			t.Errorf("%d feed requests after the lookup, want %d: the held pages are read from the store", got, pages)
		}
	}
	lookup(50, nugetstub.ManyVersions, nil)
	e.st.MustPutDeliveryRule(rep, e.tokAdmin, rRemote, testenv.PackageRule(id, "block"))
	lookup(49, nugetstub.ManyVersions, "guarded")
	e.st.Exec(`DELETE FROM remote_cache_entries c USING repositories r WHERE r.id = c.repo_id AND r.key = $1 AND c.path = $2`,
		rRemote, id+"/.v2/2.xml")
	lookup(48, 2*nugetstub.V2PageSize, "guardedPart")
}

// TestR_NUGET_045_AV2RemoteIsSeenAsHoldingWhatItHolds: what a remote of the stub's v2 feed cached is seen as a v3 remote's is. Its fill
// queues no nuget-remote-describe, whose registration a v2 upstream does not have (R-NUGET-036); the .nuspec of the cached version is the
// one inside its .nupkg, and a version not cached is a 404 that fetches nothing (Q-NUGET-256); a person's screen of the version renews the
// feed's five stored pages past their period in the background and shows the mark of the version the upstream withdrew (Q-NUGET-257,
// R-REPO-079). Two replicas, the stub's five pages of 40 tiny entries and one package of a few hundred bytes; a few seconds.
func TestR_NUGET_045_AV2RemoteIsSeenAsHoldingWhatItHolds(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true, SignIn: true})
	viewer := e.st.User("viewer")
	e.st.Policy("nuget-viewers", []string{"read"}, []string{rRemote}, viewer)
	browser := e.st.BrowserSession(testenv.Person{ID: viewer.ID}).Headers()
	rep := e.start(1)[0]
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-renew", Role: "api"})
	id := strings.ToLower(nugetstub.ManyVersionsID)
	pages := (nugetstub.ManyVersions + nugetstub.V2PageSize - 1) / nugetstub.V2PageSize

	if l := e.get(rep, rRemote, "v3/flatcontainer/"+id+"/index.json"); l.Status != 200 || e.stub.Counts().V2Feeds(id) != pages {
		t.Fatalf("version list: %d, %d feed requests, want %d", l.Status, e.stub.Counts().V2Feeds(id), pages)
	}
	pkg, _ := nugetstub.Default().Get(nugetstub.ManyVersionsID)
	nupkgBytes := nugetstub.Nupkg(pkg, pkg.Versions[0])
	if a := e.get(rep, rRemote, nupkgPath(id, "1.0.0")); a.Status != 200 || !bytes.Equal(a.Body, nupkgBytes) {
		t.Fatalf("package: %d %.300s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-remote-describe'`); n != 0 {
		t.Errorf("%d jobs nuget-remote-describe after a fill from a v2 upstream, want none", n)
	}

	t.Run("the .nuspec of the cached version is the package's, of a version not cached a 404", func(t *testing.T) {
		e := e.at(t)
		spec := "v3/flatcontainer/" + id + "/1.0.0/" + id + ".nuspec"
		a := e.get(rep, rRemote, spec)
		if want := nuspecOf(t, nupkgBytes); a.Status != 200 || !bytes.Equal(a.Body, want) || a.Header.Get("Content-Type") != "application/xml" {
			t.Fatalf("the .nuspec of the cached version: %d %q %.300s", a.Status, a.Header.Get("Content-Type"), a.Body)
		}
		if h := e.st.Do(rep, "HEAD", "/api/nuget/it/"+rRemote+"/"+spec, e.tokReader, nil); h.Status != 200 || len(h.Body) != 0 {
			t.Errorf("HEAD of the .nuspec: %d, %d bytes", h.Status, len(h.Body))
		}
		if c := e.get(rep, rRemote, spec, "If-None-Match", a.Header.Get("ETag")); c.Status != 304 {
			t.Errorf("the .nuspec with its validator: %d, want 304", c.Status)
		}
		before := e.stub.Counts().V2Packages(id)
		if m := e.get(rep, rRemote, "v3/flatcontainer/"+id+"/1.1.0/"+id+".nuspec"); m.Status != 404 {
			t.Errorf("the .nuspec of a version not cached: %d %.300s, want 404", m.Status, m.Body)
		}
		if got := e.stub.Counts().V2Packages(id); got != before {
			t.Errorf("the .nuspec of a version not cached fetched %d packages", got-before)
		}
	})

	t.Run("a screen renews the feed's stored pages and shows the version the upstream withdrew", func(t *testing.T) {
		e := e.at(t)
		var pkgID string
		testenv.WaitFor(t, "the package in the packages API", 10*time.Second, func() bool {
			a := e.st.Do(api, "GET", "/api/v1/packages/lookup?format=nuget&name="+id, e.tokReader, nil)
			pkgID, _ = a.JSON(t)["id"].(string)
			return a.Status == 200 && pkgID != ""
		})
		version := func() (refreshing, gone bool) {
			a := e.st.Do(api, "GET", "/api/v1/packages/"+pkgID+"/versions/1.0.0", "", nil, browser...)
			var d struct {
				Refreshing   bool            `json:"refreshing"`
				UpstreamGone json.RawMessage `json:"upstreamGone"`
			}
			if a.Status != 200 || json.Unmarshal(a.Body, &d) != nil {
				t.Fatalf("the version: %d %.300s", a.Status, a.Body)
			}
			return d.Refreshing, len(d.UpstreamGone) > 0 && string(d.UpstreamGone) != "null"
		}
		if refreshing, gone := version(); refreshing || gone {
			t.Fatalf("a version whose pages are within their period: refreshing %v, gone %v, want neither", refreshing, gone)
		}
		if err := e.stub.Drop(nugetstub.ManyVersionsID, "1.0.0"); err != nil {
			t.Fatal(err)
		}
		e.st.Exec(`UPDATE remote_cache_entries c SET expires_at = now() - interval '1 second' FROM repositories r
			WHERE r.id = c.repo_id AND r.key = $1 AND c.path LIKE $2`, rRemote, id+"/.v2/%")
		e.stub.Reset()
		if refreshing, gone := version(); !refreshing || gone {
			t.Fatalf("the first read of a version whose pages are past their period: refreshing %v, gone %v, want refreshing", refreshing, gone)
		}
		testenv.WaitFor(t, "the mark the renewal brought, read in place", 10*time.Second, func() bool {
			_, gone := version()
			return gone
		})
		if got := e.stub.Counts().V2Feeds(id); got != pages {
			t.Errorf("%d feed requests of the renewal, want %d (one per stored page): %s", got, pages, e.stub.Counts().Summary())
		}
	})
}

// nuspecOf is the .nuspec at the root of a package.
func nuspecOf(t *testing.T, nupkg []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(nupkg), int64(len(nupkg)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if !strings.Contains(f.Name, "/") && strings.HasSuffix(strings.ToLower(f.Name), ".nuspec") {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatal("the package holds no .nuspec")
	return nil
}

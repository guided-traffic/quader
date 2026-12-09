//go:build integration

package nuget

import (
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/test/nugetstub"
)

const (
	newtonsoft = "newtonsoft.json"
	abstract   = "contoso.core.abstractions"
)

func TestR_NUGET_015_RegistrationsAreRenderedOnTheServingRepository(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]
	base := feed(rRemote)

	for _, hive := range []string{"registration", "registration-gz", "registration-semver2"} {
		a := e.get(rep, rRemote, "v3/"+hive+"/Newtonsoft.Json/index.json", "Accept-Encoding", "gzip")
		if a.Status != 200 {
			t.Fatalf("%s: %d %s", hive, a.Status, a.Body)
		}
		wantGzip := hive != "registration"
		if got := a.Header.Get("Content-Encoding") == "gzip"; got != wantGzip {
			t.Errorf("%s: gzip = %v, want %v", hive, got, wantGzip)
		}
		d := registrationOf(t, a)
		leaves := 0
		for _, p := range d.Items {
			if !strings.HasPrefix(p.ID, base+hive+"/newtonsoft.json/index.json#page/") {
				t.Errorf("%s: page @id %q", hive, p.ID)
			}
			for _, l := range p.Items {
				leaves++
				if !strings.HasPrefix(l.ID, base+hive+"/newtonsoft.json/") || !strings.HasPrefix(l.PackageContent, base+"flatcontainer/newtonsoft.json/") {
					t.Errorf("%s: leaf %q packageContent %q", hive, l.ID, l.PackageContent)
				}
				if l.CatalogEntry.ID != "Newtonsoft.Json" {
					t.Errorf("%s: id %q", hive, l.CatalogEntry.ID)
				}
			}
		}
		if leaves != 2 {
			t.Errorf("%s: %d leaves, want 2", hive, leaves)
		}
	}

	// Every address of the document except the web links of people (projectUrl, licenseUrl,
	// iconUrl, advisoryUrl) is a quader address; the upstream's deprecation and advisory of 13.0.1
	// come without its @id and @type (Q-NUGET-85).
	a := e.get(rep, rRemote, "v3/registration-semver2/newtonsoft.json/index.json")
	if !strings.Contains(string(a.Body), `"deprecation":{"alternatePackage":{"id":"Newtonsoft.Json","range":"[13.0.3, )"},"message":"Use 13.0.3 or later.","reasons":["Legacy","CriticalBugs"]}`) ||
		!strings.Contains(string(a.Body), `"vulnerabilities":[{"advisoryUrl":"`+nugetstub.Advisory+`","severity":"2"}]`) {
		t.Errorf("the deprecation and the advisory of 13.0.1 are not passed through as the client reads them: %s", a.Body)
	}
	var any_ any
	if err := json.Unmarshal(a.Body, &any_); err != nil {
		t.Fatal(err)
	}
	var walk func(key string, v any)
	walk = func(key string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				walk(k, e)
			}
		case []any:
			for _, e := range x {
				walk(key, e)
			}
		case string:
			if (strings.HasPrefix(x, "http://") || strings.HasPrefix(x, "https://")) && key != "projectUrl" && key != "licenseUrl" && key != "iconUrl" && key != "advisoryUrl" {
				if !strings.HasPrefix(x, base) {
					t.Errorf("%s = %q is not below %s", key, x, base)
				}
			}
		}
	}
	walk("", any_)
	if strings.Contains(string(a.Body), e.srv.Listener.Addr().String()) {
		t.Error("the upstream's address is in a document")
	}

	// A leaf and the version list of the same ID.
	leaf := e.get(rep, rRemote, "v3/registration-semver2/newtonsoft.json/13.0.3.json")
	if leaf.Status != 200 || !strings.Contains(string(leaf.Body), `"listed":true`) {
		t.Errorf("leaf: %d %s", leaf.Status, leaf.Body)
	}
	if got := e.stub.Counts().Registrations(newtonsoft); got != 1 {
		t.Errorf("%d registration requests for seven documents of one ID, want 1", got)
	}
}

func TestR_NUGET_015_AnIDWithManyVersionsIsRePagedAndCollapsed(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]
	id := strings.ToLower(nugetstub.ManyVersionsID)

	// The upstream does not inline 200 versions: the index lists four pages to fetch.
	a := e.get(rep, rRemote, "v3/registration-semver2/"+id+"/index.json")
	if a.Status != 200 {
		t.Fatalf("%d %.300s", a.Status, a.Body)
	}
	d := registrationOf(t, a)
	if d.Count != 4 || len(d.Items) != 4 {
		t.Fatalf("%d pages, want 4 (200 versions in pages of 64)", d.Count)
	}
	total := 0
	for _, p := range d.Items {
		if len(p.Items) != 0 {
			t.Errorf("page %s..%s is inlined: quader's paging does not inline 200 versions", p.Lower, p.Upper)
		}
		path := strings.TrimPrefix(p.ID, feedBase+"/api/nuget/it/"+rRemote+"/")
		pg := e.get(rep, rRemote, path)
		if pg.Status != 200 {
			t.Fatalf("page %s: %d %s", p.ID, pg.Status, pg.Body)
		}
		pd := struct {
			Count int `json:"count"`
			Items []struct {
				PackageContent string `json:"packageContent"`
			} `json:"items"`
		}{}
		if err := json.Unmarshal(pg.Body, &pd); err != nil {
			t.Fatal(err)
		}
		if pd.Count != p.Count || len(pd.Items) != p.Count {
			t.Errorf("page %s: count %d, %d leaves, index says %d", p.ID, pd.Count, len(pd.Items), p.Count)
		}
		total += len(pd.Items)
	}
	if total != nugetstub.ManyVersions {
		t.Errorf("%d leaves over the pages, want %d", total, nugetstub.ManyVersions)
	}
	// The index and the four pages of the upstream, each once, however many documents were served.
	if got := e.stub.Counts().Registrations(id); got != 5 {
		t.Errorf("%d registration requests of the upstream, want 5 (index and four pages)", got)
	}
	for _, hive := range []string{"registration", "registration-gz"} {
		if b := e.get(rep, rRemote, "v3/"+hive+"/"+id+"/index.json"); b.Status != 200 {
			t.Errorf("%s: %d", hive, b.Status)
		}
	}
	if got := e.stub.Counts().Registrations(id); got != 5 {
		t.Errorf("%d registration requests after the other hives, want 5", got)
	}
	// A leaf of the last page is found, one the upstream does not have is not.
	if l := e.get(rep, rRemote, "v3/registration-semver2/"+id+"/1.199.0.json"); l.Status != 200 {
		t.Errorf("leaf 1.199.0: %d", l.Status)
	}
	if l := e.get(rep, rRemote, "v3/registration-semver2/"+id+"/9.0.0.json"); l.Status != 404 {
		t.Errorf("leaf 9.0.0: %d", l.Status)
	}
}

func TestR_NUGET_015_APackageIsCachedWithItsRowsAndServedWhenTheUpstreamIsDown(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]
	corpus := nugetstub.Default()
	pkg, _ := corpus.Get(nugetstub.NewtonsoftID)
	want := nugetstub.Nupkg(pkg, pkg.Versions[1])
	sum := sha512.Sum512(want)

	a := e.get(rep, rRemote, nupkgPath("Newtonsoft.Json", "13.0.3"))
	if a.Status != 200 {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	if got := sha512.Sum512(a.Body); got != sum {
		t.Errorf("the SHA-512 of the package served differs from the upstream's")
	}
	if ct := a.Header.Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if got := e.stub.Counts().Nupkg(newtonsoft, "13.0.3"); got != 1 {
		t.Errorf("%d package requests, want 1", got)
	}
	// The item and the rows of origin cache exist, with the declared casing.
	if got := e.itemCount(rRemote, newtonsoft+"/13.0.3/"); got != 1 {
		t.Errorf("%d items of the version, want 1", got)
	}
	if got := e.cacheRows(rRemote, newtonsoft); got != 1 {
		t.Errorf("%d NuGet rows of origin cache, want 1", got)
	}
	if got := e.st.Text(`SELECT p.display_name FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = $2`, rRemote, newtonsoft); got != "Newtonsoft.Json" {
		t.Errorf("display name = %q", got)
	}
	// The version list is cached too.
	if l := e.get(rep, rRemote, "v3/flatcontainer/newtonsoft.json/index.json"); l.Status != 200 {
		t.Fatalf("%d", l.Status)
	}

	// The upstream goes down: the package, the list and the registration are served from the cache.
	if err := e.stub.SetMode(nugetstub.Mode{Down: nugetstub.DownUnavailable}); err != nil {
		t.Fatal(err)
	}
	before := e.stub.Counts().Total()
	b := e.get(rep, rRemote, nupkgPath("Newtonsoft.Json", "13.0.3"))
	if b.Status != 200 || sha512.Sum512(b.Body) != sum {
		t.Errorf("package with the upstream down: %d", b.Status)
	}
	if l := e.get(rep, rRemote, "v3/flatcontainer/newtonsoft.json/index.json"); l.Status != 200 {
		t.Errorf("list with the upstream down: %d", l.Status)
	}
	if got := e.stub.Counts().Total(); got != before {
		t.Errorf("%d requests reached the upstream for cached content", got-before)
	}
	// The cache view serves the package too, and never asks.
	cv := e.get(rep, rRemote+"~cache", nupkgPath("Newtonsoft.Json", "13.0.3"))
	if cv.Status != 200 {
		t.Errorf("cache view: %d", cv.Status)
	}
	if cv := e.get(rep, rRemote+"~cache", nupkgPath("Newtonsoft.Json", "13.0.1")); cv.Status != 404 {
		t.Errorf("cache view of an uncached package: %d, want 404", cv.Status)
	}
	if err := e.stub.SetMode(nugetstub.Mode{}); err != nil {
		t.Fatal(err)
	}

	// A cached package is found by the cache-only search of the repository.
	s := e.get(rep, rRemote, "v3/search?q=newtonsoft")
	if s.Status != 200 || !strings.Contains(string(s.Body), `"totalHits":1`) {
		t.Errorf("search: %d %.300s", s.Status, s.Body)
	}
}

// TestR_NUGET_015_ABlockingRuleKeepsAnIDAwayFromTheUpstreamAndLeavesTheServiceIndex: a section rule that blocks Contoso.Core.* (what
// an exclude pattern of the remote said, R-CUR-002) refuses the ID's documents and packages with the 403 of R-CUR-004 before any upstream
// request, while the service index, which names no package, and another ID are served (R-NUGET-015, R-CUR-003).
func TestR_NUGET_015_ABlockingRuleKeepsAnIDAwayFromTheUpstreamAndLeavesTheServiceIndex(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]
	before := e.stub.Counts().Total()
	for _, p := range []string{
		"v3/flatcontainer/contoso.core.abstractions/index.json", "v3/registration-semver2/contoso.core.abstractions/index.json",
		nupkgPath("Contoso.Core.Abstractions", "1.0.0"),
	} {
		a := e.get(rep, rExclude, p)
		if a.Status != 403 || !strings.Contains(string(a.Body), "not_allowed_in_repository") || a.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q %s, want the rule's 403", p, a.Status, a.Header.Get("Cache-Control"), a.Body)
		}
	}
	if got := e.stub.Counts().Total(); got != before {
		t.Errorf("%d requests reached the upstream for a blocked ID", got-before)
	}
	if a := e.get(rep, rExclude, "v3/flatcontainer/newtonsoft.json/index.json"); a.Status != 200 {
		t.Errorf("an ID outside the rule: %d %s", a.Status, a.Body)
	}
}

func TestR_NUGET_014_AnUpstreamWithoutPackageContentAnswers502OnTheFirstFetch(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]
	if err := e.stub.SetMode(nugetstub.Mode{OmitResources: []string{"PackageBaseAddress"}}); err != nil {
		t.Fatal(err)
	}
	a := e.get(rep, rRemote, "v3/flatcontainer/newtonsoft.json/index.json")
	if a.Status != 502 || code(t, a) != "upstream_error" || !strings.Contains(string(a.Body), "PackageBaseAddress/3.0.0") {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	// Nothing was stored: the repaired index is used at once.
	if err := e.stub.SetMode(nugetstub.Mode{}); err != nil {
		t.Fatal(err)
	}
	if b := e.get(rep, rRemote, "v3/flatcontainer/newtonsoft.json/index.json"); b.Status != 200 {
		t.Errorf("after the repair: %d %s", b.Status, b.Body)
	}
}

// gzipHives answers the documents of the gzip registration hive gzip-coded whatever the request
// asked for, as an upstream does whose blobs carry the coding themselves.
func gzipHives(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v3/registration-gz/") {
			next.ServeHTTP(w, r)
			return
		}
		rec := &recorder{header: http.Header{}, status: 200}
		next.ServeHTTP(rec, r)
		for k, v := range rec.header {
			w.Header()[k] = v
		}
		body := rec.body.Bytes()
		if rec.status == 200 {
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			_, _ = zw.Write(body)
			_ = zw.Close()
			body = buf.Bytes()
			w.Header().Set("Content-Encoding", "gzip")
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.WriteHeader(rec.status)
		_, _ = w.Write(body)
	})
}

// recorder holds the answer of a handler.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(code int)        { r.status = code }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

func TestR_NUGET_015_AGzipHiveIsAnsweredToEveryClientInTheCodingItAccepts(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{Wrap: gzipHives})
	rep := e.start(1)[0]
	id := strings.ToLower(nugetstub.ManyVersionsID)

	plain := e.get(rep, rRemote, "v3/registration-semver2/newtonsoft.json/index.json", "Accept-Encoding", "identity")
	if plain.Status != 200 || plain.Header.Get("Content-Encoding") != "" {
		t.Fatalf("identity: %d %q", plain.Status, plain.Header.Get("Content-Encoding"))
	}
	if d := registrationOf(t, plain); len(d.Items) != 1 || len(d.Items[0].Items) != 2 {
		t.Errorf("the document of a stored gzip hive: %+v", d)
	}
	zipped := e.get(rep, rRemote, "v3/registration-semver2/newtonsoft.json/index.json", "Accept-Encoding", "gzip")
	if zipped.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip: %d %q", zipped.Status, zipped.Header.Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(bytes.NewReader(zipped.Body))
	if err != nil {
		t.Fatal(err)
	}
	inflated, _ := io.ReadAll(zr)
	if !bytes.Equal(inflated, plain.Body) {
		t.Error("the gzip and the identity variant differ in content")
	}
	if zipped.Header.Get("ETag") != plain.Header.Get("ETag") {
		t.Errorf("ETags differ: %s %s", zipped.Header.Get("ETag"), plain.Header.Get("ETag"))
	}
	// The pages of a large ID are stored gzip-coded too, and the plain hive serves identity.
	d := registrationOf(t, e.get(rep, rRemote, "v3/registration/"+id+"/index.json"))
	if len(d.Items) != 4 {
		t.Fatalf("%d pages", len(d.Items))
	}
	path := strings.TrimPrefix(d.Items[1].ID, feedBase+"/api/nuget/it/"+rRemote+"/")
	pg := e.get(rep, rRemote, path)
	if pg.Status != 200 || pg.Header.Get("Content-Encoding") != "" || !json.Valid(pg.Body) {
		t.Errorf("page: %d %q valid=%v", pg.Status, pg.Header.Get("Content-Encoding"), json.Valid(pg.Body))
	}
}

// TestR_NUGET_003_ANonASCIIIDOnARemoteIsServedAndCached: a legacy ID outside ASCII is served and cached under the path a
// client builds, which lowercases every character (.NET ToLowerInvariant); quader lowercases nothing of it but its ASCII
// letters. The same ID with its capital letter left in the path comes from no client and is the 404 of a missing
// resource (id.ClientForm, R-NUGET-003).
func TestR_NUGET_003_ANonASCIIIDOnARemoteIsServedAndCached(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{})
	rep := e.start(1)[0]
	const declared = "Ünïcode.Pkg"
	if err := e.stub.Publish(declared, "1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	if l := e.get(rep, rRemote, "v3/flatcontainer/"+url.PathEscape("Ünïcode.pkg")+"/index.json"); l.Status != 404 {
		t.Errorf("a path with the capital Ü no client sends: %d %s, want 404", l.Status, l.Body)
	}
	escaped := url.PathEscape("ünïcode.pkg") // the client's lowercase form; quader lowercases only ASCII letters itself
	l := e.get(rep, rRemote, "v3/flatcontainer/"+escaped+"/index.json")
	if l.Status != 200 || strings.Join(versionsOf(t, l), ",") != "1.0.0" {
		t.Fatalf("version list: %d %s", l.Status, l.Body)
	}
	r := e.get(rep, rRemote, "v3/registration-semver2/"+escaped+"/index.json")
	if r.Status != 200 || !strings.Contains(string(r.Body), `"id":"`+declared+`"`) {
		t.Fatalf("registration: %d %s", r.Status, r.Body)
	}
	if !strings.Contains(string(r.Body), feed(rRemote)+"flatcontainer/"+escaped+"/1.0.0/"+escaped+".1.0.0.nupkg") {
		t.Errorf("the package address is not the escaped one: %s", r.Body)
	}
	n := e.get(rep, rRemote, "v3/flatcontainer/"+escaped+"/1.0.0/"+escaped+".1.0.0.nupkg")
	if n.Status != 200 {
		t.Fatalf("package: %d %s", n.Status, n.Body)
	}
	if got := e.cacheRows(rRemote, "ünïcode.pkg"); got != 1 {
		t.Errorf("%d rows for the ID, want 1", got)
	}
	if got := e.st.Text(`SELECT p.display_name FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = $2`, rRemote, "ünïcode.pkg"); got != declared {
		t.Errorf("display name = %q", got)
	}
}

// TestR_NUGET_031_FiftyConcurrentRestoresOverThreeReplicasCauseBoundedUpstreamRequests: fifty concurrent restores over three
// replicas with Valkey stopped, so that each replica fetches under its own single flight and up to three fills of one package commit
// NuGet's rows of origin cache at once: every restore succeeds, each resource reaches the upstream at most once per replica, and one
// row is left. That the flight is one across the replicas while Valkey runs is the engine's, tested once in the area proxy
// (TestCollapse, TestDiscoveryDocument for the service index).
func TestR_NUGET_031_FiftyConcurrentRestoresOverThreeReplicasCauseBoundedUpstreamRequests(t *testing.T) {
	const limit = 3 // one fetch per replica
	e := newRemoteEnv(t, remoteOptions{})
	reps := e.start(3)
	// A slow upstream makes the requests overlap, as a cold cache does.
	if err := e.stub.SetMode(nugetstub.Mode{DelayMS: map[string]int{nugetstub.ClassNupkg: 600, nugetstub.ClassFlat: 300, nugetstub.ClassRegistration: 300}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	failures := make(chan string, 150)
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, p := range []string{
				"v3/flatcontainer/contoso.core.abstractions/index.json",
				"v3/registration-semver2/contoso.core.abstractions/index.json",
				nupkgPath("Contoso.Core.Abstractions", "1.0.0"),
			} {
				if a := e.get(reps[i%3], rRemote, p); a.Status != 200 {
					failures <- fmt.Sprintf("%s: %d %s", p, a.Status, a.Body)
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for f := range failures {
		t.Error(f)
	}
	c := e.stub.Counts()
	if got := c.Nupkg(abstract, "1.0.0"); got < 1 || got > limit {
		t.Errorf("%d package requests for 50 restores, want at most %d", got, limit)
	}
	if got := c.VersionLists(abstract); got < 1 || got > limit {
		t.Errorf("%d version list requests, want at most %d", got, limit)
	}
	if got := c.Registrations(abstract); got < 1 || got > limit {
		t.Errorf("%d registration requests, want at most %d", got, limit)
	}
	if got := c.Requests("GET", "/v3/index.json"); got < 1 || got > limit {
		t.Errorf("%d service index requests, want at most %d", got, limit)
	}
	if got := e.cacheRows(rRemote, abstract); got != 1 {
		t.Errorf("%d rows, want one however many requests", got)
	}
}

// answerPackages changes what the upstream answers for the packages of one ID: garbage serves
// bytes that are no package, other serves the package of another version.
func answerPackages(garbage, otherVersion bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			const prefix = "/v3-flatcontainer/contoso.core.abstractions/"
			if !strings.HasPrefix(r.URL.Path, prefix) || !strings.HasSuffix(r.URL.Path, ".nupkg") {
				next.ServeHTTP(w, r)
				return
			}
			switch {
			case garbage:
				_, _ = w.Write([]byte("this is not a package"))
			case otherVersion:
				r2 := r.Clone(r.Context())
				r2.URL.Path = prefix + "1.0.0/contoso.core.abstractions.1.0.0.nupkg"
				r2.URL.RawPath = ""
				next.ServeHTTP(w, r2)
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}

func TestR_NUGET_015_APackageThatIsNoPackageIsServedAsItCameCountedAndGetsNoRows(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{Wrap: answerPackages(true, false)})
	rep := e.start(1)[0]
	a := e.get(rep, rRemote, nupkgPath("Contoso.Core.Abstractions", "1.0.0"))
	if a.Status != 200 || string(a.Body) != "this is not a package" {
		t.Fatalf("%d %.100s", a.Status, a.Body)
	}
	if got := e.itemCount(rRemote, abstract+"/1.0.0/"); got != 1 {
		t.Errorf("%d items, want the bytes stored as they came", got)
	}
	if got := e.cacheRows(rRemote, abstract); got != 0 {
		t.Errorf("%d NuGet rows for bytes that are no package", got)
	}
	if got := sumSeries(rep.Metrics(t), "quader_nuget_remote_unparseable_packages_total{"); got != 1 {
		t.Errorf("quader_nuget_remote_unparseable_packages_total = %v, want 1", got)
	}
	// A second request is served from the cache.
	if b := e.get(rep, rRemote, nupkgPath("Contoso.Core.Abstractions", "1.0.0")); b.Status != 200 || string(b.Body) != "this is not a package" {
		t.Errorf("second request: %d %.100s", b.Status, b.Body)
	}
}

var _ = http.StatusOK

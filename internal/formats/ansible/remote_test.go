package ansible

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
)

func TestR_ANS_016_TheApiRootIsParsedIntoRelativePrefixes(t *testing.T) {
	d, err := parseDiscovery([]byte(`{"available_versions":{"v3":"v3/","v1":"v1"}}`))
	if err != nil || d.v3 != "v3/" || d.v1 != "v1/" {
		t.Fatalf("%+v, %v", d, err)
	}
	d, err = parseDiscovery([]byte(`{"available_versions":{"v3":"api/v3/"}}`))
	if err != nil || d.v3 != "api/v3/" || d.v1 != "" {
		t.Fatalf("a hub without v1: %+v, %v", d, err)
	}
	for _, bad := range []string{
		`{"available_versions":{"v3":"https://evil.example/v3/"}}`, `{"available_versions":{"v3":"/v3/"}}`, `{"available_versions":{"v3":"../v3/"}}`,
		`{"available_versions":{"v3":"a/./b/"}}`, `{"available_versions":{"v3":"v3/?x"}}`, `{"available_versions":{"v1":"v1/"}}`,
		`{"available_versions":{"v3":"v3/","v1":"//evil/"}}`, `{}`, `[]`, ``,
	} {
		if _, err := parseDiscovery([]byte(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		} else if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed {
			t.Errorf("%s: error %v is no upstream failure", bad, err)
		}
	}
	// The hint of the public Galaxy's API root.
	_, err = parseDiscovery([]byte(`{"x":1}`))
	if err == nil || !strings.Contains(err.Error(), "/api/") {
		t.Errorf("the refusal of a document that is no API root names no hint: %v", err)
	}
}

func upstreamRoot(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestR_ANS_016_UpstreamRequestsAreBuiltFromTheApiRootAndThePrefixes(t *testing.T) {
	a := remoteAdapter{f: New()}
	rc := formats.RemoteContext{Upstream: upstreamRoot(t, "https://user:pw@galaxy.example/api"), Discovery: &discovery{v3: "v3/", v1: "v1/"}}
	for _, tc := range []struct {
		path, variant, want string
	}{
		{"collections/acme/tools/collection.json", "doc", "https://galaxy.example/api/v3/collections/acme/tools/"},
		{"collections/acme/tools/versions.json", "offset=200", "https://galaxy.example/api/v3/collections/acme/tools/versions/?limit=100&offset=200"},
		{"collections/acme/tools/1.0.0-rc.1+b.2.json", "doc", "https://galaxy.example/api/v3/collections/acme/tools/versions/1.0.0-rc.1+b.2/"},
		{"collections/acme/tools/acme-tools-1.0.0.tar.gz", "", "https://galaxy.example/api/v3/artifacts/collections/acme-tools-1.0.0.tar.gz"},
		{"roles/lookup.json", "owner=geerlingguy&name=pip", "https://galaxy.example/api/v1/roles/?owner__username=geerlingguy&name=pip"},
		{"roles/16/versions.json", "page=2", "https://galaxy.example/api/v1/roles/16/versions/?page_size=50&page=2"},
		{"roles/16/role.json", "doc", "https://galaxy.example/api/v1/roles/16/"},
	} {
		req, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: tc.path}, tc.variant)
		if err != nil {
			t.Errorf("%s: %v", tc.path, err)
			continue
		}
		if req.URL.String() != tc.want || req.Method != http.MethodGet || req.URL.User != nil {
			t.Errorf("%s: %s %s, want %s", tc.path, req.Method, req.URL, tc.want)
		}
	}
	// The API root itself is the repository's URL, without its credentials.
	req, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: rc.Upstream}, formats.Path{Path: RootDocument}, documentVariant)
	if err != nil || req.URL.String() != "https://galaxy.example/api" {
		t.Errorf("root: %v %v", req, err)
	}
	// Without a v1 API the role paths are a missing resource; a page variant the format did not store is refused.
	rc.Discovery = &discovery{v3: "v3/"}
	if _, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: "roles/16/versions.json"}, "page=1"); !isNotFound(err) {
		t.Errorf("a role of an upstream without v1: %v", err)
	}
	for _, variant := range []string{"", "offset=-1", "offset=51200", "offset=01", "page=1", "offset=1;x"} {
		if _, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: "collections/acme/tools/versions.json"}, variant); err == nil {
			t.Errorf("the variant %q of a version list was accepted", variant)
		}
	}
	if _, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: rc.Upstream}, formats.Path{Path: "collections/acme/tools/collection.json"}, "doc"); err == nil {
		t.Error("an upstream request was built before the API root was resolved")
	}
	for _, bad := range []string{"collections/acme/tools/other.json", "collections/Acme/tools/collection.json", "collections/acme/tools/acme-other-1.0.0.tar.gz", "roles/x/versions.json", "elsewhere"} {
		if _, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: bad}, "doc"); !isNotFound(err) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func isNotFound(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.NotFound
}

const goodSum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func versionDoc(ns, name, ver, download string) []byte {
	return []byte(`{"version":"` + ver + `","href":"/x/","created_at":"2026-10-01T10:00:00Z","updated_at":"2026-10-01T10:00:00Z","requires_ansible":">=2.14.0",` +
		`"artifact":{"filename":"` + ns + `-` + name + `-` + ver + `.tar.gz","sha256":"` + goodSum + `","size":99},"collection":{"id":"i","name":"` + name + `","href":"/c/"},` +
		`"download_url":"` + download + `","name":"` + name + `","namespace":{"name":"` + ns + `"},"signatures":[],"metadata":{"dependencies":{}}}`)
}

func TestR_ANS_017_AVersionDocumentIsCheckedBeforeItIsStored(t *testing.T) {
	a := remoteAdapter{f: New()}
	rc := formats.RemoteContext{Upstream: upstreamRoot(t, "https://galaxy.example/api/")}
	hosts := []string{"cdn.example"}
	tgt := target{kind: kindVersion, ns: "acme", name: "tools", version: "1.0.0"}

	maps, ann, err := a.checkVersion(rc, hosts, versionDoc("acme", "tools", "1.0.0", "https://galaxy.example/api/v3/artifacts/acme-tools-1.0.0.tar.gz"), tgt)
	if err != nil || len(maps) != 1 || maps[0].Path.Path != "collections/acme/tools/acme-tools-1.0.0.tar.gz" ||
		maps[0].Upstream != "https://galaxy.example/api/v3/artifacts/acme-tools-1.0.0.tar.gz" || ann.Name != "acme.tools" || ann.Version != "1.0.0" || ann.Size != 99 {
		t.Fatalf("%+v %+v %v", maps, ann, err)
	}
	// A path from the root is resolved against the upstream; an extra host is allowed.
	if maps, _, err = a.checkVersion(rc, hosts, versionDoc("acme", "tools", "1.0.0", "/files/acme-tools-1.0.0.tar.gz"), tgt); err != nil || maps[0].Upstream != "https://galaxy.example/files/acme-tools-1.0.0.tar.gz" {
		t.Errorf("relative download_url: %+v %v", maps, err)
	}
	if _, _, err = a.checkVersion(rc, hosts, versionDoc("acme", "tools", "1.0.0", "https://cdn.example/x.tar.gz"), tgt); err != nil {
		t.Errorf("an extra host: %v", err)
	}
	for name, doc := range map[string][]byte{
		"another collection": versionDoc("acme", "other", "1.0.0", "https://galaxy.example/x"),
		"another namespace":  versionDoc("evil", "tools", "1.0.0", "https://galaxy.example/x"),
		"another version":    versionDoc("acme", "tools", "1.0.1", "https://galaxy.example/x"),
		"a foreign host":     versionDoc("acme", "tools", "1.0.0", "https://evil.example/x"),
		"a scheme":           versionDoc("acme", "tools", "1.0.0", "ftp://galaxy.example/x"),
		"user information":   versionDoc("acme", "tools", "1.0.0", "https://u:p@evil.example/x"),
		"a relative path":    versionDoc("acme", "tools", "1.0.0", "x/y"),
		"no object":          []byte(`[]`),
		"a short digest":     []byte(strings.Replace(string(versionDoc("acme", "tools", "1.0.0", "https://galaxy.example/x")), goodSum, "abc", 1)),
	} {
		if _, _, err := a.checkVersion(rc, hosts, doc, tgt); err == nil {
			t.Errorf("%s was accepted", name)
		} else if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed {
			t.Errorf("%s: %v is no upstream failure", name, err)
		}
	}
}

// TestR_ANS_017_AnArchiveAddressIsTheUpstreamsOriginOrAnExtraHost: a version document's archive address is taken on the upstream's
// origin, its scheme (or https under http), host and effective port, or on an extra host at any port, never http under https; any other
// address refuses the document whole, as the engine's client would refuse its fetch (Q-ANS-164). Microseconds, no data.
func TestR_ANS_017_AnArchiveAddressIsTheUpstreamsOriginOrAnExtraHost(t *testing.T) {
	a := remoteAdapter{f: New()}
	tgt := target{kind: kindVersion, ns: "acme", name: "tools", version: "1.0.0"}
	hosts := []string{"cdn.example"}
	for _, c := range []struct {
		upstream, download string
		ok                 bool
	}{
		{"https://galaxy.example/api/", "https://galaxy.example/x.tar.gz", true},
		{"https://galaxy.example/api/", "https://galaxy.example:443/x.tar.gz", true}, // the default port written out
		{"https://galaxy.example:443/api/", "https://galaxy.example/x.tar.gz", true},
		{"https://galaxy.example/api/", "https://GALAXY.example/x.tar.gz", true},
		{"https://galaxy.example/api/", "https://galaxy.example:8443/x.tar.gz", false}, // the upstream's host at another port
		{"https://galaxy.example:8443/api/", "https://galaxy.example/x.tar.gz", false},
		{"https://galaxy.example/api/", "http://galaxy.example/x.tar.gz", false}, // http under https
		{"https://galaxy.example/api/", "http://galaxy.example:443/x.tar.gz", false},
		{"http://galaxy.example/api/", "http://galaxy.example/x.tar.gz", true},
		{"http://galaxy.example/api/", "https://galaxy.example/x.tar.gz", true}, // https under http, each at its default port
		{"http://galaxy.example/api/", "https://galaxy.example:8443/x.tar.gz", false},
		{"http://galaxy.example:8080/api/", "http://galaxy.example:8080/x.tar.gz", true},
		{"http://galaxy.example:8080/api/", "http://galaxy.example/x.tar.gz", false},
		{"https://[2001:db8::1]:8443/api/", "https://[2001:db8::1]:8443/x.tar.gz", true}, // an IPv6 host
		{"https://[2001:db8::1]:8443/api/", "https://[2001:db8::1]/x.tar.gz", false},
		{"https://[2001:db8::1]/api/", "https://[2001:db8::1]:443/x.tar.gz", true},
		{"https://[2001:db8::1]/api/", "https://[2001:db8::2]/x.tar.gz", false},
		{"https://galaxy.example/api/", "https://cdn.example:8443/x.tar.gz", true}, // an extra host at any port
		{"https://galaxy.example/api/", "http://cdn.example/x.tar.gz", false},
		{"http://galaxy.example/api/", "http://cdn.example:8080/x.tar.gz", true},
	} {
		rc := formats.RemoteContext{Upstream: upstreamRoot(t, c.upstream)}
		_, _, err := a.checkVersion(rc, hosts, versionDoc("acme", "tools", "1.0.0", c.download), tgt)
		switch {
		case c.ok && err != nil:
			t.Errorf("under %s, %s was refused: %v", c.upstream, c.download, err)
		case !c.ok && errs.KindOf(err) != errs.UpstreamFailed:
			t.Errorf("under %s, %s: %v, want the document refused", c.upstream, c.download, err)
		}
	}
}

func TestR_ANS_017_ACollectionDocumentMustBeThePathsCollection(t *testing.T) {
	a := remoteAdapter{f: New()}
	tgt := target{kind: kindCollection, ns: "acme", name: "tools"}
	if dep, err := a.checkCollection([]byte(`{"namespace":"Acme","name":"Tools","highest_version":null}`), tgt); err != nil || dep {
		t.Errorf("a name in another case: %v (deprecated %v)", err, dep)
	}
	if _, err := a.checkCollection([]byte(`{"namespace":"acme","name":"base"}`), tgt); err == nil || !strings.Contains(err.Error(), "identity_mismatch") {
		t.Errorf("another collection: %v", err)
	}
	if _, err := a.checkCollection([]byte(`{}`), tgt); err == nil {
		t.Error("a document without a name")
	}
	// R-ANS-060: the upstream's flag of the collection is read with the document, for the screens of the remote.
	if dep, err := a.checkCollection([]byte(`{"namespace":"acme","name":"tools","deprecated":true}`), tgt); err != nil || !dep {
		t.Errorf("the upstream's deprecation: %v (deprecated %v)", err, dep)
	}
}

func TestR_ANS_017_AStoredVersionListPageIsShownAtTheOffsetItsLinksName(t *testing.T) {
	const entry = `{"version":"1.0.0","href":"/h/","created_at":"2026-10-01T10:00:00Z","updated_at":"2026-10-01T10:00:00Z","requires_ansible":null}`
	doc := func(prev, next string) []byte {
		return []byte(`{"meta":{"count":9},"links":{"previous":` + prev + `,"next":` + next + `},"data":[` + entry + `,` + entry + `,` + entry + `]}`)
	}
	for _, tc := range []struct {
		name       string
		prev, next string
		want       int
	}{
		{"first page", `null`, `"/x/?limit=3&offset=3"`, 0},
		{"middle page", `"/x/?limit=3&offset=0"`, `"/x/?limit=3&offset=6"`, 3},
		{"last page", `"/x/?limit=3&offset=3"`, `null`, 6},
		{"middle page of a server that writes whole addresses", `"https://galaxy.example/x/?limit=3&offset=0"`, `"https://galaxy.example/x/?limit=3&offset=6"`, 3},
	} {
		if got := pageOffsetOf(doc(tc.prev, tc.next), 3, 9); got != tc.want {
			t.Errorf("%s: offset %d, want %d", tc.name, got, tc.want)
		}
	}
	if _, err := parsePage([]byte(`{"meta":{"count":60000},"data":[]}`)); err == nil {
		t.Error("a list longer than the bound was accepted")
	}
}

func rolesPage(entries ...string) []byte {
	return []byte(`{"count":9,"next":"https://galaxy.example/api/v1/roles/16/versions/?page=3&page_size=50","previous":null,"next_link":"/api/v1/roles/16/versions/?page=3&page_size=50",` +
		`"previous_link":"/api/v1/roles/16/versions/?page=1&page_size=50","cur_page":2,"results":[` + strings.Join(entries, ",") + `]}`)
}

// roleEntryJSON is an entry of a role's version list; source is a version's own archive address, which ansible-galaxy takes in place of
// the role's name when download_url is missing.
func roleEntryJSON(name, download string) string {
	return `{"id":1,"name":"` + name + `","download_url":"` + download + `","source":"https://github.com/acme/r/archive/` + name + `.tar.gz","commit_sha":"abc"}`
}

// TestR_ANS_020_ARolesArchiveIsOnTheUpstreamsOriginOrAnExtraHost: the origin by the rule of a collection's archive, over https alone
// whatever the upstream's own scheme, and never an address with a user part (Q-ANS-56140).
func TestR_ANS_020_ARolesArchiveIsOnTheUpstreamsOriginOrAnExtraHost(t *testing.T) {
	hosts := []string{"cdn.example"}
	for _, c := range []struct {
		upstream, download string
		ok                 bool
	}{
		{"https://quader.example/api/ansible/p/r/", "https://quader.example/api/ansible/p/r/v1/roles/archives/16/1.0.0.tar.gz", true},
		{"https://quader.example/api/", "https://quader.example:443/x.tar.gz", true}, // the default port written out
		{"https://quader.example/api/", "https://QUADER.example/x.tar.gz", true},
		{"https://quader.example:8443/api/", "https://quader.example:8443/x.tar.gz", true},
		{"http://quader.example/api/", "https://quader.example/x.tar.gz", true}, // https under http, each at its default port
		{"https://quader.example/api/", "https://quader.example:8443/x.tar.gz", false},
		{"https://quader.example:8443/api/", "https://quader.example/x.tar.gz", false},
		{"https://quader.example/api/", "http://quader.example/x.tar.gz", false},
		{"http://quader.example/api/", "http://quader.example/x.tar.gz", false}, // a role's archive comes over https alone
		{"https://quader.example/api/", "https://u:p@quader.example/x.tar.gz", false},
		{"https://quader.example/api/", "https://other.example/x.tar.gz", false},
		{"https://quader.example/api/", "https://a.quader.example/x.tar.gz", false},
		{"https://quader.example/api/", "/x.tar.gz", false},
		{"https://quader.example/api/", "https://cdn.example:8443/x.tar.gz", true}, // an extra host at any port
		{"https://quader.example/api/", "http://cdn.example/x.tar.gz", false},
	} {
		if got := roleHostAllowed(hosts, upstreamRoot(t, c.upstream), c.download); got != c.ok {
			t.Errorf("under %s, %s: %t, want %t", c.upstream, c.download, got, c.ok)
		}
	}
}

// TestR_ANS_020_AVersionOnAnUnlistedHostIsDroppedAndTheRestPointsToTheRepository: a kept entry's download_url is the repository's role
// archive route, and its source, an address of GitHub, is gone.
func TestR_ANS_020_AVersionOnAnUnlistedHostIsDroppedAndTheRestPointsToTheRepository(t *testing.T) {
	hosts := []string{"github.com", "*.github.com"}
	up := upstreamRoot(t, "https://galaxy.example/api/")
	allowed := func(u string) bool { return roleHostAllowed(hosts, up, u) }
	doc := rolesPage(
		roleEntryJSON("1.0.0", "https://github.com/acme/r/archive/1.0.0.tar.gz"),
		roleEntryJSON("1.1.0", "https://codeload.github.com/acme/r/tar.gz/1.1.0"),
		roleEntryJSON("0.9.0", "https://evil.example/acme/r/archive/0.9.0.tar.gz"),
		roleEntryJSON("0.8.0", "http://github.com/acme/r/archive/0.8.0.tar.gz"),
		roleEntryJSON("bad ref", "https://github.com/acme/r/archive/x.tar.gz"),
		roleEntryJSON("0.7.0", ""),
		roleEntryJSON("0.6.0", "https://u:p@github.com/x.tar.gz"),
	)
	out, err := renderRoleVersions(doc, "16", "https://quader.example/api/ansible/p/r/", allowed, "")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Results []struct {
			Name        string `json:"name"`
			DownloadURL string `json:"download_url"`
			CommitSHA   string `json:"commit_sha"`
		} `json:"results"`
		NextLink     string `json:"next_link"`
		PreviousLink string `json:"previous_link"`
		Next         string `json:"next"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != 2 || got.Results[0].Name != "1.0.0" || got.Results[1].Name != "1.1.0" {
		t.Fatalf("results %+v", got.Results)
	}
	for _, r := range got.Results {
		if r.DownloadURL != "https://quader.example/api/ansible/p/r/v1/roles/archives/16/"+r.Name+".tar.gz" || r.CommitSHA != "abc" {
			t.Errorf("entry %+v", r)
		}
	}
	// Every ansible-core puts next_link behind the server's origin, so it has none of its own (Q-ANS-15610); next is a whole address.
	const path = "/api/ansible/p/r/v1/roles/16/versions/?"
	if got.NextLink != path+"page=3&page_size=50" || got.Next != "https://quader.example"+got.NextLink || got.PreviousLink != path+"page=1&page_size=50" {
		t.Errorf("links %q %q %q", got.NextLink, got.Next, got.PreviousLink)
	}
	if strings.Contains(string(out), "github.com") || strings.Contains(string(out), "galaxy.example") {
		t.Errorf("an upstream address is left: %s", out)
	}

	// PrepareFill records an archive per kept version, built from the document's own role id, and counts the dropped ones.
	maps, dropped, err := remoteAdapter{}.roleMappings(hosts, up, doc, target{kind: kindRoleVersions, roleID: "16"})
	if err != nil || dropped != 5 || len(maps) != 2 || maps[0].Path.Path != "roles/16/1.0.0.tar.gz" || maps[1].Upstream != "https://codeload.github.com/acme/r/tar.gz/1.1.0" {
		t.Errorf("%+v dropped %d %v", maps, dropped, err)
	}
	// Rewriting its own output keeps the same entries: Rewrite is idempotent.
	again, err := renderRoleVersions(out, "16", "https://quader.example/api/ansible/p/r/", allowed, "https://quader.example/api/ansible/p/r/")
	if err != nil || string(again) != string(out) {
		t.Errorf("a rewritten document changed: %v\n%s\n%s", err, out, again)
	}
}

// TestR_ANS_020_ALookupNamesNoGitHubRepositoryTheClientCouldDownloadFrom: the lookup the public Galaxy answered (testdata/roles) is
// served with the role's addresses on the repository and without github_user and github_repo, from which ansible-galaxy builds a
// github.com archive address for a version Quader's list lacks (role.py fetch()); the role's other fields pass, and the facts the screens
// show are still read from the stored document (R-ANS-056).
func TestR_ANS_020_ALookupNamesNoGitHubRepositoryTheClientCouldDownloadFrom(t *testing.T) {
	doc := roleFixture(t, "lookup.json")
	out, err := renderRoleLookup(doc, "https://quader.example/api/ansible/p/r/", "geerlingguy", "docker", keepEveryRole, false)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Results []map[string]json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(out, &got); err != nil || len(got.Results) != 1 {
		t.Fatalf("%v %s", err, out)
	}
	r := got.Results[0]
	if string(r["url"]) != `"https://quader.example/api/ansible/p/r/v1/roles/10923/"` || string(r["username"]) != `"geerlingguy"` ||
		string(r["github_branch"]) != `"master"` || !strings.Contains(string(r["summary_fields"]), "orchestration") {
		t.Errorf("role %v", r)
	}
	for _, k := range []string{"github_user", "github_repo"} {
		if v, ok := r[k]; ok {
			t.Errorf("the lookup names %s %s", k, v)
		}
	}
	if facts, err := parseRoleFacts(doc); err != nil || len(facts) != 1 || facts[0].GitHubUser != "geerlingguy" || facts[0].GitHubRepo != "ansible-role-docker" {
		t.Errorf("facts %+v", facts)
	}
	odd := []byte(`{"count":2,"results":[{"id":16,"url":"/api/v1/roles/16/","related":{"versions":"/api/v1/roles/16/versions/"}},{"id":"bad"}]}`)
	out, err = renderRoleLookup(odd, "https://quader.example/api/ansible/p/r/", "geerlingguy", "pip", keepEveryRole, false)
	if err != nil || !strings.Contains(string(out), `"related":{"versions":"https://quader.example/api/ansible/p/r/v1/roles/16/versions/"}`) ||
		strings.Contains(string(out), `"bad"`) {
		t.Errorf("a role's related addresses, a role without an id: %v %s", err, out)
	}
	if _, err := renderRoleLookup([]byte(`[1]`), "https://t/", "a", "b", keepEveryRole, false); err == nil {
		t.Error("a lookup that is no object was accepted")
	}
}

func TestR_ANS_020_ARoleArchiveBeyondTheLimitIsRefusedBeforeAndWhileItIsRead(t *testing.T) {
	a := remoteAdapter{}
	old := roleMax.Load()
	roleMax.Store(10)
	defer roleMax.Store(old)
	archive := formats.Path{Path: "roles/16/1.0.0.tar.gz"}

	resp := &http.Response{ContentLength: 11, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 11)))}
	if err := a.AcceptResponse(archive, resp); err == nil || errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("a declared length beyond the limit: %v", err)
	}
	resp = &http.Response{ContentLength: -1, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 11)))}
	if err := a.AcceptResponse(archive, resp); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err == nil || errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("a body of unknown length beyond the limit: %v", err)
	}
	resp = &http.Response{ContentLength: -1, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 10)))}
	if err := a.AcceptResponse(archive, resp); err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(resp.Body); err != nil || len(b) != 10 {
		t.Errorf("a body of exactly the limit: %d bytes, %v", len(b), err)
	}
	// Collection archives and documents are not bounded here.
	resp = &http.Response{ContentLength: 1 << 40, Body: io.NopCloser(strings.NewReader(""))}
	if err := a.AcceptResponse(formats.Path{Path: "collections/acme/tools/acme-tools-1.0.0.tar.gz"}, resp); err != nil {
		t.Errorf("a collection archive: %v", err)
	}
}

func TestR_ANS_020_TheNameOfARoleIsAPackageOfTheCoresNameMachinery(t *testing.T) {
	d := New().Descriptor()
	for in, want := range map[string]string{"role/16": "role/16", "Role/16": "role/16", "role/123456789012": "role/123456789012"} {
		if got, ok := d.Names.Normalize(in); !ok || got != want {
			t.Errorf("Normalize(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"role/", "role/x", "role/1234567890123", "role/1/2", "roles/16", "role/16/"} {
		if _, ok := d.Names.Normalize(bad); ok {
			t.Errorf("Normalize(%q) accepted", bad)
		}
	}
	f := New()
	p, ok := f.PackageDocumentPath("role/16")
	if !ok || p.Path != "roles/16/versions.json" {
		t.Errorf("PackageDocumentPath = %q %v", p.Path, ok)
	}
	if info := f.Classify(p); info.Package != "role/16" || info.Kind != formats.PathMetadata {
		t.Errorf("Classify(%q) = %+v", p.Path, info)
	}
	// A role package is not a collection: it has no "<ns>.<name>" form.
	if _, ok := f.PackageDocumentPath("role/x"); ok {
		t.Error("a package document for role/x")
	}
}

func TestR_ANS_018_TheArchiveOfAnotherCollectionIsRefusedAtTheFill(t *testing.T) {
	// The reader and the identity check are proven over HTTP in test/integration/ansibleremote; here the path grammar of the hook.
	a := remoteAdapter{f: New()}
	for p, want := range map[string]bool{
		"collections/acme/tools/acme-tools-1.0.0.tar.gz": true, "roles/16/1.0.0.tar.gz": true,
		"collections/acme/tools/1.0.0.json": false, "roles/16/versions.json": false, "api-root.json": false, "roles/lookup.json": false,
	} {
		if got := a.InspectsFill(formats.Path{Path: p}); got != want {
			t.Errorf("InspectsFill(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestR_ANS_017_TheRenderingOfAStoredDocumentIsDeterministic(t *testing.T) {
	rec := httptest.NewRecorder()
	rq := &formats.Request{Request: httptest.NewRequest(http.MethodGet, "/", nil)}
	rq.Header.Set("If-None-Match", `W/"a", W/"b"`)
	called := false
	if err := remoteReply(rq, rec, `W/"b"`, "", func() ([]byte, error) { called = true; return nil, nil }); err != nil || rec.Code != http.StatusNotModified || called {
		t.Errorf("a matching validator: %d, rendered %v, %v", rec.Code, called, err)
	}
	rec = httptest.NewRecorder()
	rq.Header.Set("If-None-Match", "*")
	if err := remoteReply(rq, rec, `W/"b"`, "stored", func() ([]byte, error) { return []byte(`{}`), nil }); err != nil || rec.Code != http.StatusOK ||
		rec.Header().Get("Cache-Status") != "stored" || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("the wildcard never matches: %d %v", rec.Code, err)
	}
	rec = httptest.NewRecorder()
	boom := errors.New("boom")
	if err := remoteReply(rq, rec, `W/"c"`, "", func() ([]byte, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Errorf("an error of the rendering is returned: %v", err)
	}
	// The renderer of a version leaves out the plugin listing and names the repository.
	v, _, err := galaxydoc.ParseUpstreamVersion(versionDoc("acme", "tools", "1.0.0", "https://galaxy.example/x"))
	if err != nil {
		t.Fatal(err)
	}
	if out := galaxydoc.RenderVersion(v, galaxydoc.Addr{Repo: "https://t/api/ansible/p/r/"}); strings.Contains(string(out), "galaxy.example") {
		t.Errorf("an upstream address is left: %s", out)
	}
}

// TestR_ANS_017_TheValidatorFollowsTheServingVersion: the validator of a remote's document is the same after config_version alone rose, as a
// changed description raises it, and another after serving_version rose (R-ARCH-012). Microseconds, no data.
func TestR_ANS_017_TheValidatorFollowsTheServingVersion(t *testing.T) {
	h := newHost(t)
	rq, err := h.NewRequest(t.Context(), http.MethodGet, "v3/collections/acme/tools/", nil)
	if err != nil {
		t.Fatal(err)
	}
	first := etag(rq, "collection", "digest")
	rq.Repo.Version++
	if etag(rq, "collection", "digest") != first {
		t.Error("R-ARCH-012 config_version alone moves the validator")
	}
	rq.Repo.Serving++
	if etag(rq, "collection", "digest") == first {
		t.Error("R-ARCH-012 serving_version leaves the validator")
	}
}

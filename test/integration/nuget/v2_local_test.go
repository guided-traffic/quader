//go:build integration

package nuget

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The v2 feed of a local repository (R-NUGET-040 to R-NUGET-044, R-NUGET-050), read the way the clients of R-NUGET-052 read it: the
// documents are parsed by their namespaces and, where a client finds an element by its prefixed name or walks children as elements,
// checked as text. Every package is a few KiB built in the test.

const (
	nsAtom     = "http://www.w3.org/2005/Atom"
	nsData     = "http://schemas.microsoft.com/ado/2007/08/dataservices"
	nsMetadata = "http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"
)

// v2Doc is a feed or an entry: the base, the count, the next link and each entry's properties by name ("<null>" for one written
// m:null, "@src" for the address of its content).
type v2Doc struct {
	base, count, next string
	entries           []map[string]string
}

func readV2(t testing.TB, body []byte) v2Doc {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(body))
	var (
		doc v2Doc
		cur map[string]string
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return doc
		}
		if err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			attr := func(local string) string {
				for _, a := range el.Attr {
					if a.Name.Local == local {
						return a.Value
					}
				}
				return ""
			}
			switch {
			case el.Name.Space == nsAtom && el.Name.Local == "feed":
				doc.base = attr("base")
			case el.Name.Space == nsAtom && el.Name.Local == "entry":
				if doc.base == "" { // the document of one version is an entry
					doc.base = attr("base")
				}
				cur = map[string]string{}
			case el.Name.Space == nsMetadata && el.Name.Local == "count":
				if err := dec.DecodeElement(&doc.count, &el); err != nil {
					t.Fatal(err)
				}
			case el.Name.Space == nsAtom && el.Name.Local == "link" && cur == nil && attr("rel") == "next":
				doc.next = attr("href")
			case el.Name.Space == nsAtom && el.Name.Local == "content" && cur != nil:
				cur["@src"] = attr("src")
			case el.Name.Space == nsData && cur != nil:
				var v struct {
					Null string `xml:"http://schemas.microsoft.com/ado/2007/08/dataservices/metadata null,attr"`
					Text string `xml:",chardata"`
				}
				if err := dec.DecodeElement(&v, &el); err != nil {
					t.Fatal(err)
				}
				cur[el.Name.Local] = v.Text
				if v.Null == "true" {
					cur[el.Name.Local] = "<null>"
				}
			}
		case xml.EndElement:
			if el.Name.Space == nsAtom && el.Name.Local == "entry" {
				doc.entries = append(doc.entries, cur)
				cur = nil
			}
		}
	}
}

// entriesOf lists the entries as "<Id> <Version>".
func entriesOf(d v2Doc) []string {
	out := make([]string, len(d.entries))
	for i, e := range d.entries {
		out[i] = e["Id"] + " " + e["Version"]
	}
	return out
}

// v2 sends a request below the v2 feed of a repository; hdr are further header pairs.
func (e *wenv) v2(r *testenv.Replica, method, repo, path, token string, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	var b any
	if body != nil {
		b = body
	}
	return e.st.Do(r, method, "/api/nuget/it/"+repo+"/v2"+path, token, b, hdr...)
}

// v2Read sends a query and reads its answer, failing on any status but 200 and on a type that is not Atom's.
func (e *wenv) v2Read(r *testenv.Replica, repo, path string) (v2Doc, []byte) {
	e.t.Helper()
	a := e.v2(r, http.MethodGet, repo, path, e.tokDev, nil)
	if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/atom+xml; charset=utf-8" {
		e.t.Fatalf("GET %s: %d %q %s", path, a.Status, a.Header.Get("Content-Type"), a.Body)
	}
	return readV2(e.t, a.Body), a.Body
}

// v2Push pushes a package through a push address of the v2 feed with the token in X-NuGet-ApiKey, as every v2 client sends it.
func (e *wenv) v2Push(r *testenv.Replica, repo, path, key string, pkg []byte) testenv.Answer {
	e.t.Helper()
	body, ct := form(e.t, pkg)
	return e.v2(r, http.MethodPut, repo, path, "", body, "Content-Type", ct, "X-NuGet-ApiKey", key)
}

// TestR_NUGET_040_OnePackageSetTwoProtocols: a version pushed through v3 is read through v2 at once, and one pushed through v2 through
// v3: the two feeds are one set of packages.
func TestR_NUGET_040_OnePackageSetTwoProtocols(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	if d, _ := e.v2Read(a, "nuget-local", "/FindPackagesById()?id='acme.widgets'"); !slices.Equal(entriesOf(d), []string{"Acme.Widgets 1.0.0"}) {
		t.Errorf("v2 after a v3 push: %v", entriesOf(d))
	}
	if ans := e.v2Push(a, "nuget-local", "/", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.1.0"})); ans.Status != http.StatusCreated {
		t.Fatalf("v2 push: %d %s", ans.Status, ans.Body)
	}
	ans := e.st.Do(a, http.MethodGet, "/api/nuget/it/nuget-local/v3/flatcontainer/acme.widgets/index.json", e.tokDev, nil)
	if ans.Status != http.StatusOK || !strings.Contains(string(ans.Body), `"1.1.0"`) || !strings.Contains(string(ans.Body), `"1.0.0"`) {
		t.Errorf("v3 after a v2 push: %d %s", ans.Status, ans.Body)
	}
}

// TestR_NUGET_042_TheQueriesOnALocalRepository: three IDs of a few versions answer the requests of R-NUGET-042's table as the clients
// read them: the literal prefixes d: and m:, no white space between elements, absolute addresses of the repository's v2 feed, the
// latest flags, the hash and size of the stored package, the empty feed of an unknown ID, the 404 of an unknown version, and a client
// that pages by $skip itself reaches the end with m:count telling it how far.
func TestR_NUGET_042_TheQueriesOnALocalRepository(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	stored := map[string][]byte{}
	for _, s := range []pkgSpec{
		{id: "Acme.Widgets", version: "1.0.0"},
		{id: "Acme.Widgets", version: "1.2.0"},
		{id: "Acme.Widgets", version: "2.0.0-beta"},
		{id: "Acme.Core", version: "1.0.0", description: "Core primitives", tags: "core json"},
		{id: "Other.Tool", version: "0.1.0", description: "A command line tool", title: "Other Tool", tags: "PSModule cli", authors: "Tools Inc"},
	} {
		pkg := nupkg(t, s)
		stored[s.id+" "+s.version] = pkg
		e.mustPush(a, "nuget-local", e.tokDev, pkg)
	}
	feed := "/api/nuget/it/nuget-local/v2/"

	d, raw := e.v2Read(a, "nuget-local", "/FindPackagesById()?id='Acme.Widgets'&$inlinecount=allpages")
	if got := entriesOf(d); !slices.Equal(got, []string{"Acme.Widgets 2.0.0-beta", "Acme.Widgets 1.2.0", "Acme.Widgets 1.0.0"}) || d.count != "3" {
		t.Errorf("FindPackagesById: %v, m:count %q", got, d.count)
	}
	text := string(raw)
	if !strings.HasPrefix(text, `<?xml version="1.0" encoding="utf-8"?><feed xml:base="`) || !strings.HasPrefix(d.base, "http") ||
		!strings.HasSuffix(d.base, feed) {
		t.Errorf("the feed's head or base: %.200s", text)
	}
	for _, want := range []string{"<m:count>3</m:count>", "<d:Id>Acme.Widgets</d:Id>", "<m:properties>", `<d:IsLatestVersion m:type="Edm.Boolean">`} {
		if !strings.Contains(text, want) {
			t.Errorf("the feed lacks %s", want)
		}
	}
	if ws := regexp.MustCompile(`>\s+<`).FindString(text); ws != "" {
		t.Errorf("white space between elements: %q", ws)
	}
	latest := map[string][2]string{}
	for _, en := range d.entries {
		latest[en["NormalizedVersion"]] = [2]string{en["IsLatestVersion"], en["IsAbsoluteLatestVersion"]}
	}
	if latest["1.2.0"] != [2]string{"true", "false"} || latest["2.0.0-beta"] != [2]string{"false", "true"} || latest["1.0.0"] != [2]string{"false", "false"} {
		t.Errorf("latest flags: %v", latest)
	}
	for _, en := range d.entries {
		pkg := stored[en["Id"]+" "+en["Version"]]
		sum := sha512.Sum512(pkg)
		if en["PackageHash"] != base64.StdEncoding.EncodeToString(sum[:]) || en["PackageSize"] != strconv.Itoa(len(pkg)) || en["PackageHashAlgorithm"] != "SHA512" {
			t.Errorf("%s %s: hash %q, size %q (%d bytes pushed)", en["Id"], en["Version"], en["PackageHash"], en["PackageSize"], len(pkg))
		}
		if want := d.base + "package/Acme.Widgets/" + en["NormalizedVersion"]; en["@src"] != want {
			t.Errorf("content src %q, want %q", en["@src"], want)
		}
	}

	for _, c := range []struct {
		name, path string
		want       []string
	}{
		{"PSResourceGet's latest of an ID", "/FindPackagesById()?$filter=Id%20eq%20'Acme.Widgets'%20and%20IsLatestVersion%20eq%20true&$inlinecount=allpages&id='Acme.Widgets'", []string{"Acme.Widgets 1.2.0"}},
		{"Chocolatey's exact list", "/Packages()?$filter=(tolower(Id)%20eq%20'acme.widgets')%20and%20IsLatestVersion&semVerLevel=2.0.0", []string{"Acme.Widgets 1.2.0"}},
		{"Chocolatey's search", "/Search()?$filter=IsLatestVersion&$orderby=Id&searchTerm='acme'&targetFramework=''&includePrerelease=false&$skip=0&$top=30&semVerLevel=2.0.0", []string{"Acme.Core 1.0.0", "Acme.Widgets 1.2.0"}},
		{"a search with pre-releases", "/Search()?$filter=IsAbsoluteLatestVersion&searchTerm='widgets'&includePrerelease=true", []string{"Acme.Widgets 2.0.0-beta"}},
		{"PSResourceGet's tag search", "/Search()?$filter=IsLatestVersion&searchTerm='tag:PSModule'&$inlinecount=allpages&$skip=0&$top=6000", []string{"Other.Tool 0.1.0"}},
		{"PSResourceGet's wildcard", "/Search()?$filter=IsLatestVersion%20and%20startswith(Id,%20'Other')&$inlinecount=allpages&$skip=0&$top=100", []string{"Other.Tool 0.1.0"}},
		{"an unknown ID", "/FindPackagesById()?id='Nobody.Here'", nil},
	} {
		got, _ := e.v2Read(a, "nuget-local", c.path)
		if !slices.Equal(entriesOf(got), c.want) && (len(got.entries) > 0 || len(c.want) > 0) {
			t.Errorf("%s: %v, want %v", c.name, entriesOf(got), c.want)
		}
	}

	one := e.v2(a, http.MethodGet, "nuget-local", "/Packages(Id='ACME.Widgets',Version='1.2')", e.tokDev, nil)
	if one.Status != http.StatusOK || !strings.HasPrefix(string(one.Body), `<?xml version="1.0" encoding="utf-8"?><entry xml:base="`) ||
		!slices.Equal(entriesOf(readV2(t, one.Body)), []string{"Acme.Widgets 1.2.0"}) {
		t.Errorf("one version: %d %.200s", one.Status, one.Body)
	}
	if ans := e.v2(a, http.MethodGet, "nuget-local", "/Packages(Id='acme.widgets',Version='9.9.9')", e.tokDev, nil); ans.Status != http.StatusNotFound {
		t.Errorf("an unknown version: %d %s", ans.Status, ans.Body)
	}

	// The listed versions of the repository, five, paged by $skip the way PSResourceGet pages: no next link, m:count to the end.
	var paged []string
	for skip := 0; ; skip += 2 {
		page, _ := e.v2Read(a, "nuget-local", "/Packages()?$orderby=Id&$skip="+strconv.Itoa(skip)+"&$top=2&$inlinecount=allpages")
		if page.count != "5" || page.next != "" {
			t.Fatalf("$skip=%d: m:count %q, next %q", skip, page.count, page.next)
		}
		paged = append(paged, entriesOf(page)...)
		if len(page.entries) < 2 {
			break
		}
	}
	if want := []string{
		"Acme.Core 1.0.0", "Acme.Widgets 1.0.0", "Acme.Widgets 1.2.0", "Acme.Widgets 2.0.0-beta", "Other.Tool 0.1.0",
	}; !slices.Equal(paged, want) {
		t.Errorf("paged %v, want %v", paged, want)
	}
	if ans := e.v2(a, http.MethodGet, "nuget-local", "/Search()?$expand=Owners", e.tokDev, nil); ans.Status != http.StatusBadRequest ||
		code(t, ans) != "nuget_v2_query_unsupported" {
		t.Errorf("an option no client sends: %d %s", ans.Status, ans.Body)
	}
	if ans := e.v2(a, http.MethodGet, "nuget-local", "/GetUpdates()", e.tokDev, nil); ans.Status != http.StatusNotFound || code(t, ans) != "nuget_unknown_path" ||
		!strings.Contains(string(ans.Body), "/v3/index.json") || !strings.Contains(string(ans.Body), feed[:len(feed)-1]) {
		t.Errorf("a function no client sends: %d %s", ans.Status, ans.Body)
	}
}

// TestR_NUGET_043_PushAndDeleteThroughV2: a push to each v2 address with the token in X-NuGet-ApiKey is stored and listed, other bytes
// under the version answer 409, a wrong key 401; a delete unlists, and with deleteMode delete deletes; a relist is no v2 operation.
func TestR_NUGET_043_PushAndDeleteThroughV2(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	for path, v := range map[string]string{"/": "1.0.0", "/package/": "1.1.0", "/package": "1.2.0"} {
		if ans := e.v2Push(a, "nuget-local", path, e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: v})); ans.Status != http.StatusCreated {
			t.Fatalf("push to %q: %d %s", path, ans.Status, ans.Body)
		}
		if e.listed("nuget-local", "acme.widgets", v) != "true" {
			t.Errorf("%s pushed to %q is not listed", v, path)
		}
	}
	if ans := e.v2Push(a, "nuget-local", "/", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0", description: "Other bytes"})); ans.Status != http.StatusConflict ||
		code(t, ans) != "nuget_version_exists" {
		t.Errorf("other bytes under 1.0.0: %d %s", ans.Status, ans.Body)
	}
	last := e.tokDev[len(e.tokDev)-1]
	wrong := e.tokDev[:len(e.tokDev)-1] + map[bool]string{true: "A", false: "B"}[last != 'A']
	if ans := e.v2Push(a, "nuget-local", "/", wrong, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "3.0.0"})); ans.Status != http.StatusUnauthorized ||
		ans.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
		t.Errorf("a wrong key: %d %q %s", ans.Status, ans.Header.Get("WWW-Authenticate"), ans.Body)
	}

	if ans := e.v2(a, http.MethodDelete, "nuget-local", "/Acme.Widgets/1.0.0.0", "", nil, "X-NuGet-ApiKey", e.tokDev); ans.Status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	if e.listed("nuget-local", "acme.widgets", "1.0.0") != "false" || e.versions("nuget-local", "acme.widgets") != 3 {
		t.Errorf("the delete of the unlist mode: listed %s, %d versions", e.listed("nuget-local", "acme.widgets", "1.0.0"), e.versions("nuget-local", "acme.widgets"))
	}
	if ans := e.v2(a, http.MethodPost, "nuget-local", "/acme.widgets/1.0.0", "", nil, "X-NuGet-ApiKey", e.tokDev); ans.Status != http.StatusMethodNotAllowed ||
		ans.Header.Get("Allow") != "DELETE" {
		t.Errorf("a relist through v2: %d %q", ans.Status, ans.Header.Get("Allow"))
	}

	if ans := e.v2Push(a, "nuget-hard", "/", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"})); ans.Status != http.StatusCreated {
		t.Fatalf("push to nuget-hard: %d %s", ans.Status, ans.Body)
	}
	if ans := e.v2(a, http.MethodDelete, "nuget-hard", "/acme.widgets/1.0.0", "", nil, "X-NuGet-ApiKey", e.tokDev); ans.Status != http.StatusNoContent {
		t.Fatalf("delete in delete mode: %d %s", ans.Status, ans.Body)
	}
	if got := e.versions("nuget-hard", "acme.widgets"); got != 0 {
		t.Errorf("deleteMode delete left %d versions", got)
	}
}

// TestR_NUGET_044_DownloadThroughV2: the package of a version through <v2feed>/package/... in two casings of the ID and two spellings of
// the version is the flat container's, byte for byte, and the downloads of either address are the one count both feeds show.
func TestR_NUGET_044_DownloadThroughV2(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a", "QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s")
	pkg := nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.2.0"})
	e.mustPush(a, "nuget-local", e.tokDev, pkg)
	flat := e.st.Do(a, http.MethodGet, "/api/nuget/it/nuget-local/v3/flatcontainer/acme.widgets/1.2.0/acme.widgets.1.2.0.nupkg", e.tokDev, nil)
	if flat.Status != http.StatusOK || !bytes.Equal(flat.Body, pkg) {
		t.Fatalf("flat container: %d, %d bytes", flat.Status, len(flat.Body))
	}
	for _, path := range []string{"/package/Acme.Widgets/1.2.0", "/package/acme.widgets/1.2.0.0"} {
		ans := e.v2(a, http.MethodGet, "nuget-local", path, e.tokDev, nil)
		if ans.Status != http.StatusOK || !bytes.Equal(ans.Body, flat.Body) || ans.Header.Get("Content-Type") != flat.Header.Get("Content-Type") {
			t.Errorf("%s: %d, %d bytes, %q", path, ans.Status, len(ans.Body), ans.Header.Get("Content-Type"))
		}
	}
	if head := e.v2(a, http.MethodHead, "nuget-local", "/package/acme.widgets/1.2.0", e.tokDev, nil); head.Status != http.StatusOK ||
		head.Header.Get("Content-Length") != strconv.Itoa(len(pkg)) {
		t.Errorf("HEAD: %d, Content-Length %q", head.Status, head.Header.Get("Content-Length"))
	}
	stats := func() int64 {
		return e.st.Number(`SELECT COALESCE((SELECT s.downloads FROM item_download_stats s JOIN items i ON i.id = s.item_id
			WHERE i.path = 'acme.widgets/1.2.0/acme.widgets.1.2.0.nupkg'), 0)`)
	}
	testenv.WaitFor(t, "the three downloads counted", 10*time.Second, func() bool { return stats() == 3 })
	d, _ := e.v2Read(a, "nuget-local", "/FindPackagesById()?id='acme.widgets'")
	if len(d.entries) != 1 || d.entries[0]["VersionDownloadCount"] != "3" || d.entries[0]["DownloadCount"] != "3" {
		t.Errorf("the entry's counts: %v", d.entries)
	}
}

// TestR_NUGET_050_TheChallengeAndTheKey: a read of a repository that is not open to anonymous readers answers 401 with the Basic
// challenge, which every v2 client answers with Basic and a token as the password; a push carries the token in X-NuGet-ApiKey alone.
func TestR_NUGET_050_TheChallengeAndTheKey(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	if ans := e.v2Push(a, "nuget-local", "/package/", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"})); ans.Status != http.StatusCreated {
		t.Fatalf("push with X-NuGet-ApiKey: %d %s", ans.Status, ans.Body)
	}
	for _, path := range []string{"/", "/FindPackagesById()?id='acme.widgets'", "/package/acme.widgets/1.0.0"} {
		if ans := e.v2(a, http.MethodGet, "nuget-local", path, "", nil); ans.Status != http.StatusUnauthorized ||
			ans.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
			t.Errorf("%s without a credential: %d %q", path, ans.Status, ans.Header.Get("WWW-Authenticate"))
		}
		basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ci:"+e.tokReader))
		if ans := e.v2(a, http.MethodGet, "nuget-local", path, "", nil, "Authorization", basic); ans.Status != http.StatusOK {
			t.Errorf("%s with Basic: %d %s", path, ans.Status, ans.Body)
		}
	}
}

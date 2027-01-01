package npm

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

func TestR_API_029_NPMVersionOrderIsSemVerPrecedence(t *testing.T) {
	a := viewAdapter{}
	ordered := []string{"0.9.0", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.10.0", "2.0.0"}
	for i, x := range ordered {
		for j, y := range ordered {
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := a.Compare(x, y); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", x, y, got, want)
			}
		}
	}
	if a.Compare("1.0.0+a", "1.0.0+b") == 0 {
		t.Error("two different strings compare equal")
	}
	if a.Compare("not-a-version", "0.0.1") >= 0 || a.Compare("0.0.1", "not-a-version") <= 0 {
		t.Error("a string that is no version sorts after a version")
	}
	// The view adapter says which version is a pre-release beside its order, the one definition (Q-API-433).
	for v, want := range map[string]bool{"1.0.0": false, "1.0.0-rc.1": true, "2.0.0-beta.1+build": true, "1.0.0+build": false, "garbage": false} {
		if pre := a.Prerelease(v); pre != want {
			t.Errorf("Prerelease(%s) = %v, want %v", v, pre, want)
		}
	}
}

func detail(manifest string, deprecated string, tags map[string]string) rows.ViewDetail {
	return rows.ViewDetail{VersionID: 7, Manifest: []byte(manifest), Deprecated: deprecated, HasReadme: true, Readme: "# x", ReadmeFilename: "README.md", DistTags: tags}
}

func TestR_API_029_NPMMetadataMembers(t *testing.T) {
	manifest := `{
		"name": "rich", "version": "1.0.0", "description": " A rich package ", "keywords": ["a", "", 3, "b"],
		"license": "MIT", "licenses": [{"type": "Apache-2.0"}, {"type": ""}],
		"dependencies": {"lit": "^3", "bad": 1}, "devDependencies": {"vitest": "^2"}, "peerDependencies": {"react": ">=18"},
		"optionalDependencies": {"fsevents": "^2"}, "engines": {"node": ">=20"},
		"author": {"name": "Ada", "email": "ada@example.com", "url": "https://example.com/ada"},
		"contributors": ["Bob <bob@example.com>", {"name": "Cy"}, {"email": "nameless@example.com"}],
		"homepage": "https://example.com/rich", "repository": {"type": "git", "url": "git+https://example.com/rich.git"},
		"bugs": "https://example.com/rich/issues"
	}`
	data, err := describeManifest(detail(manifest, "use something else", map[string]string{"latest": "1.0.0", "next": "2.0.0-beta.1", "old": "0.1.0"}),
		func(v string) bool { return v != "2.0.0-beta.1" })
	if err != nil {
		t.Fatal(err)
	}
	if data.Description != "A rich package" || !slices.Equal(data.Keywords, []string{"a", "b"}) || !slices.Equal(data.Licenses, []string{"MIT", "Apache-2.0"}) {
		t.Errorf("%+v", data)
	}
	if !data.HasReadme || data.Readme != "# x" || data.ReadmeFile != "README.md" {
		t.Errorf("readme %+v", data)
	}
	md := data.Metadata
	if got := md["dependencies"].(map[string]string); len(got) != 1 || got["lit"] != "^3" {
		t.Errorf("dependencies %v", md["dependencies"])
	}
	for _, k := range []string{"devDependencies", "peerDependencies", "optionalDependencies", "engines"} {
		if _, ok := md[k]; !ok {
			t.Errorf("%s is missing", k)
		}
	}
	if got := md["authors"].([]string); !slices.Equal(got, []string{"Ada <ada@example.com> (https://example.com/ada)", "Bob <bob@example.com>", "Cy"}) {
		t.Errorf("authors %v", got)
	}
	if md["homepage"] != "https://example.com/rich" || md["repositoryUrl"] != "git+https://example.com/rich.git" || md["bugsUrl"] != "https://example.com/rich/issues" {
		t.Errorf("urls %v", md)
	}
	// The deprecation is the version's own member (R-API-085), not one of its metadata.
	if data.Deprecation == nil || data.Deprecation.Message != "use something else" || md["deprecated"] != nil {
		t.Errorf("deprecation %+v, metadata member %v", data.Deprecation, md["deprecated"])
	}
	// A dist-tag that names a version the caller may not read is not shown.
	if tags := md["distTags"].(map[string]string); len(tags) != 2 || tags["latest"] != "1.0.0" || tags["old"] != "0.1.0" {
		t.Errorf("a hidden version is named by a tag: %v", tags)
	}
}

// The facts of the section "Package details" (R-UI-221): what Quader read of the tarball, the types, the publisher, the bundled
// dependencies (a list, or true for every dependency) and the optional peers; a member of another type is left out.
func TestR_UI_221_NPMPackageDetailsFacts(t *testing.T) {
	d := detail(`{"name":"p","version":"1.0.0","typings":"index.d.ts","_npmUser":{"name":"ada"},"dependencies":{"b":"1","a":"2"},
		"bundledDependencies":true,"peerDependenciesMeta":{"react-dom":{"optional":true},"react":{"optional":false},"x":3}}`, "", nil)
	d.FileCount, d.UnpackedSize, d.HasInstallScript = 12, 4096, true
	data, err := describeManifest(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	md := data.Metadata
	if md["fileCount"] != int64(12) || md["unpackedSize"] != int64(4096) || md["hasInstallScript"] != true {
		t.Errorf("the tarball's facts %v", md)
	}
	if md["types"] != "index.d.ts" || md["publisher"] != "ada" {
		t.Errorf("types and publisher %v", md)
	}
	if got := md["bundleDependencies"].([]string); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("bundled %v", got)
	}
	if got := md["optionalPeers"].([]string); !slices.Equal(got, []string{"react-dom"}) {
		t.Errorf("optional peers %v", got)
	}
	data, _ = describeManifest(detail(`{"bundleDependencies":["lit"],"types":5,"_npmUser":"ada","peerDependenciesMeta":[]}`, "", nil), nil)
	if got, _ := data.Metadata["bundleDependencies"].([]string); !slices.Equal(got, []string{"lit"}) || len(data.Metadata) != 1 {
		t.Errorf("%v", data.Metadata)
	}
}

func TestR_API_029_NPMDistTagsNameVisibleVersionsOnly(t *testing.T) {
	d := detail(`{"name":"p","version":"1.0.0"}`, "", map[string]string{"latest": "1.0.0", "next": "2.0.0-beta.1"})
	seen := map[string]bool{"1.0.0": true}
	data, err := describeManifest(d, func(v string) bool { return seen[v] })
	if err != nil {
		t.Fatal(err)
	}
	tags := data.Metadata["distTags"].(map[string]string)
	if len(tags) != 1 || tags["latest"] != "1.0.0" {
		t.Fatalf("%v", tags)
	}
	data, _ = describeManifest(d, func(string) bool { return false })
	if _, ok := data.Metadata["distTags"]; ok {
		t.Fatalf("an empty map of tags is present: %v", data.Metadata)
	}
}

func TestR_API_029_NPMMembersThatDoNotApplyAreAbsent(t *testing.T) {
	data, err := describeManifest(detail(`{"name":"p","version":"1.0.0"}`, "", nil), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Metadata) != 0 || data.Description != "" || len(data.Keywords) != 0 || len(data.Licenses) != 0 {
		t.Fatalf("%+v", data)
	}
	if _, err := describeManifest(detail(`not json`, "", nil), nil); err == nil {
		t.Fatal("a stored manifest that does not parse was accepted")
	}
	// A member of an unexpected type is left out and fails nothing.
	data, err = describeManifest(detail(`{"description": 5, "keywords": "x", "license": {"year": 1}, "dependencies": [], "author": 3, "homepage": []}`, "", nil), nil)
	if err != nil || len(data.Metadata) != 0 || data.Description != "" {
		t.Fatalf("%+v %v", data, err)
	}
}

// fakePorts hands a view port to the adapter.
type fakePorts struct{ p viewPort }

func (f fakePorts) FormatData(formats.ID) any { return f.p }

type fakeViewPort struct {
	ids       []int64
	text, kw  string
	limit     int
	summaries []rows.ViewSummary
	details   []rows.ViewDetail
	withheld  []int64
	readme    bool
	stored    []storedCall
}

func (f *fakeViewPort) ViewSummaries(_ context.Context, ids []int64) ([]rows.ViewSummary, error) {
	f.ids = ids
	return f.summaries, nil
}

func (f *fakeViewPort) ViewDetails(_ context.Context, ids []int64, withReadme bool) ([]rows.ViewDetail, error) {
	f.ids, f.readme = ids, withReadme
	return f.details, nil
}

func (f *fakeViewPort) ViewFind(_ context.Context, _ []string, text, keyword string, limit int) ([]int64, error) {
	f.text, f.kw, f.limit = text, keyword, limit
	return []int64{4, 5}, nil
}

func (f *fakeViewPort) ViewDeprecated(_ context.Context, _ []string, limit int) ([]int64, error) {
	f.limit = limit
	return []int64{9}, nil
}

func (f *fakeViewPort) ViewWithheld(context.Context, []string) ([]int64, error) {
	return f.withheld, nil
}

func (f *fakeViewPort) ViewStored(_ context.Context, repoID int64, name string, remote bool, _ int, tags bool) ([]string, map[string]string, error) {
	f.stored = append(f.stored, storedCall{repoID: repoID, name: name, remote: remote, tags: tags})
	if !tags {
		return []string{"1.0.0", "2.0.0"}, nil, nil
	}
	return []string{"1.0.0", "2.0.0"}, map[string]string{"latest": "2.0.0"}, nil
}

type storedCall struct {
	repoID int64
	name   string
	remote bool
	tags   bool
}

func TestR_EP_016_NPMAdapterListsStoredVersions(t *testing.T) {
	port := &fakeViewPort{}
	a, ports := viewAdapter{}, fakePorts{port}
	ctx := context.Background()
	got, err := a.Stored(ctx, ports, formats.StoredQuery{Repo: formats.RepoRef{ID: 7, Class: formats.Local}, Package: "@acme/sdk", Limit: 10, Tags: true})
	if err != nil || !slices.Equal(got.Versions, []string{"1.0.0", "2.0.0"}) || got.Tags["latest"] != "2.0.0" {
		t.Fatalf("hosted: %+v %v", got, err)
	}
	if got, err = a.Stored(ctx, ports, formats.StoredQuery{Repo: formats.RepoRef{ID: 8, Class: formats.Remote}, Package: "left-pad", Limit: 10}); err != nil || len(got.Tags) != 0 {
		t.Fatalf("remote without the tags: %+v %v", got, err)
	}
	if want := []storedCall{{7, "@acme/sdk", false, true}, {8, "left-pad", true, false}}; !slices.Equal(port.stored, want) {
		t.Fatalf("the port was asked %+v, want %+v", port.stored, want)
	}
	if got, err = a.Stored(ctx, ports, formats.StoredQuery{Repo: formats.RepoRef{ID: 9, Class: formats.Virtual}, Package: "x", Limit: 10}); err != nil || len(got.Versions) != 0 || len(port.stored) != 2 {
		t.Fatalf("a virtual repository stores nothing of its own: %+v %v", got, err)
	}
}

func TestR_API_029_NPMAdapterReadsThroughThePort(t *testing.T) {
	port := &fakeViewPort{
		summaries: []rows.ViewSummary{{VersionID: 3, Description: "d", Keywords: []string{"k"}}},
		details:   []rows.ViewDetail{detail(`{"description":"from the manifest"}`, "", nil)},
		withheld:  []int64{9},
	}
	a, ports := viewAdapter{}, fakePorts{port}
	ctx := context.Background()
	vs := []formats.ViewVersion{{ID: 3, Package: "p", Version: "1.0.0"}}

	got, err := a.Describe(ctx, ports, vs, formats.ViewSummary, nil)
	if err != nil || got[3].Description != "d" || !slices.Equal(port.ids, []int64{3}) {
		t.Fatalf("%v %v", got, err)
	}
	got, err = a.Describe(ctx, ports, vs, formats.ViewSummary|formats.ViewDetails|formats.ViewReadme, nil)
	if err != nil || got[7].Description != "from the manifest" || !port.readme || got[7].Readme != "# x" {
		t.Fatalf("%v %v", got, err)
	}
	if _, err = a.Describe(ctx, ports, vs, formats.ViewSummary|formats.ViewDetails, nil); err != nil || port.readme {
		t.Fatalf("a README was read without being asked for (%v)", err)
	}
	ids, err := a.Find(ctx, ports, formats.ViewFind{Repos: []string{"r"}, Keyword: "k"}, 10)
	if err != nil || !slices.Equal(ids, []formats.VersionID{4, 5}) || port.kw != "k" || port.text != "" || port.limit != 11 {
		t.Fatalf("%v %v %+v", ids, err, port)
	}
	w, err := a.Withheld(ctx, ports, []string{"r"})
	if err != nil || !slices.Equal(w, []formats.VersionID{9}) {
		t.Fatalf("%v %v", w, err)
	}
	if _, err := a.Find(ctx, nil, formats.ViewFind{Text: "x"}, 1); err == nil {
		t.Fatal("no data port is no error")
	}
}

func TestR_API_029_NPMHasAViewAdapter(t *testing.T) {
	f := New()
	if f.View() == nil {
		t.Fatal("npm has no package view")
	}
	if err := formats.Validate(f); err != nil {
		t.Fatal(err)
	}
}

// Mechanism of R-API-029, not a proof of its criteria: the stored sort key orders npm versions as Compare does, build metadata and
// numbers beyond 2^53 included, and a string that is no version first.
func TestR_API_029_TheNPMSortKeyOrdersAsCompare(t *testing.T) {
	a := viewAdapter{}
	keyOrdersAsCompare(t, a.Compare, a.SortKey, []string{
		"0.9.0", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0-0",
		"1.0.0-x.9007199254740993", "1.0.0-x.9007199254740992", "1.0.0", "1.0.0+a", "1.0.0+b", "1.0.0+1", "1.0.0+a.b", "1.0.0+10",
		"1.0.1", "1.10.0", "2.0.0", "9007199254740991.0.0", "not-a-version", "v1.0.0", "", "1.0", "\x00",
	})
}

// keyOrdersAsCompare fails for every pair of the corpus whose keys do not order as compare does, or that share a key (Q-API-429).
func keyOrdersAsCompare(t *testing.T, compare func(a, b string) int, key func(string) []byte, corpus []string) {
	t.Helper()
	for _, x := range corpus {
		for _, y := range corpus {
			if x == y {
				continue
			}
			kx, ky := key(x), key(y)
			if bytes.Equal(kx, ky) {
				t.Errorf("%q and %q share the key %x", x, y, kx)
				continue
			}
			c, k := compare(x, y), bytes.Compare(kx, ky)
			if (c < 0 && k >= 0) || (c > 0 && k <= 0) {
				t.Errorf("Compare(%q, %q) = %d, the keys %x and %x order %d", x, y, c, kx, ky, k)
			}
		}
	}
}

// TestR_NPM_050_AVersionWithoutItsRowNamesItsTarballsContent: the details name a version's content by its stored tarball's SHA-256, never
// by its name and version; a remote's version whose row is not written (its describe job has not run or failed) has nothing but that
// key and is incomplete, so the page takes the README and the manifest's facts from a copy of the identical tarball (api-and-ui.md
// R-API-029, ADR-805); a version without a stored tarball names no content. Unit tier, microseconds; no data.
func TestR_NPM_050_AVersionWithoutItsRowNamesItsTarballsContent(t *testing.T) {
	sum := bytes.Repeat([]byte{0xab}, 32)
	key := "sha256 " + strings.Repeat("ab", 32)
	described := detail(`{"license":"MIT"}`, "", nil)
	described.TarballSHA256 = sum
	port := &fakeViewPort{details: []rows.ViewDetail{described, {VersionID: 8, Undescribed: true, TarballSHA256: sum}, {VersionID: 9, Manifest: []byte(`{}`)}}}
	vs := []formats.ViewVersion{{ID: 7}, {ID: 8}, {ID: 9}}
	got, err := viewAdapter{}.Describe(context.Background(), fakePorts{port}, vs, formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := got[7]; d.ContentKey != key || d.Incomplete || !slices.Equal(d.Licenses, []string{"MIT"}) {
		t.Errorf("a described version: %+v", d)
	}
	if d := got[8]; d.ContentKey != key || !d.Incomplete || d.HasReadme || d.Metadata != nil {
		t.Errorf("a version without its row: %+v", d)
	}
	if d := got[9]; d.ContentKey != "" {
		t.Errorf("a version without a stored tarball names content %q", d.ContentKey)
	}
}

// R-SIG-084: the repository the version page and a remote's page link is the one the version's provenance is held to: read by the exact
// names repository and url, and none for a url named twice. Unit, documents below 100 bytes, microseconds.
func TestR_SIG_084_ThePagesLinkTheRepositoryTheCheckReads(t *testing.T) {
	const a, b = "https://github.com/acme/a", "https://github.com/acme/b"
	for name, tc := range map[string]struct{ manifest, want string }{
		"one member":                     {`{"repository":{"url":"` + a + `"}}`, a},
		"a member a decoder folds to it": {`{"repository":{"url":"` + a + `"},"repo\u017fitory":{"url":"` + b + `"}}`, a},
		"another letter case":            {`{"repository":{"url":"` + a + `"},"Repository":{"url":"` + b + `"}}`, a},
		"the other letter case alone":    {`{"Repository":{"url":"` + b + `"}}`, ""},
		"another letter case of its url": {`{"repository":{"url":"` + a + `","URL":"` + b + `"}}`, a},
		"a url named twice":              {`{"repository":{"url":"` + a + `","url":"` + b + `"}}`, ""},
		"a text":                         {`{"repository":"` + a + `"}`, a},
	} {
		t.Run(name, func(t *testing.T) {
			data, err := describeManifest(detail(tc.manifest, "", nil), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := data.Metadata["repositoryUrl"].(string); got != tc.want {
				t.Errorf("the version page links %q, want %q", got, tc.want)
			}
			var got string
			about := aboutOf(&remote.Parsed{Versions: map[string]json.RawMessage{"1.0.0": json.RawMessage(tc.manifest)}}, "1.0.0")
			for _, l := range about.Links {
				if l.Kind == discover.LinkRepository {
					got = l.URL
				}
			}
			if got != tc.want {
				t.Errorf("the remote's page links %q, want %q", got, tc.want)
			}
		})
	}
}

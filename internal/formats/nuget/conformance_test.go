package nuget

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/qname"
)

// nugetChanges are the writes of check 9: every hook and every route that changes package
// rows raises packages.rev_seq of the affected package.
func nugetChanges(f *Format) []formattest.ChangeCase {
	const id = "acme.widgets"
	pushTo := func(path, version string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			pkg, err := makeNupkg("Acme.Widgets", version)
			if err != nil {
				return err
			}
			body, ct, err := makeMultipart(pkg)
			if err != nil {
				return err
			}
			r, err := h.Serve(context.Background(), http.MethodPut, path, body, false, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
			if err == nil && r.Code != http.StatusCreated {
				err = fmt.Errorf("push %s to %s: status %d: %s", version, path, r.Code, r.Body.String())
			}
			return err
		}
	}
	push := func(version string) func(h *formattest.Host) error { return pushTo("v3/package", version) }
	serve := func(method, path string, want int) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			r, err := h.Serve(context.Background(), method, path, nil, false)
			if err == nil && r.Code != want {
				err = fmt.Errorf("%s %s: status %d: %s", method, path, r.Code, r.Body.String())
			}
			return err
		}
	}
	seed := func(steps ...func(h *formattest.Host) error) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, s := range steps {
				if err := s(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	deleteMode := func(h *formattest.Host) error {
		h.Repo().Config = []byte(`{"nuget":{"deleteMode":"delete"}}`)
		return nil
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	remove := func(paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodDelete, "v3/package/"+id+"/1.0.0", nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, "delete", paths...)
		}
	}
	symbols := func(version string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			pkg, err := newSnupkg("Acme.Widgets", version, snupkgSpec{entries: map[string]string{"lib/net8.0/Acme.Widgets.pdb": portablePDB}})
			if err != nil {
				return err
			}
			body, ct, err := makeMultipart(pkg)
			if err != nil {
				return err
			}
			r, err := h.Serve(context.Background(), http.MethodPut, "v3/symbolpackage", body, false, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
			if err == nil && r.Code != http.StatusCreated {
				err = fmt.Errorf("symbol push %s: status %d: %s", version, r.Code, r.Body.String())
			}
			return err
		}
	}
	return []formattest.ChangeCase{
		{Name: "a first push (OnCommit)", Package: id, Do: do(push("1.0.0"))},
		{Name: "a push through the v2 feed (OnCommit)", Package: id, Seed: push("1.0.0"), Do: do(pushTo("v2/", "1.1.0"))},
		{Name: "a push through the v2 feed's package address (OnCommit)", Package: id, Do: do(pushTo("v2/package/", "1.0.0"))},
		{Name: "an unlist through the v2 feed (DELETE in unlist mode)", Mark: true, Package: id, Seed: push("1.0.0"), Do: do(serve(http.MethodDelete, "v2/"+id+"/1.0.0", http.StatusNoContent))},
		{Name: "a later version (OnCommit)", Package: id, Seed: push("1.0.0"), Do: do(push("1.1.0"))},
		{Name: "an unlist (DELETE in unlist mode)", Mark: true, Package: id, Seed: push("1.0.0"), Do: do(serve(http.MethodDelete, "v3/package/"+id+"/1.0.0", http.StatusNoContent))},
		{Name: "a symbol push (OnCommit)", Package: id, Seed: push("1.0.0"), Do: do(symbols("1.0.0"))},
		{
			Name: "a relist (POST)", Mark: true, Package: id, Seed: seed(push("1.0.0"), serve(http.MethodDelete, "v3/package/"+id+"/1.0.0", http.StatusNoContent)),
			Do: do(serve(http.MethodPost, "v3/package/"+id+"/1.0.0", http.StatusOK)),
		},
		{
			Name: "a hard delete (DELETE in delete mode, OnItemsRemoved)", Package: id, Seed: seed(deleteMode, push("1.0.0"), push("1.1.0")),
			Do: do(serve(http.MethodDelete, "v3/package/"+id+"/1.0.0", http.StatusNoContent)),
		},
		{
			Name: "the removal of a package through the items (OnItemsRemoved)", Package: id, Seed: seed(push("1.0.0"), push("1.1.0")),
			Do: remove(NupkgPath(id, "1.0.0"), NuspecPath(id, "1.0.0")),
		},
		{
			Name: "the restore of a package from the trash (OnItemsRestored)", Package: id,
			Seed: seed(push("1.0.0"), push("1.1.0"), func(h *formattest.Host) error {
				return h.Remove(context.Background(), nil, "trash", NupkgPath(id, "1.0.0"), NuspecPath(id, "1.0.0"))
			}),
			Do: func(ctx context.Context, h *formattest.Host) error {
				return h.Restore(ctx, nil, NupkgPath(id, "1.0.0"), NuspecPath(id, "1.0.0"))
			},
		},
	}
}

// seedVersions stores a package at the versions, in this order, the way a push stores them: the
// package row and the version rows of the core through the writer of the Host, the NuGet row
// through the data port (the ingestion pipeline of R-NUGET-005 is WP3.1e; its Store calls are
// these two). The last version is the newest arrival.
func seedVersions(lowerID string, versions ...string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		store := h.FormatData(ID).(interface {
			InsertVersion(context.Context, formats.Tx, rows.VersionInput) error
		})
		ctx := context.Background()
		return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			pkg, _, err := w.EnsureLocked(ctx, h.Ref(), lowerID, lowerID)
			if err != nil {
				return err
			}
			for i, v := range versions {
				id, err := w.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v})
				if err != nil {
					return err
				}
				if err := store.InsertVersion(ctx, tx, rows.VersionInput{
					RepoID: h.Ref().ID, VersionID: int64(id), LowerID: lowerID, DeclaredID: lowerID, OriginalVersion: v, LowerVersion: v,
					PublishedAt: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC), PackageTypes: []string{"dependency"}, Metadata: []byte(`{}`),
				}); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// conformance is the fixture of the NuGet format for the kit (R-ARCH-010). Every check runs
// and none is skipped: the stored remote documents of check 4, the member documents of check 5
// (merge, R-NUGET-017), the crafted packages of check 6 (which the fill hook of the remote
// adapter reads as well, R-NUGET-015) and the view of check 11 are below; every content route has
// a case that serves it.
func conformance(f *Format) formattest.Fixture {
	feed := func(p string) string { return "v3/" + p }
	return formattest.Fixture{
		Held: "the archive a read returns holds what was charged for its entries (Q-NUGET-52770)",
		// The README is the text of a file inside the stored nupkg, which the view's port and the README route read (seedEmbedded).
		// What the format owes check 15 is the route of the README declared Wiki (routes.go) and a description search that finds no
		// version by it: the twin's rows carry the host's version ids and check 15 binds the host's repository (BindView).
		WikiSamples: []string{widgetsReadme},
		Signatures:  signatureCases(),
		GateCases:   gateCases(),
		Host: func() formattest.HostOptions {
			return formattest.HostOptions{
				Data: newDocStore(),
				// The vulnerability information is served while quader's NuGet data is complete (R-VULN-018).
				Vulnerabilities: newScanning(),
				// The push reads the shadowing verdict, and the search and the documents the scope of the caller, which is
				// the kit's: its Allow (R-AUTHZ-016).
				Resolver: conformanceResolver{shadowResolver: shadowResolver{out: formats.ShadowOutcome{Proceed: true}}},
				Subject:  authz.Subject{Kind: "user", ID: "11111111-1111-1111-1111-111111111111", Name: "alice"},
			}
		},
		Rejects: []string{
			"v3/flatcontainer/a/../index.json", "v3/flatcontainer/%2e%2e/index.json", "v3/flatcontainer/a%00b/index.json",
			"v3/flatcontainer/a%5cb/1.0.0/a.1.0.0.nupkg", "v3//flatcontainer/a/index.json", "v3/flatcontainer/a/./index.json",
			"v3/symbols/../etc/passwd", "v3/package/a/%2e%2e",
		},
		Paths: []formattest.PathCase{
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "acme.widgets/index.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme.widgets"}},
			{Path: "acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg", Want: formats.PathInfo{Kind: formats.Content, Package: "acme.widgets", Version: "1.2.3"}},
			{Path: "acme.widgets/1.2.3/acme.widgets.nuspec", Want: formats.PathInfo{Kind: formats.Content, Package: "acme.widgets", Version: "1.2.3"}},
			{Path: "acme.widgets/1.0.0-rc.1/acme.widgets.1.0.0-rc.1.snupkg", Want: formats.PathInfo{Kind: formats.Content, Package: "acme.widgets", Version: "1.0.0-rc.1"}},
			{Path: "acme.widgets/1.2.3/other.1.2.3.nupkg", Want: formats.PathInfo{Kind: formats.Content, Package: "acme.widgets"}},
			{Path: "acme.widgets/.registration/index.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme.widgets"}},
			{Path: ".nuget/index.json", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: ".symbols/acme.widgets.pdb/0123456789abcdef0123456789abcdefFFFFFFFF/acme.widgets.pdb", Want: formats.PathInfo{Kind: formats.Content, RoutingName: "acme.widgets"}},
		},
		Inspect:  formattest.InspectZip("acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg", "acme.widgets.nuspec"),
		Protocol: func(c string) string { return feed("flatcontainer/" + c) },
		Content: []formattest.ContentCase{
			{Name: "service index", Path: "v3/index.json"},
			{Name: "service index with a slash", Path: "v3/"},
			{Name: "service index without a slash", Path: "v3"},
			{Name: "version list", Path: feed("flatcontainer/acme.widgets/index.json"), Seed: seedWidgets},
			{Name: "package", Path: feed("flatcontainer/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg"), Seed: seedWidgets},
			{Name: "nuspec", Path: feed("flatcontainer/acme.widgets/1.2.3/acme.widgets.nuspec"), Seed: seedWidgets},
			{Name: "embedded icon", Path: feed("flatcontainer/acme.widgets/1.2.3/icon"), Seed: seedEmbedded},
			{Name: "embedded license", Path: feed("flatcontainer/acme.widgets/1.2.3/license"), Seed: seedEmbedded},
			{Name: "embedded readme", Path: feed("flatcontainer/acme.widgets/1.2.3/readme"), Seed: seedEmbedded},
			{Name: "registration index", Path: feed("registration-semver2/acme.widgets/index.json"), Seed: seedWidgets},
			{Name: "registration page", Path: feed("registration-gz/acme.widgets/page/1.0.0/2.0.0.json"), Seed: seedWidgets},
			{Name: "registration leaf", Path: feed("registration/acme.widgets/1.2.3.json"), Seed: seedWidgets},
			// Two versions in one version list and one registration index.
			{Name: "version list of two versions", Path: feed("flatcontainer/acme.widgets/index.json"), Seed: seedTwoWidgets},
			{Name: "registration index of two versions", Path: feed("registration-semver2/acme.widgets/index.json"), Seed: seedTwoWidgets},
			{Name: "search", Path: feed("search")},
			{Name: "vulnerability index", Path: feed("vulnerabilities/index.json")},
			{Name: "vulnerability page", Path: feed("vulnerabilities/quader.json")},
			{Name: "autocomplete", Path: feed("autocomplete")},
			{Name: "symbols", Path: feed("symbols/acme.widgets.pdb/0123456789abcdef0123456789abcdefFFFFFFFF/acme.widgets.pdb"), Seed: seedSymbols},
			// The v2 feed of the same packages (R-NUGET-040, R-NUGET-042, R-NUGET-044).
			{Name: "v2 service document", Path: "v2"},
			{Name: "v2 service document with a slash", Path: "v2/"},
			{Name: "v2 metadata", Path: "v2/$metadata"},
			{Name: "v2 versions of an ID", Path: "v2/FindPackagesById()?id='acme.widgets'", Seed: seedWidgets},
			{Name: "v2 versions of an ID in another casing", Path: "v2/FindPackagesById?id='Acme.Widgets'&semVerLevel=2.0.0", Seed: seedWidgets},
			{Name: "v2 one version", Path: "v2/Packages(Id='acme.widgets',Version='1.2.3')", Seed: seedWidgets},
			{Name: "v2 search", Path: "v2/Search()?$filter=IsLatestVersion&searchTerm='widgets'&$inlinecount=allpages", Seed: seedWidgets},
			{Name: "v2 list", Path: "v2/Packages()?$filter=IsLatestVersion", Seed: seedWidgets},
			{Name: "v2 list without parentheses", Path: "v2/Packages", Seed: seedWidgets},
			{Name: "v2 package", Path: "v2/package/acme.widgets/1.2.3", Seed: seedWidgets},
		},
		Changes: nugetChanges(f),
		Deprecation: &formattest.DeprecationFixture{
			Package: "acme.widgets", Version: "1.0.0", Deprecation: formats.Deprecation{Reasons: []string{"Legacy"}}, Seed: seedVersions("acme.widgets", "1.0.0"),
		},
		// Check 31 (R-STOR-019): a version with its .nuspec and its symbol package; the View fixture's versions hold no files.
		Copy: &formattest.CopyFixture{Package: "acme.widgets", Version: "1.0.0", Seed: seedCopy},
		// Check 36: a package pushed through its route, which the content cases' seeds are not; a deleted number is taken (R-NUGET-006).
		Again: &formattest.AgainFixture{
			First: pushSigned("Acme.Widgets", "1.0.0", signedCMS(false, 1)), Second: pushSigned("Acme.Widgets", "1.0.0", signedCMS(true, 0)),
		},
		// The package beside every content case's own, for check 21 (R-BAS-086): no case reads it.
		OtherPackage: &formattest.OtherPackage{Name: "newtonsoft.json", Seed: seedOtherPackage},
		Names: []formattest.NameCase{
			{Spellings: []string{"Acme.Widgets", "acme.widgets", "ACME.WIDGETS"}},
			{Spellings: []string{"Newtonsoft.Json", "newtonsoft.json"}},
		},
		// The arrival order is not the version order, so a Stored that sorts by version fails.
		Exposure: &formattest.ExposureFixture{
			Ranges:  []formattest.ExposureRange{{Range: "[1.0,2.0)", In: []string{"1.0", "1.9.9", "1.5.0-beta.1"}, Out: []string{"2.0", "0.9"}}},
			Refused: []string{"", "[1.0,2.0", "1.*"},
			// Check 35 (R-NUGET-034): the version list and the registration index of every hive, with 1.10.0 hidden; 2.0.0 is part of
			// 2.0.0-beta.1, and the remote's 2.0.0 holds the upper bound (Delivery).
			Documents: []string{
				"v3/flatcontainer/view.sample/index.json", "v3/registration/view.sample/index.json",
				"v3/registration-gz/view.sample/index.json", "v3/registration-semver2/view.sample/index.json",
				"v3/registration-semver2/view.sample/page/1.0.0/2.0.0.json", "v2/FindPackagesById()?id='view.sample'&semVerLevel=2.0.0",
			},
			Hidden: "1.10.0",
			// Check 35's remote case beside the Delivery fixture's, whose refused 2.0.0 is the upper bound a registration page's
			// address names: an upstream with 1.5.0 between the bounds, hidden.
			Remote: &formattest.ExposedRemote{
				Upstream: upstreamHost,
				Remote: func() *formattest.MemRemote {
					docs := registrationUpstream([]string{"1.0.0", "1.5.0", "2.0.0"}, 64, true)
					docs[PackageDocumentPath("acme.widgets")] = []byte(`{"versions":["1.0.0","1.5.0","2.0.0"]}`)
					return &formattest.MemRemote{Docs: docs}
				},
				Package: "acme.widgets", Versions: []string{"1.0.0", "1.5.0", "2.0.0"}, Hidden: "1.5.0",
				Documents: []string{
					"v3/registration/acme.widgets/page/1.0.0/2.0.0.json", "v3/registration-gz/acme.widgets/page/1.0.0/2.0.0.json",
					"v3/registration-semver2/acme.widgets/page/1.0.0/2.0.0.json",
				},
			},
		},
		View: &formattest.ViewFixture{
			Versions:    []string{"1.0.0", "1.10.0", "1.2.0", "2.0.0-beta.1", "2.0.0"},
			Package:     "view.sample",
			Prereleases: []string{"2.0.0-beta.1"},
			Lines: map[string]formattest.Line{
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.10.0": {Major: "1", Minor: "10", Patch: "0"},
				"1.2.0": {Major: "1", Minor: "2", Patch: "0"}, "2.0.0-beta.1": {Major: "2", Minor: "0", Patch: "0"},
				"2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// How NuGet's restore reads a dependency's range (R-API-086, Q-API-490): intervals, a bare minimum, a pre-release only for
			// a range with a pre-release bound.
			Ranges: []formattest.RangeCase{
				{Range: "[1.0,2.0)", Version: "1.10.0", Want: formats.RangeHolds},
				{Range: "[1.0,2.0)", Version: "2.0.0-beta.1", Want: formats.RangeOutside},
				{Range: "[2.0.0-beta.0,3.0)", Version: "2.0.0-beta.1", Want: formats.RangeHolds},
				{Range: "2.0", Version: "1.2.0", Want: formats.RangeOutside},
				{Range: "", Version: "1.0.0", Want: formats.RangeHolds},
				{Range: "1.*", Version: "1.0.0", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: seedVersions("view.sample", "1.0.0", "1.10.0", "1.2.0", "2.0.0-beta.1", "2.0.0"),
		},
		OptionNames: []string{"--password", "--store-password-in-clear-text", "-Password", "ClearTextPassword", " password: ", "QUADER_TOKEN"},
		Remote:      remoteFixture(),
		Delivery:    deliveryFixture(),
		// Check 28 (R-REPO-065, Q-NUGET-124): the registration leaf and the .nuspec of 2.0.0, beside the HEAD of its .nupkg through
		// either feed.
		Probes: []string{
			"v3/registration-semver2/acme.widgets/2.0.0.json", "v3/flatcontainer/acme.widgets/2.0.0/acme.widgets.nuspec",
			"v2/package/acme.widgets/2.0.0",
		},
		// Check 28 (R-REPO-041): the fixture's upstream is a v3 feed, whose package a remote checks by its declared identity alone, so a
		// package of other bytes with the same identity is stored.
		Unchecked: map[string]string{
			"acme.widgets/2.0.0/acme.widgets.2.0.0.nupkg": "a v3 feed announces no digest of a package; the remote checks its id and version alone (H-35)",
		},
		Catalogue: catalogueFixture(),
		Merge:     mergeFixture(),
		Discovery: discoveryFixture(),
	}
}

// discoveryFixture are the service indexes of check 6 (R-ARCH-025): one in the shape nuget.org serves,
// and crafted ones that must be refused - an address with user info, a scheme that is no web
// scheme, a relative address, an index that lacks the package content resource among 20,000
// others, a resource whose type nests 100,000 deep.
func discoveryFixture() []formattest.DiscoveryCase {
	const index = `{"version":"3.0.0","resources":[
	 {"@id":"https://api.nuget.test/v3-flatcontainer/","@type":"PackageBaseAddress/3.0.0"},
	 {"@id":"https://api.nuget.test/v3/registration5-gz-semver2/","@type":"RegistrationsBaseUrl/3.6.0"},
	 {"@id":"https://search.nuget.test/query","@type":"SearchQueryService/3.5.0"}]}`
	with := func(content string) []byte {
		return []byte(`{"resources":[{"@id":"` + content + `","@type":"PackageBaseAddress/3.0.0"},{"@id":"https://h.test/r/","@type":"RegistrationsBaseUrl/3.6.0"}]}`)
	}
	many := make([]byte, 0, 20_000*60)
	many = append(many, `{"resources":[`...)
	for i := range 20_000 {
		if i > 0 {
			many = append(many, ',')
		}
		many = append(many, fmt.Sprintf(`{"@id":"https://h.test/%d/","@type":"Other/%d"}`, i, i)...)
	}
	many = append(many, `]}`...)
	deep := `{"resources":[{"@id":"https://h.test/c/","@type":` + strings.Repeat("[", 100_000) + strings.Repeat("]", 100_000) + `}]}`
	return []formattest.DiscoveryCase{
		{Name: "a service index in the shape nuget.org serves", Doc: []byte(index), Valid: true},
		{Name: "an address with user info", Doc: with("https://user:secret@h.test/c/")},
		{Name: "a scheme that is no web scheme", Doc: with("file:///etc/")},
		{Name: "a relative address", Doc: with("/c/")},
		{Name: "20,000 resources without the package content", Doc: many},
		{Name: "a type nested 100,000 deep", Doc: []byte(deep)},
	}
}

// deliveryFixture is the fixture of check 23 (R-NUGET-035): an upstream with its service index, the version list, an inlined
// registration and the packages of 1.0.0 and 2.0.0 of acme.widgets; the documents that list versions are the version list and the
// registration index of every hive. The packages are real ones, which the fill of check 28 reads (R-NUGET-015).
func deliveryFixture() *formattest.DeliveryFixture {
	packages := map[string][]byte{}
	for _, v := range []string{"1.0.0", "2.0.0"} {
		b, err := makeNupkg("Acme.Widgets", v)
		if err != nil {
			panic(err)
		}
		packages[NupkgPath("acme.widgets", v)] = b
		packages[NuspecPath("acme.widgets", v)] = []byte("<package/>")
	}
	return &formattest.DeliveryFixture{
		Remote: func() *formattest.MemRemote {
			docs := registrationUpstream([]string{"1.0.0", "2.0.0"}, 64, true)
			docs[PackageDocumentPath("acme.widgets")] = []byte(`{"versions":["1.0.0","2.0.0"]}`)
			docs[canonDiscovery+"/"+indexFile] = []byte(upstreamIndex)
			return &formattest.MemRemote{Docs: docs, Artifacts: maps.Clone(packages)}
		},
		Seed: func(h *formattest.Host) error {
			h.FormatData(ID).(*docStore).bind(h)
			return nil
		},
		Package: "acme.widgets", Refused: "2.0.0", Kept: "1.0.0",
		Documents: []string{
			"v3/flatcontainer/acme.widgets/index.json", "v3/registration/acme.widgets/index.json",
			"v3/registration-gz/acme.widgets/index.json", "v3/registration-semver2/acme.widgets/index.json",
		},
		Queries:      []string{"v3/search?q=acme.widgets", "v3/autocomplete?q=acme.widgets"},
		Artifact:     "v3/flatcontainer/acme.widgets/2.0.0/acme.widgets.2.0.0.nupkg",
		KeptArtifact: "v3/flatcontainer/acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg",
		// Check 24 (R-NUGET-015, Q-REPO-494): the upstream dropped 2.0.0, whose package the remote cached; the version list and the
		// registration of every hive list it still.
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote {
				docs := registrationUpstream([]string{"1.0.0"}, 64, true)
				docs[PackageDocumentPath("acme.widgets")] = []byte(`{"versions":["1.0.0"]}`)
				return &formattest.MemRemote{Docs: docs, Artifacts: maps.Clone(packages)}
			},
			Hold: func(h *formattest.Host) error {
				ds, ok := h.FormatData(ID).(*docStore)
				if !ok {
					return fmt.Errorf("the host's NuGet data port is %T, no twin", h.FormatData(ID))
				}
				st := ds.Store
				v := version.MustParse("2.0.0")
				st.Seed(rows.VersionInput{
					RepoID: h.Ref().ID, VersionID: 9002, LowerID: "acme.widgets", DeclaredID: "Acme.Widgets", OriginalVersion: "2.0.0",
					LowerVersion: v.URLForm(), SortKey: v.SortKey(), FullVersion: v.FullNormalized(), PackageTypes: []string{"dependency"},
					Metadata: []byte(`{}`), Origin: rows.OriginCache, PublishedAt: time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
				})
				return nil
			},
			Lists: []string{
				"v3/flatcontainer/acme.widgets/index.json", "v3/registration/acme.widgets/index.json",
				"v3/registration-gz/acme.widgets/index.json", "v3/registration-semver2/acme.widgets/index.json",
			},
		},
	}
}

// upstreamHost is the origin of the remote repository of the kit's check 4.
const upstreamHost = "https://api.upstream.test"

// remoteFixture is the fixture of check 4: the stored documents of a remote repository as the
// upstream serves them. Their package content addresses are on the upstream's host, and none
// may be left in the rendered document.
func remoteFixture() *formattest.RemoteFixture {
	const (
		content = upstreamHost + "/v3-flatcontainer/acme.widgets/"
		reg     = upstreamHost + "/v3/registration/acme.widgets/"
	)
	leaf := func(version string) string {
		return `{"@id":"` + reg + version + `.json","@type":"Package","catalogEntry":{"@id":"` + reg + version + `.json",` +
			`"id":"Acme.Widgets","version":"` + version + `","listed":true,"published":"2026-10-01T10:00:00Z","authors":"Acme",` +
			`"description":"Widgets","packageContent":"` + content + version + `/acme.widgets.` + version + `.nupkg",` +
			`"dependencyGroups":[{"targetFramework":"net8.0","dependencies":[{"id":"Acme.Core","range":"[1.0.0, )","registration":"` + upstreamHost + `/v3/registration/acme.core/index.json"}]}]},` +
			`"packageContent":"` + content + version + `/acme.widgets.` + version + `.nupkg","registration":"` + reg + `index.json"}`
	}
	index := `{"@id":"` + reg + `index.json","count":1,"items":[{"@id":"` + reg + `index.json#page/1.0.0/1.1.0","count":2,"lower":"1.0.0","upper":"1.1.0",` +
		`"items":[` + leaf("1.0.0") + `,` + leaf("1.1.0-beta.1") + `]}]}`
	page := `{"@id":"` + reg + `page/1.0.0/1.1.0.json","count":1,"lower":"1.0.0","upper":"1.0.0","items":[` + leaf("1.0.0") + `]}`
	return &formattest.RemoteFixture{
		Upstream: upstreamHost,
		Docs: []formattest.RemoteDoc{
			{Name: "registration index", Path: "acme.widgets/.registration/index.json", Request: "v3/registration-semver2/acme.widgets/index.json", Variant: documentVariant, Body: []byte(index)},
			{Name: "registration page", Path: "acme.widgets/.registration/page/1.0.0/1.0.0.json", Request: "v3/registration-semver2/acme.widgets/page/1.0.0/1.0.0.json", Variant: documentVariant, Body: []byte(page)},
			{Name: "version list", Path: "acme.widgets/index.json", Request: "v3/flatcontainer/acme.widgets/index.json", Variant: documentVariant, Body: []byte(`{"versions":["1.0.0","1.1.0-beta.1"]}`)},
		},
		DownloadLinks: func(doc []byte) []string {
			var out []string
			var walk func(v any)
			walk = func(v any) {
				switch x := v.(type) {
				case map[string]any:
					for k, e := range x {
						if s, ok := e.(string); ok && (k == "packageContent" || k == "registration" || k == "@id") {
							out = append(out, s)
							continue
						}
						walk(e)
					}
				case []any:
					for _, e := range x {
						walk(e)
					}
				}
			}
			var v any
			if json.Unmarshal(doc, &v) == nil {
				walk(v)
			}
			return out
		},
	}
}

// conformanceResolver answers the shadowing check of the push and the read scope of the search.
type conformanceResolver struct {
	shadowResolver
}

// ReadScope is the kit's scope of the request's Host: every row while its Allow is nil, row by row and path by path once a
// check refuses targets with it.
func (r conformanceResolver) ReadScope(ctx context.Context, rq *formats.Request, keys []qname.Repo) (formats.ReadScope, error) {
	return formattest.Resolver{}.ReadScope(ctx, rq, keys)
}

// seedWidgets stores version 1.2.3 of acme.widgets with its files, the state the content cases
// of the documents and the files read.
func seedWidgets(h *formattest.Host) error {
	st := h.FormatData(ID).(*docStore)
	st.bind(h)
	if err := st.commit(h, "acme.widgets", registrationVersion("Acme.Widgets", "1.2.3", true, `{"description":"Widget primitives."}`)); err != nil {
		return err
	}
	putFiles(h)
	return nil
}

// seedSymbols stores version 1.2.3 of acme.widgets with the PDB its indexed symbol package holds (R-NUGET-021): the extracted
// file as an item and its key in the twin, as the job nuget-symbol-index leaves them.
func seedSymbols(h *formattest.Host) error {
	if err := seedWidgets(h); err != nil {
		return err
	}
	st := h.FormatData(ID).(*docStore)
	path := "acme.widgets/1.2.3/.symbols/lib/net8.0/Acme.Widgets.pdb"
	h.PutItem(path, "application/octet-stream", []byte("BSJB-kit"))
	st.AddSymbolFile(h.Ref().ID, "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb",
		rows.SymbolFile{LowerID: "acme.widgets", LowerVersion: "1.2.3", Path: path, Kind: "portable", Checksum: make([]byte, 32)})
	return nil
}

// widgetsReadme is the README of the package seedEmbedded stores, the fixture's wiki sample (R-NUGET-024, R-AUTHZ-034).
const widgetsReadme = "# Acme.Widgets readme"

// seedEmbedded stores version 1.2.3 of acme.widgets as a package that embeds an icon, a license file and a README (R-NUGET-024): the
// version row with the metadata the .nuspec gives, the .nupkg as the item and, in the twin, its bytes and its README's text, where the
// database store reads the object store.
func seedEmbedded(h *formattest.Host) error {
	st := h.FormatData(ID).(*docStore)
	st.bind(h)
	pkg, err := makeNupkg("Acme.Widgets", "1.2.3",
		withEntry("icon.png", []byte("\x89PNG\r\n\x1a\n-kit")), withEntry("LICENSE.txt", []byte("MIT")),
		withEntry("README.md", []byte(widgetsReadme)))
	if err != nil {
		return err
	}
	meta := `{"description":"Widget primitives.","icon":"icon.png","readme":"README.md","license":{"type":"file","value":"LICENSE.txt"}}`
	if err := st.commit(h, "acme.widgets", registrationVersion("Acme.Widgets", "1.2.3", true, meta)); err != nil {
		return err
	}
	h.PutItem(NupkgPath("acme.widgets", "1.2.3"), "application/zip", pkg)
	st.PutPackage(pkg)
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "acme.widgets")
	for _, v := range vs {
		if v.Version == "1.2.3" {
			st.SetReadme(int64(v.ID), widgetsReadme)
		}
	}
	return err
}

// seedOtherPackage stores version 13.0.3 of newtonsoft.json, the package check 21 seeds beside every case's own (R-BAS-086).
func seedOtherPackage(h *formattest.Host) error {
	st := h.FormatData(ID).(*docStore)
	st.bind(h)
	return st.commit(h, "newtonsoft.json", registrationVersion("Newtonsoft.Json", "13.0.3", true, `{"description":"Json for .NET."}`))
}

// seedTwoWidgets stores versions 1.2.3 and 1.3.0 of acme.widgets, for the documents that list more than one version.
func seedTwoWidgets(h *formattest.Host) error {
	if err := seedWidgets(h); err != nil {
		return err
	}
	return h.FormatData(ID).(*docStore).commit(h, "acme.widgets", registrationVersion("Acme.Widgets", "1.3.0", true, `{"description":"Widget primitives, the next one."}`))
}

// TestR_ARCH_010_NoCheckIsSkipped: every check of the kit runs over NuGet (E3.3); a skip added to
// the fixture later fails here, since the kit reports a skipped check as skipped, not as failed.
func TestR_ARCH_010_NoCheckIsSkipped(t *testing.T) {
	if s := conformance(New()).Skip; len(s) != 0 {
		t.Fatalf("the NuGet fixture skips %v", s)
	}
}

// TestR_ARCH_010_Conformance runs the conformance kit over the NuGet format: all eleven
// checks run, none is skipped (E3.3).
func TestR_ARCH_010_Conformance(t *testing.T) {
	f := New()
	formattest.Run(t, f, conformance(f))
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

package hex

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// fetched stores a file of the kit's package as the engine stores a fetch: a tarball inspected, a documentation as it came.
func fetched(t *testing.T, h *formattest.Host, path, media string, body []byte) {
	t.Helper()
	ctx, p := context.Background(), formats.Path{Path: path}
	var in *formats.Inspection
	if (remoteAdapter{}).InspectsFill(p) {
		var err error
		if in, err = (remoteAdapter{}).InspectFill(ctx, formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}, p, formattest.Spool(body)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Fill(ctx, p, media, body, in); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// TestR_HEX_017_AHeldReleaseHasItsDocumentationAndDependencies: whichever a client fetches first, the documentation and the tarball a
// remote stored of a release belong to one version, as a local's do (R-HEX-013), so that a copy takes both; the version's dependencies are
// written with it (R-API-086); and a removal of the tarball takes the documentation along. A tarball of a few hundred bytes.
func TestR_HEX_017_AHeldReleaseHasItsDocumentationAndDependencies(t *testing.T) {
	ctx := context.Background()
	tb, docs := TarballPath(kitPackage, kitKept), DocsPath(kitPackage, kitKept)
	page := hextest.Docs([2]string{"index.html", "<h1>core</h1>"})
	for name, order := range map[string][]string{"the tarball first": {tb, docs}, "the documentation first": {docs, tb}} {
		t.Run(name, func(t *testing.T) {
			h := remoteHost(t, kitRemote(kitKept, kitRefused))
			for _, p := range order {
				if p == tb {
					fetched(t, h, tb, MediaTarball, kitTarball(kitKept))
				} else {
					fetched(t, h, docs, MediaDocs, page)
				}
			}
			_, ver, found := h.VersionRows(kitPackage, kitKept)
			if !found {
				t.Fatal("the release has no version")
			}
			for _, p := range order {
				if it, ok, err := h.Items().Stat(ctx, h.Ref(), formats.Path{Path: p}); err != nil || !ok || it.Version != ver.ID {
					t.Errorf("%s belongs to version %d (%t, %v), want %d", p, it.Version, ok, err, ver.ID)
				}
			}
			tw := h.FormatData(ID).(*twin)
			if r, _, _ := tw.Release(ctx, nil, h.Ref().ID, kitPackage, kitKept); !r.Stored || r.DocsItem == 0 {
				t.Errorf("the release's row: %+v, want both files held", r)
			}
			if vs, _ := tw.ViewVersions(ctx, []int64{int64(ver.ID)}, false); len(vs) != 1 {
				t.Errorf("the dependencies of version %d were not written", ver.ID)
			}
			rq, err := h.NewRequest(ctx, http.MethodGet, tb, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Remove(ctx, rq, "delete", tb); err != nil {
				t.Fatal(err)
			}
			if _, ok, _ := h.Items().Stat(ctx, h.Ref(), formats.Path{Path: docs}); ok {
				t.Error("the documentation stays when its release's tarball goes")
			}
		})
	}
	t.Run("the documentation of a release the upstream dropped meanwhile is not stored", func(t *testing.T) {
		h := remoteHost(t, kitRemote(kitKept))
		if _, err := h.Fill(ctx, formats.Path{Path: DocsPath(kitPackage, "9.9.9")}, MediaDocs, page, nil); errs.KindOf(err) != errs.Unavailable {
			t.Errorf("%v, want 503", err)
		}
	})
}

// document is an answer's text: a registry file's payload, any other body as it is; "" for a 404.
func document(t *testing.T, h *formattest.Host, p string) string {
	t.Helper()
	r, err := get(h, p)
	if err != nil || r.Code != http.StatusOK && r.Code != http.StatusNotFound {
		t.Fatalf("%s: %v, %d", p, err, r.Code)
	}
	if r.Code == http.StatusNotFound {
		return ""
	}
	if strings.HasPrefix(p, "api/") {
		return r.Body.String()
	}
	z, err := gzip.NewReader(bytes.NewReader(r.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestR_HEX_025_ARemoteServesWhatTheRuleAndThePermissionAdmit: on a remote that holds two releases with their documentation, an endpoint
// whose rule admits `~> 1.2.0` hides the other release from names, versions, the package, its information, its tarball and its
// documentation, and a caller who may not read the package finds none of them. In-memory host, tarballs of a few hundred bytes.
func TestR_HEX_025_ARemoteServesWhatTheRuleAndThePermissionAdmit(t *testing.T) {
	held := func(t *testing.T, allow func(formats.Target) error) *formattest.Host {
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote, o.Allow = formats.Remote, kitUpstream, kitRemote(kitKept, kitRefused), allow
		h := formattest.NewHost(New(), o)
		if err := filled(h); err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{kitKept, kitRefused} {
			fetched(t, h, TarballPath(kitPackage, v), MediaTarball, kitTarball(v))
			fetched(t, h, DocsPath(kitPackage, v), MediaDocs, hextest.Docs([2]string{"index.html", v}))
		}
		return h
	}
	docs := []string{pathVersions, PackagePath(kitPackage), "api/packages/" + kitPackage}

	h := held(t, nil)
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
		Enabled: true, Packages: authz.PatternLists{Include: []string{kitPackage}}, Versions: authz.VersionLists{Range: new("~> 1.2.0")},
	})
	for _, p := range docs {
		if d := document(t, h, p); !strings.Contains(d, kitKept) || strings.Contains(d, kitRefused) {
			t.Errorf("%s on the endpoint names %q, want %s alone", p, d, kitKept)
		}
	}
	for _, p := range []string{TarballPath(kitPackage, kitRefused), DocsPath(kitPackage, kitRefused), "api/packages/" + kitPackage + "/releases/" + kitRefused} {
		if r, err := get(h, p); err != nil || r.Code != http.StatusNotFound {
			t.Errorf("%s on the endpoint: %v, %d, want 404", p, err, r.Code)
		}
	}
	for _, p := range []string{TarballPath(kitPackage, kitKept), DocsPath(kitPackage, kitKept)} {
		if r, err := get(h, p); err != nil || r.Code == http.StatusNotFound {
			t.Errorf("%s on the endpoint: %v, %d, want it served", p, err, r.Code)
		}
	}

	h = held(t, func(x formats.Target) error {
		if x.Package == kitPackage {
			return authz.NotFound()
		}
		return nil
	})
	for _, p := range append(docs, pathNames, TarballPath(kitPackage, kitKept), DocsPath(kitPackage, kitKept)) {
		if d := document(t, h, p); strings.Contains(d, kitPackage) {
			t.Errorf("%s names the package to a caller who may not read it: %q", p, d)
		}
	}
}

// TestR_HEX_017_AReleaseTheUpstreamReplacedGoesWithItsTarball: when the upstream's verified Package names another outer checksum for a
// release whose tarball the remote holds, the fill removes the tarball (its documentation and version go by the storage hook), records
// proxy.upstream_replaced with both checksums and lists the upstream's release; a Package checked with keys the remote no longer holds is
// refused with a 503 and changes nothing. Two tarballs of a few hundred bytes, under 0.1 s.
func TestR_HEX_017_AReleaseTheUpstreamReplacedGoesWithItsTarball(t *testing.T) {
	ctx := context.Background()
	h := remoteHost(t, kitRemote(kitKept, kitRefused))
	tw := h.FormatData(ID).(*twin)
	fetched(t, h, TarballPath(kitPackage, kitKept), MediaTarball, kitTarball(kitKept))
	rebuilt := hextest.Build(hextest.Spec{Name: kitPackage, Version: kitKept, Description: "Rebuilt.", Requirements: []string{"jason ~> 1.4"}})
	pkg := registry.Package{Name: kitPackage, Repository: repoName, Releases: []registry.Release{
		hextest.ReleaseOf(rebuilt, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)),
	}}
	settings, err := json.Marshal(kitSettings())
	if err != nil {
		t.Fatal(err)
	}
	prep, err := fillOf(h, string(settings), PackagePath(kitPackage), http.Header{}, kitSigner().File(registry.ResourcePackage, pkg.Marshal()))
	if err != nil {
		t.Fatal(err)
	}
	var dropped []string
	fill := func(drop func(context.Context, ...string) error) error {
		return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			_, err := New().Remote().OnFill(ctx, tx, formats.FillEvent{
				Repo: h.Ref(), Prepared: prep, FetchedAt: time.Now(), Packages: w, Data: tw, DropFiles: drop,
			})
			return err
		})
	}

	tw.settings = json.RawMessage(`{"upstreamPublicKey":"another"}`)
	if err := fill(nil); errs.KindOf(err) != errs.Unavailable || len(tw.replaced) != 0 {
		t.Errorf("a Package checked with keys the remote no longer holds: %v, %d events, want 503 and none", err, len(tw.replaced))
	}
	tw.settings = settings
	if err := fill(nil); errs.KindOf(err) != errs.Internal {
		t.Errorf("a replacement whose fill cannot remove the tarball: %v, want 500", err)
	}
	if err := fill(func(_ context.Context, paths ...string) error {
		dropped = append(dropped, paths...)
		tw.release(h.Ref().ID, kitPackage, kitKept)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{TarballPath(kitPackage, kitKept)}; !slices.Equal(dropped, want) {
		t.Errorf("removed %v, want %v", dropped, want)
	}
	held, listed := sha256.Sum256(kitTarball(kitKept)), sha256.Sum256(rebuilt)
	if len(tw.replaced) != 1 || tw.replaced[0].Held != held || tw.replaced[0].Listed != listed || tw.replaced[0].Version != kitKept {
		t.Errorf("events %+v, want one of %s naming both checksums", tw.replaced, kitKept)
	}
	if rs, _ := tw.UpstreamReleases(ctx, h.Ref().ID, kitPackage); len(rs) != 1 || rs[0].OuterChecksum != listed {
		t.Errorf("listed %+v, want the upstream's release", rs)
	}
}

// TestR_HEX_016_AChangeOfTheKeysDropsTheKeyLists: the cleanup of a remote's documents keeps the upstream's key lists, which the next list
// is held to; the drop after a change of the keys (RemovedDocuments.Evidence) takes them and the rows of the dropped Packages, even when no
// document was stored. Under 0.1 s.
func TestR_HEX_016_AChangeOfTheKeysDropsTheKeyLists(t *testing.T) {
	ctx := context.Background()
	h := remoteHost(t, kitRemote(kitKept))
	tw := h.FormatData(ID).(*twin)
	drop := func(evidence bool, docs ...formats.RemovedDocument) {
		t.Helper()
		if err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return (remoteAdapter{}).DropDocumentRows(ctx, tx, formats.RemovedDocuments{Repo: h.Ref(), Documents: docs, Packages: w, Data: tw, Evidence: evidence})
		}); err != nil {
			t.Fatal(err)
		}
	}
	tw.lists[h.Ref().ID] = rows.KeyLists{Intermediate: []byte("list")}
	drop(false, formats.RemovedDocument{Path: formats.Path{Path: pathNames}})
	if l, _ := tw.KeyLists(ctx, h.Ref().ID); l.Intermediate == nil {
		t.Error("the cleanup took the key lists")
	}
	drop(true)
	if l, _ := tw.KeyLists(ctx, h.Ref().ID); l.Intermediate != nil {
		t.Error("a change of the keys left the key lists")
	}
	drop(true, formats.RemovedDocument{Path: formats.Path{Path: PackagePath(kitPackage)}})
	if _, found, _ := tw.UpstreamPackage(ctx, h.Ref().ID, kitPackage); found {
		t.Error("a change of the keys left the package's row")
	}
}

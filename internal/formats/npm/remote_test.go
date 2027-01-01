package npm

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // dist.shasum is a SHA-1
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
)

// scriptedRemote is a remote engine whose answers a test sets.
type scriptedRemote struct {
	formats.RemoteFetcher
	ensure   func(path string) (*formats.RemoteDocument, formats.Currency, error)
	ensured  []string
	metadata func(path string) (*formats.RemoteDocument, error)
	artifact func(p formats.Path, expected formats.Digests, w http.ResponseWriter) error
	// probes are the probes the handlers told the fake of (R-REPO-065).
	probes []formats.Probe
}

func (s *scriptedRemote) Probed(_ context.Context, _ *formats.Request, p formats.Probe) {
	s.probes = append(s.probes, p)
}

func (s *scriptedRemote) EnsureCurrent(_ context.Context, _ *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, formats.Currency, error) {
	s.ensured = append(s.ensured, p.Path+" "+variant)
	return s.ensure(p.Path)
}

func (s *scriptedRemote) Metadata(_ context.Context, _ *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, error) {
	return s.metadata(p.Path)
}

func (s *scriptedRemote) Artifact(_ context.Context, _ *formats.Request, p formats.Path, expected formats.Digests, w http.ResponseWriter) error {
	return s.artifact(p, expected, w)
}

func remoteHost(t *testing.T, eng formats.RemoteFetcher) (*formattest.Host, *npmtest.Store, *Format) {
	t.Helper()
	f := New()
	twin := npmtest.New()
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: twin, Remote: eng})
	return h, twin, f
}

func shasumOf(s string) string {
	sum := sha1.Sum([]byte(s)) //nolint:gosec // dist.shasum is a SHA-1
	return hex.EncodeToString(sum[:])
}

func sriOf(s string) string {
	sum := sha512.Sum512([]byte(s))
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func TestR_NPM_024_TheRemoteClassIsRegisteredWithItsAdapter(t *testing.T) {
	f := New()
	d := f.Descriptor()
	for _, c := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		if !d.Supports(c) {
			t.Errorf("the format does not list class %s", c)
		}
	}
	if err := formats.Validate(f); err != nil {
		t.Fatal(err)
	}
}

func TestR_NPM_024_UpstreamRequests(t *testing.T) {
	a := New().Remote()
	rc := formats.RemoteContext{Upstream: mustURL(t, "https://registry.example.org/")}
	for _, c := range []struct{ path, want string }{
		{"lodash", "https://registry.example.org/lodash"},
		{"@acme/ui", "https://registry.example.org/@acme%2Fui"},
		{"@acme/ui/-/ui-1.0.0.tgz", "https://registry.example.org/@acme/ui/-/ui-1.0.0.tgz"},
	} {
		req, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: c.path}, "full")
		if err != nil || req.URL.String() != c.want {
			t.Errorf("%s: %v %v, want %s", c.path, req, err, c.want)
		}
	}
	if _, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: "-/ping"}, ""); err == nil {
		t.Error("a protocol operation was mapped to an upstream request")
	}
	x := a
	if !x.ExpectsType(formats.Path{Path: "lodash"}, "application/json") || x.ExpectsType(formats.Path{Path: "lodash"}, "text/html") ||
		!x.ExpectsType(formats.Path{Path: "lodash/-/lodash-1.0.0.tgz"}, "application/octet-stream") {
		t.Error("the expected media types")
	}
}

// A fill hook of a tarball would refuse old versions of the public registry that clients install: Q-NPM-142 has the count, and the
// conditions under which the choice is opened again.
func TestR_NPM_025_ARemoteStoresATarballWithoutReadingIt(t *testing.T) {
	fill := formats.CapabilitiesOf(New()).Remote.Fill
	for _, p := range []string{"lodash/-/lodash-1.0.0.tgz", "@acme/ui/-/ui-1.0.0.tgz"} {
		if fill != nil && fill.InspectsFill(formats.Path{Path: p}) {
			t.Errorf("the remote inspects %s before it stores it", p)
		}
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func upstreamBody(name string, modified string, versions ...string) []byte {
	vs := map[string]any{}
	times := map[string]string{"created": "2020-01-01T00:00:00.000Z"}
	if modified != "" {
		times["modified"] = modified
	}
	for _, v := range versions {
		vs[v] = map[string]any{"name": name, "version": v, "dist": map[string]any{"tarball": "https://registry.example.org/" + name + "/-/" + name + "-" + v + ".tgz", "integrity": sriOf(name + v), "shasum": shasumOf(name + v)}}
	}
	b, _ := json.Marshal(map[string]any{"name": name, "versions": vs, "time": times})
	return b
}

func TestR_NPM_024_PrepareFillChecksTheDocumentAndRecordsOnlyForeignTarballURLs(t *testing.T) {
	a := New().Remote()
	rc := formats.RemoteContext{Upstream: mustURL(t, "https://registry.example.org/")}
	body := upstreamBody("lodash", "2024-01-01T00:00:00.000Z", "1.0.0", "2.0.0")
	prep, err := a.PrepareFill(context.Background(), rc, formats.Path{Path: "lodash"}, "full", bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	if len(prep.Mappings) != 0 {
		t.Errorf("documents that name the default URLs record %d mappings", len(prep.Mappings))
	}
	foreign := bytes.ReplaceAll(body, []byte("https://registry.example.org/lodash/-/lodash-2.0.0.tgz"), []byte("https://cdn.example.net/blobs/2.tgz"))
	prep, err = a.PrepareFill(context.Background(), rc, formats.Path{Path: "lodash"}, "full", bytes.NewReader(foreign), int64(len(foreign)))
	if err != nil || len(prep.Mappings) != 1 || prep.Mappings[0].Path.Path != "lodash/-/lodash-2.0.0.tgz" || prep.Mappings[0].Upstream != "https://cdn.example.net/blobs/2.tgz" {
		t.Errorf("mappings = %+v, %v", prep.Mappings, err)
	}
	bad := upstreamBody("impostor", "", "1.0.0")
	_, err = a.PrepareFill(context.Background(), rc, formats.Path{Path: "lodash"}, "full", bytes.NewReader(bad), int64(len(bad)))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeNPMInvalidUpstreamDocument {
		t.Errorf("err = %v", err)
	}
}

// fill runs OnFill for a document the way the engine does.
func fill(t *testing.T, f *Format, twin *npmtest.Store, body []byte, ev formats.FillEvent) (formats.FillDecision, formats.Prepared) {
	t.Helper()
	rc := formats.RemoteContext{Upstream: mustURL(t, "https://registry.example.org/")}
	prep, err := f.Remote().PrepareFill(context.Background(), rc, formats.Path{Path: "react"}, "full", bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	ev.Repo = formats.RepoRef{ID: 9, Name: qr("npm-remote"), Class: formats.Remote, Format: ID}
	ev.Path, ev.Variant, ev.Prepared, ev.Data = formats.Path{Path: "react"}, "full", prep, twin
	if ev.Packages == nil {
		ev.Packages = &fakeWriter{}
	}
	decision, err := f.Remote().OnFill(context.Background(), nil, ev)
	if err != nil {
		t.Fatal(err)
	}
	return decision, prep
}

// TestR_SIG_006_ARegistrysKeysStoredWithOtherContentAreAnnounced: a fill of the keys document that stores other content, the first
// included, has the remote's signatures checked again; the stored content again and a version's attestations do not. Unit, microseconds.
func TestR_SIG_006_ARegistrysKeysStoredWithOtherContentAreAnnounced(t *testing.T) {
	for name, c := range map[string]struct {
		path   string
		stored [32]byte
		want   []int64
	}{
		"the first":                {KeysPath, [32]byte{}, []int64{9}},
		"other content":            {KeysPath, [32]byte{2}, []int64{9}},
		"the same content":         {KeysPath, [32]byte{1}, nil},
		"a version's attestations": {AttestationsPrefix + "react@1.0.0", [32]byte{2}, nil},
	} {
		twin := npmtest.New()
		d, err := New().Remote().OnFill(context.Background(), nil, formats.FillEvent{
			Repo: formats.RepoRef{ID: 9}, Path: formats.Path{Path: c.path}, Digest: [32]byte{1}, StoredDigest: c.stored, Data: twin,
		})
		if err != nil || d != formats.FillByFetchTime || !slices.Equal(twin.StoredKeys, c.want) {
			t.Errorf("%s: %v, %v, announced for %v, want %v", name, d, err, twin.StoredKeys, c.want)
		}
	}
}

func TestR_NPM_024_OnFillRecordsAFillAndKeepsTheNewerDocument(t *testing.T) {
	f := New()
	twin := npmtest.New()
	met := boundMetrics(t, f, formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: twin}), "it/npm-remote")
	stale := func() float64 {
		return counted(t, met, "quader_npm_stale_upstream_documents_total", "repo", "it/npm-remote")
	}
	t0 := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	newer := upstreamBody("react", "2026-10-30T11:00:00.000Z", "18.0.0", "18.1.0", "19.0.0")
	older := upstreamBody("react", "2026-10-30T10:00:00.000Z", "18.0.0", "18.1.0")

	// A first fill records every version; it asks the core to store the document.
	w := &fakeWriter{}
	if d, _ := fill(t, f, twin, older, formats.FillEvent{Digest: [32]byte{1}, FetchedAt: t0, Packages: w}); d != formats.FillByFetchTime {
		t.Fatal("a first fill keeps nothing")
	}
	if len(twin.Fills) != 1 || len(twin.Fills[0].Versions) != 2 {
		t.Fatalf("fills = %+v", twin.Fills)
	}
	// R-REPO-020: the signal names the package, so the merged documents of other packages stay.
	if want := "metadata_changed:" + catalog.PackageChanged(9, "react"); len(w.notes) != 1 || w.notes[0] != want {
		t.Errorf("the refresh with new content signals %v, want once %q", w.notes, want)
	}

	// The newer document replaces it, and the version the older one lacked is recorded.
	fill(t, f, twin, newer, formats.FillEvent{Digest: [32]byte{2}, FetchedAt: t0.Add(time.Second)})
	if len(twin.Fills) != 2 {
		t.Fatalf("the newer document was not recorded: %d fills", len(twin.Fills))
	}

	// A fill that carries the older document and was fetched later: the stale-copy rule
	// (R-NPM-024) keeps the stored document, renews its freshness and changes no row.
	keep, _ := fill(t, f, twin, older, formats.FillEvent{Digest: [32]byte{1}, FetchedAt: t0.Add(2 * time.Second)})
	if keep != formats.FillKeepStored || len(twin.Fills) != 2 {
		t.Errorf("a stale copy was stored: decision %v, %d fills", keep, len(twin.Fills))
	}
	if vs, _, _ := twin.ViewStored(context.Background(), 9, "react", true, 10, false); !slices.Contains(vs, "19.0.0") {
		t.Errorf("the versions %v: the stale copy marked 19.0.0 removed", vs)
	}
	if got := stale(); got != 1 {
		t.Errorf("quader_npm_stale_upstream_documents_total = %v after one stale copy, want 1", got)
	}

	// Documents of one time.modified are ordered by fetch time (R-REPO-026): the format
	// records nothing for the fill that loses that comparison.
	keep, _ = fill(t, f, twin, upstreamBody("react", "2026-10-30T11:00:00.000Z", "18.0.0"), formats.FillEvent{
		Digest: [32]byte{3}, FetchedAt: t0.Add(500 * time.Millisecond),
	})
	if keep != formats.FillKeepStored || len(twin.Fills) != 2 {
		t.Errorf("a fill the core discards was recorded: decision %v, %d fills", keep, len(twin.Fills))
	}
	if got := stale(); got != 1 {
		t.Errorf("a fill that lost on fetch time counted as a stale copy: %v", got)
	}

	// A later time.modified outranks the fetch time: the document an edge answered after
	// the stored entry was fetched is the newer one, so the entry is told to take it.
	keep, _ = fill(t, f, twin, upstreamBody("react", "2026-10-30T12:00:00.000Z", "18.0.0", "18.1.0", "19.0.0", "19.1.0"), formats.FillEvent{
		Digest: [32]byte{5}, FetchedAt: t0.Add(500 * time.Millisecond),
	})
	if keep != formats.FillReplaceStored || len(twin.Fills) != 3 {
		t.Errorf("a newer document fetched earlier: decision %v, %d fills", keep, len(twin.Fills))
	}

	// The upstream drops 18.1.0: it is marked, and keeps its record (a version nobody cached is not served any more).
	fill(t, f, twin, upstreamBody("react", "2026-10-30T14:00:00.000Z", "18.0.0", "19.0.0"), formats.FillEvent{
		Digest: [32]byte{4}, FetchedAt: t0.Add(20 * time.Second),
	})
	vs, _, _ := twin.ViewStored(context.Background(), 9, "react", true, 10, false)
	if facts, _ := twin.TarballFacts(context.Background(), 9, "react", "18.1.0"); !facts.Known || slices.Contains(vs, "18.1.0") {
		t.Errorf("18.1.0 = %+v, versions served %v", facts, vs)
	}
	// 18.1.0 and 19.1.0 left the document: both are counted.
	if got := counted(t, met, "quader_npm_removed_upstream_versions_total", "repo", "it/npm-remote"); got != 2 {
		t.Errorf("quader_npm_removed_upstream_versions_total = %v, want 2", got)
	}

	// time.modified orders the documents of one upstream address. Of two addresses the one fetched later is stored, whatever each says
	// (Q-REPO-206370).
	kept := len(twin.Fills)
	keep, _ = fill(t, f, twin, upstreamBody("react", "2026-10-30T10:00:00.000Z", "18.0.0", "20.0.0"), formats.FillEvent{
		Digest: [32]byte{6}, FetchedAt: t0.Add(30 * time.Second), Upstream: "https://other.example/",
	})
	if keep != formats.FillByFetchTime || len(twin.Fills) != kept+1 {
		t.Errorf("a later document of another address with an older time.modified: decision %v, %d fills", keep, len(twin.Fills)-kept)
	}
	keep, _ = fill(t, f, twin, upstreamBody("react", "2026-10-30T15:00:00.000Z", "18.0.0"), formats.FillEvent{
		Digest: [32]byte{7}, FetchedAt: t0.Add(25 * time.Second),
	})
	if keep != formats.FillKeepStored || len(twin.Fills) != kept+1 {
		t.Errorf("an earlier document of the address before with a newer time.modified: decision %v, %d fills", keep, len(twin.Fills)-kept)
	}
	if got := stale(); got != 1 {
		t.Errorf("a document of another address counted as a stale copy: %v", got)
	}
}

// requestFor builds a request for a path of the remote repository the host serves.
func requestFor(t *testing.T, h *formattest.Host, path string) *formats.Request {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rq
}

// TestR_NPM_025_TheGateRevalidatesOnlyForATarballThatIsNotCached: a cached tarball is served as cached, whatever the upstream deleted
// since (R-NPM-026, Q-REPO-494); for one that is not cached, a document that is not current or does not know the version is
// revalidated first, and a recorded version's digests decide when the upstream cannot be asked.
func TestR_NPM_025_TheGateRevalidatesOnlyForATarballThatIsNotCached(t *testing.T) {
	ctx := context.Background()
	eng := &scriptedRemote{}
	h, twin, f := remoteHost(t, eng)
	gate := f.Remote().(formats.FactsGate)
	met := boundMetrics(t, f, h, h.Ref().Name.String())
	revalidations := func(outcome string) float64 {
		return counted(t, met, "quader_npm_tarball_document_revalidations_total", "repo", h.Ref().Name.String(), "outcome", outcome)
	}
	path := formats.Path{Path: "evil/-/evil-1.0.1.tgz"}
	rq := requestFor(t, h, "evil/-/evil-1.0.1.tgz")

	record := func(listed bool) {
		vs := []string{"1.0.0"}
		if listed {
			vs = append(vs, "1.0.1")
		}
		body := upstreamBody("evil", "2026-10-30T11:00:00.000Z", vs...)
		rc := formats.RemoteContext{Upstream: mustURL(t, "https://registry.example.org/")}
		prep, err := f.Remote().PrepareFill(ctx, rc, formats.Path{Path: "evil"}, "full", bytes.NewReader(body), int64(len(body)))
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Remote().OnFill(ctx, nil, formats.FillEvent{
			Repo: h.Ref(), Path: formats.Path{Path: "evil"}, Variant: "full", Prepared: prep, Data: twin, Packages: &fakeWriter{},
			FetchedAt: time.Now(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a version the repository has no record of asks the upstream for the document first", func(t *testing.T) {
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			record(true)
			twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: true})
			return &formats.RemoteDocument{}, formats.Revalidated, nil
		}
		d, err := f.Remote().BeforeArtifact(ctx, h, rq, path)
		if err != nil {
			t.Fatal(err)
		}
		if len(eng.ensured) != 1 || eng.ensured[0] != "evil full" {
			t.Errorf("ensured = %v", eng.ensured)
		}
		if !bytes.Equal(d.SHA512[:8], mustDigest(sriOf("evil1.0.1"))[:8]) {
			t.Errorf("the announced digest is not the document's: %x", d.SHA512)
		}
		if d.SHA1 != nil {
			t.Errorf("R-NPM-025: the shasum is announced next to the sha512: %x", d.SHA1)
		}
	})
	t.Run("a current document is not asked again", func(t *testing.T) {
		eng.ensured = nil
		if _, err := f.Remote().BeforeArtifact(ctx, h, rq, path); err != nil || len(eng.ensured) != 0 {
			t.Errorf("err %v, ensured %v", err, eng.ensured)
		}
	})
	t.Run("an expired document is revalidated, and a version it stopped listing keeps its digests", func(t *testing.T) {
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: false})
		eng.ensured = nil
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			record(false)
			twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: true})
			return &formats.RemoteDocument{}, formats.Revalidated, nil
		}
		d, err := f.Remote().BeforeArtifact(ctx, h, rq, path)
		if err != nil || len(eng.ensured) != 1 || !bytes.Equal(d.SHA512[:8], mustDigest(sriOf("evil1.0.1"))[:8]) {
			t.Errorf("err %v, ensured %v, digest %x", err, eng.ensured, d.SHA512)
		}
		if got := revalidations("revalidated"); got != 2 {
			t.Errorf("%v revalidations counted, want this one and the first", got)
		}
	})
	t.Run("a cached tarball is served on the rows read with it and asks nothing, recorded or not", func(t *testing.T) {
		eng.ensured = nil
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			t.Fatal("the upstream was asked before a cached tarball was served")
			return nil, 0, nil
		}
		for _, v := range []string{"1.0.1", "7.7.7"} {
			p := formats.Path{Path: "evil/-/evil-" + v + ".tgz"}
			key := f.ServeFactsKey(h.Ref(), p)
			facts, _ := twin.TarballFacts(ctx, h.Ref().ID, "evil", v)
			have := formats.ServeFacts{Key: key, NPMRemote: formats.ServeNPMRemoteFacts{Known: facts.Known, Integrity: facts.Integrity, Shasum: facts.Shasum}}
			if _, _, err := gate.BeforeArtifactWith(ctx, h, requestFor(t, h, p.Path), p, have); err != nil {
				t.Errorf("%s: %v", v, err)
			}
		}
	})
	t.Run("when the upstream cannot be asked, a recorded version's digests decide and an unknown one gets the engine's error", func(t *testing.T) {
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: false})
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			return nil, 0, errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline, "offline")
		}
		if _, err := f.Remote().BeforeArtifact(ctx, h, rq, path); err != nil {
			t.Errorf("a recorded version was refused because the upstream is down: %v", err)
		}
		_, err := f.Remote().BeforeArtifact(ctx, h, requestFor(t, h, "evil/-/evil-7.7.7.tgz"), formats.Path{Path: "evil/-/evil-7.7.7.tgz"})
		if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable {
			t.Errorf("err = %v", err)
		}
		// The recorded version is counted unreachable; the unknown one ends in the engine's error and is not counted.
		if got, was := revalidations("unreachable"), revalidations("revalidated"); got != 1 || was != 2 {
			t.Errorf("unreachable %v, revalidated %v; want 1 and 2", got, was)
		}
	})
	t.Run("the cache view never contacts the upstream", func(t *testing.T) {
		eng.ensured = nil
		cv := requestFor(t, h, "evil/-/evil-7.7.7.tgz")
		cv.CacheView = true
		if _, err := f.Remote().BeforeArtifact(ctx, h, cv, formats.Path{Path: "evil/-/evil-7.7.7.tgz"}); errs.KindOf(err) != errs.NotFound || len(eng.ensured) != 0 {
			t.Errorf("err %v, ensured %v", err, eng.ensured)
		}
	})
	t.Run("a file that is no tarball is 404", func(t *testing.T) {
		_, err := f.Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: "evil/-/evil-1.0.0.sigstore"})
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound {
			t.Errorf("err = %v", err)
		}
	})
}

// TestR_NPM_026_RefusingRemovedVersionsTheGateRevalidatesAndAppliesTheMarks: with serveRemovedVersions false every tarball waits
// for a current document, and a version the upstream stopped listing or a package it withdrew is 404, cached or not (Q-NPM-13).
func TestR_NPM_026_RefusingRemovedVersionsTheGateRevalidatesAndAppliesTheMarks(t *testing.T) {
	ctx := context.Background()
	eng := &scriptedRemote{}
	h, twin, f := remoteHost(t, eng)
	gate := f.Remote()
	path := formats.Path{Path: "evil/-/evil-1.0.1.tgz"}
	rq := requestFor(t, h, "evil/-/evil-1.0.1.tgz")

	record := func(listed bool) {
		vs := []string{"1.0.0"}
		if listed {
			vs = append(vs, "1.0.1")
		}
		body := upstreamBody("evil", "2026-10-30T11:00:00.000Z", vs...)
		rc := formats.RemoteContext{Upstream: mustURL(t, "https://registry.example.org/")}
		prep, err := f.Remote().PrepareFill(ctx, rc, formats.Path{Path: "evil"}, "full", bytes.NewReader(body), int64(len(body)))
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Remote().OnFill(ctx, nil, formats.FillEvent{
			Repo: h.Ref(), Path: formats.Path{Path: "evil"}, Variant: "full", Prepared: prep, Data: twin, Packages: &fakeWriter{},
			FetchedAt: time.Now(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a version the repository has no record of asks the upstream for the document first", func(t *testing.T) {
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			record(true)
			twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: true, RefuseRemoved: true})
			return &formats.RemoteDocument{}, formats.Revalidated, nil
		}
		d, err := gate.BeforeArtifact(ctx, h, rq, path)
		if err != nil {
			t.Fatal(err)
		}
		if len(eng.ensured) != 1 || eng.ensured[0] != "evil full" {
			t.Errorf("ensured = %v", eng.ensured)
		}
		if !bytes.Equal(d.SHA512[:8], mustDigest(sriOf("evil1.0.1"))[:8]) {
			t.Errorf("the announced digest is not the document's: %x", d.SHA512)
		}
		if d.SHA1 != nil {
			t.Errorf("R-NPM-025: the shasum is announced next to the sha512: %x", d.SHA1)
		}
	})
	t.Run("a current document is not asked again", func(t *testing.T) {
		eng.ensured = nil
		if _, err := gate.BeforeArtifact(ctx, h, rq, path); err != nil || len(eng.ensured) != 0 {
			t.Errorf("err %v, ensured %v", err, eng.ensured)
		}
	})
	t.Run("an expired document is revalidated, and a version it stopped listing is 404", func(t *testing.T) {
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: false, RefuseRemoved: true})
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			record(false)
			twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: true, RefuseRemoved: true})
			return &formats.RemoteDocument{}, formats.Revalidated, nil
		}
		_, err := gate.BeforeArtifact(ctx, h, rq, path)
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound {
			t.Errorf("err = %v, want 404", err)
		}
	})
	t.Run("the removed version stays 404 without another upstream request while the document is current", func(t *testing.T) {
		eng.ensured = nil
		_, err := gate.BeforeArtifact(ctx, h, rq, path)
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || len(eng.ensured) != 0 {
			t.Errorf("err = %v, ensured %v", err, eng.ensured)
		}
	})
	t.Run("the default serveRemovedVersions keeps it served", func(t *testing.T) {
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: true})
		if _, err := gate.BeforeArtifact(ctx, h, rq, path); err != nil {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("a gone package is 404", func(t *testing.T) {
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: true, DocGone: true, RefuseRemoved: true})
		_, err := gate.BeforeArtifact(ctx, h, requestFor(t, h, "evil/-/evil-1.0.0.tgz"), formats.Path{Path: "evil/-/evil-1.0.0.tgz"})
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("when the upstream cannot be asked the stored marks decide", func(t *testing.T) {
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: false, RefuseRemoved: true})
		eng.ensure = func(string) (*formats.RemoteDocument, formats.Currency, error) {
			return nil, 0, errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline, "offline")
		}
		if _, err := gate.BeforeArtifact(ctx, h, requestFor(t, h, "evil/-/evil-1.0.0.tgz"), formats.Path{Path: "evil/-/evil-1.0.0.tgz"}); err != nil {
			t.Errorf("a recorded version was refused because the upstream is down: %v", err)
		}
		// A version nobody recorded cannot be decided: the error of the engine stands.
		_, err := gate.BeforeArtifact(ctx, h, requestFor(t, h, "evil/-/evil-7.7.7.tgz"), formats.Path{Path: "evil/-/evil-7.7.7.tgz"})
		if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("the cache view never contacts the upstream", func(t *testing.T) {
		eng.ensured = nil
		twin.SetRemoteState(npmtest.RemoteState{DocStored: true, DocCurrent: false, RefuseRemoved: true})
		cv := requestFor(t, h, "evil/-/evil-1.0.0.tgz")
		cv.CacheView = true
		if _, err := gate.BeforeArtifact(ctx, h, cv, formats.Path{Path: "evil/-/evil-1.0.0.tgz"}); err != nil || len(eng.ensured) != 0 {
			t.Errorf("err %v, ensured %v", err, eng.ensured)
		}
	})
	t.Run("a file that is no tarball is 404", func(t *testing.T) {
		_, err := gate.BeforeArtifact(ctx, h, rq, formats.Path{Path: "evil/-/evil-1.0.0.sigstore"})
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound {
			t.Errorf("err = %v", err)
		}
	})
}

func mustDigest(integrity string) []byte {
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(integrity, "sha512-"))
	return raw
}

// TestR_NPM_026_ServeCheckOfARemoteRepositoryAppliesTheSwitch: a cached tarball of a version the upstream no longer lists is served
// with the default serveRemovedVersions (Q-REPO-494) and refused with the switch false.
func TestR_NPM_026_ServeCheckOfARemoteRepositoryAppliesTheSwitch(t *testing.T) {
	h, twin, f := remoteHost(t, &scriptedRemote{})
	body := upstreamBody("evil", "2026-10-30T11:00:00.000Z", "1.0.0")
	rc := formats.RemoteContext{Upstream: mustURL(t, "https://registry.example.org/")}
	prep, err := f.Remote().PrepareFill(context.Background(), rc, formats.Path{Path: "evil"}, "full", bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Remote().OnFill(context.Background(), nil, formats.FillEvent{Repo: h.Ref(), Path: formats.Path{Path: "evil"}, Variant: "full", Prepared: prep, Data: twin, Packages: &fakeWriter{}, FetchedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	item := func(p string) formats.ItemRef { return formats.ItemRef{Repo: h.Ref(), Path: p} }
	check := func(p string) error {
		return f.ServeCheck(context.Background(), h, h.Ref(), item(p), formats.ServeStored)
	}
	if err := check("evil/-/evil-1.0.0.tgz"); err != nil {
		t.Errorf("a listed version: %v", err)
	}
	if err := check("evil/-/evil-9.9.9.tgz"); err != nil {
		t.Errorf("a version nobody recorded is not withdrawn: %v", err)
	}
	// 1.0.0 disappears from the document.
	body = upstreamBody("evil", "2026-10-30T12:00:00.000Z", "1.1.0")
	prep, _ = f.Remote().PrepareFill(context.Background(), rc, formats.Path{Path: "evil"}, "full", bytes.NewReader(body), int64(len(body)))
	if _, err := f.Remote().OnFill(context.Background(), nil, formats.FillEvent{Repo: h.Ref(), Path: formats.Path{Path: "evil"}, Variant: "full", Prepared: prep, Data: twin, Packages: &fakeWriter{}, FetchedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := check("evil/-/evil-1.0.0.tgz"); err != nil {
		t.Errorf("a version the upstream removed: %v", err)
	}
	// With serveRemovedVersions false the stored marks refuse it (R-NPM-026).
	twin.SetRemoteState(npmtest.RemoteState{RefuseRemoved: true})
	if err := check("evil/-/evil-1.0.0.tgz"); err == nil {
		t.Error("a removed version is served although serveRemovedVersions is false")
	}
	if err := check("evil/-/evil-1.1.0.tgz"); err != nil {
		t.Errorf("a listed version with serveRemovedVersions false: %v", err)
	}
	if err := check("evil"); err != nil {
		t.Errorf("a document is no item to check: %v", err)
	}
}

func TestR_NPM_001_AWriteToARemoteRepositoryAnswersClassNotWritable(t *testing.T) {
	f := New()
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/npm/npm-remote/lodash", nil)
		f.WriteError(w, r, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "A remote repository does not serve this request.",
			errs.WithAllow("GET", "HEAD"), errs.WithExtension("repositoryClass", "remote")))
		var b map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
		if w.Code != 405 || b["code"] != "npm_class_not_writable" || w.Header().Get("Allow") != "GET, HEAD" || !strings.Contains(b["error"], "remote repository") {
			t.Errorf("%s: %d %v %q", method, w.Code, b, w.Header().Get("Allow"))
		}
	}
	// A virtual repository's 405 keeps its own code.
	w := httptest.NewRecorder()
	f.WriteError(w, httptest.NewRequest(http.MethodPut, "/x", nil), errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget, "no target", errs.WithExtension("repositoryClass", "virtual")))
	if !strings.Contains(w.Body.String(), "no_deploy_target") {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestR_NPM_025_AnErrorOfTheEngineKeepsItsCacheStatus(t *testing.T) {
	f := New()
	w := httptest.NewRecorder()
	f.WriteError(w, httptest.NewRequest(http.MethodGet, "/x", nil),
		errs.E(errs.NotFound, errs.CodeNotFound, "gone", errs.WithHeader("Cache-Status", "quader; hit; detail=negative")))
	if w.Header().Get("Cache-Status") != "quader; hit; detail=negative" {
		t.Errorf("headers = %v", w.Header())
	}
}

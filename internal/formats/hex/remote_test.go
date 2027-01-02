package hex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// remoteHost is a remote of the kit's upstream, its Package filled.
func remoteHost(t *testing.T, up *formattest.MemRemote) *formattest.Host {
	t.Helper()
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	h := formattest.NewHost(New(), o)
	if err := filled(h); err != nil {
		t.Fatal(err)
	}
	return h
}

// fillOf runs PrepareFill of a document under settings over the twin, as the engine hands it the document AcceptResponse wrapped.
func fillOf(h *formattest.Host, settings string, path string, header http.Header, body []byte) (formats.Prepared, error) {
	resp := &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}
	ra, p := New().Remote(), formats.Path{Path: path}
	if err := (remoteAdapter{}).AcceptResponse(p, resp); err != nil {
		return formats.Prepared{}, err
	}
	doc, err := io.ReadAll(resp.Body)
	if err != nil {
		return formats.Prepared{}, err
	}
	// The remote holds the settings the file is checked with, which OnFill reads again (Q-HEX-110).
	h.FormatData(ID).(*twin).settings = json.RawMessage(settings)
	rc := formats.RemoteContext{Repo: h.Repo(), Settings: []byte(settings), Data: h.FormatData(ID)}
	return ra.PrepareFill(context.Background(), rc, p, "", bytes.NewReader(doc), int64(len(doc)))
}

// put runs OnFill of what a fill prepared.
func put(t *testing.T, h *formattest.Host, prep formats.Prepared) {
	t.Helper()
	err := h.Write(context.Background(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
		_, err := New().Remote().OnFill(context.Background(), tx, formats.FillEvent{
			Repo: h.Ref(), Prepared: prep, FetchedAt: time.Now(), Packages: w, Data: h.FormatData(ID),
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// isNames says that a fill's Data is the one of names, which writes no row.
func isNames(data any) bool {
	_, ok := data.(*namesFill)
	return ok
}

func jsonText(s string) string { return `"` + strings.ReplaceAll(s, "\n", `\n`) + `"` }

// refusedAs holds an error to a 502 of the code whose sentence holds the words, and, where a bound is named, to its mark.
func refusedAs(t *testing.T, what string, err error, code, words string, bound errs.BoundKey) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != code || !strings.Contains(e.Detail, words) {
		t.Errorf("%s: %v, want 502 %s saying %q", what, err, code, words)
		return
	}
	if b, marked := errs.BoundOf(err); marked != (bound != errs.BoundKey{}) || marked && b.Key != bound {
		t.Errorf("%s: the bound %+v (%t), want %q", what, b, marked, bound)
	}
}

// TestR_HEX_016_NothingOfAPackageIsStoredBeforeEveryCheckPassed: with root keys the key lists, the signature and the freshness of a package
// and the package and the repository it names are checked, with one public key the RSA signature and the names; each failure is a 502 whose
// sentence names the file and the fault, and each bound carries its mark. One upstream's keys made for the test; files of a few hundred
// bytes, but for the two past a bound, 17 MiB of zeros in 17 KiB and two million fields in 4 KiB.
func TestR_HEX_016_NothingOfAPackageIsStoredBeforeEveryCheckPassed(t *testing.T) {
	up, other := kitSigner(), hextest.NewSigner()
	now := time.Now()
	soon, year := now.Add(time.Hour), now.Add(300*24*time.Hour)
	rooted, keyed := `{"upstreamRootKeys":`+jsonText(up.RootKeysPEM())+`}`, `{"upstreamPublicKey":`+jsonText(up.PublicKeyPEM())+`}`
	path := PackagePath(kitPackage)
	good := upstreamPackage(kitKept, kitRefused)
	payload := good.Marshal()
	renamed, elsewhere, wide := good, good, good
	renamed.Name, elsewhere.Repository = "other_core", "acme"
	wide.Unknown = append([]byte{0xfa, 0x7f, 0x81, 0x80, 0x04}, make([]byte, 65537)...)
	fresh := func(p []byte) http.Header { return http.Header{"X-Hex-Freshness": {up.FreshnessOf(p, soon)}} }
	file := func(p []byte) []byte { return up.File(registry.ResourcePackage, p) }

	h := formattest.NewHost(New(), func() formattest.HostOptions {
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, &formattest.MemRemote{}
		return o
	}())
	const lists, unverifiedCode = "keys/", errs.CodeHexUpstreamUnverified

	_, err := fillOf(h, rooted, path, fresh(payload), file(payload))
	refusedAs(t, "a package before any key list", err, unverifiedCode, "keys/intermediate", errs.BoundKey{})
	for _, c := range []struct {
		what, path string
		body       []byte
		words      string
	}{
		{"an intermediate list of other root keys", pathKeysIntermediate, other.IntermediateList(4, year), "hex.upstreamRootKeys"},
		{"an expired intermediate list", pathKeysIntermediate, up.IntermediateList(4, now.Add(-time.Hour)), "expired at"},
		{"an intermediate list valid for years", pathKeysIntermediate, up.IntermediateList(4, now.Add(9000*time.Hour*2)), "longer than a Hex client accepts"},
	} {
		_, err := fillOf(h, rooted, c.path, http.Header{}, c.body)
		refusedAs(t, c.what, err, unverifiedCode, c.words, errs.BoundKey{})
	}
	for _, l := range []struct {
		path string
		body []byte
	}{{pathKeysIntermediate, up.IntermediateList(4, year)}, {pathKeysSigning, up.SigningList(7, now.Add(30*24*time.Hour))}} {
		prep, err := fillOf(h, rooted, l.path, http.Header{}, l.body)
		if err != nil {
			t.Fatalf("%s: %v", l.path, err)
		}
		put(t, h, prep)
	}
	_, err = fillOf(h, rooted, pathKeysSigning, http.Header{}, up.SigningList(6, now.Add(30*24*time.Hour)))
	refusedAs(t, "an older signing list", err, unverifiedCode, "older than one this remote read before", errs.BoundKey{})
	_, err = fillOf(h, rooted, pathKeysSigning, http.Header{}, up.SigningList(7, now.Add(31*24*time.Hour)))
	refusedAs(t, "another signing list of the same version", err, unverifiedCode, "other contents", errs.BoundKey{})
	_, err = fillOf(h, rooted, pathKeysSigning, http.Header{}, other.SigningList(8, now.Add(30*24*time.Hour)))
	refusedAs(t, "a signing list of another repository", err, unverifiedCode, "not signed by a key of its keys/intermediate", errs.BoundKey{})
	_, err = fillOf(h, rooted, pathKeysSigning, http.Header{}, make([]byte, registry.KeyListBytes+1))
	refusedAs(t, "a key list past its bound", err, errs.CodeUpstreamItemTooLarge, lists, errs.BoundHexKeyListBytes)

	otherFile := other.File(registry.ResourcePackage, payload)
	names := up.File(registry.ResourceNames, payload)
	for _, c := range []struct {
		what   string
		header http.Header
		body   []byte
		words  string
	}{
		{"a package of another repository's keys", fresh(payload), otherFile, "not signed by a key of its own key lists"},
		{"a file signed as another resource", fresh(payload), names, "not signed by a key of its own key lists"},
		{"a package without freshness", http.Header{}, file(payload), "no proof that it is current"},
		{"the freshness of another file", fresh([]byte("x")), file(payload), "no proof that it is current"},
		{"an expired freshness", http.Header{"X-Hex-Freshness": {up.FreshnessOf(payload, now.Add(-time.Hour))}}, file(payload), "was current until"},
		{"another package's file", fresh(renamed.Marshal()), file(renamed.Marshal()), `the package "other_core"`},
		{"another repository's file", fresh(elsewhere.Marshal()), file(elsewhere.Marshal()), "hex.upstreamRepositoryName"},
		{"what is no registry file", fresh(payload), []byte("<html>"), "not signed"},
	} {
		_, err := fillOf(h, rooted, path, c.header, c.body)
		refusedAs(t, c.what, err, unverifiedCode, c.words, errs.BoundKey{})
	}
	many := append(good.Marshal(), bytes.Repeat([]byte{0x78, 0x00}, 2_000_001)...)
	for _, c := range []struct {
		what    string
		payload []byte
		body    []byte
		bound   errs.BoundKey
	}{
		{"a package past 16 MiB", nil, registry.Gzip(make([]byte, 17<<20)), errs.BoundHexUpstreamBytes},
		{"a package of two million fields", many, file(many), errs.BoundHexUpstreamFields},
		{"a package with 64 KiB of unknown fields", wide.Marshal(), file(wide.Marshal()), errs.BoundHexUnknownBytes},
	} {
		_, err := fillOf(h, rooted, path, fresh(c.payload), c.body)
		refusedAs(t, c.what, err, errs.CodeUpstreamItemTooLarge, path, c.bound)
	}
	if _, found, _ := h.FormatData(ID).(*twin).UpstreamPackage(context.Background(), h.Ref().ID, kitPackage); found {
		t.Error("a refused package left a row")
	}

	for what, c := range map[string]struct {
		settings string
		header   http.Header
	}{"root keys": {rooted, fresh(payload)}, "one public key, which has no freshness": {keyed, http.Header{}}} {
		prep, err := fillOf(h, c.settings, path, c.header, file(payload))
		if got, ok := prep.Data.(*packageFill); err != nil || !ok || got.up.Name != kitPackage || len(got.up.Releases) != 2 {
			t.Errorf("with %s: %+v, %v", what, prep.Data, err)
		}
	}

	// names is held to the same checks and leaves nothing for a row (R-HEX-018).
	list, away := kitNames(), (&registry.Names{Repository: "acme"}).Marshal()
	if prep, err := fillOf(h, rooted, pathNames, fresh(list), up.File(registry.ResourceNames, list)); err != nil || !isNames(prep.Data) {
		t.Errorf("names: %+v, %v", prep.Data, err)
	} else {
		put(t, h, prep)
	}
	for _, c := range []struct {
		what   string
		header http.Header
		body   []byte
		words  string
	}{
		{"names of another repository's keys", fresh(list), other.File(registry.ResourceNames, list), "not signed by a key of its own key lists"},
		{"names without freshness", http.Header{}, up.File(registry.ResourceNames, list), "no proof that it is current"},
		{"another repository's names", fresh(away), up.File(registry.ResourceNames, away), "hex.upstreamRepositoryName"},
	} {
		_, err := fillOf(h, rooted, pathNames, c.header, c.body)
		refusedAs(t, c.what, err, unverifiedCode, c.words, errs.BoundKey{})
	}
	manyNames := append(kitNames(), many[len(good.Marshal()):]...)
	_, err = fillOf(h, rooted, pathNames, fresh(manyNames), up.File(registry.ResourceNames, manyNames))
	refusedAs(t, "names of two million fields", err, errs.CodeUpstreamItemTooLarge, "names", errs.BoundHexUpstreamFields)

	_, err = fillOf(h, keyed, path, http.Header{}, otherFile)
	refusedAs(t, "another repository's RSA key", err, unverifiedCode, "hex.upstreamPublicKey", errs.BoundKey{})
	_, err = fillOf(h, `{}`, path, http.Header{}, file(payload))
	refusedAs(t, "a remote without a key", err, unverifiedCode, "no key", errs.BoundKey{})
}

// TestR_HEX_016_AnAnswerIsTakenWithItsFreshnessAndWithoutItsValidators: a package's answer loses its length and validators, so that no 304
// renews it, and starts with its freshness; one that announces more than 16 MiB, and a key list of more than 64 KiB, is refused by its
// announcement, marked with the bound. No data.
func TestR_HEX_016_AnAnswerIsTakenWithItsFreshnessAndWithoutItsValidators(t *testing.T) {
	accept := remoteAdapter{}
	resp := &http.Response{
		StatusCode: http.StatusOK, ContentLength: 4, Body: io.NopCloser(strings.NewReader("file")),
		Header: http.Header{"Etag": {`"x"`}, "Last-Modified": {"y"}, "Content-Length": {"4"}, "X-Hex-Freshness": {"a", "b\nc"}},
	}
	if err := accept.AcceptResponse(formats.Path{Path: "packages/jason"}, resp); err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if freshness, file := splitFreshness(body); freshness != "a, b c" || string(file) != "file" {
		t.Errorf("the document %q reads as %q and %q", body, freshness, file)
	}
	if want := (http.Header{"X-Hex-Freshness": {"a", "b\nc"}}); !maps.EqualFunc(resp.Header, want, func(a, b []string) bool { return reflect.DeepEqual(a, b) }) || resp.ContentLength != -1 {
		t.Errorf("the headers left %v, the length %d", resp.Header, resp.ContentLength)
	}
	for path, bound := range map[string]errs.BoundKey{
		"packages/jason": errs.BoundUpstreamDocumentBytes, pathNames: errs.BoundUpstreamDocumentBytes, pathKeysSigning: errs.BoundHexKeyListBytes,
	} {
		big := &http.Response{StatusCode: http.StatusOK, ContentLength: 17 << 20, Header: http.Header{}, Body: http.NoBody}
		refusedAs(t, path, accept.AcceptResponse(formats.Path{Path: path}, big), errs.CodeUpstreamItemTooLarge, path, bound)
	}
}

// TestR_HEX_016_HexPmsPackageIsServedUnderQuadersNameAndKey: a Package with everything hex.pm writes (a retirement, advisories, a
// dependency's repository, a requirement of an older grammar, fields Quader does not know, a release without a time) is served as rendered
// from its rows: signed with the remote's key, repository hexpm, dependencies without a repository, requirements as written, unknown
// fields kept, advisories left out, a release Elixir reads no version of left out. A Package of five releases, about 1 KB.
func TestR_HEX_016_HexPmsPackageIsServedUnderQuadersNameAndKey(t *testing.T) {
	msg := upstreamPackage(kitKept)
	first := msg.Releases[0]
	unknown := []byte{0xfa, 0x01, 0x02, 'h', 'i'}
	of := func(version string, change func(r *registry.Release)) registry.Release {
		r := first
		r.Version, r.Dependencies = version, nil
		change(&r)
		return r
	}
	msg.Unknown = unknown
	msg.Releases = append(msg.Releases,
		of("0.9.0", func(r *registry.Release) {
			r.PublishedAt, r.Unknown = nil, unknown
			r.Dependencies = []registry.Dependency{{Package: "poison", Requirement: ">= 1.0.0 and < 2.0.0 or 3.x", App: "poison_app", Optional: true, Repository: "hexpm", Unknown: unknown}}
		}),
		of("1.0.0", func(r *registry.Release) {
			r.Retired = &registry.RetirementStatus{Reason: registry.RetiredSecurity, Message: "CVE\x00-1"}
			r.AdvisoryIndexes = []uint32{0}
		}),
		of("1.0.1", func(r *registry.Release) { r.Retired = &registry.RetirementStatus{Reason: 9} }),
		of("1.0", func(*registry.Release) {}),
		of("1.0.2", func(r *registry.Release) { r.OuterChecksum = []byte("short") }),
	)
	msg.Advisories = []registry.Advisory{{ID: "GHSA-1", Summary: "s", HTMLURL: "https://example.com", APIURL: "https://example.com"}}
	up := &formattest.MemRemote{Docs: map[string][]byte{PackagePath(kitPackage): kitSigner().File(registry.ResourcePackage, msg.Marshal())}}
	h := remoteHost(t, up)
	resp, err := get(h, PackagePath(kitPackage))
	if err != nil || resp.Code != http.StatusOK {
		t.Fatalf("%v, %d", err, resp.Code)
	}
	if _, err := registry.OpenRSA(resp.Body.Bytes(), &kitSigner().RSA.PublicKey, registry.DefaultLimits()); err == nil {
		t.Error("the answer verifies with the upstream's key: the upstream's bytes reached the client")
	}
	payload, err := registry.OpenRSA(resp.Body.Bytes(), &testKey().PublicKey, registry.DefaultLimits())
	if err != nil {
		t.Fatalf("the answer does not verify with the remote's key: %v", err)
	}
	got, err := registry.DecodePackage(payload, registry.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	want := upstreamPackage(kitKept)
	want.Releases[0].Dependencies[0].Repository = ""
	want.Unknown = unknown
	want.Releases = append([]registry.Release{
		of("0.9.0", func(r *registry.Release) {
			r.PublishedAt, r.Unknown = nil, unknown
			r.Dependencies = []registry.Dependency{{Package: "poison", Requirement: ">= 1.0.0 and < 2.0.0 or 3.x", App: "poison_app", Optional: true, Unknown: unknown}}
		}),
		of("1.0.0", func(r *registry.Release) {
			r.Retired = &registry.RetirementStatus{Reason: registry.RetiredSecurity, Message: "CVE-1"}
		}),
		of("1.0.1", func(r *registry.Release) { r.Retired = &registry.RetirementStatus{Reason: registry.RetiredOther} }),
	}, want.Releases...)
	if !bytes.Equal(got.Marshal(), want.Marshal()) {
		t.Errorf("served\n%+v\nwant\n%+v", got, want)
	}
}

// TestR_HEX_017_ATarballIsHeldToItsRelease: a remote's tarball is announced with the outer checksum of its release's row, and its fill is
// refused when its inner checksum is another or its metadata name another release, when it does not read (a hard link in contents.tar.gz, H-4601)
// and when it is past a bound, marked. Tarballs of a few hundred bytes.
func TestR_HEX_017_ATarballIsHeldToItsRelease(t *testing.T) {
	h := remoteHost(t, kitRemote(kitKept, kitRefused))
	ctx, ra := context.Background(), New().Remote()
	path := TarballPath(kitPackage, kitKept)
	rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	outer := sha256.Sum256(kitTarball(kitKept))
	if d, err := ra.BeforeArtifact(ctx, h, rq, formats.Path{Path: path}); err != nil || !bytes.Equal(d.SHA256, outer[:]) {
		t.Errorf("the digest announced: %x, %v; want %x", d.SHA256, err, outer)
	}
	if _, err := ra.BeforeArtifact(ctx, h, rq, formats.Path{Path: TarballPath(kitPackage, "9.9.9")}); errs.KindOf(err) != errs.NotFound {
		t.Errorf("a release the upstream does not list: %v, want 404", err)
	}
	base, _ := url.Parse(kitUpstream)
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}
	inspect := func(body []byte) (*formats.Inspection, error) {
		return remoteAdapter{}.InspectFill(ctx, rc, formats.Path{Path: path}, formattest.Spool(body))
	}
	if in, err := inspect(kitTarball(kitKept)); err != nil || in.Package != kitPackage || in.Version != kitKept {
		t.Errorf("the release's own tarball: %+v, %v", in, err)
	}
	_, err = inspect(kitTarball(kitRefused))
	refusedAs(t, "another release's tarball", err, errs.CodeUpstreamPackageMismatch, "inner checksum", errs.BoundKey{})
	_, err = inspect(hextest.Tarball("{<<\"name\">>,<<\"kit_core\">>}.\n", hextest.Link("lib/a.ex", "b.ex")))
	refusedAs(t, "a tarball with a hard link", err, errs.CodeUpstreamPackageMismatch, "not a tarball Quader reads", errs.BoundKey{})
	if _, refused := errs.RefusalOf(err); !refused {
		t.Errorf("a tarball with a hard link: %v is not read as Quader's refusal (R-CUR-034)", err)
	}
	_, err = inspect(hextest.Tarball(strings.Repeat("% a comment\n", 1<<18), nil))
	refusedAs(t, "a tarball whose metadata.config is past its bound", err, errs.CodeUpstreamItemTooLarge, path, errs.BoundHexTarballMemberBytes)
	refusedAs(t, "the sentences of its answer", err, errs.CodeUpstreamItemTooLarge, ". It was not stored.", errs.BoundHexTarballMemberBytes)
}

// TestR_HEX_016_AReleaseKeepsItsPlaceWithoutAnAppThatIsNoName: an app of a release's dependency and of its tarball is kept when it is an
// application's name and left out when it is not; nothing else of the release changes. Microseconds.
func TestR_HEX_016_AReleaseKeepsItsPlaceWithoutAnAppThatIsNoName(t *testing.T) {
	sum := make([]byte, 32)
	for app, want := range map[string]string{"": "", "decimal": "decimal", "decimal-core": "decimal-core", "two words": "", "a\x00b": ""} {
		row, ok := upstreamRelease(&registry.Release{
			Version: "1.0.0", InnerChecksum: sum, OuterChecksum: sum,
			Dependencies: []registry.Dependency{{Package: "decimal", Requirement: "~> 2.0", App: app}},
		})
		if !ok || len(row.Requirements) != 1 || row.Requirements[0].App != want || row.Requirements[0].Name != "decimal" {
			t.Errorf("the dependency's app %q: %+v %v, want %q", app, row, ok, want)
		}
		if got := plainMeta(rows.Meta{App: app, Elixir: "~> 1.18"}); got.App != want || got.Elixir != "~> 1.18" {
			t.Errorf("the tarball's app %q: %+v, want %q", app, got, want)
		}
	}
}

// TestR_REPO_065_WhatAProbeOfHexIs: a HEAD of a remote's tarball tells the host of a probe of its release; a GET of it, the package's
// document and a HEAD of that do not (R-HEX-017). In-memory host, tarballs of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfHexIs(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(t, up)
	tb := TarballPath(kitPackage, kitKept)
	for _, c := range []struct {
		method, path string
		probes       []formats.Probe
	}{
		{http.MethodHead, tb, []formats.Probe{{Name: kitPackage, Version: kitKept, Files: []formats.Path{{Path: tb}}}}},
		{http.MethodGet, tb, nil},
		{http.MethodGet, PackagePath(kitPackage), nil},
		{http.MethodHead, PackagePath(kitPackage), nil},
	} {
		up.Probes = nil
		if resp, err := h.Serve(context.Background(), c.method, c.path, nil, false); err != nil || resp.Code != http.StatusOK {
			t.Errorf("%s %s: %v, %d", c.method, c.path, err, resp.Code)
		}
		if got := up.ProbesSeen(); len(got) != len(c.probes) || len(got) > 0 && !reflect.DeepEqual(got, c.probes) {
			t.Errorf("%s %s told %+v, want %+v", c.method, c.path, got, c.probes)
		}
	}
}

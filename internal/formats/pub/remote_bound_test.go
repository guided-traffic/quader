package pub

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// fillListing reads doc as the fill of the kit package's listing does.
func fillListing(ctx context.Context, doc []byte) (formats.Prepared, error) {
	return remoteAdapter{f: New()}.PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: listingPath(kitPackage)}, "",
		bytes.NewReader(doc), int64(len(doc)))
}

// wantVersionsBound wants the 502 of a document that is no listing, marked as a refusal by Quader's own bound of limit versions.
func wantVersionsBound(t *testing.T, what string, err error, limit int64) {
	t.Helper()
	e, ok := errs.As(err)
	b, over := errs.BoundOf(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !over || b.Key != errs.BoundUpstreamListEntries || b.Limit != limit {
		t.Errorf("%s: %v (bound %+v), want 502 upstream_error of the bound of %d versions", what, err, b, limit)
	}
}

// lowerListedVersions sets the bound for one test.
func lowerListedVersions(t *testing.T, n int) {
	was := maxListedVersions
	maxListedVersions = n
	t.Cleanup(func() { maxListedVersions = was })
}

// TestR_PUB_014_AListingOfMillionsOfVersionsIsReadToItsBoundAlone: of 1 MiB of versions of two bytes, half a million, the fill decodes no
// more than the bound, here a thousand, and allocates little more than the document. Unit, 1 MiB made in the test, a few milliseconds.
func TestR_PUB_014_AListingOfMillionsOfVersionsIsReadToItsBoundAlone(t *testing.T) {
	lowerListedVersions(t, 1000)
	doc := append([]byte(`{"name":"`+kitPackage+`","versions":[`), bytes.Repeat([]byte("0,"), 1<<19)...)
	doc = append(doc, "0]}"...)
	var err error
	used := crafted.Allocated(func() { _, err = fillListing(context.Background(), doc) })
	wantVersionsBound(t, "the fill", err, 1000)
	if used > 2*uint64(len(doc)) {
		t.Errorf("allocated %d bytes to refuse %d", used, len(doc))
	}
}

// TestR_PUB_015_AListingIsReadUpToItsBoundOfVersions: with the bound at ten versions, a listing of ten is read in its order by the fill, the
// served listing and the archive's gate, and one of eleven is 502 to each, with nothing the fill could store; an archive whose stored
// listing is past the bound is recorded without its facts. Unit and in-memory host, listings of a few kilobytes.
func TestR_PUB_015_AListingIsReadUpToItsBoundOfVersions(t *testing.T) {
	lowerListedVersions(t, 10)
	ctx := context.Background()
	versions := strings.Split("9.0.0,1.0.0,8.0.0,2.0.0,7.0.0,3.0.0,6.0.0,4.0.0,5.0.0,"+kitKept, ",")
	ten, eleven := kitListing(versions...), kitListing(append(versions, "10.0.0")...)

	prep, err := fillListing(ctx, ten)
	if err != nil {
		t.Fatal(err)
	}
	if got := prep.Data.(*listingFill).listed.Versions; strings.Join(got, ",") != strings.Join(versions, ",") {
		t.Errorf("the fill read %v, want %v", got, versions)
	}
	_, err = fillListing(ctx, eleven)
	wantVersionsBound(t, "the fill", err, 10)

	up := kitRemote(kitKept)
	h := remoteHost(up)
	gate := func() error {
		p := archivePath(kitPackage, kitKept)
		rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = h.Format().Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: p})
		return err
	}
	up.Docs[listingPath(kitPackage)] = ten
	if r, err := send(h, http.MethodGet, listingPath(kitPackage), nil); err != nil || r.Code != http.StatusOK ||
		len(readServed(t, r.Body.Bytes()).Versions) != 10 {
		t.Errorf("a listing at the bound: %v %v, want its ten versions", r, err)
	}
	if err := gate(); err != nil {
		t.Errorf("the gate of an archive: %v", err)
	}
	up.Docs[listingPath(kitPackage)] = eleven
	if r, err := send(h, http.MethodGet, listingPath(kitPackage), nil); err != nil || r.Code != http.StatusBadGateway {
		t.Errorf("a stored listing past the bound: %v %v, want 502", r, err)
	}
	wantVersionsBound(t, "the gate of an archive", gate(), 10)

	if err := storedKitListing(up)(h); err != nil {
		t.Fatal(err)
	}
	l, _, err := storedListing(ctx, readMeter(ctx), h.FormatData(ID).(*twin), h.Ref().ID, kitPackage)
	if err != nil || l.name != kitPackage || len(l.entries) != 0 {
		t.Errorf("the inspection's listing past the bound: %+v %v, want one of no version", l, err)
	}
}

// TestR_PUB_015_AListingsVersionIsFoundByItsName: a version is found first, last and in the middle of the listing by its text, one it does
// not name or writes otherwise is not (a held version keeps its own place), a version named twice keeps its first object, and of a member named twice the last counts. A listing nested without end is 502.
// Unit, documents of a few hundred bytes, and one of a kilobyte.
func TestR_PUB_015_AListingsVersionIsFoundByItsName(t *testing.T) {
	entry := func(v, at string) string {
		return `{"version":"` + v + `","archive_url":"https://pub.kit.test/` + at + `","pubspec":{"name":"` + kitPackage + `","version":"` + v + `"}}`
	}
	doc := `{"versions":[` + entry("9.9.9", "old") + `],"name":"` + kitPackage + `","versions":[` +
		strings.Join([]string{entry("1.0.0", "a"), entry("1.1.0", "b"), entry("1.0.0", "again"), entry("1.2.0", "c")}, ",") + `]}`
	ctx := context.Background()
	l, err := readUpstreamListing(readMeter(ctx), []byte(doc), kitPackage)
	if err != nil {
		t.Fatal(err)
	}
	for v, at := range map[string]string{"1.0.0": "a", "1.1.0": "b", "1.2.0": "c", "9.9.9": "", "1.0": "", "1.0.00": ""} {
		if e, ok := l.entry(v); ok != (at != "") || ok && e.url != "https://pub.kit.test/"+at || hasEntry(l, v) != ok {
			t.Errorf("%s: %+v %t, want the object at %q", v, e, ok, at)
		}
	}
	if l.left != 1 {
		t.Errorf("%d versions left out, want the one named twice", l.left)
	}
	deep := `{"name":"` + kitPackage + `","versions":[],"x":` + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + `}`
	_, err = fillListing(ctx, []byte(deep))
	if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError {
		t.Errorf("a listing nested 1000 deep: %v, want 502 upstream_error", err)
	}
}

// TestR_PUB_015_AListingOfManyValuesIsNotNestedTooDeeply: what bounds a listing is its versions, not the values in them: one of a single
// version with more values than the general bound of a JSON document is read. Unit, 4 MB made in the test, since that bound is fixed.
func TestR_PUB_015_AListingOfManyValuesIsNotNestedTooDeeply(t *testing.T) {
	values := strings.Repeat("0,", untrusted.DefaultLimits().JSONMembers) + "0"
	doc := `{"name":"` + kitPackage + `","versions":[{"version":"1.0.0","archive_url":"https://pub.kit.test/a","x":[` + values +
		`],"pubspec":{"name":"` + kitPackage + `","version":"1.0.0"}}]}`
	ctx := context.Background()
	l, err := readUpstreamListing(readMeter(ctx), []byte(doc), kitPackage)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEntry(l, "1.0.0") || l.left != 0 {
		t.Errorf("read %d versions and left out %d, want the one listed", len(l.entries), l.left)
	}
}

// TestR_PUB_014_AListedVersionsPubspecStatesThatVersion: a version whose pubspec names another package or another version, which is what
// a client would read, is left out and counted, and so is one that does not say both once; pub's equality counts, not the text. Unit,
// documents of about a hundred bytes.
func TestR_PUB_014_AListedVersionsPubspecStatesThatVersion(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		pubspec string
		kept    bool
	}{
		{`{"name":"kit_core","version":"0.0.1"}`, true},
		{`{"name":"kit_core","version":"0.0.01"}`, true},
		{`{"name":"kit_core","version":"0.0.1","Version":"9.0.0","Name":"kit_other","description":"a","description":"b"}`, true},
		{`{"name":"kit_core","version":"0.0.2"}`, false},
		{`{"name":"kit_core","version":"0.0.1+1"}`, false},
		{`{"name":"kit_other","version":"0.0.1"}`, false},
		{`{"name":"Kit_core","version":"0.0.1"}`, false},
		{`{"name":"kit_core","version":"9.0.0","version":"0.0.1"}`, false},
		{`{"name":"kit_other","name":"kit_core","version":"0.0.1"}`, false},
		{`{"name":"kit_core","Version":"0.0.1"}`, false},
		{`{"version":"0.0.1"}`, false},
		{`{"name":"kit_core","version":null}`, false},
		{`{"name":"kit_core","version":1}`, false},
		{`{}`, false},
	} {
		doc := `{"name":"kit_core","versions":[{"version":"0.0.1","archive_url":"https://pub.kit.test/a","pubspec":` + tc.pubspec + `}]}`
		l, err := readUpstreamListing(readMeter(ctx), []byte(doc), "kit_core")
		if err != nil {
			t.Fatalf("%s: %v", tc.pubspec, err)
		}
		if hasEntry(l, "0.0.1") != tc.kept || l.left != 1-len(l.entries) {
			t.Errorf("%s: kept %t, %d left out", tc.pubspec, hasEntry(l, "0.0.1"), l.left)
		}
	}
}

// TestR_PUB_015_WhatIsKeptOfAListingIsChargedAndGivenBack: the fill, the served listing, the catalogue, the merge of a virtual repository
// and an archive's commit charge the memory guard for the versions they keep and give it back, the fill all but what its commit keeps; a charge the guard refuses ends each
// with its 503: the merge leaves no member out for it, the commit records no archive without its facts. In-memory host, a listing of 70
// versions, 25 KB.
func TestR_PUB_015_WhatIsKeptOfAListingIsChargedAndGivenBack(t *testing.T) {
	const listed = 70
	versions := make([]string, listed)
	for i := range versions {
		versions[i] = "1.0." + strconv.Itoa(i)
	}
	path := listingPath(kitPackage)
	doc := kitListing(versions...)
	up := kitRemote(kitKept)
	up.Docs[path] = doc
	h := remoteHost(up)
	if err := storedKitListing(up)(h); err != nil {
		t.Fatal(err)
	}
	cat, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: up.Docs})
	if err != nil {
		t.Fatal(err)
	}
	request := func(ctx context.Context) *formats.Request {
		rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return rq
	}
	for name, read := range map[string]func(ctx context.Context) error{
		"the fill": func(ctx context.Context) error { _, err := fillListing(ctx, doc); return err },
		"the served listing": func(ctx context.Context) error {
			return h.Format().(*Format).handleListing(ctx, request(ctx), httptest.NewRecorder())
		},
		"the catalogue": func(ctx context.Context) error {
			_, err := remoteAdapter{f: New()}.Package(ctx, cat, kitPackage, discover.VersionsRequest{Limit: 1})
			return err
		},
		"the merge": func(ctx context.Context) error {
			_, err := New().Virtual().Merge(ctx, request(ctx), formats.Path{Path: path},
				[]formats.MemberDocument{{Member: vRemote, Tier: formats.TierRemote, Doc: doc}})
			return err
		},
		"the inspection": func(ctx context.Context) error {
			m := readMeter(ctx)
			defer m.Release()
			_, _, err := storedListing(ctx, m, h.FormatData(ID).(*twin), h.Ref().ID, kitPackage)
			return err
		},
	} {
		l := &formattest.WorkLedger{}
		if err := read(l.In(context.Background())); err != nil || l.Charged < listed*listedVersionCost || (l.Held > 0) != (name == "the fill") {
			t.Errorf("%s: %v, charged %d and still held %d, want at least %d, and something held by the fill alone, until its commit", name, err, l.Charged, l.Held, listed*listedVersionCost)
		}
		l = &formattest.WorkLedger{Refuse: true}
		if e, ok := errs.As(read(l.In(context.Background()))); !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeServerBusy {
			t.Errorf("%s without room: %v, want server_busy", name, e)
		}
	}
}

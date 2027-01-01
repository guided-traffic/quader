package pub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	pubarchive "github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// remoteHost is a remote repository over the fake upstream, with the twin as its data port.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// served is a listing as the client reads it.
type served struct {
	Name              string          `json:"name"`
	IsDiscontinued    bool            `json:"isDiscontinued"`
	ReplacedBy        string          `json:"replacedBy"`
	AdvisoriesUpdated *string         `json:"advisoriesUpdated"`
	Latest            servedVersion   `json:"latest"`
	Versions          []servedVersion `json:"versions"`
}

type servedVersion struct {
	Version       string          `json:"version"`
	Retracted     bool            `json:"retracted"`
	ArchiveURL    string          `json:"archive_url"`
	ArchiveSHA256 *string         `json:"archive_sha256"`
	Pubspec       json.RawMessage `json:"pubspec"`
	Published     string          `json:"published"`
}

// isNotFound reports a 404.
func isNotFound(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.NotFound
}

func readServed(t *testing.T, b []byte) served {
	t.Helper()
	var s served
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("the listing does not read: %v: %s", err, b)
	}
	return s
}

// TestR_PUB_014_AListingIsAskedWithTheAPIsAccept: a listing is asked below the upstream's URL with version 2's Accept; an archive's own
// address below the URL is the one the engine never asks (the listing names it); any other path has no upstream address.
func TestR_PUB_014_AListingIsAskedWithTheAPIsAccept(t *testing.T) {
	a := remoteAdapter{f: New()}
	u, _ := url.Parse("https://pub.example.org/hosted/")
	req, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: "api/packages/http"}, "")
	if err != nil || req.URL.String() != "https://pub.example.org/hosted/api/packages/http" || req.Header.Get("Accept") != mediaAPI {
		t.Fatalf("the listing's request: %v %v", req, err)
	}
	req, err = a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: "packages/http/versions/1.7.0.tar.gz"}, "")
	if err != nil || req.URL.String() != "https://pub.example.org/hosted/packages/http/versions/1.7.0.tar.gz" || req.Header.Get("Accept") != "" {
		t.Fatalf("an archive's request: %v %v", req, err)
	}
	for _, p := range []string{"api/packages/http/versions/1.7.0", "api/packages/http/advisories", "notes.txt"} {
		if _, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: p}, ""); err == nil {
			t.Errorf("%s has an upstream address", p)
		}
	}
	if doc, ok := a.NamingDocument(formats.Path{Path: "packages/http/versions/1.7.0.tar.gz"}); !ok || doc.Path != "api/packages/http" {
		t.Errorf("the naming document %v %t", doc, ok)
	}
}

// TestR_PUB_014_AnUpstreamListingIsReadBeforeItIsStored: each version's archive_url becomes the URL map's row of its archive, and a version
// the remote cannot serve is left out; a document that is no listing of the package is 502 upstream_error and nothing is stored.
func TestR_PUB_014_AnUpstreamListingIsReadBeforeItIsStored(t *testing.T) {
	a := remoteAdapter{f: New()}
	p := formats.Path{Path: listingPath(kitPackage)}
	spec := func(v string) string { return pubtest.JSON(kitSpec(v)) }
	entry := func(v, url, sha, pubspec string) string {
		return `{"version":"` + v + `","archive_url":"` + url + `","archive_sha256":"` + sha + `","pubspec":` + pubspec + `}`
	}
	sha := pubtest.SHA256(kitArchive(kitKept))
	doc := `{"name":"kit_core","isDiscontinued":true,"replacedBy":"kit_next","latest":{},"versions":[` + strings.Join([]string{
		entry("1.0.0", "https://files.kit.test/kit_core-1.0.0.tar.gz", sha, spec("1.0.0")),
		entry("1.1.0", "https://pub.kit.test/api/archives/kit_core-1.1.0.tar.gz", "", spec("1.1.0")),
		entry("1.x", "https://pub.kit.test/a.tar.gz", sha, spec("1.x")),           // no version pub reads
		entry("1.2.0", "/api/archives/kit_core-1.2.0.tar.gz", sha, spec("1.2.0")), // no absolute address
		entry("1.3.0", "ftp://pub.kit.test/a.tar.gz", sha, spec("1.3.0")),         // no http address
		entry("1.4.0", "https://pub.kit.test/a.tar.gz", "abc", spec("1.4.0")),     // no SHA-256
		entry("1.5.0", "https://pub.kit.test/a.tar.gz", sha, `"x"`),               // no pubspec object
		entry("1.0.0", "https://pub.kit.test/again.tar.gz", sha, spec("1.0.0")),   // named twice
	}, ",") + `]}`
	prep, err := a.PrepareFill(context.Background(), formats.RemoteContext{}, p, "", strings.NewReader(doc), int64(len(doc)))
	if err != nil {
		t.Fatal(err)
	}
	want := []formats.URLMapping{
		{Path: formats.Path{Path: "packages/kit_core/versions/1.0.0.tar.gz"}, Upstream: "https://files.kit.test/kit_core-1.0.0.tar.gz"},
		{Path: formats.Path{Path: "packages/kit_core/versions/1.1.0.tar.gz"}, Upstream: "https://pub.kit.test/api/archives/kit_core-1.1.0.tar.gz"},
	}
	if len(prep.Mappings) != len(want) || prep.Mappings[0] != want[0] || prep.Mappings[1] != want[1] {
		t.Errorf("the URL map %v, want %v", prep.Mappings, want)
	}
	l, ok := a.ListedVersions(p, "", prep.Data)
	if !ok || len(l.Packages) != 1 || strings.Join(l.Packages[0].Versions, ",") != "1.0.0,1.1.0" || l.Partial {
		t.Errorf("the listed versions %+v", l)
	}
	if fill := prep.Data.(*listingFill); !fill.listed.Discontinued || fill.listed.ReplacedBy != "kit_next" {
		t.Errorf("the discontinuation %+v", fill.listed)
	}
	for name, bad := range map[string]string{
		"no JSON":             "<html>",
		"an array":            `[{"name":"kit_core"}]`,
		"another package":     `{"name":"kit_other","versions":[]}`,
		"no versions":         `{"name":"kit_core"}`,
		"versions of no list": `{"name":"kit_core","versions":{}}`,
	} {
		_, err := a.PrepareFill(context.Background(), formats.RemoteContext{}, p, "", strings.NewReader(bad), int64(len(bad)))
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError {
			t.Errorf("%s: %v, want 502 upstream_error", name, err)
		}
	}
	if pkg, v, ok := a.DeletedVersions(p, ""); !ok || pkg != kitPackage || v != "" {
		t.Errorf("the 404 of a listing deletes %q %q %t, want the package", pkg, v, ok)
	}
}

// TestR_PUB_015_TheRewriteAppendsHeldVersionsAndStatesTheStoredSHA256 (R-PUB-015's unit): the served listing of a stored upstream listing
// with held rows and a version without archive_sha256. Every archive_url is Quader's; a version the remote stored states the stored
// archive's SHA-256, one it did not the listing's, one the listing names none for no member; the versions the upstream no longer names
// follow from their rows; latest is computed over what is served; the upstream's advisoriesUpdated and its other members are left out;
// a version the caller does not read is left out.
func TestR_PUB_015_TheRewriteAppendsHeldVersionsAndStatesTheStoredSHA256(t *testing.T) {
	stored := sha256.Sum256([]byte("the stored archive of 1.2.0"))
	upstreamSHA := sha256.Sum256([]byte("the upstream's archive of 1.0.0"))
	spec := func(v string) json.RawMessage { return json.RawMessage(pubtest.JSON(kitSpec(v))) }
	up := &upstreamListing{name: kitPackage, entries: []upstreamEntry{
		{
			version: "1.0.0", url: "https://pub.kit.test/a", sha256: upstreamSHA, hasSHA: true, pubspec: spec("1.0.0"),
			published: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		},
		{version: "1.1.0", url: "https://pub.kit.test/b", pubspec: spec("1.1.0"), retracted: true},
		{version: "1.2.0", url: "https://pub.kit.test/c", pubspec: spec("1.2.0")},
		{version: "3.0.0-dev.1", url: "https://pub.kit.test/d", pubspec: spec("3.0.0-dev.1")},
	}}
	held := heldRow(1, "0.9.0")
	held.Retracted = true
	rowsOf := []rows.Version{held, {Version: "1.2.0", SHA256: stored, Pubspec: spec("1.2.0"), State: rows.StateLive}, heldRow(1, "2.0.0")}
	kept := map[string]bool{"0.9.0": true, "1.0.0": true, "1.1.0": true, "1.2.0": true, "3.0.0-dev.1": true}
	l := rewriteListing(kitPackage, up, rows.Package{Discontinued: true}, rowsOf, kept, func(v string) string {
		return "https://quader.test/api/pub/p/r/" + archivePath(kitPackage, v)
	})
	if l.Discontinued {
		t.Error("the rows' discontinuation, not the upstream's, where the upstream has a listing")
	}
	body, err := renderListing(l)
	if err != nil {
		t.Fatal(err)
	}
	s := readServed(t, body)
	var got []string
	for _, v := range s.Versions {
		got = append(got, v.Version)
		if !strings.HasPrefix(v.ArchiveURL, "https://quader.test/api/pub/p/r/packages/kit_core/versions/") {
			t.Errorf("%s: archive_url %s", v.Version, v.ArchiveURL)
		}
	}
	if strings.Join(got, ",") != "0.9.0,1.0.0,1.1.0,1.2.0,3.0.0-dev.1" {
		t.Errorf("the versions %v: the held 0.9.0 in pub's order, 2.0.0 the caller does not read left out", got)
	}
	shaOf := func(i int) string {
		if s.Versions[i].ArchiveSHA256 == nil {
			return ""
		}
		return *s.Versions[i].ArchiveSHA256
	}
	switch {
	case shaOf(0) != hex.EncodeToString(held.SHA256[:]) || !s.Versions[0].Retracted:
		t.Errorf("the held version %+v, want its row's SHA-256 and retraction", s.Versions[0])
	case shaOf(1) != hex.EncodeToString(upstreamSHA[:]) || s.Versions[1].Published != "2026-12-01T10:00:00Z":
		t.Errorf("1.0.0 %+v, want the listing's SHA-256 and time", s.Versions[1])
	case shaOf(2) != "" || !s.Versions[2].Retracted:
		t.Errorf("1.1.0 %+v, want no archive_sha256 and the upstream's retraction", s.Versions[2])
	case shaOf(3) != hex.EncodeToString(stored[:]):
		t.Errorf("1.2.0 %+v, want the stored archive's SHA-256", s.Versions[3])
	case s.Latest.Version != "1.2.0":
		t.Errorf("latest %s, want 1.2.0: the newest release not retracted", s.Latest.Version)
	case s.AdvisoriesUpdated != nil || bytes.Contains(body, []byte("advisoriesUpdated")):
		t.Error("the upstream's advisoriesUpdated reaches the client")
	}
	// Without the upstream's listing (its 404): the held versions alone, with the rows' discontinuation.
	l = rewriteListing(kitPackage, nil, rows.Package{Discontinued: true, ReplacedBy: "kit_next"}, rowsOf, kept, func(string) string { return "x" })
	if len(l.Versions) != 2 || !l.Discontinued || l.ReplacedBy != "kit_next" {
		t.Errorf("the held listing %+v", l)
	}
}

// TestR_PUB_015_ARemotesListingKeepsTheVersionsItHolds: a remote's listing is the upstream's rewritten, a version the upstream dropped
// that the remote holds stays in it, and a package the upstream does not have is 404; the deprecated version document is cut from the
// listing and never asked of the upstream.
func TestR_PUB_015_ARemotesListingKeepsTheVersionsItHolds(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	if err := holdRefused(h); err != nil {
		t.Fatal(err)
	}
	r, err := send(h, http.MethodGet, listingPath(kitPackage), nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("the listing: %v %v", r, err)
	}
	s := readServed(t, r.Body.Bytes())
	if len(s.Versions) != 2 || s.Versions[0].Version != kitKept || s.Versions[1].Version != kitRefused || s.Latest.Version != kitRefused {
		t.Errorf("the listing %+v, want the upstream's version and the held one", s)
	}
	if !strings.Contains(s.Versions[0].ArchiveURL, "/"+archivePath(kitPackage, kitKept)) || strings.Contains(r.Body.String(), "api/archives") {
		t.Errorf("the archive_url %s names the upstream", s.Versions[0].ArchiveURL)
	}
	r, err = send(h, http.MethodGet, listingPath(kitPackage)+"/versions/"+kitRefused, nil)
	if err != nil || r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"version":"`+kitRefused+`"`) {
		t.Errorf("the held version's document: %v %v", r, err)
	}
	for _, asked := range up.Asked() {
		if strings.Contains(asked, "/versions/") {
			t.Errorf("the upstream was asked %s", asked)
		}
	}
	up.NegativeMisses = true
	if r, err := send(h, http.MethodGet, listingPath("kit_absent"), nil); err != nil || r.Code != http.StatusNotFound {
		t.Errorf("an absent package: %v %v", r, err)
	}
}

// TestR_PUB_016_TheGateAnnouncesTheListingsSHA256: an archive the remote did not store is held to its version's archive_sha256; a version
// whose listing names none is announced nothing; a version the listing does not name, and a package the upstream does not have, are 404
// before any request for the archive.
func TestR_PUB_016_TheGateAnnouncesTheListingsSHA256(t *testing.T) {
	ctx := context.Background()
	up := kitRemote(kitKept, kitRefused)
	up.Docs[listingPath(kitPackage)] = bytes.ReplaceAll(kitListing(kitKept, kitRefused), []byte(`"archive_sha256":"`+pubtest.SHA256(kitArchive(kitRefused))+`",`), nil)
	h := remoteHost(up)
	gate := func(v string) (formats.Digests, error) {
		p := archivePath(kitPackage, v)
		rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		return h.Format().Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: p})
	}
	want := sha256.Sum256(kitArchive(kitKept))
	if d, err := gate(kitKept); err != nil || !bytes.Equal(d.SHA256, want[:]) {
		t.Errorf("%s: %x %v, want the listing's SHA-256", kitKept, d.SHA256, err)
	}
	if d, err := gate(kitRefused); err != nil || d.SHA256 != nil {
		t.Errorf("%s: %x %v, want nothing announced", kitRefused, d.SHA256, err)
	}
	if _, err := gate("9.9.9"); !isNotFound(err) {
		t.Errorf("a version the listing does not name: %v, want 404", err)
	}
	delete(up.Docs, listingPath(kitPackage))
	up.NegativeMisses = true
	if _, err := gate(kitKept); !isNotFound(err) {
		t.Errorf("a package the upstream does not have: %v, want 404", err)
	}
}

// TestR_PUB_016_AnArchiveIsRecordedUncheckedExactlyWhenNothingHeldIt: an archive's fill is read and recorded with the time and retraction
// its stored listing names, and pub.unchecked exactly when the engine held it to no SHA-256. In-memory host, archives of a few hundred
// bytes.
func TestR_PUB_016_AnArchiveIsRecordedUncheckedExactlyWhenNothingHeldIt(t *testing.T) {
	ctx := context.Background()
	up := kitRemote(kitKept, kitRefused)
	up.Docs[listingPath(kitPackage)] = bytes.ReplaceAll(kitListing(kitKept, kitRefused), []byte(`"version":"`+kitRefused+`","retracted":false`),
		[]byte(`"version":"`+kitRefused+`","retracted":true`))
	h := remoteHost(up)
	if err := storedKitListing(up)(h); err != nil {
		t.Fatal(err)
	}
	a := remoteAdapter{f: New()}
	tw := h.FormatData(ID).(*twin)
	for _, c := range []struct {
		v                    string
		unchecked, retracted bool
	}{{kitKept, false, false}, {kitRefused, true, true}} {
		archive := kitArchive(c.v)
		p := formats.Path{Path: archivePath(kitPackage, c.v)}
		ins, err := a.InspectFill(ctx, h.FillContext(), p, formattest.Spool(archive))
		if err != nil || ins == nil {
			t.Fatalf("inspect %s: %v %v", c.v, ins, err)
		}
		var held formats.Digests
		if !c.unchecked {
			sum := sha256.Sum256(archive)
			held.SHA256 = sum[:]
		}
		res, err := h.FillHeld(ctx, p, mediaArchive, archive, ins, held)
		if err != nil {
			t.Fatalf("commit %s: %v", c.v, err)
		}
		if got := h.ItemProperties(res.Item.ID)[propUnchecked] == "true"; got != c.unchecked {
			t.Errorf("%s: pub.unchecked %t, want %t", c.v, got, c.unchecked)
		}
		rs, _ := tw.Versions(ctx, nil, h.Ref().ID, kitPackage)
		var row rows.Version
		for _, r := range rs {
			if r.Version == c.v {
				row = r
			}
		}
		if row.SHA256 != sha256.Sum256(archive) || row.Retracted != c.retracted || !row.PublishedAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("%s: the row %+v", c.v, row)
		}
	}
}

// TestR_PUB_016_AnArchiveIsItsPathsVersionByPubsEquality: an upstream's archive is the one of its path when its pubspec names the path's
// package as written and a version equal to the path's under pub's equality, a leading zero in a number no difference; the inspection
// names the path's spelling. Every other name or version is 502 upstream_package_mismatch. Unit, archives of a few hundred bytes,
// milliseconds.
func TestR_PUB_016_AnArchiveIsItsPathsVersionByPubsEquality(t *testing.T) {
	a := remoteAdapter{f: New()}
	for _, c := range []struct {
		what, path, name, version string
		taken                     bool
	}{
		{"a leading zero in a number", "0.0.1", kitPackage, "0.0.01", true},
		{"a leading zero in the pre-release", "0.0.1-beta.1", kitPackage, "0.0.1-beta.01", true},
		{"a leading zero in the build metadata", "3.3.1+2", kitPackage, "3.3.1+02", true},
		{"a listing that writes the zero too", "0.0.01", kitPackage, "0.0.01", true},
		{"another number", "0.0.1", kitPackage, "0.0.10", false},
		{"another pre-release", "1.0.0-beta.1", kitPackage, "1.0.0-beta.2", false},
		{"a pre-release the path does not have", "0.0.1", kitPackage, "0.0.1-0", false},
		{"no pre-release where the path has one", "0.0.1-0", kitPackage, "0.0.1", false},
		{"other build metadata", "0.0.1+1", kitPackage, "0.0.1+2", false},
		{"build metadata the path does not have", "0.0.1", kitPackage, "0.0.1+1", false},
		{"no build metadata where the path has some", "0.0.1+1", kitPackage, "0.0.1", false},
		{"a text part in another letter case", "1.0.0-a", kitPackage, "1.0.0-A", false},
		{"a part more", "1.0.0-1", kitPackage, "1.0.0-1.0", false},
		{"another package", "0.0.1", "kit_other", "0.0.1", false},
		{"the name in another letter case", "0.0.1", "Kit_core", "0.0.1", false},
	} {
		p := formats.Path{Path: archivePath(kitPackage, c.path)}
		archive := pubtest.Archive(pubtest.Spec{Name: c.name, Version: c.version})
		ins, err := a.InspectFill(context.Background(), remoteHost(kitRemote(kitKept)).FillContext(), p, formattest.Spool(archive))
		if c.taken {
			if err != nil || ins == nil || ins.Package != kitPackage || ins.Version != c.path || ins.Properties["pub.version"] != c.path {
				t.Errorf("%s: %+v %v, want the archive of %s", c.what, ins, err, c.path)
			}
			continue
		}
		if e, ok := errs.As(err); ins != nil || !ok || e.Status() != http.StatusBadGateway || e.Code != errs.CodeUpstreamPackageMismatch {
			t.Errorf("%s: %+v %v, want 502 upstream_package_mismatch", c.what, ins, err)
		}
	}
}

// TestR_PUB_016_AVersionIsRecordedAsItsListingSpellsIt: an archive whose pubspec writes its listing's 0.0.1 as 0.0.01 is recorded as
// 0.0.1 with the listing's publish time and retraction, the pubspec kept as written; the served listing names the version once, also
// after the upstream dropped it. In-memory host, archives of a few hundred bytes.
func TestR_PUB_016_AVersionIsRecordedAsItsListingSpellsIt(t *testing.T) {
	const listed, written = "0.0.1", "0.0.01"
	ctx := context.Background()
	archive := kitArchive(written)
	up := kitRemote(kitKept)
	up.Docs[listingPath(kitPackage)] = bytes.ReplaceAll(kitListing(written, kitKept), []byte(`{"version":"`+written+`","retracted":false`),
		[]byte(`{"version":"`+listed+`","retracted":true`))
	h := remoteHost(up)
	if err := storedKitListing(up)(h); err != nil {
		t.Fatal(err)
	}
	p := formats.Path{Path: archivePath(kitPackage, listed)}
	ins, err := remoteAdapter{f: New()}.InspectFill(ctx, h.FillContext(), p, formattest.Spool(archive))
	if err != nil || ins == nil {
		t.Fatalf("inspect: %+v %v", ins, err)
	}
	sum := sha256.Sum256(archive)
	res, err := h.FillHeld(ctx, p, mediaArchive, archive, ins, formats.Digests{SHA256: sum[:]})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := h.ItemProperties(res.Item.ID)["pub.version"]; got != listed {
		t.Errorf("pub.version %q, want %q", got, listed)
	}
	rs, _ := h.FormatData(ID).(*twin).Versions(ctx, nil, h.Ref().ID, kitPackage)
	if len(rs) != 1 {
		t.Fatalf("the rows %+v, want one", rs)
	}
	if r := rs[0]; r.Version != listed || r.Canonical != listed || !bytes.Equal(r.SortKey, pubver.Key(listed)) || !r.Retracted ||
		!r.PublishedAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) || string(r.Pubspec) != pubtest.JSON(kitSpec(written)) {
		t.Errorf("the row %+v, want the listing's spelling, time and retraction with the pubspec as written", r)
	}
	served := func(when string) {
		t.Helper()
		r, err := send(h, http.MethodGet, listingPath(kitPackage), nil)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("the listing %s: %v %v", when, r, err)
		}
		s := readServed(t, r.Body.Bytes())
		if len(s.Versions) != 2 || s.Versions[0].Version != listed || !s.Versions[0].Retracted || s.Versions[1].Version != kitKept {
			t.Errorf("the listing %s: %+v, want %s once and retracted, then %s", when, s.Versions, listed, kitKept)
		}
	}
	served("of the upstream's versions")
	up.Docs[listingPath(kitPackage)] = kitListing(kitKept)
	served("after the upstream dropped the version")
}

// TestR_PUB_016_AnArchiveIsStoredOnlyWhenItWasReadToItsEnd: an upstream's archive that breaks a rule is 502 content_refused, one that
// crosses a bound 502 upstream_item_too_large, each with a sentence that begins with Quader's refusal, names the path and carries the
// reader's detail; a rule after a pubspec Quader does not take refuses it too. Only an archive read to its end whose pubspec.yaml alone
// Quader does not take passes, with the path's name and version and the reader's code. Unit, 17 archives of at most 12 KB, milliseconds.
func TestR_PUB_016_AnArchiveIsStoredOnlyWhenItWasReadToItsEnd(t *testing.T) {
	const lib = "lib/kit_core.dart"
	through := []pubtest.Link{{Name: "alias", Target: "lib"}, {Name: "alias/b.dart", Target: "a.dart"}}
	below := `entry "alias/b.dart" lies below the link "alias"`
	// pack is the kit's archive with another pubspec.yaml ("" for the kit's own), one file more ("" for none) and links.
	pack := func(doc, extra, body string, links ...pubtest.Link) []byte {
		files := map[string]string{"pubspec.yaml": pubtest.Pubspec(kitSpec(kitRefused)), lib: "// kit\n"}
		if doc != "" {
			files["pubspec.yaml"] = doc
		}
		if extra != "" {
			files[extra] = body
		}
		return pubtest.Tar(files, links...)
	}
	long := pubtest.Pubspec(kitSpec(kitRefused)) + "#" + strings.Repeat("x", pubspec.MaxBytes)
	// declared is an archive whose second file states a byte past the unpacked bytes, and holds none of them.
	declared := func(doc string) []byte {
		var b bytes.Buffer
		zw := gzip.NewWriter(&b)
		tw := tar.NewWriter(zw)
		_ = tw.WriteHeader(&tar.Header{Name: "pubspec.yaml", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(doc))})
		_, _ = tw.Write([]byte(doc))
		_ = tw.WriteHeader(&tar.Header{Name: "z.bin", Typeflag: tar.TypeReg, Mode: 0o644, Size: pubarchive.MaxUnpackedBytes + 1})
		_ = zw.Close()
		return b.Bytes()
	}
	good := pack("", "", "")
	const broken, badName, badVersion = "name: [\n", "name: Kit-Core\nversion: 1.1.0\n", "name: kit_core\nversion: v1.1.0\n"
	for _, c := range []struct {
		what    string
		archive []byte
		code    string // the reader's where the archive is stored, else the refusal's
		says    string // the reader's words in the refusal, "" where the archive is stored
	}{
		{"a pubspec past its bound", pack(long, "", ""), errs.CodePubInvalidArchive, ""},
		{"a pubspec that is no YAML", pack(broken, "", ""), errs.CodePubInvalidArchive, ""},
		{"a pubspec whose name pub refuses", pack(badName, "", ""), "pub_invalid_name", ""},
		{"a pubspec whose version pub refuses", pack(badVersion, "", ""), "pub_invalid_version", ""},

		{"an entry below a link", pack("", "", "", through...), errs.CodeContentRefused, below},
		{"a pubspec past its bound before it", pack(long, "", "", through...), errs.CodeContentRefused, below},
		{"a pubspec that is no YAML before it", pack(broken, "", "", through...), errs.CodeContentRefused, below},
		{"a name with a colon before it", pack("", "lib/a:b.dart", "", through...), errs.CodeContentRefused, `the path "lib/a:b.dart" holds`},
		{"a hard link", pack("", "", "", pubtest.Link{Name: "h", Target: lib, Hard: true}), errs.CodeContentRefused, `entry "h" is a hard link`},
		{
			"a link that leaves the package", pack("", "", "", pubtest.Link{Name: "out", Target: "../x"}), errs.CodeContentRefused,
			`entry "out" is a link to "../x", which leaves the archive`,
		},
		{
			"a name used twice", pack("", "", "", pubtest.Link{Name: "a", Target: lib}, pubtest.Link{Name: "a", Target: lib}), errs.CodeContentRefused,
			`the name "a" is used by two entries`,
		},
		{"a second pubspec.yaml", pack("", "Pubspec.yaml", ""), errs.CodeContentRefused, `"Pubspec.yaml" is another spelling of pubspec.yaml`},
		{"no pubspec", pubtest.Tar(map[string]string{lib: ""}), errs.CodeContentRefused, "it holds no pubspec.yaml at its root"},
		{"bytes after the archive", append(bytes.Clone(good), 'x'), errs.CodeContentRefused, "holds data after its gzip stream"},
		{"an archive that is cut off", good[:len(good)/2], errs.CodeContentRefused, "not a valid gzip-compressed tar archive"},
		{
			"an archive past its unpacked bytes", declared(pubtest.Pubspec(kitSpec(kitRefused))), errs.CodeUpstreamItemTooLarge,
			"the archive unpacks to more than 268435456 bytes",
		},
		{
			"an archive past its unpacked bytes behind a pubspec past its bound", declared(long), errs.CodeUpstreamItemTooLarge,
			"the archive unpacks to more than 268435456 bytes",
		},
	} {
		p := formats.Path{Path: archivePath(kitPackage, kitRefused)}
		if len(c.archive) > 12<<10 {
			t.Errorf("%s: an archive of %d bytes", c.what, len(c.archive))
		}
		ins, err := remoteAdapter{f: New()}.InspectFill(context.Background(), remoteHost(kitRemote(kitKept)).FillContext(), p, formattest.Spool(c.archive))
		if c.says == "" {
			if err != nil || ins == nil || ins.Package != kitPackage || ins.Version != kitRefused || ins.Payload.(*filledArchive).unread != c.code {
				t.Errorf("%s: %+v %v, want it stored unread with %s", c.what, ins, err, c.code)
			}
			continue
		}
		e, ok := errs.As(err)
		if ins != nil || !ok || e.Status() != http.StatusBadGateway || e.Code != c.code {
			t.Errorf("%s: %+v %v, want 502 %s", c.what, ins, err, c.code)
			continue
		}
		if !strings.HasPrefix(e.Detail, "Quader refused the upstream's archive at "+p.Path) || !strings.Contains(e.Detail, "it is not stored") ||
			!strings.Contains(e.Detail, c.says) {
			t.Errorf("%s: the sentence %q does not name Quader, the path and %q", c.what, e.Detail, c.says)
		}
		if got := errors.Is(err, untrusted.ErrThroughLink); got != (c.says == below) {
			t.Errorf("%s: the reader's cause of an entry below a link %t", c.what, got)
		}
	}
}

// TestR_PUB_016_AnArchiveQuaderDoesNotReadGetsTheRowOfItsListing: an archive whose pubspec.yaml alone Quader does not read (it nests too deep) is
// stored with the minimal row of its listing's facts, the listing's pubspec, the stored SHA-256, the publish time and the retraction, no
// text, and the property pub.unread with the reader's code, so that the remote holds it when the upstream drops it (Q-PUB-44). In-memory
// host, one archive of a few hundred bytes.
func TestR_PUB_016_AnArchiveQuaderDoesNotReadGetsTheRowOfItsListing(t *testing.T) {
	ctx := context.Background()
	deep := []string{"deep: " + strings.Repeat("[", pubspec.MaxDepth) + strings.Repeat("]", pubspec.MaxDepth)}
	odd := pubtest.Archive(pubtest.Spec{Name: kitPackage, Version: kitRefused, Pubspec: deep})
	up := kitRemote(kitKept, kitRefused)
	up.Docs[listingPath(kitPackage)] = bytes.ReplaceAll(kitListing(kitKept, kitRefused), []byte(`"version":"`+kitRefused+`","retracted":false`),
		[]byte(`"version":"`+kitRefused+`","retracted":true`))
	h := remoteHost(up)
	if err := storedKitListing(up)(h); err != nil {
		t.Fatal(err)
	}
	a := remoteAdapter{f: New()}
	p := formats.Path{Path: archivePath(kitPackage, kitRefused)}
	ins, err := a.InspectFill(ctx, h.FillContext(), p, formattest.Spool(odd))
	if err != nil || ins == nil || ins.Package != kitPackage || ins.Version != kitRefused {
		t.Fatalf("inspect: %+v %v, want the path's name and version", ins, err)
	}
	sum := sha256.Sum256(odd)
	res, err := h.FillHeld(ctx, p, mediaArchive, odd, ins, formats.Digests{SHA256: sum[:]})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	props := h.ItemProperties(res.Item.ID)
	if props[propUnread] != "pub_invalid_archive" || props[propUnchecked] != "" || props["pub.name"] != kitPackage || props["pub.sdk"] != "" {
		t.Errorf("the properties %v, want pub.unread with the reader's code and no fact of the archive", props)
	}
	tw := h.FormatData(ID).(*twin)
	rs, _ := tw.Versions(ctx, nil, h.Ref().ID, kitPackage)
	var row rows.Version
	for _, r := range rs {
		if r.Version == kitRefused {
			row = r
		}
	}
	if row.SHA256 != sum || !row.Retracted || string(row.Pubspec) != pubtest.JSON(kitSpec(kitRefused)) || row.SDK != "" || row.Readme != nil ||
		!row.PublishedAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the row %+v, want the listing's pubspec, time and retraction with the stored SHA-256 and no text", row)
	}
	// The screens and the search read the listing's pubspec as they read a read archive's (R-PUB-021).
	_, gv, ok := h.VersionRows(kitPackage, kitRefused)
	if !ok || string(gv.Attributes) != `{"description":"The package `+kitPackage+` of the tests."}` {
		t.Errorf("the version %+v, want the search's attributes of the listing's pubspec", gv)
	}
	vv := formats.ViewVersion{ID: gv.ID, Repo: h.Ref(), Package: kitPackage, Version: kitRefused}
	got, err := New().View().Describe(ctx, h, []formats.ViewVersion{vv}, formats.ViewSummary, nil)
	if d := got[gv.ID]; err != nil || d.Description != "The package "+kitPackage+" of the tests." || d.Yanked == nil {
		t.Errorf("the summary %+v %v, want the listing's description and the retraction", d, err)
	}
}

// TestR_PUB_016_AnUnreadArchiveNoListingNamesIsTheVersionOfItsPath: an archive whose pubspec Quader does not read and whose version the
// stored listing does not name, or of which no listing is stored, is the version of its path with the archive as its lead and the mark, and
// has no row, so no listing names it; a second read that refuses it still changes nothing. A fill that finds the listing's entry writes the
// row, and the removal of the archive takes the version, with a row or without. In-memory host, archives of a few hundred bytes.
func TestR_PUB_016_AnUnreadArchiveNoListingNamesIsTheVersionOfItsPath(t *testing.T) {
	const v = "9.9.9"
	ctx, p := context.Background(), archivePath(kitPackage, "9.9.9")
	spec := pubtest.Spec{
		Name: kitPackage, Version: v, Pubspec: []string{"deep: " + strings.Repeat("[", pubspec.MaxDepth) + strings.Repeat("]", pubspec.MaxDepth)},
	}
	odd := pubtest.Archive(spec)
	for _, listed := range []bool{true, false} {
		up := kitRemote(kitKept)
		h := remoteHost(up)
		if listed {
			if err := storedKitListing(up)(h); err != nil {
				t.Fatal(err)
			}
		}
		tw := h.FormatData(ID).(*twin)
		fill := func() formats.ItemRef {
			t.Helper()
			ins, err := remoteAdapter{f: New()}.InspectFill(ctx, h.FillContext(), formats.Path{Path: p}, formattest.Spool(odd))
			if err != nil || ins == nil {
				t.Fatalf("inspect: %+v %v", ins, err)
			}
			res, err := h.FillHeld(ctx, formats.Path{Path: p}, mediaArchive, odd, ins, formats.Digests{})
			if err != nil {
				t.Fatalf("commit: %v", err)
			}
			return res.Item
		}
		// state is the version of the archive, by its lead, and the row.
		state := func(when string, item formats.ItemRef, version, row bool) {
			t.Helper()
			_, got, ok := h.VersionRows(kitPackage, v)
			if ok != version || ok && (got.LeadItem != item.ID || got.Attributes != nil) {
				t.Errorf("a listing stored %t, %s: the version %+v %t, want it %t with the archive as its lead and no fact", listed, when, got, ok, version)
			}
			rs, _ := tw.Versions(ctx, nil, h.Ref().ID, kitPackage)
			live := slices.ContainsFunc(rs, func(r rows.Version) bool { return r.Version == v && r.State == rows.StateLive })
			if live != row {
				t.Errorf("a listing stored %t, %s: the rows %+v, want one of %s %t", listed, when, rs, v, row)
			}
		}
		marked := map[string]string{propUnread: "pub_invalid_archive", propUnchecked: "true", "pub.name": kitPackage, "pub.version": v}

		item := fill()
		state("after the fill", item, true, false)
		if got := h.ItemProperties(item.ID); !maps.Equal(got, marked) {
			t.Errorf("the properties %v, want %v", got, marked)
		}
		if r, err := send(h, http.MethodGet, listingPath(kitPackage), nil); err != nil || strings.Contains(r.Body.String(), v) {
			t.Errorf("the listing names a version whose pubspec nobody read: %v %v", r, err)
		}
		if taken, err := h.Reread(ctx, p, "the next release"); taken || !errors.Is(err, formats.ErrStillUnread) {
			t.Errorf("the second read took the archive: %t %v", taken, err)
		}
		state("after the second read", item, true, false)

		if err := h.Remove(ctx, nil, "delete", p); err != nil {
			t.Fatal(err)
		}
		state("after the removal", item, false, false)

		tw.storeListing(h.Ref().ID, listingPath(kitPackage), kitListing(kitKept, v))
		item = fill()
		if rs, _ := tw.Versions(ctx, nil, h.Ref().ID, kitPackage); len(rs) != 1 || string(rs[0].Pubspec) != pubtest.JSON(kitSpec(v)) {
			t.Errorf("a listing that names the version: the rows %+v, want its entry's pubspec", rs)
		}
		if _, got, ok := h.VersionRows(kitPackage, v); !ok || got.LeadItem != item.ID || got.Attributes == nil {
			t.Errorf("a listing that names the version: %+v %t, want it with the attributes of the listing's pubspec", got, ok)
		}
		if err := h.Remove(ctx, nil, "delete", p); err != nil {
			t.Fatal(err)
		}
		state("after the removal of the listed one", item, false, false)
	}
}

// TestR_PUB_016_AnArchiveOfAnotherSpellingIsRefused: a remote holds one spelling of a name, and the archive of another is not stored,
// whether its pubspec reads or not. An archive inspected before the name was held is no version. In-memory host, archives of a few hundred
// bytes.
func TestR_PUB_016_AnArchiveOfAnotherSpellingIsRefused(t *testing.T) {
	ctx, other := context.Background(), strings.ToUpper(kitPackage)
	p := formats.Path{Path: archivePath(other, kitKept)}
	for name, spec := range map[string]pubtest.Spec{
		"a pubspec that reads": {Name: other, Version: kitKept},
		"a pubspec of no name": {Name: "Kit-Core", Version: kitKept},
	} {
		h, body := remoteHost(kitRemote(kitKept)), pubtest.Archive(spec)
		tw := h.FormatData(ID).(*twin)
		inspect := func() (*formats.Inspection, error) {
			return remoteAdapter{f: New()}.InspectFill(ctx, h.FillContext(), p, formattest.Spool(body))
		}
		early, err := inspect()
		if err != nil || early == nil {
			t.Fatalf("%s, no spelling held: %+v %v", name, early, err)
		}
		if _, err := tw.LockPackage(ctx, nil, h.Ref().ID, names.Fold(kitPackage), kitPackage); err != nil {
			t.Fatal(err)
		}
		ins, err := inspect()
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamPackageMismatch || ins != nil {
			t.Errorf("%s: %+v %v, want upstream_package_mismatch", name, ins, err)
		}
		res, err := h.FillHeld(ctx, p, mediaArchive, body, early, formats.Digests{})
		if err != nil {
			t.Fatalf("%s, committed after the name was held: %v", name, err)
		}
		if _, marked := h.ItemProperties(res.Item.ID)[propUnread]; marked != (spec.Name != other) {
			t.Errorf("%s, committed after the name was held: the mark %t", name, marked)
		}
		if _, _, ok := h.VersionRows(other, kitKept); ok || len(tw.versions) != 0 {
			t.Errorf("%s: a version %t and the rows %+v, want none of the other spelling", name, ok, tw.versions)
		}
	}
}

// TestR_ARCH_019_AnArchivesListingIsTheOneStoredAtItsCommit: an archive whose listing was replaced between its inspection and its commit
// is recorded with what the new one says of it. In process, one archive, milliseconds.
func TestR_ARCH_019_AnArchivesListingIsTheOneStoredAtItsCommit(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	if err := storedKitListing(up)(h); err != nil {
		t.Fatal(err)
	}
	tw, at := h.FormatData(ID).(*twin), listingPath(kitPackage)
	formattest.FillAcrossAReplacement(t, h, formats.Path{Path: archivePath(kitPackage, kitKept)}, mediaArchive, kitArchive(kitKept), nil, func() {
		tw.storeListing(h.Ref().ID, at, bytes.ReplaceAll(up.Docs[at], []byte(`"retracted":false`), []byte(`"retracted":true`)))
	})
	if rs, _ := tw.Versions(t.Context(), nil, h.Ref().ID, kitPackage); len(rs) != 1 || !rs[0].Retracted {
		t.Errorf("the rows %+v, want one retracted", rs)
	}
}

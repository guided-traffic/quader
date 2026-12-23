package composer

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Composer's shasum is SHA-1 (R-COMPOSER-011)
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/observability"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// remoteHost is a remote repository over the fake upstream, with the twin as its data port.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// served sends a GET and wants 200.
func served(t *testing.T, h *formattest.Host, p string) []byte {
	t.Helper()
	r, err := send(h, http.MethodGet, p, nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("GET %s: %v %v", p, r, err)
	}
	return r.Body.Bytes()
}

// member reads an entry's member as a string, "" for none.
func member(e minify.Entry, key string) string {
	v, ok := e.Get(key)
	if !ok {
		return ""
	}
	return string(v)
}

// distOf reads an entry's dist.
func distOf(t *testing.T, e minify.Entry) upstreamDistFields {
	t.Helper()
	var d upstreamDistFields
	raw, _ := e.Get(memberDist)
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("dist %s: %v", raw, err)
	}
	return d
}

// stubDocument is an upstream's document of every case R-COMPOSER-015 names, minified as Packagist minifies: each entry after the first
// names only what changed, "__unset" a member it drops.
func stubDocument() []byte {
	ref := func(v string) string { return kitReference(v) }
	return []byte(`{"minified":"composer/2.0","packages":{"kit/core":[` +
		`{"name":"kit/core","version":"2.0.0","version_normalized":"2.0.0.0","description":"The kit.","time":"2026-12-01T10:00:00+00:00",` +
		`"dist":{"type":"zip","url":"https://api.kit.test/repos/kit/core/zipball/` + ref("2.0.0") + `","reference":"` + ref("2.0.0") + `","shasum":""},` +
		`"source":{"type":"git","url":"https://git.kit.test/kit/core.git","reference":"` + ref("2.0.0") + `"},` +
		`"notification-url":"https://packagist.org/downloads/","require":{"php":">=8.1","ext-json":"*"},"abandoned":"kit/next"},` +
		`{"version":"1.5.0","version_normalized":"1.5.0.0","dist":"__unset"},` +
		`{"version":"1.4.0","version_normalized":"1.4.0.0","dist":{"type":"phar","url":"https://api.kit.test/kit.phar","reference":"x","shasum":""}},` +
		`{"version":"1.3.0","version_normalized":"1.3.0.0","dist":{"type":"zip","url":"/dists/kit.zip","reference":"y","shasum":""}},` +
		`{"version":"dev-main","version_normalized":"dev-main","dist":{"type":"zip","url":"https://api.kit.test/z.zip","reference":"z","shasum":""}},` +
		`{"version":"one point oh","version_normalized":"__unset"},` +
		`{"name":"other/pkg","version":"1.2.0","version_normalized":"1.2.0.0"},` +
		`{"name":"kit/core","version":"1.0.0","version_normalized":"1.0.0.0","require":{"php":">=7.4"},` +
		`"dist":{"type":"tar","url":"https://api.kit.test/repos/kit/core/tarball/` + ref("1.0.0") + `","reference":"` + ref("1.0.0") + `","shasum":"` +
		strings.Repeat("ab", 20) + `"}}` +
		`]},"security-advisories":[{"advisoryId":"PKSA-1"}],"filter":{"kit/core":[{"constraint":"1.0.0","list":"malware"}]}}`)
}

// TestR_COMPOSER_015_ARemotesDocumentServesEveryArchiveOnQuader: the upstream's document expanded, each entry Quader can serve with its
// dist on Quader and without source and notification-url, every other member as the upstream wrote it; a version without a dist, a phar
// dist, a relative URL, a dev version in the tagged document, a version that does not normalize and another package's entry left out and
// counted by reason; the document-level security-advisories dropped and the filter kept; each archive's upstream URL a row of the URL map.
// Unit, about 5 ms; a document of 2 KiB.
func TestR_COMPOSER_015_ARemotesDocumentServesEveryArchiveOnQuader(t *testing.T) {
	ctx := context.Background()
	up := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitRoot, documentPath(kitPackage, false): stubDocument()}}
	h := remoteHost(up)
	body := served(t, h, documentPath(kitPackage, false))
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["security-advisories"]; ok {
		t.Error("the upstream's security-advisories are served")
	}
	if want := `{"kit/core":[{"constraint":"1.0.0","list":"malware"}]}`; string(top["filter"]) != want {
		t.Errorf("filter %s, want %s", top["filter"], want)
	}
	list := listOf(t, body, kitPackage)
	if len(list) != 2 || member(list[0], memberVersion) != `"2.0.0"` || member(list[1], memberVersion) != `"1.0.0"` {
		t.Fatalf("served %d entries %s, want 2.0.0 and 1.0.0", len(list), body)
	}
	for i, c := range []struct{ version, typ, shasum, require string }{
		{"2.0.0", distZip, "", `{"php":">=8.1","ext-json":"*"}`},
		{"1.0.0", distTar, strings.Repeat("ab", 20), `{"php":">=7.4"}`},
	} {
		e := list[i]
		d := distOf(t, e)
		want := "/dist/kit/core/" + c.version + "/" + kitReference(c.version) + "." + c.typ
		if !strings.HasSuffix(d.URL, want) || strings.Contains(d.URL, "kit.test") || d.Type != c.typ || d.Shasum != c.shasum ||
			string(d.Reference) != `"`+kitReference(c.version)+`"` {
			t.Errorf("%s: dist %+v, want %s on Quader with the upstream's reference and shasum %q", c.version, d, want, c.shasum)
		}
		for _, gone := range []string{memberSource, memberNotificationURL} {
			if _, ok := e.Get(gone); ok {
				t.Errorf("%s: %s is served", c.version, gone)
			}
		}
		if got := member(e, "require"); got != c.require {
			t.Errorf("%s: require %s, want %s", c.version, got, c.require)
		}
		for _, kept := range []string{"description", "time", "abandoned"} {
			if _, ok := e.Get(kept); !ok {
				t.Errorf("%s: %s is not served", c.version, kept)
			}
		}
	}

	// The fill's reading: the URL map's rows and the count by reason, on the replica's metric.
	m := observability.NewMetrics("all")
	f := New()
	f.Bind(h, &config.Config{}, m)
	rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
	doc := stubDocument()
	prep, err := f.Remote().PrepareFill(ctx, rc, formats.Path{Path: documentPath(kitPackage, false)}, "", bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		t.Fatal(err)
	}
	if len(prep.Mappings) != 2 || prep.Mappings[0].Path.Path != kitDist("2.0.0") ||
		prep.Mappings[0].Upstream != "https://api.kit.test/repos/kit/core/zipball/"+kitReference("2.0.0") {
		t.Errorf("URL map %+v, want the two archives at their upstream URLs", prep.Mappings)
	}
	for reason, want := range map[string]float64{
		leftNoDist: 1, leftDistType: 1, leftDistURL: 1, leftStability: 1, leftVersion: 1, leftName: 1,
	} {
		if got := counted(t, m, metricLeftOut, map[string]string{"reason": reason}); got != want {
			t.Errorf("left out for %s: %v, want %v", reason, got, want)
		}
	}
}

// counted sums a counter family's series whose labels hold want.
func counted(t *testing.T, m *observability.Metrics, name string, want map[string]string) float64 {
	t.Helper()
	fams, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	for _, f := range fams {
		if f.GetName() != name {
			continue
		}
		for _, mm := range f.GetMetric() {
			ok := true
			for k, v := range want {
				found := false
				for _, l := range mm.GetLabel() {
					found = found || (l.GetName() == k && l.GetValue() == v)
				}
				ok = ok && found
			}
			if ok {
				sum += mm.GetCounter().GetValue()
			}
		}
	}
	return sum
}

// TestR_COMPOSER_015_ADocumentWithoutAnEntryQuaderReadsIsNone: a document none of whose entries Quader reads is no document (502), and
// one that lists nothing is an empty list, as is one whose entries are read but offer no dist Quader serves (Q-COMPOSER-39, Drupal's
// dev document). Unit, microseconds.
func TestR_COMPOSER_015_ADocumentWithoutAnEntryQuaderReadsIsNone(t *testing.T) {
	read := func(doc string, dev bool) (*upstreamDocument, error) {
		return readDocument(t.Context(), newMeter(t.Context()), []byte(doc), kitPackage, dev, New().limits())
	}
	if _, err := read(`{"packages":{"kit/core":[{"name":"kit/core","version":"x y"}]}}`, false); !isKind(err, errs.UpstreamFailed) {
		t.Errorf("no entry read: %v, want 502", err)
	}
	sourceOnly := `{"packages":{"kit/core":[{"name":"kit/core","version":"dev-1.x","dist":null,` +
		`"source":{"type":"git","url":"https://git.example.org/kit/core.git","reference":"5b9f9036"}}]}}`
	if d, err := read(sourceOnly, true); err != nil || len(d.entries) != 0 || d.left[leftNoDist] != 1 {
		t.Errorf("a source-only document: %v %v, want an empty list with one entry left out for no_dist", d, err)
	}
	for _, doc := range []string{`{"packages":{"kit/core":[]}}`, `{"packages":{}}`, `{"packages":[]}`} {
		if d, err := read(doc, false); err != nil || len(d.entries) != 0 {
			t.Errorf("%s: %v %v, want an empty list", doc, d, err)
		}
	}
	for _, doc := range []string{`[]`, `{"packages":{"kit/core":{}}}`, "\xff"} {
		if _, err := read(doc, false); err == nil {
			t.Errorf("%q is read as a document", doc)
		}
	}
}

// TestR_COMPOSER_006_ARemotesArchiveIsAddressedByItsReference: the token is the upstream's reference where it is 1 to 128 characters of
// [A-Za-z0-9._-] starting with a letter or a digit, else h- and the first 40 hexadecimal digits of the SHA-256 of the dist URL; the
// version's segment before it is the version as written by the same rule, else the hash of the version (Q-COMPOSER-55); a dev version's
// archive is addressed below <name>~dev (Q-COMPOSER-36), and an address reads back as it was made. Unit, microseconds.
func TestR_COMPOSER_006_ARemotesArchiveIsAddressedByItsReference(t *testing.T) {
	const distURL = "https://ftp.drupal.org/files/projects/token-8.x-1.18.zip"
	sum := sha256.Sum256([]byte(distURL))
	hashed := "h-" + hex.EncodeToString(sum[:])[:40]
	long := strings.Repeat("a", 129)
	for _, c := range []struct{ ref, want string }{
		{"0a1b2c3d4e5f60718293a4b5c6d7e8f901234567", "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567"},
		{"8.x-1.18", "8.x-1.18"},
		{"trunk/@123", hashed},
		{strings.Repeat("a", 128), strings.Repeat("a", 128)},
		{long, hashed},
		{"", hashed},
		{"-x", hashed},
		{"..", hashed},
	} {
		if got := tokenOf(c.ref, distURL); got != c.want {
			t.Errorf("token of %q = %q, want %q", c.ref, got, c.want)
		}
	}
	branch := sha256.Sum256([]byte("dev-feature/x"))
	branchSegment := "h-" + hex.EncodeToString(branch[:])[:40]
	for _, c := range []struct {
		name    string
		dev     bool
		version string
		segment string
		want    string
	}{
		{kitPackage, false, "1.18.0", "1.18.0", "dist/kit/core/1.18.0/8.x-1.18.zip"},
		{kitPackage, false, "v2.0.0-beta1", "v2.0.0-beta1", "dist/kit/core/v2.0.0-beta1/8.x-1.18.zip"},
		{kitPackage, true, "dev-main", "dev-main", "dist/kit/core~dev/dev-main/8.x-1.18.zip"},
		{kitPackage, true, "dev-feature/x", branchSegment, "dist/kit/core~dev/" + branchSegment + "/8.x-1.18.zip"},
	} {
		p := distPath(c.name, c.dev, c.version, "8.x-1.18", distZip)
		a, ok := parseDistPath(p)
		if p != c.want || !ok || a != (distAddr{name: c.name, dev: c.dev, version: c.segment, token: "8.x-1.18", typ: distZip}) {
			t.Errorf("%s: %s reads back %+v %v", c.want, p, a, ok)
		}
	}
	if _, ok := parseDistPath("dist/kit/core/8.x-1.18.zip"); ok {
		t.Error("an address without the version's segment reads as an archive's")
	}
}

// TestR_COMPOSER_003_ARemoteAsksNoDocumentOfANameOutsideTheRule: a document or an archive of a name Composer's rule refuses, an upper-case
// spelling included, matches no route and answers 404 before the upstream is asked (R-COMPOSER-003). Unit, about 1 ms.
func TestR_COMPOSER_003_ARemoteAsksNoDocumentOfANameOutsideTheRule(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	for _, p := range []string{
		"p2/Kit/Core.json", "p2/kit/core~DEV.json", "p2/kit_/core.json", "dist/Kit/core/" + kitKept + "/" + kitReference(kitKept) + ".zip",
	} {
		// No route matches the path: the core's 404.
		if _, err := send(h, http.MethodGet, p, nil); !isKind(err, errs.NotFound) {
			t.Errorf("GET %s: %v, want 404", p, err)
		}
	}
	if asked := up.Asked(); len(asked) != 0 {
		t.Errorf("the upstream was asked %v", asked)
	}
}

// TestR_COMPOSER_014_ARemoteAsksTheAddressesItsUpstreamNames: packages.json below the upstream URL; a package's documents at the
// metadata-url, a host-relative one against the upstream's scheme and host, an absolute one as written; an archive at the URL map's row,
// so the address below the upstream is never asked; any other path none. Unit, microseconds.
func TestR_COMPOSER_014_ARemoteAsksTheAddressesItsUpstreamNames(t *testing.T) {
	ctx := context.Background()
	ra := New().Remote()
	upstream, _ := url.Parse("https://mirror.kit.test/composer/")
	rel, err := parseRoot(kitRoot)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := parseRoot([]byte(`{"metadata-url":"https://repo.packagist.org/p2/%package%.json"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		root any
		path string
		want string
	}{
		{rel, UpstreamDiscoveryPath, "https://mirror.kit.test/composer/packages.json"},
		{rel, documentPath(kitPackage, false), "https://mirror.kit.test/p2/kit/core.json"},
		{rel, documentPath(kitPackage, true), "https://mirror.kit.test/p2/kit/core~dev.json"},
		{abs, documentPath(kitPackage, false), "https://repo.packagist.org/p2/kit/core.json"},
		{abs, "notes.txt", ""},
	} {
		req, err := ra.UpstreamRequest(ctx, formats.RemoteContext{Upstream: upstream, Discovery: c.root}, formats.Path{Path: c.path}, "")
		switch {
		case c.want == "" && err == nil:
			t.Errorf("%s asks %s", c.path, req.URL)
		case c.want != "" && (err != nil || req.URL.String() != c.want):
			t.Errorf("%s asks %v (%v), want %s", c.path, req, err, c.want)
		}
	}
	if _, err := ra.UpstreamRequest(ctx, formats.RemoteContext{Upstream: upstream}, formats.Path{Path: documentPath(kitPackage, false)}, ""); err == nil {
		t.Error("a document is asked before packages.json was read")
	}
	nd, ok := ra.(formats.DocumentNamedArtifacts)
	if !ok {
		t.Fatal("the remote adapter names no archive's document")
	}
	for p, want := range map[string]string{
		distPath(kitPackage, false, "1.0.0", "abc", distZip):   "p2/kit/core.json",
		distPath(kitPackage, true, "dev-main", "abc", distZip): "p2/kit/core~dev.json",
	} {
		if doc, ok := nd.NamingDocument(formats.Path{Path: p}); !ok || doc.Path != want {
			t.Errorf("%s is named by %v %v, want %s", p, doc, ok, want)
		}
	}
}

// TestR_COMPOSER_016_AnArchivesShasumIsAnnouncedAndTheStoredOneStated: the upstream's shasum of 40 hexadecimal digits is the SHA-1 the
// engine checks, an empty one announces nothing, an archive its document does not name is 404 before any request for it; once stored, the
// archive's entry states the stored SHA-1, also of a version the upstream no longer lists. Unit, about 5 ms; archives of a few hundred
// bytes.
func TestR_COMPOSER_016_AnArchivesShasumIsAnnouncedAndTheStoredOneStated(t *testing.T) {
	ctx := context.Background()
	empty := bytes.ReplaceAll(kitDocument(kitKept), []byte(hexSHA1(kitArchive(kitKept))), nil)
	up := kitRemote(kitKept, kitRefused)
	up.Docs[documentPath(kitPackage, false)] = append(empty[:len(empty)-3:len(empty)-3], []byte(","+kitEntry(kitRefused)+"]}}")...)
	h := remoteHost(up)
	ra := New().Remote()
	for _, c := range []struct {
		path    string
		want    []byte
		missing bool
	}{
		{kitDist(kitRefused), sha1Of(kitArchive(kitRefused)), false},
		{kitDist(kitKept), nil, false},
		{kitDist("9.9.9"), nil, true},
	} {
		rq, err := h.NewRequest(ctx, http.MethodGet, c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		d, err := ra.BeforeArtifact(ctx, h, rq, formats.Path{Path: c.path})
		switch {
		case c.missing && !isKind(err, errs.NotFound):
			t.Errorf("%s: %v, want 404", c.path, err)
		case !c.missing && (err != nil || !bytes.Equal(d.SHA1, c.want) || d.SHA256 != nil):
			t.Errorf("%s announces %x (%v), want the SHA-1 %x", c.path, d.SHA1, err, c.want)
		}
	}
	if !New().Descriptor().ChecksumRequireUnsupported {
		t.Error("the format does not declare that it cannot require a SHA-256")
	}

	// Stored: the kept version with the upstream's empty shasum, and the refused one, which the upstream then drops.
	if err := storedDocuments(up)(h); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{kitKept, kitRefused} {
		if _, err := h.Fill(ctx, formats.Path{Path: kitDist(v)}, mediaZip, kitArchive(v), nil); err != nil {
			t.Fatalf("fill %s: %v", v, err)
		}
	}
	up.Docs[documentPath(kitPackage, false)] = empty
	list := listOf(t, served(t, h, documentPath(kitPackage, false)), kitPackage)
	if len(list) != 2 {
		t.Fatalf("%d entries, want the listed and the held version", len(list))
	}
	for i, v := range []string{kitKept, kitRefused} {
		if d := distOf(t, list[i]); member(list[i], memberVersion) != `"`+v+`"` || d.Shasum != hexSHA1(kitArchive(v)) {
			t.Errorf("entry %d: %s with shasum %q, want %s with the stored SHA-1", i, member(list[i], memberVersion), d.Shasum, v)
		}
	}
}

// isKind reports an error of the kind.
func isKind(err error, k errs.Kind) bool { return err != nil && errs.KindOf(err) == k }

func sha1Of(b []byte) []byte { s := sha1.Sum(b); return s[:] } //nolint:gosec // Composer's shasum

func hexSHA1(b []byte) string { return hex.EncodeToString(sha1Of(b)) }

// TestR_COMPOSER_016_AFilledArchiveIsAVersionOfTheRemote: an archive's fill records the version with the archive as its lead file, its
// properties and the row with the upstream's entry and the stored digests; a later archive of the same dev version (a branch that moved)
// joins the version and updates the row, and the earlier archive stays stored. The removal of the row's archive, permanent on a remote
// (storage.md R-STOR-018), makes the row the version's tombstone and the next fill of the archive brings it back; the removal of the earlier
// archive changes no row (R-COMPOSER-013). Unit, about 10 ms; archives of a few hundred bytes.
func TestR_COMPOSER_016_AFilledArchiveIsAVersionOfTheRemote(t *testing.T) {
	ctx := context.Background()
	up := kitRemote(kitKept)
	h := remoteHost(up)
	if err := storedDocuments(up)(h); err != nil {
		t.Fatal(err)
	}
	c, err := h.Fill(ctx, formats.Path{Path: kitDist(kitKept)}, mediaZip, kitArchive(kitKept), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := h.ItemProperties(c.Item.ID); p["composer.name"] != kitPackage || p["composer.version"] != kitKept || p["composer.versionNormalized"] != "1.2.0.0" {
		t.Errorf("properties %v", p)
	}
	row, found, err := twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, "1.2.0.0")
	if err != nil || !found || row.SHA256 != sha256.Sum256(kitArchive(kitKept)) || !bytes.Equal(row.SHA1[:], sha1Of(kitArchive(kitKept))) ||
		!bytes.Contains(row.Entry, []byte(`"source"`)) || row.State != rows.StateLive {
		t.Fatalf("row %+v %v %v, want the entry as it came with the stored digests", row, found, err)
	}

	// The dev branch moves: a second archive of dev-main.
	first := kitArchive(kitDev)
	if _, err := h.Fill(ctx, formats.Path{Path: kitDist(kitDev)}, mediaZip, first, nil); err != nil {
		t.Fatal(err)
	}
	moved := []byte(strings.ReplaceAll(kitEntry(kitDev), kitReference(kitDev), kitReference("moved")))
	devDoc := []byte(`{"minified":"composer/2.0","packages":{"kit/core":[` + string(moved) + `]}}`)
	twinOf(h).storeDocument(h.Ref().ID, documentPath(kitPackage, true), devDoc)
	second := append(bytes.Clone(first), 0)
	movedPath := distPath(kitPackage, true, kitDev, kitReference("moved"), distZip)
	if _, err := h.Fill(ctx, formats.Path{Path: movedPath}, mediaZip, second, nil); err != nil {
		t.Fatal(err)
	}
	if vs := h.StoredVersions(); len(vs) != 2 {
		t.Errorf("versions %+v, want 1.2.0 and dev-main", vs)
	}
	row, _, _ = twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, kitDev)
	if row.SHA256 != sha256.Sum256(second) {
		t.Errorf("the dev version's row names the earlier archive")
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, kitDist(kitDev), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "delete", kitDist(kitDev)); err != nil {
		t.Fatal(err)
	}
	if row, _, _ = twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, kitDev); row.State != rows.StateLive {
		t.Errorf("the earlier archive's removal moved the row to %s", row.State)
	}
	if err := h.Remove(ctx, rq, "delete", movedPath); err != nil {
		t.Fatal(err)
	}
	if row, _, _ = twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, kitDev); row.State != rows.StateDeleted {
		t.Errorf("the row's archive's removal left the row %s", row.State)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: movedPath}, mediaZip, second, nil); err != nil {
		t.Fatal(err)
	}
	if row, _, _ = twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, kitDev); row.State != rows.StateLive {
		t.Errorf("the archive's next fill left the row %s", row.State)
	}

	// A document that no longer lists the archive refuses its fill.
	twinOf(h).storeDocument(h.Ref().ID, documentPath(kitPackage, false), kitDocument("1.0.0"))
	if _, err := h.Fill(ctx, formats.Path{Path: kitDist(kitRefused)}, mediaZip, kitArchive(kitRefused), nil); !isKind(err, errs.UpstreamFailed) {
		t.Errorf("an archive its document no longer lists: %v, want 502", err)
	}
}

// TestR_COMPOSER_016_AnArchiveIsRecordedOnlyWithAnEntryThatNamesWhatItWasHeldTo: a filled archive's version is recorded with an entry
// that names what the engine held the archive to (CommitEvent.Verified, Q-COMPOSER-54), whatever another request made of the stored
// document between the gate and the commit. The gate reads the entry's shasum; then the document is refreshed (the injected step between
// the engine's check and the commit); then the fill commits with what the engine held it to under the default verify-if-available, or
// with nothing under ignore. An archive held to a SHA-1 is recorded with the refreshed entry where it names that SHA-1, its other members
// as the upstream rewrote them, and refused with 502, nothing stored, where it names another SHA-1 or none or no longer lists the archive;
// an archive held to nothing is recorded with its address's entry whatever SHA-1 that names; every row states the stored archive's SHA-1.
// Unit, milliseconds; one archive of a few hundred bytes and a document of one entry per case.
func TestR_COMPOSER_016_AnArchiveIsRecordedOnlyWithAnEntryThatNamesWhatItWasHeldTo(t *testing.T) {
	ctx := context.Background()
	archive := kitArchive(kitKept)
	sum, other := hexSHA1(archive), strings.Repeat("ab", 20)
	listed := kitDocument(kitKept)
	naming := func(s string) []byte {
		return bytes.ReplaceAll(listed, []byte(`"shasum":"`+sum+`"`), []byte(`"shasum":"`+s+`"`))
	}
	rewritten := bytes.ReplaceAll(listed, []byte(`">=8.1"`), []byte(`">=8.2"`))
	dropped := kitDocument(kitRefused)
	tagged, p := documentPath(kitPackage, false), formats.Path{Path: kitDist(kitKept)}
	for _, c := range []struct {
		name string
		// gate is the stored document the gate reads, refreshed the one by the commit.
		gate, refreshed []byte
		// ignored is the policy ignore: the engine compared nothing the gate announced.
		ignored bool
		// member is a member the recorded entry holds; "" for a fill refused.
		member string
	}{
		{"held, the refreshed entry names the SHA-1 and another require", listed, rewritten, false, `">=8.2"`},
		{"held, the refreshed entry names another SHA-1", listed, naming(other), false, ""},
		{"held, the refreshed entry names no SHA-1", listed, naming(""), false, ""},
		{"held, the upstream dropped the version before the commit", listed, dropped, false, ""},
		{"not held, the gate's entry names none and the refreshed one another SHA-1", naming(""), naming(other), false, other},
		{"not held, the policy ignores the SHA-1 and the refreshed entry names another", listed, naming(other), true, other},
		{"not held, the upstream dropped the version before the commit", naming(""), dropped, false, ""},
	} {
		t.Run("R-COMPOSER-016 "+c.name, func(t *testing.T) {
			up := kitRemote(kitKept)
			up.Docs[tagged] = c.gate
			h := remoteHost(up)
			twinOf(h).storeDocument(h.Ref().ID, tagged, c.gate)
			rq, err := h.NewRequest(ctx, http.MethodGet, p.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			announced, err := New().Remote().BeforeArtifact(ctx, h, rq, p)
			if err != nil {
				t.Fatalf("the gate: %v", err)
			}
			held := announced
			if c.ignored {
				held = formats.Digests{}
			}
			// Another request refreshes the stored document after the engine held the archive and before the fill commits.
			up.Docs[tagged] = c.refreshed
			twinOf(h).storeDocument(h.Ref().ID, tagged, c.refreshed)
			_, err = h.FillHeld(ctx, p, mediaZip, archive, nil, held)
			row, found, rerr := twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, "1.2.0.0")
			if rerr != nil {
				t.Fatal(rerr)
			}
			if c.member == "" {
				if !isKind(err, errs.UpstreamFailed) || found || len(h.LiveItems("dist/")) != 0 || len(h.StoredVersions()) != 0 {
					t.Fatalf("the fill: %v, a row %t, items %v: want 502 and nothing stored", err, found, h.LiveItems("dist/"))
				}
				return
			}
			if err != nil || !found {
				t.Fatalf("the fill: %v, a row %t: want the version recorded", err, found)
			}
			if !bytes.Contains(row.Entry, []byte(c.member)) || !bytes.Equal(row.SHA1[:], sha1Of(archive)) {
				t.Errorf("row %s with SHA-1 %x, want the refreshed entry (%s) and the stored archive's SHA-1", row.Entry, row.SHA1, c.member)
			}
		})
	}
}

// TestR_COMPOSER_016_TwoVersionsOfOneUpstreamArchiveAreServedAndRecordedEachOnItsOwn: two tags on one commit name the same upstream
// archive (one dist url, reference and shasum). Each version has an address of its own (Q-COMPOSER-55): a version the delivery rules
// refuse is refused at its address with 403 before the upstream is asked, the other version is served at its own, and a fill records the
// version its address names, also when a refresh lists the two entries in the other order between the gate and the commit; the removal
// of one version's archive takes that version's row, not the other's of the same bytes. Both orders of the upstream's entries. Unit,
// milliseconds; one archive of a few hundred bytes and a document of two entries.
func TestR_COMPOSER_016_TwoVersionsOfOneUpstreamArchiveAreServedAndRecordedEachOnItsOwn(t *testing.T) {
	status := func(r *formattest.Response, err error) string {
		if err != nil {
			return err.Error()
		}
		return strconv.Itoa(r.Code)
	}
	ctx := context.Background()
	const second = "1.2.1" // a second tag on kitKept's commit
	archive := kitArchive(kitKept)
	shared := func(v string) string {
		n, _ := semver.Normalize(v)
		return strings.Replace(kitEntry(kitKept), `"version":"`+kitKept+`","version_normalized":"1.2.0.0"`,
			`"version":"`+v+`","version_normalized":"`+n+`"`, 1)
	}
	document := func(vs ...string) []byte {
		entries := make([]string, len(vs))
		for i, v := range vs {
			entries[i] = shared(v)
		}
		return []byte(`{"packages":{"` + kitPackage + `":[` + strings.Join(entries, ",") + `]}}`)
	}
	tagged := documentPath(kitPackage, false)
	refused, _ := versionCanon{}.Canonical(kitKept)
	blocked := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{
		Kind: rc.KindVersion, Name: kitPackage, Version: refused, Effect: rc.Block,
	}}}
	for _, order := range [][]string{{kitKept, second}, {second, kitKept}} {
		t.Run("R-COMPOSER-016 the upstream lists "+strings.Join(order, " before "), func(t *testing.T) {
			listed := document(order...)
			up := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitRoot, tagged: listed}, Artifacts: map[string][]byte{}}
			// The address of each version as a client reads it from a remote that holds back nothing.
			addr := map[string]string{}
			for _, e := range listOf(t, served(t, remoteHost(up), tagged), kitPackage) {
				u := distOf(t, e).URL
				i := strings.Index(u, "/"+segDist+"/")
				p, err := url.PathUnescape(u[i+1:])
				if i < 0 || err != nil {
					t.Fatalf("dist url %s", u)
				}
				addr[strings.Trim(member(e, memberVersion), `"`)] = p
				up.Artifacts[p] = archive
			}
			if addr[kitKept] == addr[second] {
				t.Errorf("both versions are addressed at %s: a request names neither", addr[kitKept])
			}
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote, o.Delivery = formats.Remote, kitUpstream, up, blocked
			h := formattest.NewHost(New(), o)
			twinOf(h).storeDocument(h.Ref().ID, tagged, listed)
			if r, err := send(h, http.MethodGet, addr[kitKept], nil); err != nil || r.Code != http.StatusForbidden {
				t.Errorf("the refused version %s at %s: %s, want 403", kitKept, addr[kitKept], status(r, err))
			}
			if asked := up.Asked(); slices.Contains(asked, "artifact "+addr[kitKept]) && addr[kitKept] != addr[second] {
				t.Errorf("the refused version's archive was asked of the upstream: %v", asked)
			}
			if r, err := send(h, http.MethodGet, addr[second], nil); err != nil || r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), archive) {
				t.Errorf("the delivered version %s at %s: %s, want 200 and the archive", second, addr[second], status(r, err))
			}
			reversed := slices.Clone(order)
			slices.Reverse(reversed)
			// A refresh lists the entries in the other order after the gate and before the fill commits.
			twinOf(h).storeDocument(h.Ref().ID, tagged, document(reversed...))
			c, err := h.FillHeld(ctx, formats.Path{Path: addr[second]}, mediaZip, archive, nil, formats.Digests{SHA1: sha1Of(archive)})
			if err != nil {
				t.Fatalf("the fill of %s: %v", second, err)
			}
			if v := h.ItemProperties(c.Item.ID)["composer.version"]; v != second {
				t.Errorf("the archive at %s is recorded as %s, want %s", addr[second], v, second)
			}
			if _, found, _ := twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, "1.2.0.0"); found {
				t.Errorf("the refused version %s has a row from the archive of %s", kitKept, second)
			}
			row, found, _ := twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, "1.2.1.0")
			if !found || !bytes.Contains(row.Entry, []byte(`"`+second+`"`)) {
				t.Errorf("the version %s: row %t %s, want its entry", second, found, row.Entry)
			}
			// The other version's archive stored too (a fill before the rule), the same bytes: the removal of one takes the row its address
			// names, not the other's of the same SHA-256.
			held := formats.Digests{SHA1: sha1Of(archive)}
			if _, err := h.FillHeld(ctx, formats.Path{Path: addr[kitKept]}, mediaZip, archive, nil, held); err != nil {
				t.Fatalf("the fill of %s: %v", kitKept, err)
			}
			rq, err := h.NewRequest(ctx, http.MethodGet, addr[second], nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Remove(ctx, rq, "delete", addr[second]); err != nil {
				t.Fatal(err)
			}
			kept, _, _ := twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, "1.2.0.0")
			removed, _, _ := twinOf(h).Version(ctx, nil, h.Ref().ID, kitPackage, "1.2.1.0")
			if kept.State != rows.StateLive || removed.State != rows.StateDeleted {
				t.Errorf("after the removal of %s: %s is %s, %s is %s; want live and deleted", addr[second], kitKept, kept.State, second, removed.State)
			}
		})
	}
}

// TestR_COMPOSER_017_AnAbsentDocument: the upstream's 404 of the tagged versions' document is the package's absence unless the remote
// holds a version of it, which is then listed; its 404 of the dev versions' document is an empty list where the tagged one is there, and
// the package's absence where it is not. Unit, about 5 ms.
func TestR_COMPOSER_017_AnAbsentDocument(t *testing.T) {
	up := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitRoot, documentPath(kitPackage, false): kitDocument(kitKept)}, NegativeMisses: true}
	h := remoteHost(up)
	if list := listOf(t, served(t, h, documentPath(kitPackage, true)), kitPackage); len(list) != 0 {
		t.Errorf("the dev document lists %d entries, want none", len(list))
	}
	for _, p := range []string{documentPath("kit/absent", false), documentPath("kit/absent", true)} {
		if r, err := send(h, http.MethodGet, p, nil); err != nil || r.Code != http.StatusNotFound {
			t.Errorf("GET %s: %v %v, want 404", p, r, err)
		}
	}
	delete(up.Docs, documentPath(kitPackage, false))
	if r, err := send(h, http.MethodGet, documentPath(kitPackage, false), nil); err != nil || r.Code != http.StatusNotFound {
		t.Errorf("a dropped package: %v %v, want 404", r, err)
	}
	if err := holdRefused(h); err != nil {
		t.Fatal(err)
	}
	if list := listOf(t, served(t, h, documentPath(kitPackage, false)), kitPackage); len(list) != 1 || member(list[0], memberVersion) != `"`+kitRefused+`"` {
		t.Errorf("a dropped package with a held version lists %d entries, want the held one", len(list))
	}
	ra, ok := New().Remote().(formats.StoredDeletion)
	if !ok {
		t.Fatal("the remote adapter reads no deletion of a stored document")
	}
	if name, _, ok := ra.DeletedStoredVersions(formats.Path{Path: documentPath(kitPackage, false)}, ""); !ok || name != kitPackage {
		t.Errorf("the tagged document's 404 deletes %q %v, want the package", name, ok)
	}
	if _, _, ok := ra.DeletedStoredVersions(formats.Path{Path: documentPath(kitPackage, true)}, ""); ok {
		t.Error("the dev document's 404 deletes the package")
	}
}

// TestR_COMPOSER_022_ARemoteAnnouncesItsUpstreamsFilterLists: a remote's packages.json announces the lists its upstream announces, with
// metadata true and without the upstream's summary-url; an upstream without a filter, or with one Quader does not read, announces none.
// Unit, about 2 ms.
func TestR_COMPOSER_022_ARemoteAnnouncesItsUpstreamsFilterLists(t *testing.T) {
	for _, c := range []struct {
		root, want string
	}{
		{`{"metadata-url":"/p2/%package%.json","filter":{"metadata":true,"lists":{"malware":{"enabled":true}},"summary-url":"/filter.json"}}`, `{"metadata":true,"lists":{"malware":{"enabled":true}}}`},
		{`{"metadata-url":"/p2/%package%.json"}`, ""},
		{`{"metadata-url":"/p2/%package%.json","filter":{"metadata":false,"lists":{"malware":{}}}}`, ""},
		{`{"metadata-url":"/p2/%package%.json","filter":{"metadata":true,"lists":[]}}`, ""},
	} {
		h := remoteHost(&formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: []byte(c.root)}})
		var root map[string]json.RawMessage
		if err := json.Unmarshal(served(t, h, FileRoot), &root); err != nil {
			t.Fatal(err)
		}
		if string(root["filter"]) != c.want {
			t.Errorf("%s: filter %s, want %q", c.root, root["filter"], c.want)
		}
		if _, ok := root["metadata-url"]; !ok {
			t.Errorf("%s: no metadata-url", c.root)
		}
	}
	h := remoteHost(&formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: []byte(`{"providers-url":"/p/%package%.json"}`)}})
	if r, err := send(h, http.MethodGet, FileRoot, nil); err != nil || r.Code != http.StatusBadGateway {
		t.Errorf("a Composer 1 upstream: %v %v, want 502", r, err)
	}
}

// TestR_COMPOSER_012_AnUpstreamsAbandonedIsTheRemotesMark: the fill of a tagged versions' document mirrors its newest entry's abandoned
// into the package's mark, without an event, and a document without it clears the mark; the package screens show it as the deprecation.
// Unit, about 2 ms.
func TestR_COMPOSER_012_AnUpstreamsAbandonedIsTheRemotesMark(t *testing.T) {
	ctx := context.Background()
	up := kitRemote(kitKept)
	h := remoteHost(up)
	p := documentPath(kitPackage, false)
	up.Docs[p] = stubDocument()
	if err := h.FillUpstream(ctx, p); err != nil {
		t.Fatal(err)
	}
	a, found, _ := twinOf(h).Abandoned(ctx, nil, h.Ref().ID, kitPackage)
	if !found || a.Replacement != "kit/next" || len(twinOf(h).changes) != 0 {
		t.Errorf("mark %+v %v, events %v; want kit/next without an event", a, found, twinOf(h).changes)
	}
	vs := []formats.ViewVersion{{ID: 7, Repo: h.Ref(), Package: kitPackage, Version: "2.0.0"}}
	got, err := New().View().Describe(ctx, h, vs, formats.ViewSummary, nil)
	if err != nil || got[7].Deprecation == nil || got[7].Deprecation.Alternate == nil || got[7].Deprecation.Alternate.Package != "kit/next" {
		t.Errorf("view %+v %v, want the deprecation with kit/next", got, err)
	}
	up.Docs[p] = kitDocument(kitKept)
	if err := h.FillUpstream(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := twinOf(h).Abandoned(ctx, nil, h.Ref().ID, kitPackage); found {
		t.Error("a document without abandoned left the mark")
	}
}

// TestR_COMPOSER_013_ARemotesVersionIsPromotedIntoALocal: a remote's stored version is copied into a local as its archive at the local's
// address with the upstream's entry, less the members a local writes itself and the source and notification-url no entry of Quader
// carries; a dev version and a tar archive are refused before anything is copied. Unit, about 5 ms; archives of a few hundred bytes.
func TestR_COMPOSER_013_ARemotesVersionIsPromotedIntoALocal(t *testing.T) {
	ctx := context.Background()
	f := New()
	up := kitRemote(kitKept)
	so := hostOptions()
	so.Class, so.RemoteURL, so.Remote = formats.Remote, kitUpstream, up
	src := formattest.NewHost(f, so)
	do := hostOptions()
	do.Data, do.RepoKey, do.RepoID, do.FirstID = so.Data, "local", 2, 1<<20
	dst := formattest.NewHost(f, do)
	if err := storedDocuments(up)(src); err != nil {
		t.Fatal(err)
	}
	var lead formats.Committed
	for _, v := range []string{kitKept, kitDev} {
		c, err := src.Fill(ctx, formats.Path{Path: kitDist(v)}, mediaZip, kitArchive(v), nil)
		if err != nil {
			t.Fatal(err)
		}
		if v == kitKept {
			lead = c
		}
	}
	closure := func(v string) []formats.ClosureItem {
		t.Helper()
		items, err := f.VersionClosure(ctx, src, src.Ref(), formats.CopyVersion{Package: kitPackage, Version: v, TargetPackage: kitPackage, TargetVersion: v})
		if err != nil || len(items) != 1 {
			t.Fatalf("closure of %s: %+v %v", v, items, err)
		}
		return items
	}
	if dev := closure(kitDev); dev[0].Refusal == nil || errs.KindOf(dev[0].Refusal) != errs.Unprocessable {
		t.Errorf("a dev version's closure %+v, want its refusal", dev)
	}
	items := closure(kitKept)
	if items[0].Source != kitDist(kitKept) || items[0].Target != archivePath(kitPackage, kitKept) || items[0].Refusal != nil {
		t.Fatalf("closure %+v, want the archive at the local's address", items)
	}
	sp, sv, ok := src.VersionRows(kitPackage, kitKept)
	if !ok {
		t.Fatal("the fill stored no version")
	}
	archive := kitArchive(kitKept)
	sum := sha256.Sum256(archive)
	target := dst.PutItem(items[0].Target, mediaZip, archive)
	caller, err := dst.NewRequest(ctx, http.MethodPut, archivePath(kitPackage, kitKept), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.WriteCopy(ctx, caller, func(tx formats.Tx, w formats.PackageWriter) error {
		return f.OnItemsCopied(ctx, tx, formats.CopyEvent{
			Source: src.Ref(), Target: dst.Ref(), Package: kitPackage, Version: kitKept, TargetPackage: kitPackage, TargetVersion: kitKept,
			SourceVersion: sv, SourcePackage: sp, Packages: w, Data: do.Data,
			Items: []formats.CopiedItem{{Source: lead.Item, Target: target, Version: sv.ID, SHA256: sum[:], Size: int64(len(archive))}},
		})
	}); err != nil {
		t.Fatal(err)
	}
	list := listOf(t, served(t, dst, documentPath(kitPackage, false)), kitPackage)
	if len(list) != 1 {
		t.Fatalf("the local lists %d versions, want the copy", len(list))
	}
	d := distOf(t, list[0])
	if !strings.HasSuffix(d.URL, "/"+archivePath(kitPackage, kitKept)) || d.Shasum != hexSHA1(archive) || string(d.Reference) != `"`+hexSHA1(archive)+`"` {
		t.Errorf("dist %+v, want the local's address with the archive's SHA-1", d)
	}
	if _, ok := list[0].Get(memberSource); ok {
		t.Error("the copy serves the upstream's source")
	}
	if got := member(list[0], "require"); got != `{"php":">=8.1"}` {
		t.Errorf("require %s, want the upstream's", got)
	}
}

// TestR_COMPOSER_005_ARemotesChangedDocumentIsDatedAfterTheOneBefore: a remote's document whose upstream changed is dated after the
// date its bytes before were given, also within the same second (Q-COMPOSER-4): the stamp book names the document, not the upstream's
// digest, so Composer's If-Modified-Since never answers 304 to a change. Unit, about 5 ms; two documents of 2 KiB.
func TestR_COMPOSER_005_ARemotesChangedDocumentIsDatedAfterTheOneBefore(t *testing.T) {
	p := documentPath(kitPackage, false)
	up := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitRoot, p: stubDocument()}}
	h := remoteHost(up)
	dated := func() (time.Time, []byte) {
		t.Helper()
		r, err := send(h, http.MethodGet, p, nil)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("GET %s: %v %v", p, r, err)
		}
		at, err := http.ParseTime(r.Header().Get("Last-Modified"))
		if err != nil {
			t.Fatalf("Last-Modified %q: %v", r.Header().Get("Last-Modified"), err)
		}
		return at, r.Body.Bytes()
	}
	first, before := dated()
	up.Docs[p] = bytes.Replace(stubDocument(), []byte(`"The kit."`), []byte(`"The kit, changed."`), 1)
	second, after := dated()
	if bytes.Equal(before, after) {
		t.Fatal("the changed upstream document served the same bytes")
	}
	if !second.After(first) {
		t.Errorf("the changed document is dated %v, not after %v", second, first)
	}
}

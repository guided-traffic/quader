package pub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
)

// entry is a version's object of the tests' listings.
func entry(version string, retracted bool) Entry {
	var sum [32]byte
	sum[0], sum[31] = 0xab, 0x01
	return Entry{
		Version: version, Retracted: retracted, ArchiveURL: "https://quader.example.com/api/pub/it/main/" + archivePath("acme_core", version),
		SHA256: sum, Pubspec: json.RawMessage(`{"name":"acme_core","version":"` + version + `"}`),
		Published: time.Date(2026, 12, 19, 10, 0, 0, 123456789, time.FixedZone("CET", 3600)),
	}
}

// TestR_PUB_007_TheListingIsRenderedInTheSpecificationsOrder holds a listing byte for byte: name, isDiscontinued and replacedBy,
// advisoriesUpdated, latest and versions, each version's object in its order, times in UTC with microseconds, no escape of HTML's
// characters. Milliseconds, no data.
func TestR_PUB_007_TheListingIsRenderedInTheSpecificationsOrder(t *testing.T) {
	at := time.Date(2026, 12, 18, 8, 30, 0, 0, time.UTC)
	got, err := renderListing(Listing{
		Name: "acme_core", Discontinued: true, ReplacedBy: "acme_next", AdvisoriesUpdated: &at,
		Versions: []Entry{entry("1.0.0", false), entry("1.1.0", true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	obj := func(v string, retracted string) string {
		return `{"version":"` + v + `","retracted":` + retracted + `,"archive_url":"https://quader.example.com/api/pub/it/main/packages/acme_core/` +
			`versions/` + v + `.tar.gz","archive_sha256":"ab000000000000000000000000000000000000000000000000000000000000` +
			`01","pubspec":{"name":"acme_core","version":"` + v + `"},"published":"2026-12-19T09:00:00.123456Z"}`
	}
	want := `{"name":"acme_core","isDiscontinued":true,"replacedBy":"acme_next","advisoriesUpdated":"2026-12-18T08:30:00Z","latest":` +
		obj("1.0.0", "false") + `,"versions":[` + obj("1.0.0", "false") + `,` + obj("1.1.0", "true") + `]}`
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if !json.Valid(got) {
		t.Error("the listing is no JSON")
	}
	plain, err := renderListing(Listing{Name: "acme_core", Versions: []Entry{{Version: "1.0.0", ArchiveURL: "https://h/a?b&c<d>", Pubspec: json.RawMessage(`{}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(plain); strings.Contains(s, "isDiscontinued") || strings.Contains(s, "advisoriesUpdated") || strings.Contains(s, "published") ||
		!strings.Contains(s, `"archive_url":"https://h/a?b&c<d>"`) {
		t.Errorf("a plain listing: %s", s)
	}
	if _, err := renderListing(Listing{Name: "acme_core"}); err == nil {
		t.Error("a listing without a version renders")
	}
}

// TestR_PUB_007_LatestIsThePrimaryVersionNotRetracted: latest is pub's primary version of the versions not retracted, a release before
// a pre-release, and of all versions where every one is retracted. Milliseconds, no data.
func TestR_PUB_007_LatestIsThePrimaryVersionNotRetracted(t *testing.T) {
	cases := []struct {
		name string
		es   []Entry
		want string
	}{
		{"the newest release", []Entry{entry("1.0.0", false), entry("1.2.0", false), entry("2.0.0-dev.1", false)}, "1.2.0"},
		{"a retracted newest is skipped", []Entry{entry("1.0.0", false), entry("1.2.0", true)}, "1.0.0"},
		{"pre-releases alone", []Entry{entry("1.0.0-dev.1", false), entry("1.0.0-dev.2", false)}, "1.0.0-dev.2"},
		{"every version retracted", []Entry{entry("1.0.0", true), entry("1.1.0", true)}, "1.1.0"},
		{"build metadata above its release", []Entry{entry("1.0.0", false), entry("1.0.0+1", false)}, "1.0.0+1"},
	}
	for _, c := range cases {
		i, err := latestOf(c.es)
		if err != nil || i < 0 || c.es[i].Version != c.want {
			t.Errorf("%s: %d %v, want %s", c.name, i, err, c.want)
		}
	}
}

// TestR_PUB_007_AListingCarriesItsETagAndAnswers304: the listing's ETag is the SHA-256 of its bytes; If-None-Match with it, weak or in a
// list, answers 304 without a body; a new version changes it. Through the test host over the twin, archives of about a kilobyte.
func TestR_PUB_007_AListingCarriesItsETagAndAnswers304(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if err := published(pubtest.Spec{Name: "acme_core", Version: v})(h); err != nil {
			t.Fatal(err)
		}
	}
	r, err := send(h, http.MethodGet, "api/packages/acme_core", nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("%v %d %s", err, r.Code, r.Body)
	}
	etag := r.Header().Get("ETag")
	if r.Header().Get("Content-Type") != "application/vnd.pub.v2+json" || r.Header().Get("Cache-Control") != "no-cache" || etag == "" {
		t.Fatalf("headers %v", r.Header())
	}
	for _, inm := range []string{etag, "W/" + etag, `"other", ` + etag, "*"} {
		r, err := send(h, http.MethodGet, "api/packages/acme_core", nil, func(r *http.Request) { r.Header.Set("If-None-Match", inm) })
		if err != nil || r.Code != http.StatusNotModified || r.Body.Len() != 0 {
			t.Errorf("If-None-Match %s: %v %d %s", inm, err, r.Code, r.Body)
		}
	}
	if err := published(pubtest.Spec{Name: "acme_core", Version: "1.2.0"})(h); err != nil {
		t.Fatal(err)
	}
	r, err = send(h, http.MethodGet, "api/packages/acme_core", nil, func(r *http.Request) { r.Header.Set("If-None-Match", etag) })
	if err != nil || r.Code != http.StatusOK || r.Header().Get("ETag") == etag {
		t.Fatalf("after a publish: %v %d %q", err, r.Code, r.Header().Get("ETag"))
	}
}

// TestR_PUB_008_AVersionsDocumentIsItsObjectOfTheListing: api/packages/<name>/versions/<version> answers the bytes of the version's
// object in the listing the same caller reads; a version the listing does not hold is 404. Through the test host, archives of about a
// kilobyte.
func TestR_PUB_008_AVersionsDocumentIsItsObjectOfTheListing(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	for _, v := range []string{"1.0.0", "1.1.0-dev.1"} {
		if err := published(pubtest.Spec{Name: "acme_core", Version: v})(h); err != nil {
			t.Fatal(err)
		}
	}
	l, err := send(h, http.MethodGet, "api/packages/acme_core", nil)
	if err != nil || l.Code != http.StatusOK {
		t.Fatalf("%v %d", err, l.Code)
	}
	want, found, err := versionEntry(l.Body.Bytes(), "1.1.0-dev.1")
	if err != nil || !found {
		t.Fatalf("%v %v", found, err)
	}
	r, err := send(h, http.MethodGet, "api/packages/acme_core/versions/1.1.0-dev.1", nil)
	if err != nil || r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), want) || r.Header().Get("ETag") == "" {
		t.Fatalf("%v %d %s", err, r.Code, r.Body)
	}
	r, err = send(h, http.MethodGet, "api/packages/acme_core/versions/2.0.0", nil)
	if err != nil || r.Code != http.StatusNotFound {
		t.Fatalf("an unknown version: %v %d %s", err, r.Code, r.Body)
	}
}

// TestR_PUB_007_AVersionTheCallerMayNotReadIsLeftOut: a listing names only the versions whose archive the caller may read (R-AUTHZ-016),
// latest among them, and a version's document of another answers 404. Through the test host, whose grant hides one archive; the
// integration tier has no rule that hides one version of a local pub repository before the format's exposure (package PUB-8). Archives
// of about a kilobyte.
func TestR_PUB_007_AVersionTheCallerMayNotReadIsLeftOut(t *testing.T) {
	hidden := ""
	o := hostOptions()
	o.Allow = func(tg formats.Target) error {
		if hidden != "" && tg.Path == hidden {
			return errs.E(errs.NotFound, errs.CodeNotFound, "hidden")
		}
		return nil
	}
	h := formattest.NewHost(New(), o)
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if err := published(pubtest.Spec{Name: "acme_core", Version: v})(h); err != nil {
			t.Fatal(err)
		}
	}
	hidden = archivePath("acme_core", "1.1.0")
	r, err := send(h, http.MethodGet, "api/packages/acme_core", nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("%v %d %s", err, r.Code, r.Body)
	}
	var l struct {
		Latest   struct{ Version string }   `json:"latest"`
		Versions []struct{ Version string } `json:"versions"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &l); err != nil || len(l.Versions) != 1 || l.Versions[0].Version != "1.0.0" || l.Latest.Version != "1.0.0" {
		t.Fatalf("%v %s", err, r.Body)
	}
	if r, err := send(h, http.MethodGet, "api/packages/acme_core/versions/1.1.0", nil); err != nil || r.Code != http.StatusNotFound {
		t.Fatalf("the hidden version's document: %v %d", err, r.Code)
	}
}

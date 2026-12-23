package composer

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Composer's dist shasum is SHA-1 (R-COMPOSER-006)
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

const testRepo = "https://quader.example.com/api/composer/acme/php/"

// rowOf is the stored row of a version of acme/hello with the members of entry.
func rowOf(t *testing.T, v, entry string, published time.Time) rows.Version {
	t.Helper()
	n, err := semver.Normalize(v)
	if err != nil {
		t.Fatal(err)
	}
	return rows.Version{
		RepoID: 1, Name: "acme/hello", Normalized: n, Version: v, SortKey: semver.Key(v), SHA1: sha1.Sum([]byte(v)),
		SHA256: sha256.Sum256([]byte(v)), Entry: []byte(entry), State: rows.StateLive, PublishedAt: published,
	}
}

// listOf reads a rendered document: its minified marker and its list of the one package, expanded.
func listOf(t *testing.T, doc []byte, name string) []minify.Entry {
	t.Helper()
	var d struct {
		Minified string                     `json:"minified"`
		Packages map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(doc, &d); err != nil || d.Minified != minified || len(d.Packages) != 1 {
		t.Fatalf("document %s: %v", doc, err)
	}
	var out []minify.Entry
	err := minify.ReadList(json.NewDecoder(bytes.NewReader(d.Packages[name])), true,
		minify.Bounds{Versions: MaxVersions, EntryBytes: 1 << 20, Members: maxExpandedMembers, Bytes: maxExpandedBytes, Limits: untrusted.DefaultLimits()},
		func(e minify.Entry) error { out = append(out, e); return nil })
	if err != nil {
		t.Fatalf("list of %s: %v", doc, err)
	}
	return out
}

// TestR_COMPOSER_005_TheRendererListsTheVersionsNewestFirstMinified: a package's document lists the versions asked, the newest first by
// Composer's order, each minified against the one before ("__unset" for a member it lacks), and composer/metadata-minifier's expand
// turns the list back into each version's entry: name, version, version_normalized, the stored members, time (composer.json's, else the
// upload's), published-time and the dist of R-COMPOSER-006.
func TestR_COMPOSER_005_TheRendererListsTheVersionsNewestFirstMinified(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	st := newTwin()
	for _, r := range []rows.Version{
		rowOf(t, "1.0.0", `{"description":"Hello"}`, at),
		rowOf(t, "1.0.1", `{"description":"Hello","require":{"php":">=8.1"},"time":"2026-01-02T03:04:05+00:00"}`, at.Add(time.Hour)),
		rowOf(t, "v1.1.0", `{"description":"Hello","require":{"php":">=8.2"}}`, at.Add(2*time.Hour)),
		rowOf(t, "2.0.0-beta1", `{"description":"Hello, again"}`, at.Add(3*time.Hour)),
	} {
		if err := st.PutVersion(context.Background(), nil, r); err != nil {
			t.Fatal(err)
		}
		st.versions[len(st.versions)-1].PublishedAt = r.PublishedAt
	}
	lim := untrusted.DefaultLimits()
	doc, err := renderDocument(context.Background(), st, 1, "acme/hello", []string{"1.0.0", "1.0.1", "v1.1.0", "2.0.0-beta1"}, testRepo, lim)
	if err != nil {
		t.Fatal(err)
	}
	got := listOf(t, doc, "acme/hello")
	var order []string
	for i, e := range got {
		v, _ := e.Get("version")
		order = append(order, strings.Trim(string(v), `"`))
		var row rows.Version
		for _, r := range st.versions {
			if `"`+r.Version+`"` == string(v) {
				row = r
			}
		}
		want, err := entryOf(&row, testRepo, nil, lim)
		if err != nil {
			t.Fatal(err)
		}
		// The expand keeps the members of the entry before in their places, as PHP's array_merge does: the order of members may differ.
		if !sameJSON(t, e.AppendJSON(nil), want.AppendJSON(nil)) {
			t.Errorf("entry %d expands to\n%s\nwant\n%s", i, e.AppendJSON(nil), want.AppendJSON(nil))
		}
	}
	if !slices.Equal(order, []string{"2.0.0-beta1", "v1.1.0", "1.0.1", "1.0.0"}) {
		t.Fatalf("order %v", order)
	}
	if !bytes.Contains(doc, []byte(`"require":"__unset"`)) {
		t.Errorf("1.0.0 after 1.0.1 does not unset require: %s", doc)
	}
	first := got[3]
	if tm, _ := first.Get("time"); string(tm) != `"2026-12-18T09:30:00+00:00"` {
		t.Errorf("time of 1.0.0 = %s, want the upload's", tm)
	}
	if tm, _ := got[2].Get("time"); string(tm) != `"2026-01-02T03:04:05+00:00"` {
		t.Errorf("time of 1.0.1 = %s, want composer.json's", tm)
	}
	sum := sha1.Sum([]byte("1.0.0"))
	wantDist := `{"type":"zip","url":"` + testRepo + `acme/hello/1.0.0.zip","reference":"` + hex.EncodeToString(sum[:]) + `","shasum":"` + hex.EncodeToString(sum[:]) + `"}`
	if d, _ := first.Get("dist"); string(d) != wantDist {
		t.Errorf("dist = %s, want %s", d, wantDist)
	}

	// The versions asked, no other: what the caller may read (filter.go).
	doc, err = renderDocument(context.Background(), st, 1, "acme/hello", []string{"1.0.0"}, testRepo, lim)
	if err != nil {
		t.Fatal(err)
	}
	if got := listOf(t, doc, "acme/hello"); len(got) != 1 {
		t.Fatalf("one version asked, %d listed: %s", len(got), doc)
	}
	doc, err = renderDocument(context.Background(), st, 1, "acme/hello", nil, testRepo, lim)
	if err != nil || string(doc) != `{"minified":"composer/2.0","packages":{"acme/hello":[]}}` {
		t.Fatalf("no version: %s %v", doc, err)
	}
}

// sameJSON reports whether two JSON texts hold the same values, members in any order.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

// TestR_COMPOSER_005_TheTwoDocumentsSplitByStability: the document ~dev lists the dev versions (dev-<branch>, <n>.x-dev), the other
// every version of another stability.
func TestR_COMPOSER_005_TheTwoDocumentsSplitByStability(t *testing.T) {
	var vs []formats.VersionRow
	for _, v := range []string{"dev-main", "1.0.0", "1.x-dev", "2.0.0-RC1", "v2.1.0-alpha3", "dev-feature/x"} {
		vs = append(vs, formats.VersionRow{Version: v})
	}
	if got := ofStability(vs, true); !slices.Equal(got, []string{"dev-main", "1.x-dev", "dev-feature/x"}) {
		t.Errorf("~dev lists %v", got)
	}
	if got := ofStability(vs, false); !slices.Equal(got, []string{"1.0.0", "2.0.0-RC1", "v2.1.0-alpha3"}) {
		t.Errorf("the tagged document lists %v", got)
	}
}

// TestR_COMPOSER_005_ADocumentIsDatedByItsBytes: a document's date is the second its bytes were made; the same bytes keep their date, a
// change within the second is dated a second after the date before (Q-COMPOSER-4); If-Modified-Since at or after the date is 304, and
// If-None-Match, which a Bastion sends, decides alone where it is present.
func TestR_COMPOSER_005_ADocumentIsDatedByItsBytes(t *testing.T) {
	var b stampBook
	t0 := time.Date(2026, 12, 18, 9, 30, 0, 400_000_000, time.UTC)
	a, c := sha256.Sum256([]byte("a")), sha256.Sum256([]byte("c"))
	first := b.date("k", a, t0)
	if !first.Equal(t0.Truncate(time.Second)) {
		t.Fatalf("first date %v", first)
	}
	if got := b.date("k", a, t0.Add(5*time.Second)); !got.Equal(first) {
		t.Errorf("the same bytes are dated %v, want %v", got, first)
	}
	changed := b.date("k", c, t0.Add(100*time.Millisecond))
	if !changed.Equal(first.Add(time.Second)) {
		t.Errorf("a change within the second is dated %v, want %v", changed, first.Add(time.Second))
	}
	if got := b.date("k", a, t0.Add(200*time.Millisecond)); !got.Equal(changed.Add(time.Second)) {
		t.Errorf("a change back within the second is dated %v, want %v", got, changed.Add(time.Second))
	}
	if got := b.date("other", c, t0); !got.Equal(first) {
		t.Errorf("another document is dated %v, want %v", got, first)
	}

	etag := `W/"abc"`
	req := func(h map[string]string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for k, v := range h {
			r.Header.Set(k, v)
		}
		return r
	}
	for _, c := range []struct {
		h    map[string]string
		want bool
	}{
		{map[string]string{"If-Modified-Since": first.Format(http.TimeFormat)}, true},
		{map[string]string{"If-Modified-Since": first.Add(time.Hour).Format(http.TimeFormat)}, true},
		{map[string]string{"If-Modified-Since": first.Add(-time.Second).Format(http.TimeFormat)}, false},
		{map[string]string{"If-Modified-Since": "yesterday"}, false},
		{map[string]string{"If-None-Match": `"abc"`}, true},
		{map[string]string{"If-None-Match": `W/"x", W/"abc"`}, true},
		{map[string]string{"If-None-Match": `W/"x"`, "If-Modified-Since": first.Format(http.TimeFormat)}, false},
		{map[string]string{"If-None-Match": "*"}, true},
		{nil, false},
	} {
		if got := notModified(req(c.h), etag, first); got != c.want {
			t.Errorf("%v: notModified = %v", c.h, got)
		}
	}
}

// TestR_COMPOSER_005_GzipWhereTheRequestTakesIt: Composer's Accept-Encoding takes gzip; a quality of zero refuses it, and a wildcard is not
// read as consent.
func TestR_COMPOSER_005_GzipWhereTheRequestTakesIt(t *testing.T) {
	for h, want := range map[string]bool{
		"deflate, gzip, br, zstd": true, "gzip;q=0.5": true, "x-gzip": true, "GZIP": true, "gzip;q=0": false, "*": false, "": false,
		"br, zstd": false, "identity": false,
	} {
		if got := acceptsGzip(h); got != want {
			t.Errorf("%q: %v", h, got)
		}
	}
}

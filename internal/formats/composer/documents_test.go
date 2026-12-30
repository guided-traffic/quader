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
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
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

// TestR_COMPOSER_005_AConditionalRequestIsDecidedByDateOrETag: If-Modified-Since at or after a document's date is 304, and If-None-Match,
// which a Bastion sends, decides alone where it is present.
func TestR_COMPOSER_005_AConditionalRequestIsDecidedByDateOrETag(t *testing.T) {
	first := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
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

// TestR_COMPOSER_005_TwoReplicasDateADocumentAlike: two replicas over one database give a document one Last-Modified by the database's
// clock, whichever rendered it first: the same bytes keep the date hours later and on the other replica, which answers 304 to a client
// that holds them; a change is dated by the same clock, and the return to the bytes before, within that second and on the replica that
// still keeps them, one second later, so a client that holds the change is told of it (Q-COMPOSER-15390). Unit; documents of 2 KiB.
func TestR_COMPOSER_005_TwoReplicasDateADocumentAlike(t *testing.T) {
	p := documentPath(kitPackage, false)
	up := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitRoot, p: stubDocument()}}
	clock := time.Date(2026, 12, 1, 12, 0, 0, 200e6, time.UTC)
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote, o.Now = formats.Remote, kitUpstream, up, func() time.Time { return clock }
	a, b := formattest.NewHost(New(), o), formattest.NewHost(New(), o)
	expect := func(when string, h *formattest.Host, since, want time.Time, code int) {
		t.Helper()
		r, err := send(h, http.MethodGet, p, nil, func(rq *http.Request) {
			if !since.IsZero() {
				rq.Header.Set("If-Modified-Since", since.Format(http.TimeFormat))
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Header().Get("Last-Modified"); r.Code != code || got != want.Format(http.TimeFormat) {
			t.Errorf("%s: %d dated %q, want %d dated %q", when, r.Code, got, code, want.Format(http.TimeFormat))
		}
	}
	first := clock.Truncate(time.Second)
	expect("the first rendering", a, time.Time{}, first, http.StatusOK)
	clock = clock.Add(3 * time.Hour)
	expect("the same bytes on the other replica", b, first, first, http.StatusNotModified)
	up.Docs[p] = bytes.Replace(stubDocument(), []byte(`"The kit."`), []byte(`"The kit, changed."`), 1)
	second := clock.Truncate(time.Second)
	expect("a change", b, first, second, http.StatusOK)
	expect("the change on the other replica", a, second, second, http.StatusNotModified)
	up.Docs[p] = stubDocument()
	expect("the bytes before the change", a, second, second.Add(time.Second), http.StatusOK)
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

// TestR_COMPOSER_005_AReadThatStartsOverStartsTheDocumentOver: rows read again after a lost connection leave each version once in a local's
// document, minified, in the document a virtual repository merges and among a remote's stored versions. Unit, two
// versions, milliseconds.
func TestR_COMPOSER_005_AReadThatStartsOverStartsTheDocumentOver(t *testing.T) {
	st := newTwin()
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if err := st.PutVersion(t.Context(), nil, rowOf(t, v, `{"description":"Hello"}`, time.Unix(1_790_000_000, 0))); err != nil {
			t.Fatal(err)
		}
	}
	h := formattest.NewHost(New(), formattest.HostOptions{Data: st})
	p, lim := formats.Path{Path: "p2/acme/hello.json"}, untrusted.DefaultLimits()
	type answers struct {
		document, part string
		held           []string
	}
	read := func(lost int) (a answers) {
		st.lost = lost
		doc, err := renderDocument(t.Context(), st, 1, "acme/hello", []string{"1.0.0", "1.1.0"}, testRepo, lim)
		if err != nil {
			t.Fatal(err)
		}
		part, _, ok, err := New().Virtual().(virtualAdapter).LocalDocument(t.Context(), &formats.Request{Host: h}, formats.RepoRef{ID: 1}, p, "")
		if err != nil || !ok {
			t.Fatalf("the member's document: %v %v", ok, err)
		}
		mem := workmem.NewMeter(t.Context(), 1)
		defer mem.Release()
		es, _, _, err := withHeld(t.Context(), mem, st, 1, "acme/hello", false, nil, lim)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			a.held = append(a.held, e.normalized)
		}
		a.document, a.part = string(doc), string(part)
		return a
	}
	want := read(0)
	if n := len(listOf(t, []byte(want.document), "acme/hello")); n != 2 {
		t.Fatalf("%d versions, want two", n)
	}
	for lost := 1; lost <= 2; lost++ {
		got := read(lost)
		if got.document != want.document {
			t.Errorf("a read that starts over after %d rows renders\n%s\nwant\n%s", lost, got.document, want.document)
		}
		if got.part != want.part {
			t.Errorf("a read that starts over after %d rows gives the merge\n%s\nwant\n%s", lost, got.part, want.part)
		}
		if !slices.Equal(got.held, want.held) {
			t.Errorf("a read that starts over after %d rows holds %v, want %v", lost, got.held, want.held)
		}
	}
}

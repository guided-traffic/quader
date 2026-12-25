package repository

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// pacedCatalog is the catalog of the tests with a format of two presets, one of them with a pace.
func pacedCatalog() *catalog.Registry {
	cat := testCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pacedfmt", Classes: []Class{Remote}, Layout: "pacedfmt", ProtocolBasePath: "/api/pacedfmt/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, UpstreamPresets: []catalog.UpstreamPreset{
			{ID: "free", DisplayName: "Free", URL: "https://free.example/", Default: true},
			{ID: "paced", DisplayName: "Paced", URL: "https://paced.example/feed/", UpstreamRequestsPerMinute: 40},
		},
	}, Names: lower{}})
	return cat
}

// TestR_REPO_3270_AnOmittedPaceIsThePresetsAndNullIsNone: a remote whose document omits limits.maxUpstreamRequestsPerMinute stores the
// pace of the preset on its upstream's host, none where the host has none; an explicit null stores none and a value is kept.
func TestR_REPO_3270_AnOmittedPaceIsThePresetsAndNullIsNone(t *testing.T) {
	cat := pacedCatalog()
	n := func(v int) *int { return &v }
	for name, c := range map[string]struct {
		remote string
		want   *int
	}{
		"omitted limits on the preset's host":           {`{"url":"https://paced.example/feed/"}`, n(40)},
		"limits without the member, another path of it": {`{"url":"https://paced.example/other/","limits":{"maxConcurrentFetches":8}}`, n(40)},
		"an explicit null":                              {`{"url":"https://paced.example/feed/","limits":{"maxUpstreamRequestsPerMinute":null}}`, nil},
		"an explicit value":                             {`{"url":"https://paced.example/feed/","limits":{"maxUpstreamRequestsPerMinute":7}}`, n(7)},
		"a preset without a pace":                       {`{"url":"https://free.example/"}`, nil},
		"a host of no preset":                           {`{"url":"https://hub.example/"}`, nil},
		"a value on a host of no preset":                {`{"url":"https://hub.example/","limits":{"maxUpstreamRequestsPerMinute":60000}}`, n(60000)},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := DecodeDocument([]byte(`{"key":"paced","class":"remote","format":"pacedfmt","remote":` + c.remote + `}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, v := validate(cat, &d, true); v.err() != nil {
				t.Fatal(v.err())
			}
			if got := settingsOf(t, d).Limits.MaxUpstreamRequestsPerMinute; intOr(got, 0) != intOr(c.want, 0) || (got == nil) != (c.want == nil) {
				t.Fatalf("maxUpstreamRequestsPerMinute = %d (null: %v), want %d", intOr(got, 0), got == nil, intOr(c.want, 0))
			}
		})
	}
	for _, v := range []string{"0", "-1", "60001"} {
		_, bad := validateRemoteDoc(t, `{"limits":{"maxUpstreamRequestsPerMinute":`+v+`}}`)
		if got := fieldsOf(bad.err())["/remote/limits/maxUpstreamRequestsPerMinute"]; got != errs.FieldOutOfRange.String() {
			t.Errorf("%s: %q (%v), want out_of_range", v, got, bad.err())
		}
	}
}

// TestR_REPO_3270_AMergePatchTakesThePaceAway: null in a merge patch is no pace, also on the host of a preset with one, where a member
// that is only gone would be the preset's again; null for the limits as a whole is their defaults, and a new url keeps the stored pace.
func TestR_REPO_3270_AMergePatchTakesThePaceAway(t *testing.T) {
	cat := pacedCatalog()
	for name, c := range map[string]struct {
		stored, patch string
		want          int // 0 for none
	}{
		"null":                              {`{"url":"https://paced.example/feed/"}`, `{"remote":{"limits":{"maxUpstreamRequestsPerMinute":null}}}`, 0},
		"null for the limits":               {`{"url":"https://paced.example/feed/","limits":{"maxUpstreamRequestsPerMinute":7}}`, `{"remote":{"limits":null}}`, 40},
		"another limit, none stored":        {`{"url":"https://paced.example/feed/","limits":{"maxUpstreamRequestsPerMinute":null}}`, `{"remote":{"limits":{"maxConcurrentFetches":8}}}`, 0},
		"a url that leaves the paced host":  {`{"url":"https://paced.example/feed/"}`, `{"remote":{"url":"https://free.example/"}}`, 40},
		"a url that moves to the paced one": {`{"url":"https://free.example/"}`, `{"remote":{"url":"https://paced.example/feed/"}}`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := DecodeDocument([]byte(`{"key":"paced","class":"remote","format":"pacedfmt","remote":` + c.stored + `}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, v := validate(cat, &d, true); v.err() != nil {
				t.Fatal(v.err())
			}
			nd := patched(t, d, c.patch)
			if _, v := validate(cat, &nd, false); v.err() != nil {
				t.Fatal(v.err())
			}
			if got := intOr(settingsOf(t, nd).Limits.MaxUpstreamRequestsPerMinute, 0); got != c.want {
				t.Fatalf("maxUpstreamRequestsPerMinute = %d after %s, want %d", got, c.patch, c.want)
			}
		})
	}
}

// TestR_REPO_069_ThePaceIsPartOfAStoredAddress: the reconcile writes a well-known repository's pace with its address and leaves the other
// limits; a document that lacks the member reads as one without a pace, which is the address of a product without one.
func TestR_REPO_069_ThePaceIsPartOfAStoredAddress(t *testing.T) {
	d := patched(t, storedPreset(t), `{"remote":{"limits":{"maxConcurrentFetches":16}}}`)
	product := wellknown.Address{URL: "https://registry.example.org/"}
	stored := settingsOf(t, d)
	if got := storedAddress(&stored, d); got.RequestsPerMinute != 0 || !wellknown.AddressEqual(product, got) {
		t.Fatalf("a document without the member reads as %+v, want the product's address without a pace", got)
	}
	for _, pace := range []int{25, 0} {
		product.RequestsPerMinute = pace
		if err := setAddress(&d, product, false); err != nil {
			t.Fatal(err)
		}
		rs := settingsOf(t, d)
		if got := storedAddress(&rs, d); !wellknown.AddressEqual(product, got) || rs.Limits.MaxConcurrentFetches != 16 {
			t.Errorf("written %+v, read %+v with %d fetches at once; want the same address and 16", product, got, rs.Limits.MaxConcurrentFetches)
		}
	}
}

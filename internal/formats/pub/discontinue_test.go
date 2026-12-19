package pub

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// readListing reads a package's listing through its route.
func readListing(t *testing.T, h *formattest.Host, name string) (int, string) {
	t.Helper()
	r, err := send(h, http.MethodGet, listingPath(name), nil)
	if err != nil {
		t.Fatal(err)
	}
	return r.Code, r.Body.String()
}

// discontinue sets or clears the discontinuation of a package as the management operation hands it to the format.
func discontinue(h *formattest.Host, c formats.DeprecationChange) (*formats.Deprecation, bool, error) {
	ctx := context.Background()
	rq, err := h.NewRequest(ctx, http.MethodGet, listingPath("acme_core"), nil)
	if err != nil {
		return nil, false, err
	}
	return New().Deprecate(ctx, rq, c)
}

// removeArchives removes archives as the item store does, for a reason: "delete", "trash" (R-PUB-013).
func removeArchives(t *testing.T, h *formattest.Host, reason string, paths ...string) {
	t.Helper()
	ctx := context.Background()
	rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
	if err == nil {
		err = h.Remove(ctx, rq, reason, paths...)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestR_PUB_012_ADiscontinuationIsThePackagesDeprecation: the platform's deprecation of a package is pub's discontinuation, the listing's
// isDiscontinued with replacedBy where a package replaces it; the same change again changes nothing, a clear removes the mark. Through
// the test host over the twin, about 20 ms, two archives of about 400 bytes.
func TestR_PUB_012_ADiscontinuationIsThePackagesDeprecation(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if err := published(pubtest.Spec{Name: "acme_core", Version: v})(h); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name        string
		d           *formats.Deprecation
		changed     bool
		want, avoid string
	}{
		{
			"discontinued with a replacement", &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: " acme_next "}}, true,
			`"isDiscontinued":true,"replacedBy":"acme_next"`, "",
		},
		{
			"the same again", &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: "acme_next"}}, false,
			`"isDiscontinued":true,"replacedBy":"acme_next"`, "",
		},
		{"discontinued without a replacement", &formats.Deprecation{Package: true}, true, `"isDiscontinued":true`, "replacedBy"},
		{"cleared", nil, true, `"name":"acme_core"`, "isDiscontinued"},
		{"cleared again", nil, false, `"name":"acme_core"`, "isDiscontinued"},
	} {
		held, changed, err := discontinue(h, formats.DeprecationChange{Package: "acme_core", Deprecation: c.d})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if changed != c.changed || (held == nil) != (c.d == nil) || (held != nil && !held.Package) {
			t.Errorf("%s: held %+v changed %t, want changed %t", c.name, held, changed, c.changed)
		}
		code, body := readListing(t, h, "acme_core")
		if code != http.StatusOK || !bytes.Contains([]byte(body), []byte(c.want)) || (c.avoid != "" && bytes.Contains([]byte(body), []byte(c.avoid))) {
			t.Errorf("%s: the listing %d %s, want %s without %q", c.name, code, body, c.want, c.avoid)
		}
	}
}

// TestR_PUB_012_ADiscontinuationCarriesWhatPubCarries refuses what pub's listing cannot carry with 422 (a version, a message, reasons, a
// replacement's range, a replacement that is no pub name or the package itself) and answers a package the repository does not hold in
// this spelling as missing. Milliseconds, one archive of about 400 bytes.
func TestR_PUB_012_ADiscontinuationCarriesWhatPubCarries(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	if err := published(pubtest.Spec{Name: "acme_core", Version: "1.0.0"})(h); err != nil {
		t.Fatal(err)
	}
	alt := func(p, r string) *formats.Deprecation {
		return &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: p, Range: r}}
	}
	for _, c := range []struct {
		name string
		c    formats.DeprecationChange
		kind errs.Kind
	}{
		{"a version", formats.DeprecationChange{Package: "acme_core", Version: "1.0.0", Deprecation: &formats.Deprecation{}}, errs.Unprocessable},
		{"a message", formats.DeprecationChange{Package: "acme_core", Deprecation: &formats.Deprecation{Message: "use acme_next"}}, errs.Unprocessable},
		{"reasons", formats.DeprecationChange{Package: "acme_core", Deprecation: &formats.Deprecation{Reasons: []string{"Legacy"}}}, errs.Unprocessable},
		{"a replacement's range", formats.DeprecationChange{Package: "acme_core", Deprecation: alt("acme_next", "^1.0.0")}, errs.Unprocessable},
		{"a replacement that is no name", formats.DeprecationChange{Package: "acme_core", Deprecation: alt("Acme-Next", "")}, errs.Unprocessable},
		{"the package itself", formats.DeprecationChange{Package: "acme_core", Deprecation: alt("Acme_Core", "")}, errs.Unprocessable},
		{"another spelling", formats.DeprecationChange{Package: "Acme_Core", Deprecation: &formats.Deprecation{}}, errs.NotFound},
		{"a package the repository does not hold", formats.DeprecationChange{Package: "acme_none", Deprecation: &formats.Deprecation{}}, errs.NotFound},
	} {
		_, _, err := discontinue(h, c.c)
		if e, ok := errs.As(err); !ok || e.Kind != c.kind {
			t.Errorf("%s: %v, want kind %v", c.name, err, c.kind)
		}
	}
	if _, body := readListing(t, h, "acme_core"); bytes.Contains([]byte(body), []byte("isDiscontinued")) {
		t.Errorf("a refusal changed the listing: %s", body)
	}
}

// TestR_PUB_013_ADiscontinuationOutlivesTheLastVersionFor90Days: a package whose last version went keeps its discontinuation, so a new
// version within 90 days is discontinued too; a first version more than 90 days after the last one went clears the mark. Through the test
// host over the twin, about 20 ms, three archives of about 400 bytes.
func TestR_PUB_013_ADiscontinuationOutlivesTheLastVersionFor90Days(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: tw, Resolver: proceedResolver{}})
	v1, v2, v3 := pubtest.Spec{Name: "acme_core", Version: "1.0.0"}, pubtest.Spec{Name: "acme_core", Version: "1.1.0"},
		pubtest.Spec{Name: "acme_core", Version: "2.0.0"}
	if err := published(v1)(h); err != nil {
		t.Fatal(err)
	}
	if _, _, err := discontinue(h, formats.DeprecationChange{Package: "acme_core", Deprecation: &formats.Deprecation{}}); err != nil {
		t.Fatal(err)
	}
	removeArchives(t, h, "delete", pubtest.Path(v1))
	if code, _ := readListing(t, h, "acme_core"); code != http.StatusNotFound {
		t.Errorf("a package without versions answers %d, want 404", code)
	}
	if err := published(v2)(h); err != nil {
		t.Fatal(err)
	}
	if _, body := readListing(t, h, "acme_core"); !bytes.Contains([]byte(body), []byte(`"isDiscontinued":true`)) {
		t.Errorf("a version a day after the last went lost the mark: %s", body)
	}
	removeArchives(t, h, "delete", pubtest.Path(v2))
	tw.mu.Lock()
	for i := range tw.versions {
		tw.versions[i].RemovedAt = time.Now().Add(-91 * 24 * time.Hour)
	}
	tw.mu.Unlock()
	if err := published(v3)(h); err != nil {
		t.Fatal(err)
	}
	if _, body := readListing(t, h, "acme_core"); bytes.Contains([]byte(body), []byte("isDiscontinued")) {
		t.Errorf("a version 91 days after the last went kept the mark: %s", body)
	}
	if p, _, _ := tw.Package(context.Background(), nil, 1, "acme_core"); p.Discontinued || p.ReplacedBy != "" {
		t.Errorf("the package's row %+v, want the mark cleared", p)
	}
	states := map[string]string{}
	for _, v := range tw.versions {
		states[v.Version] = v.State
	}
	if states["1.0.0"] != rows.StateDeleted || states["1.1.0"] != rows.StateDeleted || states["2.0.0"] != rows.StateLive {
		t.Errorf("the rows' states %v, want two tombstones and one live version", states)
	}
}

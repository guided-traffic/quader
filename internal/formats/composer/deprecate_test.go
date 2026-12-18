package composer

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// abandonedOf reads the member abandoned of every entry of a package's document, expanded; "-" for an entry without it.
func abandonedOf(t *testing.T, h *formattest.Host, doc string) []string {
	t.Helper()
	r, err := send(h, http.MethodGet, doc, nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("GET %s: %v %v", doc, r, err)
	}
	var out []string
	for _, e := range listOf(t, r.Body.Bytes(), "acme/hello") {
		v, ok := e.Get("abandoned")
		if !ok {
			out = append(out, "-")
			continue
		}
		out = append(out, string(v))
	}
	return out
}

// TestR_COMPOSER_012_AnAbandonedPackageIsMarkedInEveryEntry: the platform's deprecation of a package is Composer's abandoned in every
// version's entry of both documents, the package to use instead as its string and true without one, and the deprecation of the package
// screens' versions; a repeat changes nothing, a clear removes it. About 50 ms; three archives of a few hundred bytes.
func TestR_COMPOSER_012_AnAbandonedPackageIsMarkedInEveryEntry(t *testing.T) {
	ctx := context.Background()
	f := New()
	h := formattest.NewHost(f, hostOptions())
	hello := composertest.Spec{Name: "acme/hello"}
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0-RC1"} {
		if err := stored(hello, v)(h); err != nil {
			t.Fatal(err)
		}
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, "p2/acme/hello.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	set := func(d *formats.Deprecation) (*formats.Deprecation, bool) {
		t.Helper()
		held, changed, err := f.Deprecate(ctx, rq, formats.DeprecationChange{Package: "Acme/Hello", Deprecation: d})
		if err != nil {
			t.Fatal(err)
		}
		return held, changed
	}
	to := &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: "Acme/New-Hello"}}
	held, changed := set(to)
	if !changed || !held.Package || held.Alternate == nil || held.Alternate.Package != "acme/new-hello" {
		t.Fatalf("the mark held: %+v, changed %v", held, changed)
	}
	if got := abandonedOf(t, h, "p2/acme/hello.json"); len(got) != 3 || got[0] != `"acme/new-hello"` || got[2] != `"acme/new-hello"` {
		t.Errorf("the entries say abandoned %v", got)
	}
	if _, changed := set(to); changed {
		t.Error("the same mark again changed the package")
	}
	set(&formats.Deprecation{})
	if got := abandonedOf(t, h, "p2/acme/hello.json"); len(got) != 3 || got[1] != "true" {
		t.Errorf("abandoned without a replacement says %v", got)
	}
	ids := map[string]formats.VersionID{}
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), "acme/hello")
	if err != nil {
		t.Fatal(err)
	}
	var list []formats.ViewVersion
	for _, v := range vs {
		ids[v.Version] = v.ID
		list = append(list, formats.ViewVersion{ID: v.ID, Repo: h.Ref(), Package: "acme/hello", Version: v.Version})
	}
	data, err := viewAdapter{}.Describe(ctx, h, list, formats.ViewSummary, nil)
	if err != nil || data[ids["1.1.0"]].Deprecation == nil || !data[ids["1.1.0"]].Deprecation.Package {
		t.Errorf("the view's data %+v, %v", data, err)
	}
	if _, changed, err := f.Deprecate(ctx, rq, formats.DeprecationChange{Package: "acme/hello"}); err != nil || !changed {
		t.Fatalf("the clear: %v, changed %v", err, changed)
	}
	if got := abandonedOf(t, h, "p2/acme/hello.json"); got[0] != "-" || got[2] != "-" {
		t.Errorf("after the clear the entries say %v", got)
	}
	if got := twinOf(h).changes; len(got) != 3 {
		t.Errorf("metadata changes %v, want the mark, its change and the clear", got)
	}
}

// TestR_COMPOSER_012_WhatAbandonedCannotCarryIsRefused: Composer abandons a whole package and carries the package to use instead, no
// message, no reasons and no range; the replacement is a Composer name other than the package; a package the repository does not hold is
// 404.
func TestR_COMPOSER_012_WhatAbandonedCannotCarryIsRefused(t *testing.T) {
	ctx := context.Background()
	f := New()
	h := formattest.NewHost(f, hostOptions())
	if err := stored(composertest.Spec{Name: "acme/hello"}, "1.0.0")(h); err != nil {
		t.Fatal(err)
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, "p2/acme/hello.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	alt := func(name, rng string) *formats.Deprecation {
		return &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: name, Range: rng}}
	}
	for name, c := range map[string]struct {
		change formats.DeprecationChange
		kind   errs.Kind
	}{
		"a version":            {formats.DeprecationChange{Package: "acme/hello", Version: "1.0.0", Deprecation: &formats.Deprecation{}}, errs.Unprocessable},
		"a message":            {formats.DeprecationChange{Package: "acme/hello", Deprecation: &formats.Deprecation{Message: "use acme/new"}}, errs.Unprocessable},
		"reasons":              {formats.DeprecationChange{Package: "acme/hello", Deprecation: &formats.Deprecation{Reasons: []string{"Legacy"}}}, errs.Unprocessable},
		"a range":              {formats.DeprecationChange{Package: "acme/hello", Deprecation: alt("acme/new", "^2.0")}, errs.Unprocessable},
		"no Composer name":     {formats.DeprecationChange{Package: "acme/hello", Deprecation: alt("acme", "")}, errs.Unprocessable},
		"the package itself":   {formats.DeprecationChange{Package: "acme/hello", Deprecation: alt("ACME/hello", "")}, errs.Unprocessable},
		"a package not stored": {formats.DeprecationChange{Package: "acme/absent", Deprecation: &formats.Deprecation{}}, errs.NotFound},
	} {
		if _, _, err := f.Deprecate(ctx, rq, c.change); errs.KindOf(err) != c.kind {
			t.Errorf("%s: %v, want %v", name, err, c.kind)
		}
	}
	if len(twinOf(h).changes) != 0 {
		t.Errorf("a refusal changed %v", twinOf(h).changes)
	}
}

// twinOf is the twin a host's data port is.
func twinOf(h *formattest.Host) *twin { return h.FormatData(ID).(*twin) }

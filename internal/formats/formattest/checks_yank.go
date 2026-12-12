package formattest

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// yank is check 9's case of a format whose versions are yanked (formats.Yanker, api-and-ui.md R-API-085): on the fixture's seeded version
// a yank, a changed reason and an unyank each raise the package's revision, which a client's cached document follows, and report a
// change; a repeat of each reports none and raises nothing; the version holds what the change asked; and a version the package does not
// hold is missing (NotFound).
func (r *run) yank() {
	y := formats.CapabilitiesOf(r.f).Yanker
	if y == nil {
		return
	}
	fx := r.fx.Yank
	if fx == nil || fx.Package == "" || fx.Version == "" || fx.Absent == "" || fx.Seed == nil {
		r.failf("the format yanks versions (formats.Yanker) and the fixture has no Yank with a Package, a Version, an Absent version and a Seed")
		return
	}
	h := r.host("")
	if err := fx.Seed(h); err != nil {
		r.failf("yank: the seed fails: %v", err)
		return
	}
	reason := &formats.Yank{Reason: "kit: a broken build"}
	steps := []struct {
		what    string
		yank    *formats.Yank
		changes bool
	}{
		{"a yank with a reason", reason, true},
		{"the same yank again", reason, false},
		{"a yank whose reason changes to none", &formats.Yank{}, true},
		{"an unyank", nil, true},
		{"the same unyank again", nil, false},
	}
	for _, st := range steps {
		before := h.RevSeq(fx.Package)
		held, changed, err := yankOn(h, y, formats.YankChange{Package: fx.Package, Version: fx.Version, Yank: st.yank})
		after := h.RevSeq(fx.Package)
		switch {
		case err != nil:
			r.failf("yank: %s of %s %s fails: %v", st.what, fx.Package, fx.Version, err)
		case changed != st.changes:
			r.failf("yank: %s reports changed = %v, want %v", st.what, changed, st.changes)
		case !sameYank(held, st.yank):
			r.failf("yank: after %s the version holds %+v, want %+v", st.what, held, st.yank)
		case st.changes && after <= before:
			r.failf("yank: %s leaves rev_seq of %q at %d (before %d); a change of a yank must raise it so that clients learn of it (R-ARCH-009)",
				st.what, fx.Package, after, before)
		case !st.changes && after != before:
			r.failf("yank: %s moves rev_seq of %q from %d to %d; a repeat changes nothing", st.what, fx.Package, before, after)
		}
	}
	_, _, err := yankOn(h, y, formats.YankChange{Package: fx.Package, Version: fx.Absent, Yank: reason})
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound {
		r.failf("yank: a yank of the version %q the package does not hold answers %v, want a NotFound error", fx.Absent, err)
	}
	for _, v := range h.Violations() {
		r.failf("yank: %s", v)
	}
}

// yankOn runs one change the way the management operation does: a request of the Host's repository by the fixture's subject, on the
// operation's route, through the format's Yanker.
func yankOn(h *Host, y formats.Yanker, c formats.YankChange) (*formats.Yank, bool, error) {
	ctx := context.Background()
	rq := h.bareRequest(ctx, http.MethodPut, "")
	rq.Route = &formats.Route{Name: "api.package.yank", Method: http.MethodPut, Action: formats.ActionDeploy, Kind: formats.Admin}
	defer h.Begin(rq)()
	return y.Yank(ctx, rq, c)
}

// sameYank reports whether a version's yank is the one asked: both none, or both with the same reason.
func sameYank(a, b *formats.Yank) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Reason == b.Reason
}

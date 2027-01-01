package formattest

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// copiedMarks is check 9's case of a format in which a copy of an upstream's version hides nothing of the upstream
// (catalog.Facts.VersionsFixed): the marks of such a copy, its yank, its retraction, its deprecation and its listing, are changed with
// manage (formats.AuthorizeMark, repositories-and-proxy.md Q-REPO-233980). Each change case of a mark (ChangeCase.Mark) and the yank and
// the deprecation of the management operation run three times: on a version of the repository's own for a caller without manage, as before; on a copy for that caller,
// who is refused with a 403 that changes nothing; and on a copy for a caller with manage.
func (r *run) copiedMarks() {
	if !r.d.VersionsFixed {
		return
	}
	cases := slices.DeleteFunc(slices.Clone(r.fx.Changes), func(c ChangeCase) bool { return !c.Mark || c.Do == nil })
	caps := formats.CapabilitiesOf(r.f)
	if fx := r.fx.Yank; caps.Yanker != nil && fx != nil {
		cases = append(cases, ChangeCase{
			Name: "a yank by the management operation", Package: fx.Package, Seed: fx.Seed,
			Do: func(_ context.Context, h *Host) error {
				_, _, err := yankOn(h, caps.Yanker, formats.YankChange{Package: fx.Package, Version: fx.Version, Yank: &formats.Yank{}})
				return err
			},
		})
	}
	if caps.Deprecator != nil && caps.Deprecator.DeprecationSubject() == formats.DeprecateVersion {
		fx := r.fx.Deprecation
		if fx == nil || fx.Package == "" || fx.Version == "" || fx.Seed == nil {
			r.failf("the format deprecates versions and the fixture has no Deprecation with a Package, a Version and a Seed: the deprecation of a copied version takes manage (Q-REPO-233980)")
			return
		}
		cases = append(cases, ChangeCase{
			Name: "a deprecation by the management operation", Package: fx.Package, Seed: fx.Seed,
			Do: func(ctx context.Context, h *Host) error {
				rq := h.bareRequest(ctx, http.MethodPut, "")
				rq.Route = &formats.Route{Name: "api.package.deprecation", Method: http.MethodPut, Action: formats.ActionDeploy, Kind: formats.Admin}
				defer h.Begin(rq)()
				_, _, err := caps.Deprecator.Deprecate(ctx, rq, formats.DeprecationChange{Package: fx.Package, Version: fx.Version, Deprecation: &fx.Deprecation})
				return err
			},
		})
	}
	for _, c := range cases {
		r.copiedMark(c, "a version of the repository's own, without manage", false, false, false)
		r.copiedMark(c, "a copy of an upstream's version, without manage", true, false, true)
		r.copiedMark(c, "a copy of an upstream's version, with manage", true, true, false)
	}
}

// copiedMark runs the change of a mark once: on the seed's versions, marked as an upstream's with copied, for a caller who holds every
// action, manage only with manages; refused says what the run must end with.
func (r *run) copiedMark(c ChangeCase, on string, copied, manages, refused bool) {
	what := fmt.Sprintf("change %q on %s", c.Name, on)
	h := r.host("")
	h.keep = true
	if c.Seed != nil {
		if err := c.Seed(h); err != nil {
			return // check 9 reports a seed that fails
		}
	}
	if copied {
		h.MarkUpstream()
	}
	asked := 0
	h.mu.Lock()
	h.answered = nil
	h.refuse = func(_ string, t formats.Target) bool {
		manage := slices.Contains(t.Actions, formats.ActionManage)
		if manage {
			asked++
		}
		return manage && !manages
	}
	h.mu.Unlock()
	before := h.RevSeq(c.Package)
	err := c.Do(context.Background(), h)
	after := h.RevSeq(c.Package)
	switch {
	case copied != (asked > 0):
		r.failf("%s: manage was asked %d times; the mark of a copy takes it and that of an own version does not (formats.AuthorizeMark, Q-REPO-233980)", what, asked)
	case refused && (err == nil || after != before):
		r.failf("%s: the change ends with %v and leaves rev_seq at %d (before %d), want it refused and nothing changed", what, err, after, before)
	case !refused && (err != nil || after <= before):
		r.failf("%s: the change ends with %v and leaves rev_seq at %d (before %d), want it made", what, err, after, before)
	case refused:
		r.refusedMark(what, h, err)
	}
	for _, v := range h.Violations() {
		r.failf("%s: %s", what, v)
	}
}

// refusedMark holds the refusal of a mark to a 403: the answer of the request the change made, or the error of the management operation.
func (r *run) refusedMark(what string, h *Host, err error) {
	h.mu.Lock()
	answers := slices.Clone(h.answered)
	h.mu.Unlock()
	if len(answers) == 0 {
		if e, ok := errs.As(err); !ok || e.Kind != errs.Forbidden {
			r.failf("%s: the refusal is %v, want a Forbidden error", what, err)
		}
		return
	}
	if last := answers[len(answers)-1]; last.rec.Code != http.StatusForbidden {
		r.failf("%s: route %q answers %d, want 403", what, last.route, last.rec.Code)
	}
}

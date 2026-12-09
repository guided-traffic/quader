package formattest

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckWriteRefusals is check 27 (authorization.md R-AUTHZ-018, repositories-and-proxy.md R-REPO-048): a write the ownership rule
// refuses, or the shadowing check refuses or cannot decide, is answered with that refusal in the format's error shape and stores
// nothing.
const CheckWriteRefusals Check = 27

// The rules of check 27. Each change case runs once as the fixture states it, and the kit notes whether its requests asked
// PackageWriter.Claim, Host.CheckOwnership and Resolver.ShadowCheck. Then, once the case's seed is stored:
//
//   - a case that asked Claim runs with the claim refused at the commit (403 package_owned_by_other_owner while the early check
//     allows: another principal's first publish took the name in between), and a case that asked CheckOwnership with both refused;
//   - a case that asked ShadowCheck runs with the check refusing (403 shadows_remote_package), undetermined (503
//     shadow_check_unavailable with Retry-After) and failing (an error, no outcome);
//   - the request that met the refusal answers its status in the error shape the format declares (catalog.Facts.Bastion.ErrorShape),
//     with its code where the shape carries one, its detail, and the Retry-After of a 503; the items, the package rows and their
//     revisions, the versions and the notifications are after that request as they were before it;
//   - a format with package names and a route that writes asks Claim in a case, and one whose local repositories take claims
//     (pinsAndClaims) asks ShadowCheck in a case: a write that never asks has nothing a refusal could stop.

// writeRefusal is one way check 27 refuses a write once the case's seed is stored.
type writeRefusal struct {
	name string
	// claim and precheck refuse PackageWriter.Claim and Host.CheckOwnership with ownedByAnother.
	claim, precheck bool
	// shadow answers Resolver.ShadowCheck for the name the format asks about; nil leaves it to the fixture's resolver.
	shadow func(name string) (formats.ShadowOutcome, error)
	// applies says whether the case's run as the fixture states it asked what the refusal refuses.
	applies func(a asked) bool
}

// asked counts what a change case asked once its seed was stored.
type asked struct{ claims, prechecks, shadows int }

// shadowWait is the Retry-After of an undetermined shadowing check: R-REPO-048's default when no circuit says how long it stays open.
const shadowWait = 30 * time.Second

// ownedByAnother is the ownership rule's refusal of a caller who is none of a name's owners (R-AUTHZ-018 rule 1).
func ownedByAnother() *errs.Error {
	return errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner,
		"The package is owned by another owner, and the caller is none of its owners and holds no manage on it.")
}

// writeRefusalCases are the refusals of check 27, in the order they run.
var writeRefusalCases = [...]writeRefusal{
	{
		name: "the claim refused at the commit", claim: true,
		applies: func(a asked) bool { return a.claims > 0 },
	},
	{
		name: "the ownership refused", claim: true, precheck: true,
		applies: func(a asked) bool { return a.prechecks > 0 },
	},
	{
		name: "the shadowing check refusing",
		shadow: func(name string) (formats.ShadowOutcome, error) {
			e := errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage,
				"Publishing the package "+name+" would replace a package that a remote repository serves for the clients of the virtual repositories that contain this repository.",
				errs.WithExtension("package", name), errs.WithExtension("virtualRepositories", []string{"it/all"}))
			return formats.ShadowOutcome{Code: errs.CodeShadowsRemotePackage, Refusal: e}, nil
		},
		applies: func(a asked) bool { return a.shadows > 0 },
	},
	{
		name: "the shadowing check undetermined",
		shadow: func(name string) (formats.ShadowOutcome, error) {
			e := errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
				"Whether a remote repository already serves the package "+name+" could not be determined; retry later.", errs.WithRetryAfter(shadowWait))
			return formats.ShadowOutcome{Code: errs.CodeShadowCheckUnavailable, RetryAfter: shadowWait, Refusal: e}, nil
		},
		applies: func(a asked) bool { return a.shadows > 0 },
	},
	{
		name: "the shadowing check failing",
		shadow: func(string) (formats.ShadowOutcome, error) {
			return formats.ShadowOutcome{}, errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable,
				"What the remote repositories hold could not be read; retry later.", errs.WithRetryAfter(5*time.Second))
		},
		applies: func(a asked) bool { return a.shadows > 0 },
	},
}

// refusalRun is one run of a change case under check 27: what it asked once armed, and the refusals it met, each with the request
// it met it in (0: outside a request).
type refusalRun struct {
	mu    sync.Mutex
	h     *Host
	r     writeRefusal // the zero writeRefusal is the run as the fixture states it
	armed bool
	asked asked
	met   []metRefusal
}

// metRefusal is a refusal a run handed the format: the request it ran in and the error the answer must carry.
type metRefusal struct {
	seq  int
	want *errs.Error
}

// ask notes a call of kind ("claim", "precheck" or "shadow") and, armed with a refusal of it, records where it was met.
func (rr *refusalRun) ask(kind string, refuse bool, want *errs.Error) bool {
	seq := rr.h.runningRequest()
	rr.mu.Lock()
	defer rr.mu.Unlock()
	if !rr.armed {
		return false
	}
	switch kind {
	case "claim":
		rr.asked.claims++
	case "precheck":
		rr.asked.prechecks++
	case "shadow":
		rr.asked.shadows++
	}
	if refuse {
		rr.met = append(rr.met, metRefusal{seq: seq, want: want})
	}
	return refuse
}

// refusingResolver is the fixture's resolver with ShadowCheck under the run's control.
type refusingResolver struct {
	formats.Resolver
	rr *refusalRun
}

func (s refusingResolver) ShadowCheck(ctx context.Context, rq *formats.Request, name string) (formats.ShadowOutcome, error) {
	if s.rr.r.shadow == nil {
		s.rr.ask("shadow", false, nil)
		return s.Resolver.ShadowCheck(ctx, rq, name)
	}
	out, err := s.rr.r.shadow(name)
	want, _ := errs.As(err)
	if err == nil {
		want, _ = errs.As(out.Refusal)
	}
	if s.rr.ask("shadow", true, want) {
		return out, err
	}
	return s.Resolver.ShadowCheck(ctx, rq, name)
}

// refusalHost is a fresh Host of the fixture with Claim, CheckOwnership and ShadowCheck under the run's control; it keeps its answers
// and the state around each request.
func (r *run) refusalHost(rr *refusalRun) *Host {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	claim, precheck := o.Claim, o.Precheck
	o.Claim = func(t formats.Target, w formats.OwnershipWrite) error {
		if e := ownedByAnother(); rr.ask("claim", rr.r.claim, e) {
			return e
		}
		if claim != nil {
			return claim(t, w)
		}
		return nil
	}
	o.Precheck = func(t formats.Target, w formats.OwnershipWrite) error {
		if e := ownedByAnother(); rr.ask("precheck", rr.r.precheck, e) {
			return e
		}
		if precheck != nil {
			return precheck(t, w)
		}
		return nil
	}
	res := o.Resolver
	if res == nil {
		res = Resolver{}
	}
	o.Resolver = refusingResolver{Resolver: res, rr: rr}
	h := NewHost(r.f, o)
	h.keep = true
	rr.h = h
	return h
}

// writeRefusals is check 27.
func (r *run) writeRefusals() {
	var total asked
	for _, c := range r.fx.Changes {
		if c.Do == nil {
			continue // check 9 reports a case without a Do
		}
		base := &refusalRun{}
		if _, _, err := r.refusalCase(c, base); err != nil {
			continue // check 9 reports a case that fails as the fixture states it
		}
		total.claims += base.asked.claims
		total.prechecks += base.asked.prechecks
		total.shadows += base.asked.shadows
		for _, v := range &writeRefusalCases {
			if v.applies(base.asked) {
				r.refusedCase(c, v)
			}
		}
	}
	switch {
	case total == (asked{}) && !r.refusalsApply():
		r.failf("%s: no change case asked PackageWriter.Claim, Host.CheckOwnership or Resolver.ShadowCheck and the check is not skipped (Skip[%d] needs a reason)",
			CheckWriteRefusals, CheckWriteRefusals)
	case total.claims == 0 && r.d.PackageNames && r.hasWriteRoutes():
		r.failf("no change case asked PackageWriter.Claim: a format with package names decides the ownership of each write in its commit (R-AUTHZ-018); a change case whose write claims, or a skip with the reason")
	case total.shadows == 0 && r.d.PackageNames && r.d.PinsAndClaims:
		r.failf("no change case asked Resolver.ShadowCheck: the first version of a name in a repository that takes claims is checked for shadowing before it is stored (R-REPO-048); a change case that publishes a name the repository does not hold")
	}
}

// refusalsApply says whether a refusal could stop a write of the format: it has package names, and a route that writes or local
// repositories that take claims. Such a format cannot skip check 27.
func (r *run) refusalsApply() bool {
	return r.d.PackageNames && (r.hasWriteRoutes() || r.d.PinsAndClaims)
}

// refusalCase runs the case on a fresh refusal Host: the seed as the fixture states it, then Do with the run armed. It returns the
// Host, the state before Do and Do's error; a seed that fails is reported by check 9 and returns its error.
func (r *run) refusalCase(c ChangeCase, rr *refusalRun) (*Host, heldState, error) {
	h := r.refusalHost(rr)
	if c.Seed != nil {
		if err := c.Seed(h); err != nil {
			return nil, heldState{}, err
		}
	}
	h.forgetTargets()
	h.mu.Lock()
	h.answered = nil
	before := h.stateLocked()
	h.mu.Unlock()
	rr.mu.Lock()
	rr.armed = true
	rr.mu.Unlock()
	return h, before, c.Do(context.Background(), h)
}

// refusedCase runs the case under the refusal v and judges what met it.
func (r *run) refusedCase(c ChangeCase, v writeRefusal) {
	rr := &refusalRun{r: v}
	h, before, doErr := r.refusalCase(c, rr)
	if h == nil {
		return
	}
	what := fmt.Sprintf("change %q with %s", c.Name, v.name)
	if len(rr.met) == 0 {
		r.failf("%s: the case asked it as the fixture states it and not under the refusal", what)
		return
	}
	m := rr.met[0]
	if m.seq == 0 {
		// Met outside a request (a hook a case drives through the Host): the error is the answer a route would render.
		if e, ok := errs.As(doErr); !ok || e.Kind != m.want.Kind || e.Code != m.want.Code {
			r.failf("%s: the change ends with %v, want the refusal %s (%s) as it is", what, doErr, m.want.Code, m.want.Kind)
		}
		h.mu.Lock()
		after := h.stateLocked()
		h.mu.Unlock()
		r.judgeHeld(what, "the change", before, after)
		return
	}
	a, ok := h.answerOf(m.seq)
	if !ok {
		r.failf("%s: the request that met it wrote no answer", what)
		return
	}
	r.judgeRefusalAnswer(what, a, m.want)
	r.judgeHeld(what, fmt.Sprintf("route %q", a.route), a.before, a.after)
}

// judgeRefusalAnswer holds the answer of the request that met the refusal to the refusal: its status, the format's declared error
// shape with its code and detail, and the Retry-After of a wait.
func (r *run) judgeRefusalAnswer(what string, a answer, want *errs.Error) {
	status := want.Status()
	switch {
	case a.rec.Code < http.StatusBadRequest:
		r.failf("%s: route %q answers %d: the client is told the write succeeded, and the refusal is %d %s (R-AUTHZ-018, R-REPO-048)",
			what, a.route, a.rec.Code, status, want.Code)
		return
	case a.rec.Code != status:
		r.failf("%s: route %q answers %d, and the refusal is %d %s: a format passes the refusal on as it is (R-AUTHZ-018, R-REPO-048)",
			what, a.route, a.rec.Code, status, want.Code)
	}
	shape := r.d.Bastion.Shape()
	got, err := errs.ReadShape(shape, a.rec.Header().Get("Content-Type"), a.rec.Body.Bytes())
	switch {
	case err != nil:
		r.failf("%s: route %q answers %q, which is not the declared error shape %s: %v; the client prints the reason of a refusal from that shape (catalog.Facts.Bastion.ErrorShape, R-BAS-095)",
			what, a.route, a.rec.Body.String(), shape, err)
	case got.Code != "" && got.Code != want.Code, got.Detail != want.Detail:
		r.failf("%s: route %q answers the code %q and the detail %q in the shape %s, want %q and %q: the client is told why the write was refused",
			what, a.route, got.Code, got.Detail, shape, want.Code, want.Detail)
	}
	if want.RetryAfter > 0 {
		told := strconv.FormatInt(int64(r.d.Bastion.CapRetryAfter(want.RetryAfter)/time.Second), 10)
		if ra := a.rec.Header().Get("Retry-After"); ra != told {
			r.failf("%s: route %q answers Retry-After %q, want %q: a client waits as long as the check cannot decide (R-REPO-048)", what, a.route, ra, told)
		}
	}
}

// judgeHeld holds a refused write to storing nothing: the state after it is the state before it.
func (r *run) judgeHeld(what, who string, before, after heldState) {
	for _, d := range before.changes(after) {
		r.failf("%s: %s stored what it was refused: %s (R-AUTHZ-018, R-REPO-048)", what, who, d)
	}
}

// answer is a response ServeRequest wrote on a Host that keeps them (check 27), with the state the Host held before and after its
// request.
type answer struct {
	seq           int
	route         string
	rec           *httptest.ResponseRecorder
	before, after heldState
}

// runningRequest is the number of the request ServeRequest runs on a Host that keeps its answers, 0 between requests.
func (h *Host) runningRequest() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running
}

// answerOf returns the answer of the request with the number.
func (h *Host) answerOf(seq int) (answer, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, a := range h.answered {
		if a.seq == seq {
			return a, true
		}
	}
	return answer{}, false
}

// heldState is what a refused write leaves as it found it: the items with their content, link and removal, the package rows with
// their revisions, the versions with their state, and the notifications sent.
type heldState struct {
	items    map[string]string
	packages map[string]formats.RevSeq
	versions map[string]string
	notified int
}

// stateLocked reads the Host's state; the caller holds the lock.
func (h *Host) stateLocked() heldState {
	s := heldState{items: map[string]string{}, packages: map[string]formats.RevSeq{}, versions: map[string]string{}, notified: len(h.notified)}
	for p, rec := range h.items {
		s.items[p] = fmt.Sprintf("%x version %d removed %t", rec.digests.SHA256, rec.version, rec.removed)
	}
	names := map[formats.PackageID]string{}
	for name, p := range h.pkgs {
		s.packages[name] = p.rev
		names[p.id] = name
	}
	for _, v := range h.vers {
		s.versions[names[v.pkg]+"@"+v.version] = fmt.Sprintf("trashed %t deleted %t", v.trashed, v.deleted)
	}
	return s
}

// changes names what differs between the state s and after, in a stable order.
func (s heldState) changes(after heldState) []string {
	var out []string
	for _, p := range slices.Sorted(maps.Keys(after.items)) {
		switch was, ok := s.items[p]; {
		case !ok:
			out = append(out, fmt.Sprintf("the item %s", p))
		case was != after.items[p]:
			out = append(out, fmt.Sprintf("the item %s changed (%s, was %s)", p, after.items[p], was))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(after.packages)) {
		switch was, ok := s.packages[name]; {
		case !ok:
			out = append(out, fmt.Sprintf("the package row %q", name))
		case was != after.packages[name]:
			out = append(out, fmt.Sprintf("rev_seq of %q from %d to %d", name, was, after.packages[name]))
		}
	}
	for _, v := range slices.Sorted(maps.Keys(after.versions)) {
		switch was, ok := s.versions[v]; {
		case !ok:
			out = append(out, fmt.Sprintf("the version %s", v))
		case was != after.versions[v]:
			out = append(out, fmt.Sprintf("the version %s changed (%s, was %s)", v, after.versions[v], was))
		}
	}
	if n := after.notified - s.notified; n > 0 {
		out = append(out, fmt.Sprintf("%d notifications of a committed transaction", n))
	}
	return out
}

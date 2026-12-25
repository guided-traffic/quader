package formattest

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckWriteRefusals is check 27 (authorization.md R-AUTHZ-018, repositories-and-proxy.md R-REPO-023, R-REPO-048): a write the ownership
// rule refuses, the shadowing check refuses or cannot decide, or the namespace auto claim fails, is answered with that refusal in the
// format's error shape and stores nothing; and what a write tells the ownership rule (a publish, a first version) and the auto claim is
// what the name held before it.
const CheckWriteRefusals Check = 27

// The rules of check 27. Each change case runs once as the fixture states it, and the kit notes whether its requests asked
// PackageWriter.Claim, Host.CheckOwnership and Resolver.ShadowCheck. Then, once the case's seed is stored:
//
//   - a case that asked Claim runs with the claim refused at the commit (403 package_owned_by_other_owner while the early check
//     allows: another principal's first publish took the name in between), and a case that asked CheckOwnership with both refused;
//   - a case that asked ShadowCheck runs with the check refusing (403 shadows_remote_package), undetermined (503
//     shadow_check_unavailable with Retry-After), undetermined without a refusal of its own (an outcome whose Refusal is nil: the format
//     answers 503 shadow_check_unavailable with the outcome's Retry-After and a detail of its own) and failing (an error, no outcome);
//   - a case that asked PackageWriter.AutoClaim runs with the auto claim failing (503 database_unavailable);
//   - the request that met the refusal answers its status in the error shape the format declares (catalog.Facts.Bastion.ErrorShape),
//     with its code where the shape carries one, its detail, and the Retry-After of a 503; the items, the package rows and their
//     revisions, the versions and the notifications are after that request as they were before it;
//   - a format with package names and a route that writes asks Claim in a case, and one whose local repositories take claims
//     (pinsAndClaims) asks ShadowCheck in a case: a write that never asks has nothing a refusal could stop.
//
// And in the run as the fixture states it (authorization.md R-AUTHZ-018 rules 1 and 3, repositories-and-proxy.md R-REPO-023):
//
//   - a Claim or a CheckOwnership with FirstVersion names a package that held no live version before the request: any holder of the
//     action passes an unclaimed name's first version, so a later version told as a first one would pass without manage;
//   - a Claim of a publish (Publish) of a package that held no live version before the request says FirstVersion: else a holder of
//     the action who may claim the name is refused its first publish;
//   - in a format whose local repositories take claims (pinsAndClaims), a first version's publish asks PackageWriter.AutoClaim for its
//     name in the same request, and no request asks it for a name that held an own live version, one that is no upstream's;
//   - on a local repository a request that changes what a package holds asks Claim for that package, a file that joins a version the
//     repository holds included, and a package a case asked CheckOwnership for is claimed in the case (judgeOmittedClaims).
//
// And where a copy brings an upstream's versions, in a format with a copier whose local repositories take claims, each case that stores a
// version or a file under a name its seed holds runs once more with the seed's versions marked as an upstream's (judgeFirstOwn):
//
//   - a request whose Claim says a publish and that stores a version or a file of a name held only as an upstream's versions asks
//     Resolver.ShadowCheck and PackageWriter.AutoClaim for the name, as for a new one (formats.OwnVersions), and says no FirstVersion;
//   - the fixture has such a case.

// writeRefusal is one way check 27 refuses a write once the case's seed is stored.
type writeRefusal struct {
	name string
	// claim and precheck refuse PackageWriter.Claim and Host.CheckOwnership with ownedByAnother; autoClaim fails
	// PackageWriter.AutoClaim with autoClaimFailed.
	claim, precheck, autoClaim bool
	// shadow answers Resolver.ShadowCheck for the name the format asks about; nil leaves it to the fixture's resolver.
	shadow func(name string) (formats.ShadowOutcome, error)
	// applies says whether the case's run as the fixture states it asked what the refusal refuses.
	applies func(a asked) bool
}

// asked counts what a change case asked once its seed was stored.
type asked struct{ claims, prechecks, shadows, autoClaims int }

// ownershipCall is a Claim ("claim"), a CheckOwnership ("precheck"), an AutoClaim ("autoclaim") or a ShadowCheck ("shadow", both with
// the name in t.Package) a run's requests asked, with the request it ran in (0: outside a request).
type ownershipCall struct {
	seq  int
	kind string
	t    formats.Target
	w    formats.OwnershipWrite
}

// shadowWait is the Retry-After of an undetermined shadowing check: R-REPO-048's default when no circuit says how long it stays open.
const shadowWait = 30 * time.Second

// autoClaimFailed is the error of an auto claim whose transaction could not read the claims (R-REPO-023).
func autoClaimFailed() *errs.Error {
	return errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The namespace claims could not be read; retry later.",
		errs.WithRetryAfter(5*time.Second))
}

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
		name: "the shadowing check undetermined without a refusal of its own",
		shadow: func(string) (formats.ShadowOutcome, error) {
			return formats.ShadowOutcome{Code: errs.CodeShadowCheckUnavailable, RetryAfter: shadowWait, Undetermined: true}, nil
		},
		applies: func(a asked) bool { return a.shadows > 0 },
	},
	{
		name: "the auto claim failing", autoClaim: true,
		applies: func(a asked) bool { return a.autoClaims > 0 },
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
	mu sync.Mutex
	h  *Host
	r  writeRefusal // the zero writeRefusal is the run as the fixture states it
	// copied runs the case with the versions its seed stored marked as an upstream's.
	copied bool
	armed  bool
	asked  asked
	met    []metRefusal
	calls  []ownershipCall
}

// metRefusal is a refusal a run handed the format: the request it ran in and the error the answer must carry.
type metRefusal struct {
	seq  int
	want *errs.Error
}

// ask is call for a shadowing check of the name.
func (rr *refusalRun) ask(name string, refuse bool, want *errs.Error) bool {
	return rr.call(ownershipCall{kind: "shadow", t: formats.Target{Package: name}}, refuse, want)
}

// call notes a call and, armed with a refusal of it, records where it was met.
func (rr *refusalRun) call(c ownershipCall, refuse bool, want *errs.Error) bool {
	seq := rr.h.runningRequest()
	rr.mu.Lock()
	defer rr.mu.Unlock()
	if !rr.armed {
		return false
	}
	switch c.kind {
	case "claim":
		rr.asked.claims++
	case "precheck":
		rr.asked.prechecks++
	case "autoclaim":
		rr.asked.autoClaims++
	case "shadow":
		rr.asked.shadows++
	}
	c.seq = seq
	rr.calls = append(rr.calls, c)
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
		s.rr.ask(name, false, nil)
		return s.Resolver.ShadowCheck(ctx, rq, name)
	}
	out, err := s.rr.r.shadow(name)
	want, _ := errs.As(err)
	if err == nil {
		want, _ = errs.As(out.Refusal)
	}
	if err == nil && out.Refusal == nil && !out.Proceed {
		// No refusal of its own: the format answers the wait in its own words (an empty detail is not compared).
		want = errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable, "", errs.WithRetryAfter(out.RetryAfter))
	}
	if s.rr.ask(name, true, want) {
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
	claim, precheck, autoClaim := o.Claim, o.Precheck, o.AutoClaim
	o.Claim = func(t formats.Target, w formats.OwnershipWrite) error {
		if e := ownedByAnother(); rr.call(ownershipCall{kind: "claim", t: t, w: w}, rr.r.claim, e) {
			return e
		}
		if claim != nil {
			return claim(t, w)
		}
		return nil
	}
	o.Precheck = func(t formats.Target, w formats.OwnershipWrite) error {
		if e := ownedByAnother(); rr.call(ownershipCall{kind: "precheck", t: t, w: w}, rr.r.precheck, e) {
			return e
		}
		if precheck != nil {
			return precheck(t, w)
		}
		return nil
	}
	o.AutoClaim = func(name string) (formats.AutoClaimResult, error) {
		if e := autoClaimFailed(); rr.call(ownershipCall{kind: "autoclaim", t: formats.Target{Package: name}}, rr.r.autoClaim, e) {
			return formats.AutoClaimResult{}, e
		}
		if autoClaim != nil {
			return autoClaim(name)
		}
		return formats.AutoClaimResult{Reason: "disabled"}, nil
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
	joins, firstOwn := r.d.PinsAndClaims && formats.CapabilitiesOf(r.f).ItemsCopier != nil, 0
	for _, c := range r.fx.Changes {
		if c.Do == nil {
			continue // check 9 reports a case without a Do
		}
		base := &refusalRun{}
		h, before, err := r.refusalCase(c, base)
		if err != nil {
			continue // check 9 reports a case that fails as the fixture states it
		}
		r.judgeOwnershipCalls(c, h, before, base.calls)
		r.judgeOmittedClaims(c, h, base.calls)
		if joins {
			firstOwn += r.judgeFirstOwn(c)
		}
		total.claims += base.asked.claims
		total.prechecks += base.asked.prechecks
		total.shadows += base.asked.shadows
		total.autoClaims += base.asked.autoClaims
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
	case joins && firstOwn == 0:
		r.failf("no change case publishes a further version or file of a name its seed holds: after a copy of an upstream's version that publish is the name's first own one, checked for shadowing and claimed (R-REPO-023, R-REPO-048)")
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
	if rr.copied {
		h.MarkUpstream()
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
	case got.Code != "" && got.Code != want.Code, want.Detail != "" && got.Detail != want.Detail:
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
	// upstream are the versions marked as an upstream's.
	upstream map[string]bool
	// holds is what each package holds: its versions with their state and the items linked to them with their content.
	holds    map[string]map[string]string
	notified int
}

// stateLocked reads the Host's state; the caller holds the lock.
func (h *Host) stateLocked() heldState {
	s := heldState{
		items: map[string]string{}, packages: map[string]formats.RevSeq{}, versions: map[string]string{}, upstream: map[string]bool{},
		holds: map[string]map[string]string{}, notified: len(h.notified),
	}
	names := map[formats.PackageID]string{}
	for name, p := range h.pkgs {
		s.packages[name] = p.rev
		s.holds[name] = map[string]string{}
		names[p.id] = name
	}
	for _, v := range h.vers {
		state := fmt.Sprintf("trashed %t deleted %t", v.trashed, v.deleted)
		s.versions[names[v.pkg]+"@"+v.version], s.upstream[names[v.pkg]+"@"+v.version] = state, v.upstream
		if holds := s.holds[names[v.pkg]]; holds != nil {
			holds["the version "+v.version] = state
		}
	}
	for p, rec := range h.items {
		s.items[p] = fmt.Sprintf("%x version %d removed %t", rec.digests.SHA256, rec.version, rec.removed)
		if v, ok := h.vers[rec.version]; ok && s.holds[names[v.pkg]] != nil {
			s.holds[names[v.pkg]]["the item "+p] = s.items[p]
		}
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

// judgeOwnershipCalls holds what the requests of a change case, run as the fixture states it, told the ownership rule and the auto claim
// to what each named package held before the request (R-AUTHZ-018 rules 1 and 3, R-REPO-023).
func (r *run) judgeOwnershipCalls(c ChangeCase, h *Host, before heldState, calls []ownershipCall) {
	held := func(seq int) heldState {
		if a, ok := h.answerOf(seq); ok && seq != 0 {
			return a.before
		}
		return before
	}
	where := func(seq int) string {
		if a, ok := h.answerOf(seq); ok && seq != 0 {
			return fmt.Sprintf("route %q", a.route)
		}
		return "the change"
	}
	autoClaimed := map[int]map[string]bool{}
	for _, call := range calls {
		if call.kind == "autoclaim" {
			if autoClaimed[call.seq] == nil {
				autoClaimed[call.seq] = map[string]bool{}
			}
			autoClaimed[call.seq][call.t.Package] = true
		}
	}
	what := fmt.Sprintf("change %q", c.Name)
	for _, call := range calls {
		name, live := call.t.Package, held(call.seq).live(call.t.Package)
		own := held(call.seq).own(call.t.Package)
		asked := map[string]string{"claim": "PackageWriter.Claim", "precheck": "Host.CheckOwnership", "autoclaim": "PackageWriter.AutoClaim"}[call.kind]
		switch {
		case call.kind == "autoclaim" && own:
			r.failf("%s: %s asked %s for %q, which held an own live version before the request: the namespace auto claim belongs to a name's first own version (R-REPO-023)",
				what, where(call.seq), asked, name)
		case call.kind == "autoclaim", call.kind == "shadow":
		case call.w.FirstVersion && live:
			r.failf("%s: %s asked %s with FirstVersion for %q, which held a live version before the request: any holder of the action passes an unclaimed name's first version, and a name with versions needs manage (R-AUTHZ-018 rules 1 and 3)",
				what, where(call.seq), asked, name)
		case call.kind == "claim" && call.w.Publish && !call.w.FirstVersion && !live:
			r.failf("%s: %s asked %s for a publish of %q without FirstVersion, which held no live version before the request: a holder of the action who may claim the name is refused its first version (R-AUTHZ-018 rule 1)",
				what, where(call.seq), asked, name)
		case call.kind == "claim" && call.w.Publish && call.w.FirstVersion && r.d.PinsAndClaims && !autoClaimed[call.seq][name]:
			r.failf("%s: %s claimed the first version of %q without PackageWriter.AutoClaim in the same request: a repository that takes claims claims the name's namespace with its first version (R-REPO-023)",
				what, where(call.seq), name)
		}
	}
}

// live says whether the package held a live version (neither trashed nor deleted) in the state.
func (s heldState) live(name string) bool {
	for v, state := range s.versions {
		if strings.HasPrefix(v, name+"@") && state == "trashed false deleted false" {
			return true
		}
	}
	return false
}

// own says whether the package held an own live version, one that is no upstream's, in the state.
func (s heldState) own(name string) bool {
	for v, state := range s.versions {
		if strings.HasPrefix(v, name+"@") && state == "trashed false deleted false" && !s.upstream[v] {
			return true
		}
	}
	return false
}

// judgeFirstOwn runs a change case with the versions its seed stored marked as an upstream's, as a copy out of a remote repository leaves
// them, and holds each request that publishes into such a name to what a name's first own version asks. It returns how many it judged.
func (r *run) judgeFirstOwn(c ChangeCase) (judged int) {
	rr := &refusalRun{copied: true}
	h, before, err := r.refusalCase(c, rr)
	what := fmt.Sprintf("change %q with the versions of its seed copied from an upstream", c.Name)
	if err != nil {
		r.failf("%s: %v, and it passes with versions of the repository's own: a write asks more for a copy of an upstream's version and does not fail on it (R-REPO-048)", what, err)
		return 0
	}
	r.judgeOwnershipCalls(ChangeCase{Name: c.Name + " (copied seed)"}, h, before, rr.calls)
	asked := map[string]bool{}
	for _, call := range rr.calls {
		asked[fmt.Sprint(call.kind, " ", call.seq, " ", call.t.Package)] = true
	}
	seen := map[string]bool{}
	for _, call := range rr.calls {
		a, ok := h.answerOf(call.seq)
		name := call.t.Package
		key := fmt.Sprint(call.seq, " ", name)
		if !ok || call.kind != "claim" || !call.w.Publish || seen[key] || !a.before.live(name) || a.before.own(name) || !a.before.stores(a.after, name) {
			continue
		}
		seen[key] = true
		judged++
		for _, q := range [...]struct{ kind, method string }{{"shadow", "Resolver.ShadowCheck"}, {"autoclaim", "PackageWriter.AutoClaim"}} {
			if !asked[fmt.Sprint(q.kind, " ", call.seq, " ", name)] {
				r.failf("%s: route %q published into %q, which held only an upstream's versions, without %s in the same request: the first own version of a name is checked for shadowing and claimed, and a copy of an upstream's is none (formats.OwnVersions, R-REPO-023, R-REPO-048)",
					what, a.route, name, q.method)
			}
		}
	}
	return judged
}

// stores says whether the package holds a version or an item in after that it did not hold so in the state s.
func (s heldState) stores(after heldState, name string) bool {
	for k, v := range after.holds[name] {
		if s.holds[name][k] != v {
			return true
		}
	}
	return false
}

// judgeOmittedClaims holds a change case of a local repository, run as the fixture states it, to the Claim its writes owe (R-AUTHZ-018):
// each request claims every package it changed in the same request, and a package a request asked CheckOwnership for is claimed by the
// time the case ends, since the early check decides nothing. What a case does outside a request (a hook the platform drives: a trash, a
// purge, a restore) is the platform's to decide. A route whose write changes no package row has no change case and stands in
// Fixture.NoRevision with its reason, which is the exception of this rule too: a blob of OCI and Ollama (H-662).
func (r *run) judgeOmittedClaims(c ChangeCase, h *Host, calls []ownershipCall) {
	if !r.d.PackageNames || h.ref.Class != formats.Local {
		return
	}
	claimed, ever := map[int]map[string]bool{}, map[string]bool{}
	for _, call := range calls {
		if call.kind != "claim" {
			continue
		}
		if claimed[call.seq] == nil {
			claimed[call.seq] = map[string]bool{}
		}
		claimed[call.seq][call.t.Package], ever[call.t.Package] = true, true
	}
	h.mu.Lock()
	answers := slices.Clone(h.answered)
	h.mu.Unlock()
	named := map[string]bool{}
	for _, a := range answers {
		changed := a.before.changedPackages(a.after)
		for _, name := range slices.Sorted(maps.Keys(changed)) {
			if !claimed[a.seq][name] {
				named[name] = true
				r.failf("change %q: route %q changed %s of the package %q and asked PackageWriter.Claim for it nowhere in the request: whoever changes what a package holds passes the ownership rule in the transaction of the change (R-AUTHZ-018)",
					c.Name, a.route, changed[name], name)
			}
		}
	}
	for _, call := range calls {
		if name := call.t.Package; call.kind == "precheck" && !ever[name] && !named[name] {
			named[name] = true
			r.failf("change %q asked Host.CheckOwnership for %q and PackageWriter.Claim nowhere: the early check locks and claims nothing, and the owners may change before the commit (R-AUTHZ-018)",
				c.Name, name)
		}
	}
}

// changedPackages names each package that differs between the state s and after, with the first difference: a version, an item of one, or
// the revision alone, which a change of the format's own rows raises. A package row the request made and left without a version is none:
// the name had no package (a manifest removed under an image name of blobs alone).
func (s heldState) changedPackages(after heldState) map[string]string {
	out := map[string]string{}
	for name, rev := range after.packages {
		was, is := s.holds[name], after.holds[name]
		keys := slices.Concat(slices.Collect(maps.Keys(was)), slices.Collect(maps.Keys(is)))
		slices.Sort(keys)
		if i := slices.IndexFunc(keys, func(k string) bool { return was[k] != is[k] }); i >= 0 {
			out[name] = keys[i]
		} else if before, ok := s.packages[name]; ok && before != rev {
			out[name] = "rev_seq"
		}
	}
	return out
}

package formattest

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The second half of check 13 (authorization.md R-AUTHZ-007, Q-AUTHZ-425): the action a protocol route is decided with. The
// dispatcher's coarse check decides a request with the route's Action before its body is read, and the handler's Authorize calls
// decide the package and the path with the actions their targets name; together they are the row of the format's action map. The
// kit holds the route table to the route's kind, every Authorize call of a route to the route's action and the extra actions the
// fixture states for it, and the handler to a refusal of its own action:
//
//   - a route's Action is the one its kind implies (read for Download, Metadata, Computed and Volatile, deploy for Upload and
//     Admin, delete for Delete) unless Fixture.Actions names another with the reason;
//   - every target a route hands Authorize asks the route's action or an extra action Fixture.Actions states for it, and nothing
//     else; a target without actions asks read, as the decision point reads it;
//   - a request that decided a package or a path asked the route's action there at least once;
//   - the request again, on a fresh Host its case's seed prepared as it did the first, with that decision refused answers the
//     decision point's refusal (or the status Fixture.Actions states the route answers it with), and changes nothing the Host
//     holds: a handler that goes on after a refused decision serves or writes what a grant's patterns exclude, and on the Host the
//     first request changed a delete meets a gone item and a write an advanced state, whose answer is no answer to the refusal;
//   - every entry of Fixture.Actions has a reason, names a route, names no action its kind implies already and no refusal status
//     that is the decision point's own, each extra action it names is asked by a case, and the refusal it states is one a case met.

// kindAction is the action a route of the kind is decided with.
func kindAction(k formats.RouteKind) formats.Action {
	switch k {
	case formats.Upload, formats.Admin:
		return formats.ActionDeploy
	case formats.Delete:
		return formats.ActionDelete
	}
	return formats.ActionRead
}

// ownAction is the action the route is decided with: the fixture's, else its kind's.
func (r *run) ownAction(rt *formats.Route) formats.Action {
	if a := r.fx.Actions[rt.Name].Own; a != "" {
		return a
	}
	return kindAction(rt.Kind)
}

// routeNamed returns the route of the format with the name, nil for none.
func (r *run) routeNamed(name string) *formats.Route {
	for _, rt := range r.f.Routes() {
		if rt.Name == name {
			return &rt
		}
	}
	return nil
}

// routeActions is the first rule and the shape of Fixture.Actions.
func (r *run) routeActions() {
	for _, rt := range r.f.Routes() {
		own := r.ownAction(&rt)
		switch {
		case rt.Action == own:
		case r.fx.Actions[rt.Name].Own != "":
			r.failf("route %q (%s) is decided with %s and Fixture.Actions states %s for it (R-AUTHZ-007)", rt.Name, rt.Kind, rt.Action, own)
		default:
			r.failf("route %q (%s) is decided with %s and its kind with %s (R-AUTHZ-007): give the route its kind's action, or state %s in Fixture.Actions with the reason",
				rt.Name, rt.Kind, rt.Action, own, rt.Action)
		}
	}
	for name, ra := range r.fx.Actions {
		rt := r.routeNamed(name)
		switch {
		case rt == nil:
			r.failf("Fixture.Actions names the route %q, which the format does not have", name)
			continue
		case ra.Why == "":
			r.failf("Fixture.Actions states the actions of route %q without a reason", name)
		case ra.Own == "" && len(ra.Extra) == 0 && ra.Refused == 0:
			r.failf("Fixture.Actions[%q] states no action and no refusal", name)
		}
		if ra.Own != "" && ra.Own == kindAction(rt.Kind) {
			r.failf("Fixture.Actions[%q] states %s, the action its kind implies", name, ra.Own)
		}
		switch own := refusedStatus(r.ownAction(rt)); {
		case ra.Refused == 0:
		case ra.Refused < http.StatusBadRequest || ra.Refused > 599:
			r.failf("Fixture.Actions[%q] states %d as the answer to a refused decision, which is no refusal", name, ra.Refused)
		case ra.Refused == own:
			r.failf("Fixture.Actions[%q] states the refusal %d, the decision point's own for %s", name, ra.Refused, r.ownAction(rt))
		}
		for _, a := range ra.Extra {
			if a == r.ownAction(rt) {
				r.failf("Fixture.Actions[%q] names %s as an extra action, which is the route's own", name, a)
			}
		}
	}
}

// actionsOf returns the actions a target asks: read when it names none, as the decision point reads it.
func actionsOf(t formats.Target) []formats.Action {
	if len(t.Actions) == 0 {
		return []formats.Action{formats.ActionRead}
	}
	return t.Actions
}

// decides reports whether a target decides a package or a path, not the repository.
func decides(t formats.Target) bool { return t.Package != "" || t.Path != "" }

// judgeActions applies the second and the third rule to the Authorize calls of one request or one change case, and notes the
// actions each route asked in asked. It returns the routes that decided a package or a path with their own action, for the
// refusal rule.
func (r *run) judgeActions(what string, calls []AuthorizeCall, asked map[string]map[formats.Action]bool) (own []string) {
	byRoute := map[string][]AuthorizeCall{}
	var order []string
	for _, c := range calls {
		if _, ok := byRoute[c.Route]; !ok {
			order = append(order, c.Route)
		}
		byRoute[c.Route] = append(byRoute[c.Route], c)
	}
	for _, name := range order {
		rt := r.routeNamed(name)
		if rt == nil {
			continue // a request no route took (a bare request of a check), which no route decided
		}
		want := r.ownAction(rt)
		allowed := append([]formats.Action{want}, r.fx.Actions[name].Extra...)
		if asked[name] == nil {
			asked[name] = map[formats.Action]bool{}
		}
		decided, withOwn := false, false
		for _, c := range byRoute[name] {
			acts := actionsOf(c.Target)
			for _, a := range acts {
				asked[name][a] = true
				if !slices.Contains(allowed, a) {
					r.failf("%s: route %q asked Authorize for %s on %s, which is neither its action %s nor an extra action Fixture.Actions states for it (R-AUTHZ-007)",
						what, name, a, targetText(c.Target), want)
				}
			}
			if decides(c.Target) {
				decided = true
				withOwn = withOwn || slices.Contains(acts, want)
			}
		}
		switch {
		case decided && !withOwn:
			r.failf("%s: route %q decided a package or a path, and never with its action %s: a grant's patterns for %s do not decide the request (R-AUTHZ-007)",
				what, name, want, want)
		case withOwn:
			own = append(own, name)
		}
	}
	return own
}

// targetText names a target in a failure.
func targetText(t formats.Target) string {
	switch {
	case t.Path != "":
		return fmt.Sprintf("the path %q", t.Path)
	case t.Package != "":
		return fmt.Sprintf("the package %q", t.Package)
	}
	return "the repository"
}

// refuseOwn returns the refusal check 13 sets on a Host: the route's own action, wherever it decides a package or a path.
func (r *run) refuseOwn(route string) func(string, formats.Target) bool {
	rt := r.routeNamed(route)
	want := r.ownAction(rt)
	return func(name string, t formats.Target) bool {
		return name == route && decides(t) && slices.Contains(actionsOf(t), want)
	}
}

// refusedStatus is the status of the decision point's refusal of the action: 404 for read, which tells nobody what exists
// (R-AUTHZ-016), 403 for any other.
func refusedStatus(a formats.Action) int {
	e, _ := errs.As(refusal(formats.Target{Actions: []formats.Action{a}}))
	return e.Status()
}

// judgeRefused holds the answer of a route whose own decision was refused to the decision point's refusal, or to the status
// Fixture.Actions states the route answers it with: an answer below 400 served what a grant's patterns exclude, and another
// refusal tells the client something else than the decision.
func (r *run) judgeRefused(what, route string, code int) {
	want := r.ownAction(r.routeNamed(route))
	if r.refusalsMet == nil {
		r.refusalsMet = map[string]bool{}
	}
	r.refusalsMet[route] = true
	status, stated := refusedStatus(want), r.fx.Actions[route].Refused
	switch {
	case code < http.StatusBadRequest:
		r.failf("%s: route %q answers %d with its decision of %s refused: a handler that goes on after a refused decision serves or writes what a grant's patterns exclude (R-AUTHZ-005, R-AUTHZ-007)",
			what, route, code, want)
	case stated != 0 && code != stated:
		r.failf("%s: route %q answers %d with its decision of %s refused, and Fixture.Actions states it answers %d", what, route, code, want, stated)
	case stated == 0 && code != status:
		r.failf("%s: route %q answers %d with its decision of %s refused, and the decision point refuses it %d: a handler passes the refusal on as it is (R-AUTHZ-016)",
			what, route, code, want, status)
	}
}

// refusedRequest is the refusal rule for a request a case served: the same request on a fresh Host, which fresh prepares as the case
// prepared the first (its class and its seed), with the route's own action refused wherever it decides a package or a path, answers
// the decision point's refusal and leaves the Host's items, package rows and versions as they were. The first request may have
// changed what it addressed (a delete removed the item, a session's cancel ended the session), so its own Host is no Host to ask again.
func (r *run) refusedRequest(what string, fresh func() (*Host, bool), route, method, path string, body []byte) {
	h, ok := fresh()
	if !ok {
		return // the first run reported a failing seed
	}
	h.mu.Lock()
	h.refuse = r.refuseOwn(route)
	before := h.stateLocked()
	h.mu.Unlock()
	h.forgetTargets()
	rq, err := h.NewRequest(context.Background(), method, path, bytes.NewReader(body))
	if err != nil {
		return
	}
	r.judgeRefused(what, route, h.ServeRequest(rq, false).Code)
	h.mu.Lock()
	after := h.stateLocked()
	h.mu.Unlock()
	for _, d := range before.changes(after) {
		r.failf("%s: route %q, with its decision of %s refused, still wrote %s: a handler that goes on after a refused decision writes what a grant's patterns exclude (R-AUTHZ-005, R-AUTHZ-007)",
			what, route, r.ownAction(r.routeNamed(route)), d)
	}
}

// refusedChange is the refusal rule for a change case: the case again on a fresh Host, with the route's own action refused wherever
// it decides a package or a path, answers the decision point's refusal there and raises no revision of its package.
func (r *run) refusedChange(c ChangeCase, route string) {
	h := r.host("")
	if c.Seed != nil {
		if err := c.Seed(h); err != nil {
			return // the first run reported a failing seed
		}
	}
	before := h.RevSeq(c.Package)
	h.mu.Lock()
	h.refuse = r.refuseOwn(route)
	h.mu.Unlock()
	h.forgetTargets()
	_ = c.Do(context.Background(), h) // the refusal is expected to fail the case
	what := fmt.Sprintf("change %q", c.Name)
	if codes := h.answersOf(route); len(codes) == 0 {
		r.failf("%s: route %q answered nothing with its decision of %s refused, and it answered without", what, route, r.ownAction(r.routeNamed(route)))
	} else {
		r.judgeRefused(what, route, codes[0])
	}
	if after := h.RevSeq(c.Package); after > before {
		r.failf("%s: route %q raised rev_seq of %q from %d to %d with its decision of %s refused: a handler that goes on after a refused decision writes what a grant's patterns exclude (R-AUTHZ-005, R-AUTHZ-007)",
			what, route, c.Package, before, after, r.ownAction(r.routeNamed(route)))
	}
}

// staleActions is the last rule: an extra action no case asked, and a refusal no case met, are statements the kit cannot hold.
func (r *run) staleActions(asked map[string]map[formats.Action]bool) {
	for name, ra := range r.fx.Actions {
		for _, a := range ra.Extra {
			if !asked[name][a] {
				r.failf("Fixture.Actions[%q] states the extra action %s, which no case of the route asked: a case that asks it, or no entry", name, a)
			}
		}
		if ra.Refused != 0 && !r.refusalsMet[name] {
			r.failf("Fixture.Actions[%q] states the refusal %d, and no case of the route met a refusal of its decision: a case the route serves, or no refusal", name, ra.Refused)
		}
	}
}

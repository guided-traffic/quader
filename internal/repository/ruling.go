package repository

import (
	"slices"

	"github.com/guided-traffic/quader/internal/qname"
)

// What step 3 of R-REPO-019 reads: the pin rule or the claims in effect that decide a name for one member. A member in which the name has
// two spellings (Repository.Spellings) is decided by a match of either, every other member by the name as typed (formats/oci.md
// Q-OCI-37920). Every reader of the pin rules and claims of a virtual repository goes through ruleFor or pinFor.

// ruling is the pin rule that decides a name or, without one, the claims of the most specific match; neither for a name nothing covers.
type ruling struct {
	pin    pinMatch
	pinned bool
	claims []claimHit
}

// ruleOf is the ruling of a virtual repository on a folded name as typed.
func ruleOf(idx *claimIndex, v Repository, name string) ruling {
	if v.virt == nil || name == "" {
		return ruling{}
	}
	if pin, ok := v.virt.pins.best(name); ok {
		return ruling{pin: pin, pinned: true}
	}
	return ruling{claims: mostSpecific(inEffect(idx.lookup(v.Format, name), v.virt))}
}

// ruleFor is the ruling of a virtual repository on a folded name for one of its members; typed is ruleOf of the name. A pin rule on either
// spelling comes before a claim on either, and the most specific match of either decides, the name as typed on a tie.
func ruleFor(idx *claimIndex, v, m Repository, name string, typed ruling) ruling {
	s, ok := m.spelled(name)
	if !ok || v.virt == nil {
		return typed
	}
	if pin, ok := pinFor(v, m, name); ok {
		return ruling{pin: pin, pinned: true}
	}
	// No pin rule covers the name in either spelling, so typed holds claims alone.
	second := mostSpecific(inEffect(idx.lookup(v.Format, s.second), v.virt))
	if len(second) > 0 && (len(typed.claims) == 0 || second[0].pattern.rankIn(s.secondExtra) > typed.claims[0].pattern.rankIn(s.typedExtra)) {
		return ruling{claims: second}
	}
	return typed
}

// pinFor is the pin rule of a virtual repository that decides a folded name for a member at or below it.
func pinFor(v, m Repository, name string) (pinMatch, bool) {
	if v.virt == nil {
		return pinMatch{}, false
	}
	pin, found := v.virt.pins.best(name)
	if s, ok := m.spelled(name); ok {
		second, also := v.virt.pins.best(s.second)
		if also && (!found || second.pattern.rankIn(s.secondExtra) > pin.pattern.rankIn(s.typedExtra)) {
			return second, true
		}
	}
	return pin, found
}

// spelledName is the second spelling of a typed name, and the length each spelling lacks of the canonical one: two patterns are compared
// on the canonical name, so a match of the short one counts as if its literal began with what the canonical name has more.
type spelledName struct {
	second                  string
	typedExtra, secondExtra int
}

// spelled is the second spelling of the folded name in the repository, false for a name with one.
func (r Repository) spelled(name string) (spelledName, bool) {
	canonical, other := r.Spellings(name)
	switch extra := len(canonical) - len(other); other {
	case "":
		return spelledName{}, false
	case name:
		return spelledName{second: canonical, typedExtra: extra}, true
	default:
		return spelledName{second: other, secondExtra: extra}, true
	}
}

// leavesOut reports why the ruling of v keeps the name from a member reached through next, "" where it does not. The claimants are
// compared by id.
func (d ruling) leavesOut(v, m Repository, next qname.Repo) string {
	switch {
	case d.pinned && !d.pin.handsTo(v, m, next):
		return DropPinnedOut
	case !d.pinned && len(d.claims) > 0 && !claimedBy(d.claims, m.rid):
		return DropClaimedElsewhere
	}
	return ""
}

// decision is the ruling as the explanation names it.
func (d ruling) decision(nameOf func(int64) qname.Repo) RouteDecision {
	switch {
	case d.pinned:
		return RouteDecision{Kind: DecidedByPin, Pattern: d.pin.pattern.String()}
	case len(d.claims) > 0:
		out := RouteDecision{Kind: DecidedByClaim, Pattern: d.claims[0].pattern.String()}
		for _, h := range d.claims {
			out.ClaimedBy = append(out.ClaimedBy, nameOf(h.repoID))
		}
		return out
	}
	return RouteDecision{}
}

// same reports whether two decisions are of one kind, pattern and set of claimants.
func (d RouteDecision) same(o RouteDecision) bool {
	return d.Kind == o.Kind && d.Pattern == o.Pattern && slices.Equal(d.ClaimedBy, o.ClaimedBy)
}

// claimants are the repositories whose claim decided the name for any member, each once.
func (out Route) claimants() []qname.Repo {
	all := slices.Clone(out.Decision.ClaimedBy)
	for _, m := range out.decided {
		for _, c := range out.MemberDecisions[m].ClaimedBy {
			if !slices.Contains(all, c) {
				all = append(all, c)
			}
		}
	}
	return all
}

// decideFor notes the ruling of a member that differs from the one of the name as typed, and the claims of a remote member's ruling for
// the basis of a first publish.
func (out *Route) decideFor(m Repository, d ruling, nameOf func(int64) qname.Repo) {
	if rd := d.decision(nameOf); !rd.same(out.Decision) {
		if out.MemberDecisions == nil {
			out.MemberDecisions = map[qname.Repo]RouteDecision{}
		}
		out.MemberDecisions[m.Name] = rd
		out.decided = append(out.decided, m.Name)
	}
	if m.Class == Remote {
		out.basedOn(d.claims)
	}
}

// basedOn notes claims that decided a remote member, each once, for the basis of a first publish.
func (out *Route) basedOn(claims []claimHit) {
	for _, h := range claims {
		if !slices.Contains(out.claims, h) {
			out.claims = append(out.claims, h)
		}
	}
}

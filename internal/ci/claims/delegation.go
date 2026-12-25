package claims

import (
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/reason"
)

// Bounds are what a delegation lets its delegate write (R-CI-023): the CI repository and tenant IDs a mapping of its tier
// pins, in the normalised identity of the issuer's profile (R-CI-031); the repositories a mapping may grant on, as
// instance selectors (R-AUTHZ-004); the actions; and the longest lifetime. Bounds are a pure value: the service reads them
// from the delegation's row under its lock.
type Bounds struct {
	RepositoryIDs []string
	TenantIDs     []string
	Repositories  []string
	Actions       []Action
	// MaxTTLSeconds is the delegation's bound, nil for none.
	MaxTTLSeconds *int64
}

// CheckDelegated applies the bounds of a delegation to a mapping of its tier (R-CI-023) and returns every violation, each
// an *Error with reason outside_delegation and the pointer of the member, in the order of the body: the policies and the
// groups (a delegated mapping grants inline only), the condition's pin, the inline grants' repositories and actions, and
// the lifetime. roles are the issuer profile's (R-CI-031); maxTTL is the mapping's bound after its default.
//
// The pin: the top level of the condition (the root leaf, or a leaf child of a root `all`) holds an equals or in leaf on the
// profile's repository-ID claim whose values are all among the delegation's repository IDs, or one on the tenant-ID claim
// whose values are all among its tenant IDs. A leaf under `any` or `not` does not count, and neither does one that names
// another ID beside the delegation's: the condition is a conjunction, so such a leaf confines the mapping to the
// delegation's jobs only when every value it admits is the delegation's.
//
// A repository selector of an inline grant is within the delegation when one of the delegation's selectors certainly
// covers it (the same text, `@any`, or a format-free pattern that matches a key selector): a template is known only at the
// exchange and is refused, so the save proves the bound and the exchange needs no second one (Q-CI-95).
func CheckDelegated(roles Roles, b Bounds, match Node, grants Spec, maxTTL *int64) []*Error {
	var out []*Error
	add := func(ptr, detail string) { out = append(out, refuse(reason.OutsideDelegation, ptr, detail)) }
	if len(grants.Policies) > 0 {
		add("/grants/policies", "a delegated mapping grants inline only: it names no policy")
	}
	if len(grants.Groups) > 0 {
		add("/grants/groups", "a delegated mapping grants inline only: it names no group")
	}
	if !pinsWithin(match, roles.RepositoryID, b.RepositoryIDs) && !pinsWithin(match, roles.TenantID, b.TenantIDs) {
		add("/match", "the condition pins none of the delegation's IDs: its top level needs an equals or in leaf without ignoreCase on "+
			pinClaims(roles, b)+" whose values are all the delegation's")
	}
	for i, g := range grants.Inline {
		ptr := "/grants/inline/" + strconv.Itoa(i)
		for j, sel := range g.Repositories {
			if !withinSelectors(b.Repositories, sel) {
				add(ptr+"/repositories/"+strconv.Itoa(j), "the delegation grants on "+strings.Join(b.Repositories, ", ")+
					": a selector is a literal one of them or a repository one of them covers, never a template")
			}
		}
		for j, a := range g.Actions {
			if !slices.Contains(b.Actions, a) {
				add(ptr+"/actions/"+strconv.Itoa(j), "the delegation allows the actions "+joinActions(b.Actions)+", not "+strconv.Quote(string(a)))
			}
		}
	}
	if b.MaxTTLSeconds != nil && (maxTTL == nil || *maxTTL > *b.MaxTTLSeconds) {
		add("/maxTtlSeconds", "the delegation bounds a token's lifetime to "+strconv.FormatInt(*b.MaxTTLSeconds, 10)+" seconds")
	}
	return out
}

// pinsWithin reports whether a top-level leaf pins the referenced value exactly, with equals or in, to values that are all
// in ids.
func pinsWithin(n Node, ref ClaimRef, ids []string) bool {
	if ref.IsZero() || len(ids) == 0 {
		return false
	}
	for _, leaf := range n.topLeaves() {
		if !leaf.exact() || !leaf.reads(ref) {
			continue
		}
		vals := leafValues(leaf)
		if len(vals) > 0 && !slices.ContainsFunc(vals, func(v string) bool { return !slices.Contains(ids, v) }) {
			return true
		}
	}
	return false
}

// leafValues are the literals of an equals or in leaf; nil when one of them is not a scalar literal.
func leafValues(leaf Node) []string {
	if leaf.Equals != nil {
		if v, ok := literalValue(leaf.Equals); ok {
			return []string{v}
		}
		return nil
	}
	out := make([]string, 0, len(leaf.In))
	for _, raw := range leaf.In {
		v, ok := literalValue(raw)
		if !ok {
			return nil
		}
		out = append(out, v)
	}
	return out
}

// withinSelectors reports whether one of the delegation's selectors covers the grant's selector; a template covers nothing
// that can be proven at the save.
func withinSelectors(allowed []string, sel string) bool {
	if t, err := ParseTemplate(sel); err != nil || !t.IsLiteral() {
		return false
	}
	for _, a := range allowed {
		if covers(a, sel) {
			return true
		}
	}
	return false
}

// pinClaims names the claims a pin of the delegation reads, for the sentence of a refusal.
func pinClaims(roles Roles, b Bounds) string {
	var names []string
	if len(b.RepositoryIDs) > 0 && !roles.RepositoryID.IsZero() {
		names = append(names, roles.RepositoryID.String())
	}
	if len(b.TenantIDs) > 0 && !roles.TenantID.IsZero() {
		names = append(names, roles.TenantID.String())
	}
	if len(names) == 0 {
		return "a claim this issuer's profile does not name (the delegation names IDs the issuer's tokens cannot carry)"
	}
	return strings.Join(names, " or ")
}

func joinActions(as []Action) string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = string(a)
	}
	return strings.Join(out, ", ")
}

// BoundsWiden reports whether bounds after admit everything bounds before admit: every ID, selector and action of before
// stays, and the lifetime bound is not shorter. A delegation change that does not only widen is checked against the
// delegation's mappings (R-CI-023, Q-CI-96).
func BoundsWiden(before, after Bounds) bool {
	subset := func(a, b []string) bool {
		return !slices.ContainsFunc(a, func(s string) bool { return !slices.Contains(b, s) })
	}
	switch {
	case !subset(before.RepositoryIDs, after.RepositoryIDs), !subset(before.TenantIDs, after.TenantIDs),
		!subset(before.Repositories, after.Repositories),
		slices.ContainsFunc(before.Actions, func(a Action) bool { return !slices.Contains(after.Actions, a) }):
		return false
	case after.MaxTTLSeconds == nil:
		return true
	}
	return before.MaxTTLSeconds != nil && *after.MaxTTLSeconds >= *before.MaxTTLSeconds
}

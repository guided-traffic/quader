package principal

// The rule of R-AUTH-044 (Q-AUTH-230, owner 2026-11-29): a user is external when its own flag is set or it is a member of at
// least one group that marks its members external; otherwise it is internal. The break-glass account is never external, and no
// other kind of principal carries the status.

// memberGroup is a group of a principal as the principal cache reads it: the reference and whether the group marks its members
// external.
type memberGroup struct {
	ref      GroupRef
	external bool
}

// externalOf is the status of a principal of kind from its own flag and its groups.
func externalOf(kind Kind, own bool, groups []memberGroup) bool {
	if kind != KindUser {
		return false
	}
	if own {
		return true
	}
	for _, g := range groups {
		if g.external {
			return true
		}
	}
	return false
}

// ExternalVia says why a user is external, in the form of AdminVia: "direct" for its own flag, then "group:<name>" for each group
// that marks its members external, in the order given. An empty list is an internal user; the break-glass account's is always
// empty.
func ExternalVia(breakGlass, own bool, markedGroups []string) []string { //nolint:revive // flag arguments mirror the row
	via := []string{}
	if breakGlass {
		return via
	}
	if own {
		via = append(via, "direct")
	}
	for _, g := range markedGroups {
		via = append(via, "group:"+g)
	}
	return via
}

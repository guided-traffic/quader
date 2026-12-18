package authz

import (
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// hidesIndex is the rule of R-AUTHZ-045 for one grant: it narrows a read by package on a repository whose clients need an index of
// the whole repository. All three hold: a package pattern, include or exclude, since either fails closed for the index, a path in no
// package (Q-AUTHZ-160); actions that hold read; and a local or remote repository covered whose format says its clients need such an
// index (catalog.Facts.WholeIndex, Q-AUTHZ-457). A virtual repository is decided on its members, whose own grants are warned. A
// policy (policyHidesIndex), a token scope's element and a CI mapping's inline grant (Engine.HidesIndex, Q-AUTHZ-459) ask it.
func hidesIndex(packages PatternLists, acts ActionSet, covered []repoView, reg *catalog.Registry) bool {
	if len(packages.Include)+len(packages.Exclude) == 0 || !acts.Has(Read) || reg == nil {
		return false
	}
	for _, r := range covered {
		if e, _ := reg.Lookup(r.Format); e.WholeIndex && r.Class != repository.Virtual {
			return true
		}
	}
	return false
}

// HidesIndex reports whether a grant its writer names by selector text, a token scope's element or a CI mapping's inline grant,
// leaves the clients of a repository it covers without their index (R-AUTHZ-045, Q-AUTHZ-459): hidesIndex over the repositories of
// the installed index that the selectors, read in the context in, cover. actions are the grant's action names; a name that is no
// action reads nothing. A selector that does not parse, such as a template, covers nothing here.
func (e *Engine) HidesIndex(in qname.Context, selectors []string, packages PatternLists, actions []string) bool {
	idx := e.Index()
	if idx == nil {
		return false
	}
	acts, _ := ParseActions(actions)
	var covered []repoView
	for _, r := range idx.repos {
		if e.compile.selectorsMatch(selectors, in, r.repoView) {
			covered = append(covered, r.repoView)
		}
	}
	return hidesIndex(packages, acts, covered, e.o.Formats)
}

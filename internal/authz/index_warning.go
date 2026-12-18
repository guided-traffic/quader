package authz

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// hidesIndex is the rule of R-AUTHZ-045 for one grant: it narrows a read by package (narrowsReadByPackage) on a repository whose
// clients need an index of the whole repository (wholeIndexRepos). A policy asks it (policyHidesIndex); a token scope's element and
// a CI mapping's inline grant ask its two halves through Engine.HidesIndexFor (Q-AUTHZ-459).
func hidesIndex(packages PatternLists, acts ActionSet, covered []repoView, reg *catalog.Registry) bool {
	return narrowsReadByPackage(packages, acts) && len(wholeIndexRepos(covered, reg)) > 0
}

// narrowsReadByPackage is the grant's half of the rule: a package pattern, include or exclude, since either fails closed for the
// index, a path in no package (Q-AUTHZ-160); and actions that hold read.
func narrowsReadByPackage(packages PatternLists, acts ActionSet) bool {
	return len(packages.Include)+len(packages.Exclude) > 0 && acts.Has(Read)
}

// wholeIndexRepos is the repositories' half of the rule: the local and remote repositories covered whose format says its clients
// need an index of the whole repository (catalog.Facts.WholeIndex, Q-AUTHZ-457). A virtual repository is decided on its members,
// whose own grants are warned.
func wholeIndexRepos(covered []repoView, reg *catalog.Registry) []repoView {
	if reg == nil {
		return nil
	}
	var out []repoView
	for _, r := range covered {
		if e, _ := reg.Lookup(r.Format); e.WholeIndex && r.Class != repository.Virtual {
			out = append(out, r)
		}
	}
	return out
}

// coveredOn is the repositories of idx that the selectors, read in the context in, cover. A selector that does not parse, such as a
// template, covers nothing.
func (e *Engine) coveredOn(idx *Index, in qname.Context, selectors []string) []repoView {
	var covered []repoView
	for _, r := range idx.repos {
		if e.compile.selectorsMatch(selectors, in, r.repoView) {
			covered = append(covered, r.repoView)
		}
	}
	return covered
}

// HidesIndexFor reports whether a grant its writer names by selector text, a token scope's element or a CI mapping's inline grant,
// leaves the clients of a repository it covers without their index (R-AUTHZ-045, Q-AUTHZ-459): hidesIndex over the repositories of
// the installed index that the selectors, read in the context in, cover, counting only those owner may read (Q-AUTHZ-461), the
// token's owner or the mapping's saver. The answer would otherwise tell a caller that a Debian, RPM or apk repository it may not read
// exists; a repository owner may not read is as one the selectors do not cover. The read is the decision point's own, at repository
// level, without an endpoint's exposure ceiling, since neither the token nor the mapping is bound to the endpoint that asks; one
// derivation of owner decides every candidate (ReadableOn). actions are the grant's action names; a name that is no action reads
// nothing.
func (e *Engine) HidesIndexFor(ctx context.Context, owner Subject, in qname.Context, selectors []string, packages PatternLists, actions []string) bool {
	idx := e.Index()
	if idx == nil {
		return false
	}
	if acts, _ := ParseActions(actions); !narrowsReadByPackage(packages, acts) {
		return false
	}
	candidates := wholeIndexRepos(e.coveredOn(idx, in, selectors), e.o.Formats)
	if len(candidates) == 0 {
		return false
	}
	keys := make([]qname.Repo, len(candidates))
	for i, r := range candidates {
		keys[i] = r.Name
	}
	owner.Endpoint, owner.CacheFill = "", false
	readable, err := e.ReadableOn(ctx, idx, owner, keys)
	return err == nil && len(readable) > 0
}

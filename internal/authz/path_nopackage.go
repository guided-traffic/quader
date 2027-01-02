package authz

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// A path pattern cannot narrow the packages of a format whose packages have no document (catalog.Facts.NoPackageDocument: an APT
// archive, a ClamAV database). The decision point decides such a package and each of its versions without a path, so a grant with
// any path pattern would hide every package of the repository from the package screens, the search and the version lists while the
// files are decided on their own paths (Q-AUTHZ-250, the half state of Q-AUTHZ-343). The writers of a policy, an exposure rule, a token
// scope and a CI inline grant therefore refuse a path pattern that restricts on a repository of such a format (Q-AUTHZ-343): every
// exclude pattern, and every include pattern of a list that does not hold "**". A list whose include holds "**" admits every path
// and a package without one (compileSet), so it is taken. A selector that comes to cover such a repository after the save, and a
// grant stored before this rule, are decided fail closed as before: the patterns admit no package of it, and its files on their
// paths.

// admitsEveryPath is the one path pattern that admits every path: "**". An include list that holds it leaves the dimension
// unrestricted, a coordinate without a path included (compileSet).
func admitsEveryPath(p string) bool { return p == "**" }

// pathPattern is one pattern of a path dimension with its place: the list ("include" or "exclude") and its index there.
type pathPattern struct {
	list    string
	index   int
	pattern string
}

// pathPatterns lists every pattern of a path dimension, the include list first.
func pathPatterns(include, exclude []string) []pathPattern {
	out := make([]pathPattern, 0, len(include)+len(exclude))
	for i, p := range include {
		out = append(out, pathPattern{list: "include", index: i, pattern: p})
	}
	for i, p := range exclude {
		out = append(out, pathPattern{list: "exclude", index: i, pattern: p})
	}
	return out
}

// restrictingPaths lists the patterns of a path dimension that restrict it: every exclude pattern, and every include pattern
// unless the include list holds "**".
func restrictingPaths(include, exclude []string) []pathPattern {
	if slices.ContainsFunc(include, admitsEveryPath) {
		include = nil
	}
	return pathPatterns(include, exclude)
}

// noPackagePaths reports why the packages of a format have no path (catalog.Facts.NoPackageDocument), "" for a format whose
// packages have one, which has no packages, or which the catalog does not know.
func noPackagePaths(reg *catalog.Registry, format string) string {
	if reg == nil {
		return ""
	}
	e, ok := reg.Lookup(format)
	if !ok || e.Names == nil {
		return ""
	}
	return e.NoPackageDocument
}

// noPackagePathFields refuses each restricting path pattern of a policy that covers a repository whose packages have no path,
// with 422 validation_failed, the reason pattern, at the pattern and the repository named on the problem.
func noPackagePathFields(p PatternLists, covered []repository.Repository, reg *catalog.Registry) []ProblemField {
	restricting := restrictingPaths(p.Include, p.Exclude)
	if len(restricting) == 0 {
		return nil
	}
	for _, r := range covered {
		reason := noPackagePaths(reg, r.Format)
		if reason == "" {
			continue
		}
		ps := make([]ProblemField, len(restricting))
		for i, pp := range restricting {
			ps[i] = errs.InvalidValue("/resources/paths/"+pp.list+"/"+strconv.Itoa(pp.index), errs.ReasonPattern,
				noPackagePathDetail(pp.pattern, r.Name.String(), reason, true)).OfRepository(r.Name.String())
		}
		return ps
	}
	return nil
}

// noPackagePathDetail is the sentence of a refused pattern: the repository it cannot narrow, the format's reason, and what narrows
// instead, package names where the writer has them (a grant, a token scope, a CI inline grant), else nothing but the whole
// repository (an exposure rule of a format whose rules narrow no package).
func noPackagePathDetail(pattern, repo, reason string, byName bool) string {
	instead := "narrow it by package names instead, or leave the paths empty"
	if !byName {
		instead = "a rule exposes it whole, so leave the paths empty"
	}
	return fmt.Sprintf("The path pattern %q cannot narrow %s: %s, so its packages have no path to match; %s.", pattern, repo, reason, instead)
}

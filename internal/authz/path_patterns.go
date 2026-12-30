package authz

import (
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
)

// PathPatternProblem is one path pattern of a grant its writer names by selector text that is refused because of a repository the
// selectors cover, with the sentence that says why and what to write instead.
type PathPatternProblem struct {
	// List is "include" or "exclude", Index the pattern's place in it.
	List    string
	Index   int
	Pattern string
	// Repo is the covered repository the sentence names; a reader of the question may read it.
	Repo   qname.Repo
	Detail string
	// NoPackagePath is set where the packages of Repo have no path at all (Q-AUTHZ-343), the refusal a screen words from the
	// repository.
	NoPackagePath bool
}

// PathPatternProblems lists the path patterns among include and exclude that cannot work on a repository the selectors, read in the
// context in, cover on the installed index, each pattern once, in the order written. The policy validation refuses the same patterns
// from its own list of repositories; a token scope and a CI inline grant, whose writers hold none, are refused through this. The rules,
// the first that holds deciding the sentence:
//
//   - every pattern that restricts, where a covered repository's packages have no path (Q-AUTHZ-343);
//   - an upper-case letter, where a covered repository's format stores lower-case paths (Q-AUTHZ-253);
//   - a pattern that names only paths inside a package of a covered repository (Q-AUTHZ-255).
//
// Only the repositories at least one of the readers may read count (Q-AUTHZ-466), so an answer neither names nor hints at any other: a
// pattern that is wrong only there is taken, and the decision point folds its case (Q-AUTHZ-254) or fails closed (Q-AUTHZ-343). Of
// several repositories the first by qualified name is named, so the same question has the same answer. A selector that does not
// parse, such as a template, covers nothing; its writer refuses it on its own.
func (e *Engine) PathPatternProblems(ctx context.Context, readers []Subject, in qname.Context, selectors, include, exclude []string) []PathPatternProblem {
	idx := e.Index()
	patterns := pathPatterns(include, exclude)
	if idx == nil || e.o.Formats == nil || len(patterns) == 0 {
		return nil
	}
	restricting := restrictingPaths(include, exclude)
	refuses := map[string]bool{} // by format: whether it refuses any of the patterns
	candidates := slices.DeleteFunc(e.coveredOn(idx, in, selectors), func(r repoView) bool {
		yes, known := refuses[r.Format]
		if !known {
			yes = formatRefusesPaths(e.o.Formats, r.Format, patterns, restricting)
			refuses[r.Format] = yes
		}
		return !yes
	})
	readable := firstOfEachFormat(e.readableByAny(ctx, idx, readers, candidates))
	for _, r := range readable {
		if reason := noPackagePaths(e.o.Formats, r.Format); reason != "" && len(restricting) > 0 {
			out := make([]PathPatternProblem, len(restricting))
			for i, p := range restricting {
				out[i] = p.problem(r, noPackagePathDetail(p.pattern, r.Name.String(), reason, true))
				out[i].NoPackagePath = true
			}
			return out
		}
	}
	var out []PathPatternProblem
	for _, p := range patterns {
		if problem, ok := pathPatternProblem(e.o.Formats, readable, p); ok {
			out = append(out, problem)
		}
	}
	return out
}

func (p pathPattern) problem(r repoView, detail string) PathPatternProblem {
	return PathPatternProblem{List: p.list, Index: p.index, Pattern: p.pattern, Repo: r.Name, Detail: detail}
}

// formatRefusesPaths reports whether a repository of the format refuses one of the patterns by any rule of PathPatternProblems.
func formatRefusesPaths(reg *catalog.Registry, format string, patterns, restricting []pathPattern) bool {
	if len(restricting) > 0 && noPackagePaths(reg, format) != "" {
		return true
	}
	return slices.ContainsFunc(patterns, func(p pathPattern) bool {
		_, _, inside := inPackageIn(reg, format, p.pattern)
		return inside || upperCaseIn(reg, format, p.pattern)
	})
}

// pathPatternProblem is why one of the repositories refuses the pattern: its letter case before its place inside a package.
func pathPatternProblem(reg *catalog.Registry, repos []repoView, p pathPattern) (PathPatternProblem, bool) {
	for _, r := range repos {
		if upperCaseIn(reg, r.Format, p.pattern) {
			return p.problem(r, upperCaseDetail(p.pattern, r.Name)), true
		}
	}
	for _, r := range repos {
		if pkg, doc, inside := inPackageIn(reg, r.Format, p.pattern); inside {
			return p.problem(r, inPackageDetail(p.pattern, r.Name.String(), pkg, doc)), true
		}
	}
	return PathPatternProblem{}, false
}

// upperCaseIn reports whether the pattern has an upper-case letter outside a template while the format stores lower-case paths.
func upperCaseIn(reg *catalog.Registry, format, pattern string) bool {
	e, ok := reg.Lookup(format)
	return ok && e.LowerCasePaths && HasUpperCase(pattern)
}

// readableByAny is the repositories at least one of the readers may read, in the order of their qualified names: the decision
// point's own read at repository level, without an endpoint's exposure ceiling, since neither a token nor a CI mapping is bound to
// the endpoint its writer asks through. One derivation of a reader decides every repository (ReadableOn).
func (e *Engine) readableByAny(ctx context.Context, idx *Index, readers []Subject, repos []repoView) []repoView {
	if len(repos) == 0 {
		return nil
	}
	keys := make([]qname.Repo, len(repos))
	for i, r := range repos {
		keys[i] = r.Name
	}
	readable := map[qname.Repo]bool{}
	for _, sub := range readers {
		sub.Endpoint, sub.CacheFill, sub.ExposureRules = "", false, false
		names, err := e.ReadableOn(ctx, idx, sub, keys)
		if err != nil {
			continue // no answer is no read: the repositories stay out
		}
		for _, n := range names {
			readable[n] = true
		}
	}
	out := slices.DeleteFunc(slices.Clone(repos), func(r repoView) bool { return !readable[r.Name] })
	slices.SortFunc(out, func(a, b repoView) int {
		return cmp.Or(cmp.Compare(a.Name.Project, b.Name.Project), cmp.Compare(a.Name.Key, b.Name.Key))
	})
	return out
}

// firstOfEachFormat keeps the first repository of each format: the path rules are the format's, so the others add nothing.
func firstOfEachFormat(repos []repoView) []repoView {
	seen := map[string]bool{}
	return slices.DeleteFunc(repos, func(r repoView) bool {
		had := seen[r.Format]
		seen[r.Format] = true
		return had
	})
}

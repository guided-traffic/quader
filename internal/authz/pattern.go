package authz

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// The pattern syntax of R-AUTHZ-005 is the one of R-REPO-005, and one compiler
// implements it: [repository.CompilePattern] (Q-AUTHZ-25). Package-name patterns
// use the subject "name", path patterns "path"; this file adds only what a grant
// needs on top: the limits, the folding of a name with the rule of its format
// (the catalog's one normaliser, [catalog.Names]) and the include and exclude
// semantics of a resource set.

// Limits of R-AUTHZ-005. The length is counted in characters; the compiler
// counts bytes and is the stricter of the two.
const (
	maxPatternLen   = 1024
	maxPatternCount = 256
)

// The bounds on the policies of one project (R-AUTHZ-021, Q-AUTHZ-1220). Every replica holds each policy's patterns compiled in the
// index that decides every request, so the sum of the patterns bounds the memory one project takes and the number of policies the
// grants a decision walks. Global policies are not counted.
const (
	maxProjectPolicies = 500
	maxProjectPatterns = 5000
)

// fold normalizes a package name or a package-name pattern with the rule of its
// format (R-AUTHZ-005): names and patterns are folded by the same function, so
// "Acme.*" and "ACME.Core" meet in the form the format compares. A nil rule (a
// format without package names, a format the catalog does not know) folds
// nothing, and a string the rule does not take for a name stays as it is.
func fold(names catalog.Names, s string) string {
	if names == nil {
		return s
	}
	if n, ok := names.Normalize(s); ok {
		return n
	}
	return s
}

// caseFold is the fold of the path dimension on a format whose canonical paths are lower case
// (catalog.Facts.LowerCasePaths, NuGet): a path pattern and a path are compared in lower case, so a
// pattern written in another case decides what its writer meant whenever it was written and whatever
// selector brought it to the repository (Q-AUTHZ-254).
type caseFold struct{}

func (caseFold) Normalize(s string) (string, bool) { return strings.ToLower(s), true }

// pathFoldIn returns the fold of the path dimension of a format: caseFold for a format with lower-case
// paths, nil for every other format and for one the catalog does not know.
func pathFoldIn(reg *catalog.Registry, format string) catalog.Names {
	if reg == nil {
		return nil
	}
	if e, ok := reg.Lookup(format); ok && e.LowerCasePaths {
		return caseFold{}
	}
	return nil
}

// namesIn returns the name rule of a format in the catalog; nil for a format
// without package names and for one the catalog does not know.
func namesIn(reg *catalog.Registry, format string) catalog.Names {
	e, _ := reg.Lookup(format)
	return e.Names
}

// compileName compiles a package-name glob (R-AUTHZ-005) folded with names.
func compileName(pattern string, names catalog.Names) (*repository.Pattern, error) {
	if err := checkLength(pattern); err != nil {
		return nil, err
	}
	return repository.CompilePattern(repository.SubjectName, fold(names, pattern))
}

// compilePath compiles a path pattern (R-AUTHZ-005).
func compilePath(pattern string) (*repository.Pattern, error) {
	if err := checkLength(pattern); err != nil {
		return nil, err
	}
	return repository.CompilePattern(repository.SubjectPath, pattern)
}

func checkLength(p string) error {
	n := utf8.RuneCountInString(p)
	if n < 1 || n > maxPatternLen {
		return fmt.Errorf("a pattern has 1 to %d characters", maxPatternLen)
	}
	return nil
}

// ValidatePackagePattern reports why a package-name pattern is invalid, nil if
// it is valid (R-AUTHZ-005).
func ValidatePackagePattern(p string) error { _, err := compileName(p, nil); return err }

// ValidatePathPattern reports why a path pattern is invalid, nil if it is valid.
func ValidatePathPattern(p string) error { _, err := compilePath(p); return err }

// ValidatePatternCount reports a list longer than the limit.
func ValidatePatternCount(list []string) error {
	if len(list) > maxPatternCount {
		return fmt.Errorf("a pattern list holds at most %d patterns", maxPatternCount)
	}
	return nil
}

// dimension is a pattern dimension of a resource set.
type dimension int

const (
	dimPackage dimension = iota
	dimPath
)

// globSet is one dimension of a resource set: include and exclude lists
// (R-AUTHZ-005).
type globSet struct {
	include []*repository.Pattern
	exclude []*repository.Pattern
	names   catalog.Names
}

// compileSet compiles an include and an exclude list of one dimension; names is
// the fold of the dimension: the name rule of the format for packages, and for
// paths the case fold of a format whose canonical paths are lower case
// (pathFoldIn), nil for none. The fold is applied to the patterns here and to
// every value match compares (Q-AUTHZ-254). A path include list that holds "**" admits every path, so it is dropped: the
// dimension is then restricted by its excludes alone, and a coordinate without a path passes it as it passes an empty include
// list (Q-AUTHZ-343; a package of a format whose packages have no path is such a coordinate).
func compileSet(dim dimension, include, exclude []string, names catalog.Names) (globSet, error) {
	g := globSet{names: names}
	if dim == dimPath && slices.ContainsFunc(include, admitsEveryPath) {
		include = nil
	}
	compile := func(p string) (*repository.Pattern, error) {
		if dim == dimPackage {
			return compileName(p, g.names)
		}
		return compilePath(fold(g.names, p))
	}
	for _, p := range include {
		re, err := compile(p)
		if err != nil {
			return globSet{}, fmt.Errorf("pattern %q: %w", p, err)
		}
		g.include = append(g.include, re)
	}
	for _, p := range exclude {
		re, err := compile(p)
		if err != nil {
			return globSet{}, fmt.Errorf("pattern %q: %w", p, err)
		}
		g.exclude = append(g.exclude, re)
	}
	return g, nil
}

// match applies the rules of R-AUTHZ-005: an empty include list leaves the
// dimension unrestricted (a coordinate without a value passes it, unless the
// value matches an exclude); a non-empty one requires a value that matches an
// include and no exclude.
//
// The package dimension of a format with package names (names set) fails closed
// for a coordinate without a name once it holds any pattern: such a coordinate is
// a path the format placed in no package, and nothing shows that it lies outside
// the excluded names (Q-AUTHZ-160). The path dimension fails closed the same way
// for a coordinate without a path (matchPath, Q-AUTHZ-250).
func (g globSet) match(v string, present bool) bool {
	v = fold(g.names, v)
	if len(g.include) == 0 {
		if !present {
			return g.names == nil || len(g.exclude) == 0
		}
		return !g.excluded(v)
	}
	return present && g.included(v) && !g.excluded(v)
}

func (g globSet) included(v string) bool {
	for _, re := range g.include {
		if re.Match(v) {
			return true
		}
	}
	return false
}

func (g globSet) excluded(v string) bool {
	for _, re := range g.exclude {
		if re.Match(v) {
			return true
		}
	}
	return false
}

// resourceSet is the package and path part of a resource set.
type resourceSet struct {
	packages globSet
	paths    globSet
}

// matches reports whether the coordinate is inside the set. A repository-level
// coordinate (search, the NuGet service index, a listing) matches whatever the
// patterns say (R-AUTHZ-005); results that list items are filtered per item.
func (r resourceSet) matches(repoLevel bool, pkg, path string) bool {
	if repoLevel {
		return true
	}
	return r.packages.match(pkg, pkg != "") && r.paths.matchPath(path)
}

// matchesIn is matches for a coordinate of the repository r: a package with two spellings there (formats/oci.md Q-OCI-279) is inside the
// set when a pattern written for either spelling admits it and no exclude names either (matchEither), in each dimension. A path the
// format answers for the repository as a whole matches as the repository-level coordinate (repoInfo.ofRepository, Q-AUTHZ-460); grants,
// token scopes and CI mappings' grants all decide here.
func (s resourceSet) matchesIn(r *repoInfo, repoLevel bool, pkg, path string) bool {
	if repoLevel || r.ofRepository(pkg, path) {
		return true
	}
	altPkg, altPath := r.otherSpelling(pkg, path)
	if altPkg == "" {
		return s.matches(false, pkg, path)
	}
	if !s.packages.matchEither(pkg, altPkg) {
		return false
	}
	if altPath == "" {
		return s.paths.matchPath(path)
	}
	return s.paths.matchEither(path, altPath)
}

// matchEither is match for a value that has a second spelling, both present: an empty include list leaves the dimension unrestricted,
// a non-empty one requires that one spelling matches an include, and an exclude that matches either spelling refuses.
func (g globSet) matchEither(v, alt string) bool {
	v, alt = fold(g.names, v), fold(g.names, alt)
	if g.excluded(v) || g.excluded(alt) {
		return false
	}
	return len(g.include) == 0 || g.included(v) || g.included(alt)
}

// matchPath is the path dimension of a coordinate that is not repository-level.
// Such a coordinate without a path names a package and nothing at a path; once
// the dimension holds any pattern, include or exclude, nothing shows that what
// the coordinate stands for lies outside the excluded paths, so it does not match
// (Q-AUTHZ-250, the path form of Q-AUTHZ-160). Formats state the canonical path of
// what a protocol request serves or writes, and the decision point's own questions
// about a package as a whole carry the path of its package document (atPackage),
// so this refuses only a coordinate that lacks one.
func (g globSet) matchPath(path string) bool {
	if path == "" {
		return len(g.include) == 0 && len(g.exclude) == 0
	}
	return g.match(path, true)
}

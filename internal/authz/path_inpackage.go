package authz

import (
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Path patterns name packages and folders, never a version or a file of one (R-AUTHZ-005, Q-AUTHZ-255). A grant, a token
// scope and a CI contribution decide a package and every version of it on the package document's path, so a pattern that
// names only paths inside a package - npm's "<name>/-/…", NuGet's "<id>/<version>/…", OCI's "<name>/_tags/…" - would hide a
// file from its download and leave the version listed everywhere. The writers refuse such a pattern where it covers a
// repository whose format can tell (catalog.Entry.InPackage); a pattern the format cannot place decides on the paths it
// matches. The policy validation refuses it from the repositories it covers, the exposure rule from its repository; a token
// scope and a CI inline grant, whose writers hold no list of repositories, are refused through [Engine.InPackagePath].

// inPackageIn is the test of the catalog for one format: the package the pattern names paths inside of, and the path of that
// package's document ("" for a format without one).
func inPackageIn(reg *catalog.Registry, format, pattern string) (pkg, doc string, inside bool) {
	e, ok := reg.Lookup(format)
	if !ok || e.InPackage == nil {
		return "", "", false
	}
	if pkg, inside = e.InPackage(pattern); !inside {
		return "", "", false
	}
	if e.DocumentPath != nil {
		doc, _ = e.DocumentPath(pkg)
	}
	return pkg, doc, true
}

// InPackagePath reports the first path pattern among patterns that names only paths inside a package of a repository the
// selectors, read in the context in, cover on the installed index, with the repository and the sentence that refuses it. A
// selector that does not parse covers nothing here; its writer refuses it on its own.
func (e *Engine) InPackagePath(in qname.Context, selectors, patterns []string) (pattern string, repo qname.Repo, detail string, found bool) {
	idx := e.Index()
	if idx == nil || e.o.Formats == nil || len(patterns) == 0 {
		return "", qname.Repo{}, "", false
	}
	for _, r := range idx.repos {
		if !e.compile.selectorsMatch(selectors, in, r.repoView) {
			continue
		}
		for _, p := range patterns {
			if pkg, doc, inside := inPackageIn(e.o.Formats, r.Format, p); inside {
				return p, r.Name, inPackageDetail(p, r.Name.String(), pkg, doc), true
			}
		}
	}
	return "", qname.Repo{}, "", false
}

// inPackagePathFields refuses each path pattern of a policy that names only paths inside a package of a repository it covers.
func inPackagePathFields(p PatternLists, covered []repository.Repository, reg *catalog.Registry) []ProblemField {
	var ps []ProblemField
	for _, l := range []struct {
		pointer string
		list    []string
	}{{"/resources/paths/include", p.Include}, {"/resources/paths/exclude", p.Exclude}} {
		for i, pat := range l.list {
			for _, r := range covered {
				if pkg, doc, inside := inPackageIn(reg, r.Format, pat); inside {
					ps = append(ps, field(l.pointer+"/"+strconv.Itoa(i), errs.CodeInvalidPattern, inPackageDetail(pat, r.Name.String(), pkg, doc)))
					break
				}
			}
		}
	}
	return ps
}

// inPackageDetail is the sentence of a refused pattern: what it names, the rule, and how to name the package instead.
func inPackageDetail(pattern, repo, pkg, doc string) string {
	instead := "name the folder that holds its files or use a package-name pattern"
	if doc != "" {
		instead = fmt.Sprintf("name the package by its path %q or use a package-name pattern", doc)
	}
	return fmt.Sprintf("The path pattern %q names only paths inside the package %q of %s. Path patterns name packages and folders, never a version or a file of one: %s.",
		pattern, pkg, repo, instead)
}

// inPackageDetailFor is the sentence for a pattern an exposure rule names for its repository, of the format, "" when the
// pattern names a package or a folder.
func inPackageDetailFor(reg *catalog.Registry, format, pattern, repo string) string {
	pkg, doc, inside := inPackageIn(reg, format, pattern)
	if !inside {
		return ""
	}
	return inPackageDetail(pattern, repo, pkg, doc)
}

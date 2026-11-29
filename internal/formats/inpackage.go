package formats

import (
	"strings"

	"github.com/guided-traffic/quader/internal/repository"
)

// Path patterns name packages and folders, never a version or a file inside a package (R-AUTHZ-005, Q-AUTHZ-255). The
// writers of a grant, a token scope, a CI inline grant and an exposure rule refuse a pattern the format can tell lies
// inside a package; inPackage is that test, derived from the format's own Classify and PackageDocumentPath, so no
// format states a rule of its own and none can drift from its layout.
//
// The pattern is turned into probe paths: every wildcard becomes "x", a whole-segment "**" one segment "x", and a pattern
// that ends in "/**" is probed once more as the folder above it. A probe is inside a package when the format places it in
// a package and it is neither the package's document nor a folder above that document (a format without package documents:
// when it places the probe in a version). The pattern is inside when a probe is and the pattern matches the document of no
// probe's package: npm's "<name>/-/…", NuGet's "<id>/<version>/…", OCI's "<name>/_tags/…" and Ansible's archives are,
// while "@acme/**", "acme.core/**" and "team/app/**" match their packages' documents and are not. A pattern a probe cannot
// place in a package (a generic folder, "**/*.deb") is not judged; it decides on the paths it matches.

// probe is one path inPackage classifies.
type probe struct {
	path   string
	folder bool
}

// inPackage reports whether every path the format would place in a package that the pattern names lies inside that
// package, and the package of the first probe that does. lower folds the pattern as the decision point compares it on a
// format with lower-case paths (Q-AUTHZ-254). A template ("{{…}}") is known only when rendered and is not judged; a pattern
// that does not compile is left to the syntax check.
func inPackage(f Format, lower bool, pattern string) (pkg string, inside bool) {
	if strings.Contains(pattern, "{{") {
		return "", false
	}
	if lower {
		pattern = strings.ToLower(pattern)
	}
	pat, err := repository.CompilePattern(repository.SubjectPath, pattern)
	if err != nil {
		return "", false
	}
	for _, pr := range probesOf(pattern) {
		info := f.Classify(Path{Path: pr.path, Folder: pr.folder})
		if info.Package == "" {
			continue
		}
		doc, ok := f.PackageDocumentPath(info.Package)
		switch {
		case ok && doc.Path != "" && pat.Match(doc.Path):
			return "", false
		case ok && doc.Path != "" && (pr.path == doc.Path || strings.HasPrefix(doc.Path, pr.path+"/")):
			continue
		case (!ok || doc.Path == "") && info.Version == "":
			continue
		}
		if !inside {
			pkg, inside = info.Package, true
		}
	}
	return pkg, inside
}

// probesOf returns the probe paths of a pattern that compiles.
func probesOf(pattern string) []probe {
	segs := splitPattern(pattern)
	out := []probe{{path: probePath(segs)}}
	if n := len(segs); n > 1 && segs[n-1] == "**" {
		out = append(out, probe{path: probePath(segs[:n-1]), folder: true})
	}
	return out
}

// probePath joins the segments with every wildcard replaced by "x" and every escape resolved.
func probePath(segs []string) string {
	parts := make([]string, len(segs))
	for i, s := range segs {
		if s == "**" {
			parts[i] = "x"
			continue
		}
		var b strings.Builder
		rs := []rune(s)
		for j := 0; j < len(rs); j++ {
			switch r := rs[j]; {
			case r == '\\' && j+1 < len(rs):
				j++
				b.WriteRune(rs[j])
			case r == '*' || r == '?':
				b.WriteByte('x')
			default:
				b.WriteRune(r)
			}
		}
		parts[i] = b.String()
	}
	return strings.Join(parts, "/")
}

// splitPattern splits a path pattern at every "/" a backslash does not escape, keeping the escapes.
func splitPattern(p string) []string {
	var out []string
	var cur strings.Builder
	esc := false
	for _, r := range p {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\':
			cur.WriteRune(r)
			esc = true
		case r == '/':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	return append(out, cur.String())
}

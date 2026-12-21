package vsix

import (
	"slices"
	"strings"
)

// Field names a fact a .vsix states.
type Field string

// The facts compared.
const (
	FieldPublisher    Field = "publisher"
	FieldName         Field = "name"
	FieldVersion      Field = "version"
	FieldPlatform     Field = "targetPlatform"
	FieldEngine       Field = "engine"
	FieldDependencies Field = "extensionDependencies"
	FieldPack         Field = "extensionPack"
	FieldWeb          Field = "web"
)

// Disagreement is a fact that the two members state differently, each value as written (a list joined with commas).
type Disagreement struct {
	Field    Field
	Package  string
	Manifest string
}

// Disagreements lists the facts the two members state differently, in the order of the Field constants. Publisher and name are
// compared without case (formats/vsx.md R-VSX-003, R-VSX-028); the version and the engine as written; the dependencies and the pack
// as sets of IDs without case, since vsce writes each list into the manifest once per ID; the web flag only one way: a package.json
// with a browser entry point and a manifest without the web flag disagree, while a manifest that marks a .vsix without one as web
// does not, because vsce deduces the kind web from more than that entry point. Nothing is resolved here.
func (i Info) Disagreements() []Disagreement {
	p, m := i.Package, i.Manifest
	var out []Disagreement
	add := func(f Field, pv, mv string) { out = append(out, Disagreement{Field: f, Package: pv, Manifest: mv}) }
	if !strings.EqualFold(p.Publisher, m.Publisher) {
		add(FieldPublisher, p.Publisher, m.Publisher)
	}
	if !strings.EqualFold(p.Name, m.Name) {
		add(FieldName, p.Name, m.Name)
	}
	if p.Version != m.Version {
		add(FieldVersion, p.Version, m.Version)
	}
	if p.Engine != m.Engine {
		add(FieldEngine, p.Engine, m.Engine)
	}
	if !sameIDs(p.Dependencies, m.Dependencies) {
		add(FieldDependencies, strings.Join(p.Dependencies, ","), strings.Join(m.Dependencies, ","))
	}
	if !sameIDs(p.Pack, m.Pack) {
		add(FieldPack, strings.Join(p.Pack, ","), strings.Join(m.Pack, ","))
	}
	if p.Browser != "" && !m.Web {
		add(FieldWeb, "browser "+p.Browser, "not web")
	}
	return out
}

// Identity is what a .vsix is asked to be: the extension, version and platform a request names.
type Identity struct {
	Publisher, Name, Version, Platform string
}

// Mismatch is a fact of one member that differs from the Identity asked for.
type Mismatch struct {
	// Member is PackageMember or ManifestMember.
	Member string
	Field  Field
	Want   string
	Got    string
}

// Against lists where either member differs from want (R-VSX-014: the identity of a fill equals the request): package.json's
// publisher, name and version and the manifest's publisher, name, version and platform (Platform, so universal where it names none).
// Publisher and name are compared without case, version and platform as written. An empty list is a .vsix that is what was asked for.
func (i Info) Against(want Identity) []Mismatch {
	var out []Mismatch
	check := func(member string, f Field, got string, fold bool) {
		w := wantOf(want, f)
		same := got == w
		if fold {
			same = strings.EqualFold(got, w)
		}
		if !same {
			out = append(out, Mismatch{Member: member, Field: f, Want: w, Got: got})
		}
	}
	check(PackageMember, FieldPublisher, i.Package.Publisher, true)
	check(PackageMember, FieldName, i.Package.Name, true)
	check(PackageMember, FieldVersion, i.Package.Version, false)
	check(ManifestMember, FieldPublisher, i.Manifest.Publisher, true)
	check(ManifestMember, FieldName, i.Manifest.Name, true)
	check(ManifestMember, FieldVersion, i.Manifest.Version, false)
	check(ManifestMember, FieldPlatform, i.Manifest.Platform(), false)
	return out
}

func wantOf(want Identity, f Field) string {
	switch f {
	case FieldPublisher:
		return want.Publisher
	case FieldName:
		return want.Name
	case FieldVersion:
		return want.Version
	case FieldPlatform:
		return want.Platform
	}
	return ""
}

// sameIDs reports whether a and b hold the same IDs, compared without case, whatever their order and repeats.
func sameIDs(a, b []string) bool {
	return slices.Equal(foldedSet(a), foldedSet(b))
}

func foldedSet(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, strings.ToLower(s))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

package cargo

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/cargo.md R-CARGO-018): a crate is looked up by its exact
// name over its index file, which is all a sparse index serves of it; the guide under the lookup says where crates.io shows a crate's
// name (Q-CARGO-48).
//
//	Package(name)         ─▶ u.Document(<dir>/<lname>), the spelling asked, then the other spellings of - and _ ─▶ its versions
//	VersionProbe(name, v) ─▶ the same ─▶ the version's .crate (a probe, R-CUR-011)

// The declaration's reasons (formats.CatalogueDeclaration).
const (
	noSearch = "a sparse index serves no search; a crate is looked up by its name"
	noLevels = "a crate name has no levels"
)

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: no search, no levels, no size the index file tells; the guide of a crate's name.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideCargo,
	}, nil
}

// Search implements [discover.Catalogue]: the lookup is the catalogue's only call.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a crate name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// spellings are the index files a name may be found under, the name as asked first: Cargo asks the other spellings of - and _ itself,
// and an upstream holds the crate under one of them (R-CARGO-004).
func spellings(name string) []string {
	out := []string{name}
	for _, s := range []string{strings.ReplaceAll(name, "-", "_"), strings.ReplaceAll(name, "_", "-")} {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// isCrateName reports whether s is a crate name crates.io's rules admit (R-CARGO-004).
func isCrateName(s string) bool { return names.Valid(s) == nil }

// catalogueLines reads a crate's index file through u, filling it when stale, in the first spelling the upstream has; found is false for
// a name that is no crate name and for a crate the upstream does not have.
func catalogueLines(ctx context.Context, u discover.Upstream, name string) ([]upstreamLine, bool, error) {
	name = strings.TrimSpace(name)
	if !isCrateName(name) {
		return nil, false, nil
	}
	for _, s := range spellings(name) {
		lname := strings.ToLower(s)
		doc, found, err := u.Document(ctx, names.IndexPath(lname), "")
		if err != nil {
			return nil, false, err
		}
		if !found {
			continue
		}
		lines, err := readIndex(doc, lname)
		if err != nil {
			return nil, false, err
		}
		if len(lines) > 0 {
			return lines, true, nil
		}
	}
	return nil, false, nil
}

// Package implements [discover.Catalogue]: the versions the crate's index file lists, newest first by SemVer precedence, each once by
// its canonical version. The file tells no time, no size and no description.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if names.Valid(strings.TrimSpace(name)) != nil {
		return discover.PackageInfo{}, formats.NameShapeError("A Cargo lookup takes a crate's name, for example serde or tokio.")
	}
	lines, found, err := catalogueLines(ctx, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	seen := map[string]bool{}
	var facts []discover.VersionFacts
	for _, l := range lines {
		if seen[l.versionCanon] {
			continue
		}
		seen[l.versionCanon] = true
		facts = append(facts, discover.VersionFacts{Version: l.versionCanon})
	}
	slices.SortFunc(facts, func(a, b discover.VersionFacts) int { return semver.CompareStrings(b.Version, a.Version) })
	info := discover.PackageInfo{Found: true, Name: lines[0].name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the crate's index file lists, by its .crate.
// A version the file does not list is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	lines, found, err := catalogueLines(ctx, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	want := semver.Canon(strings.TrimSpace(v))
	for _, l := range lines {
		if l.versionCanon == want {
			return formats.Probe{
				Name: names.Canonical(l.name), Version: l.vers, Files: []formats.Path{{Path: names.CratePath(l.name, l.vers)}},
			}, true, nil
		}
	}
	return formats.Probe{}, false, nil
}

package pypi

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/pypi.md R-PYPI-014, Q-PYPI-16). pypi.org answers no search
// (its XML-RPC search is disabled), and a project name has no levels, so a project is looked up by its exact name: its versions are those
// of the files its page lists, each with the files' summed size and the earliest upload time.
//
//	Package(name, filter) ─▶ GET simple/<project>/ (u.Document: the stored page where the remote holds one, nothing stored otherwise)
//	VersionProbe(name, v) ─▶ the same page ─▶ the files of the version (a probe, R-CUR-011)

// The sentences of the declaration (formats.CatalogueDeclaration).
const (
	noSearch = "pypi.org offers no search API; its XML-RPC search is disabled"
	noLevels = "a project name has no levels"
)

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(_ context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "perVersion",
		Guide: discover.NameGuidePyPI,
	}
	// pypi.org's site searches what its simple index serves (R-CUR-029); a private index has no known site.
	if discover.SameUpstream(u.Base(), pypiURL) {
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://pypi.org/search/", Query: "q"}}
	}
	return caps, nil
}

// pypiURL is the preset's upstream, pypi.org's simple index.
const pypiURL = "https://pypi.org/simple/"

// lookupProject reads the name Package is handed (R-CUR-029, Q-CUR-277): a project's name as pypi.org shows it, or the requirement
// <name>==<version>, read without its version. A copied command or a page's address is read by ReadLookup, which the lookup calls first
// (Q-CUR-286); Package takes the name it answered. Any other shape answers 422 validation_failed on /name.
func lookupProject(name string) (string, error) {
	name, _, _ = strings.Cut(strings.TrimSpace(name), "==")
	name = strings.TrimSpace(name)
	if !names.Valid(name) {
		return "", formats.NameShapeError("A PyPI lookup takes a project's name, for example requests or zope.interface.")
	}
	return name, nil
}

// Search implements [discover.Catalogue]: no simple index answers one.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a project name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions of the files the project's page lists, newest first by PEP 440's order. A version
// all of whose files are yanked is flagged unlisted, as pip and uv pass it over unless it is pinned (PEP 592).
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name, err := lookupProject(name)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	project, pg, found, err := catalogPage(ctx, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	type acc struct {
		facts  discover.VersionFacts
		order  pep440.Version
		yanked bool
	}
	byVersion := map[string]*acc{}
	for _, f := range pg.Files {
		d, err := dist.ParseFor(f.Filename, project)
		if err != nil {
			continue
		}
		c := d.Version.Canonical()
		a := byVersion[c]
		if a == nil {
			a = &acc{facts: discover.VersionFacts{Version: c}, order: d.Version, yanked: true}
			byVersion[c] = a
		}
		a.facts.Size += f.Size
		a.yanked = a.yanked && f.Yanked
		if !f.UploadTime.IsZero() && (a.facts.Published.IsZero() || f.UploadTime.Before(a.facts.Published)) {
			a.facts.Published = f.UploadTime
		}
	}
	if len(byVersion) == 0 {
		return discover.PackageInfo{}, nil
	}
	all := make([]*acc, 0, len(byVersion))
	for _, a := range byVersion {
		all = append(all, a)
	}
	slices.SortFunc(all, func(a, b *acc) int { return pep440.Compare(b.order, a.order) })
	versions := make([]discover.VersionFacts, len(all))
	for i, a := range all {
		versions[i] = a.facts
		if a.yanked {
			versions[i].Flags = []string{"unlisted"}
		}
	}
	info := discover.PackageInfo{Found: true, Name: project}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(versions, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the files of one version the project's page lists, each
// wheel's announced core metadata beside it (entryPaths), as a client's HEAD of one of the files names them (Q-PYPI-15). A version the
// page does not list is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, version string) (formats.Probe, bool, error) {
	canon, ok := versionCanon{}.Canonical(version)
	if !ok {
		return formats.Probe{}, false, nil
	}
	project, pg, found, err := catalogPage(ctx, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	var files []formats.Path
	for _, f := range pg.Files {
		if canonicalOf(project, f.Filename) == canon {
			files = append(files, entryPaths(project, f)...)
		}
	}
	if len(files) == 0 {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: project, Version: canon, Files: files}, true, nil
}

// catalogPage reads a project's page through the upstream the catalogue was handed; found is false for a name that is none and for a
// project the upstream does not have or whose page the reader refuses.
func catalogPage(ctx context.Context, u discover.Upstream, name string) (string, index.Page, bool, error) {
	name = strings.TrimSpace(name)
	if !names.Valid(name) {
		return "", index.Page{}, false, nil
	}
	project := names.Normalize(name)
	doc, found, err := u.Document(ctx, dirSimple+"/"+project, "")
	if err != nil || !found {
		return "", index.Page{}, false, err
	}
	pg, _, err := upstreamPage(doc, project, nil)
	if err != nil {
		return "", index.Page{}, false, nil //nolint:nilerr // an upstream's answer that is no page names no versions
	}
	return project, pg, true, nil
}

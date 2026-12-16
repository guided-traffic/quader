package pypi

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
)

var _ formats.VersionLister = remoteAdapter{}

// ListedVersions implements [formats.VersionLister]: a project's page names every file the index offers of it, and so every version
// that has one (repositories-and-proxy.md R-REPO-079); a yanked file is still offered. A provenance names no version.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	pf, ok := data.(pageFill)
	if !ok {
		return formats.VersionListing{}, false
	}
	seen := map[string]bool{}
	var vs []string
	for _, f := range pf.files {
		d, err := dist.ParseFor(f.Filename, pf.project)
		if err != nil || seen[d.Version.Canonical()] {
			continue
		}
		seen[d.Version.Canonical()] = true
		vs = append(vs, d.Version.Canonical())
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: pf.project, Versions: vs}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the index's 404 for a project's page is the deletion of the project, every version
// with it.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	project, ok := pageOf(p.Path)
	return project, "", ok
}

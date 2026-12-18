package nuget

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// ListedVersions implements [formats.VersionLister]: a package's version list of the package base address (`{id}/index.json`, what a
// restore reads) names every version the feed offers of it, an unlisted one included (repositories-and-proxy.md R-REPO-079); so does
// the first page of a v2 upstream's feed of the ID when it names no next page (R-NUGET-045). The registration documents are left
// alone: an index whose pages are not inlined names none of its versions, and a page names a range; so is a v2 feed of more than one
// page, whose pages each name a part.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	d, ok := data.(fillData)
	if !ok || (d.kind != kindVersions && (d.kind != kindV2Page || !d.complete)) {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: d.id, Versions: d.versions}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the feed's 404 for a package's version list is the deletion of the package, every
// version with it; a feed answers it for an ID it never had, which the remote then holds no version of.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	t, err := parseTarget(p)
	if err != nil || t.kind != kindVersions {
		return "", "", false
	}
	return t.id, "", true
}

// urlForms maps the versions of an upstream's list to the URL form a version row stores; one that is no NuGet version is left out.
func urlForms(vs []string) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		if u, ok := urlForm(v); ok {
			out = append(out, u)
		}
	}
	return out
}

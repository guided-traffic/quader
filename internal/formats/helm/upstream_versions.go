package helm

import "github.com/guided-traffic/quader/internal/formats"

var _ formats.VersionLister = remoteAdapter{}

// ListedVersions implements [formats.VersionLister]: the chart repository's index.yaml names every chart and every version the upstream
// offers (repositories-and-proxy.md R-REPO-079), so a held chart it no longer names has none of its versions there. An index with entries
// Helm skips (an entry that does not read) may hold the held version in one of them: it only names versions again.
func (remoteAdapter) ListedVersions(p formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*indexFill)
	if !ok || !isIndex(p) {
		return formats.VersionListing{}, false
	}
	at := map[string]int{}
	var l formats.VersionListing
	for _, e := range fill.entries {
		i, seen := at[e.Name]
		if !seen {
			i = len(l.Packages)
			at[e.Name] = i
			l.Packages = append(l.Packages, formats.ListedPackage{Name: e.Name})
		}
		l.Packages[i].Versions = append(l.Packages[i].Versions, e.Version)
	}
	if fill.skipped > 0 {
		l.Partial = true
	} else {
		l.Every = true
	}
	return l, true
}

// DeletedVersions implements [formats.VersionLister]: a 404 for the index says nothing of a version: the repository's address may have
// moved, and its one document names every chart, so its absence is no deletion of one.
func (remoteAdapter) DeletedVersions(formats.Path, string) (string, string, bool) {
	return "", "", false
}

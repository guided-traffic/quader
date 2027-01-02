package oci

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/formats/oci/tagorder"
)

// The bounds of the tags FileNames reads for one page of manifests: the candidates of one manifest and of all, and the tags a name says.
const (
	maxManifestTags   = 20
	maxPageTags       = 4000
	maxManifestLabels = 3
)

var _ formats.FileNamer = (*Format)(nil)

// FileNames implements [formats.FileNamer] (R-OCI-007, R-UI-283): a manifest, whose file is named by its digest, is named by its tags,
// "1.4.0, latest", at most three, and a manifest an index lists for a platform by a tag of the index and the platform, "1.4.0,
// linux/arm64". Only a tag the caller is listed names it: a tag is a version of its own, which an exposure, an examination or a rule may
// keep from a caller who is listed the manifest. An attachment tag and a tag that is a commit name nothing. One statement for all files
// given, none for other paths, and one question of the caller's.
func (f *Format) FileNames(ctx context.Context, ports formats.DataPorts, files []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error) {
	asked := map[formats.FileRef]rows.ManifestName{}
	var of []rows.ManifestName
	for _, r := range files {
		name, kind, tail, ok := splitLayout(r.Path)
		if !ok || kind != dirManifests || !ValidName(name) {
			continue
		}
		d, ok := manifest.ParseDigest(tail)
		if !ok {
			continue
		}
		m := rows.ManifestName{Repo: r.Repo.String(), Name: name, Digest: d}
		asked[r] = m
		of = append(of, m)
	}
	if len(of) == 0 {
		return nil, nil
	}
	st, err := portOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	held, err := st.ManifestTags(ctx, of, maxManifestTags, maxPageTags)
	if err != nil {
		return nil, err
	}
	tags := map[rows.ManifestName][]rows.ManifestTag{}
	for _, t := range held {
		if !commitTag(t.Tag) && !IsAttachmentTag(t.Tag) {
			tags[t.ManifestName] = append(tags[t.ManifestName], t)
		}
	}
	tagFile := func(r formats.FileRef, t rows.ManifestTag) formats.FileRef {
		return formats.FileRef{Repo: r.Repo, Path: TagPath(t.Name, t.Tag)}
	}
	var ask []formats.FileRef
	seen := map[formats.FileRef]bool{}
	for r, m := range asked {
		for _, t := range tags[m] {
			if p := tagFile(r, t); !seen[p] {
				seen[p] = true
				ask = append(ask, p)
			}
		}
	}
	listed, err := shown.Of(ctx, ask)
	if err != nil {
		return nil, err
	}
	out := make(map[formats.FileRef]string, len(asked))
	for r, m := range asked {
		if l := manifestLabel(slices.DeleteFunc(slices.Clone(tags[m]), func(t rows.ManifestTag) bool { return !listed[tagFile(r, t)] })); l != "" {
			out[r] = l
		}
	}
	return out, nil
}

// manifestLabel is the name of a manifest by the tags that lead to it, the newest first (tagorder): its own, else the first of an index
// with the platform the index lists it for; "" for none.
func manifestLabel(tags []rows.ManifestTag) string {
	slices.SortFunc(tags, func(a, b rows.ManifestTag) int {
		if (a.Platform == "") != (b.Platform == "") {
			if a.Platform == "" {
				return -1
			}
			return 1
		}
		if c := tagorder.Compare(b.Tag, a.Tag); c != 0 {
			return c
		}
		return strings.Compare(a.Platform, b.Platform)
	})
	if len(tags) == 0 {
		return ""
	}
	if tags[0].Platform != "" {
		return tags[0].Tag + ", " + tags[0].Platform
	}
	var names []string
	for _, t := range tags {
		if t.Platform == "" && len(names) < maxManifestLabels {
			names = append(names, t.Tag)
		}
	}
	return strings.Join(names, ", ")
}

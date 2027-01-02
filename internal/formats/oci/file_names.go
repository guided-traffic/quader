package oci

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/formats/oci/tagorder"
	"github.com/guided-traffic/quader/internal/qname"
)

// The bounds of the tags FileNames reads for one page of manifests: those of one manifest in the first round, those of all in every round
// together, and the tags a name says.
const (
	maxManifestTags   = 20
	maxPageTags       = 4000
	maxManifestLabels = 3
)

var _ formats.FileNamer = (*Format)(nil)

// FileNames implements [formats.FileNamer] (R-OCI-007, R-UI-283): a manifest, whose file is named by its digest, is named by its tags,
// "1.4.0, latest", at most three, and a manifest an index lists for a platform by a tag of the index and the platform, "1.4.0,
// linux/arm64". Only a tag the caller is listed names it: a tag is a version of its own, which an exposure, an examination or a rule may
// keep from a caller who is listed the manifest. An attachment tag and a tag that is a commit name nothing. One statement and one question of
// the caller's for all files given, a further one of each for the manifests [callersTags] reads on, none for other paths.
func (f *Format) FileNames(ctx context.Context, ports formats.DataPorts, files []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error) {
	asked, repos := map[formats.FileRef]rows.ManifestName{}, map[string]qname.Repo{}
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
		if _, again := asked[r]; again {
			continue
		}
		asked[r], repos[m.Repo] = m, r.Repo
		of = append(of, m)
	}
	if len(of) == 0 {
		return nil, nil
	}
	st, err := portOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	tags, err := callersTags(ctx, st, of, func(t rows.ManifestTag) formats.FileRef {
		return formats.FileRef{Repo: repos[t.Repo], Path: TagPath(t.Name, t.Tag)}
	}, shown)
	if err != nil {
		return nil, err
	}
	out := make(map[formats.FileRef]string, len(asked))
	for r, m := range asked {
		if l := manifestLabel(tags[m]); l != "" {
			out[r] = l
		}
	}
	return out, nil
}

// callersTags reads the tags that lead to each manifest and that the caller is listed, round by round: first the candidates of every one, then
// more of those whose read came back full and that have fewer names than a label says, until none is left or the tags of a call are spent.
// fileOf is a tag's file.
func callersTags(ctx context.Context, st Store, of []rows.ManifestName, fileOf func(rows.ManifestTag) formats.FileRef, shown formats.Shown) (map[rows.ManifestName][]rows.ManifestTag, error) {
	out := map[rows.ManifestName][]rows.ManifestTag{}
	skip, per, left := 0, maxManifestTags, maxPageTags
	for len(of) > 0 && per > 0 {
		held, err := st.ManifestTags(ctx, of, skip, per, left)
		if err != nil {
			return nil, err
		}
		read, indexed := map[rows.ManifestName]int{}, map[rows.ManifestName]bool{}
		var ask []formats.FileRef
		seen := map[formats.FileRef]bool{}
		for _, t := range held {
			read[t.ManifestName]++
			indexed[t.ManifestName] = indexed[t.ManifestName] || t.Platform != ""
			if p := fileOf(t); namingTag(t.Tag) && !seen[p] {
				seen[p] = true
				ask = append(ask, p)
			}
		}
		listed, err := shown.Of(ctx, ask)
		if err != nil {
			return nil, err
		}
		for _, t := range held {
			if namingTag(t.Tag) && listed[fileOf(t)] {
				out[t.ManifestName] = append(out[t.ManifestName], t)
			}
		}
		// A manifest's own tags come before its indexes', which name it only where no own tag does.
		of = slices.DeleteFunc(of, func(m rows.ManifestName) bool {
			return read[m] < per || len(out[m]) >= maxManifestLabels || indexed[m] && len(out[m]) > 0
		})
		skip, left = skip+per, left-len(held)
		per = left / max(len(of), 1)
	}
	return out, nil
}

// namingTag says whether a tag names a manifest: no commit's and no attachment tag does.
func namingTag(tag string) bool { return !commitTag(tag) && !IsAttachmentTag(tag) }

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

package ollama

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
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

// FileNames implements [formats.FileNamer] (R-OLL-005, R-UI-283): the manifest of a model or of a list, whose file is named by its
// digest, is named by its tags, "8b, latest", at most three, the newest first. Only a tag the caller is listed names it, since a tag is a
// version of its own. One statement and one question of the caller's for all files given, a further one of each for the manifests
// [callersTags] reads on, none for other paths.
func (f *Format) FileNames(ctx context.Context, ports formats.DataPorts, files []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error) {
	asked, repos := map[formats.FileRef]rows.ManifestName{}, map[string]qname.Repo{}
	var of []rows.ManifestName
	for _, r := range files {
		name, kind, tail, ok := splitLayout(r.Path)
		if !ok || kind != dirManifests {
			continue
		}
		d, ok := ParseDigest(tail)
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
	st, err := hostPort(ports)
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
		if names := tags[m]; len(names) > 0 {
			out[r] = strings.Join(names[:min(len(names), maxManifestLabels)], ", ")
		}
	}
	return out, nil
}

// callersTags reads the tags that name each manifest and that the caller is listed, round by round: first the candidates of every one, then
// more of those whose read came back full and that have fewer names than a label says, until none is left or the tags of a call are spent.
// fileOf is a tag's file.
func callersTags(ctx context.Context, st Store, of []rows.ManifestName, fileOf func(rows.ManifestTag) formats.FileRef, shown formats.Shown) (map[rows.ManifestName][]string, error) {
	out := map[rows.ManifestName][]string{}
	skip, per, left := 0, maxManifestTags, maxPageTags
	for len(of) > 0 && per > 0 {
		held, err := st.ManifestTags(ctx, of, skip, per, left)
		if err != nil {
			return nil, err
		}
		read := map[rows.ManifestName]int{}
		ask := make([]formats.FileRef, len(held))
		for i, t := range held {
			read[t.ManifestName]++
			ask[i] = fileOf(t)
		}
		listed, err := shown.Of(ctx, ask)
		if err != nil {
			return nil, err
		}
		for i, t := range held {
			if listed[ask[i]] && !slices.Contains(out[t.ManifestName], t.Tag) {
				out[t.ManifestName] = append(out[t.ManifestName], t.Tag)
			}
		}
		of = slices.DeleteFunc(of, func(m rows.ManifestName) bool { return read[m] < per || len(out[m]) >= maxManifestLabels })
		skip, left = skip+per, left-len(held)
		per = left / max(len(of), 1)
	}
	return out, nil
}

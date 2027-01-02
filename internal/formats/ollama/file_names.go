package ollama

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// The bounds of the tags FileNames reads for one page of manifests: the candidates of one manifest and of all, and the tags a name says.
const (
	maxManifestTags   = 20
	maxPageTags       = 4000
	maxManifestLabels = 3
)

var _ formats.FileNamer = (*Format)(nil)

// FileNames implements [formats.FileNamer] (R-OLL-005, R-UI-283): the manifest of a model or of a list, whose file is named by its
// digest, is named by its tags, "8b, latest", at most three, the newest first. Only a tag the caller is listed names it, since a tag is a
// version of its own. One statement for all files given, none for other paths, and one question of the caller's.
func (f *Format) FileNames(ctx context.Context, ports formats.DataPorts, files []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error) {
	asked := map[formats.FileRef]rows.ManifestName{}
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
		asked[r] = m
		of = append(of, m)
	}
	if len(of) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	held, err := st.ManifestTags(ctx, of, maxManifestTags, maxPageTags)
	if err != nil {
		return nil, err
	}
	tags := map[rows.ManifestName][]string{}
	for _, t := range held {
		if !slices.Contains(tags[t.ManifestName], t.Tag) {
			tags[t.ManifestName] = append(tags[t.ManifestName], t.Tag)
		}
	}
	var ask []formats.FileRef
	for r, m := range asked {
		for _, t := range tags[m] {
			ask = append(ask, formats.FileRef{Repo: r.Repo, Path: TagPath(m.Name, t)})
		}
	}
	listed, err := shown.Of(ctx, ask)
	if err != nil {
		return nil, err
	}
	out := make(map[formats.FileRef]string, len(asked))
	for r, m := range asked {
		var names []string
		for _, t := range tags[m] {
			if len(names) < maxManifestLabels && listed[formats.FileRef{Repo: r.Repo, Path: TagPath(m.Name, t)}] {
				names = append(names, t)
			}
		}
		if len(names) > 0 {
			out[r] = strings.Join(names, ", ")
		}
	}
	return out, nil
}

package ollama

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// View is the format's part of the package screens: a version is a tag, and its page shows the model its manifest names (R-OLL-018,
// view_model.go).
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders tags by their bytes. No tag of a model is a ranked version (Q-OLL-17): `latest`, `3b`, `70b-instruct-q4_K_M`, `Q4_K_M`
// name a size and a quantization rather than a release, so the lists order the tags by the time of their push, newest first (Q-API-431).
func (viewAdapter) Compare(a, b string) int { return strings.Compare(a, b) }

// SortKey is the key of a string the format does not rank, for every tag (Q-OLL-17).
func (viewAdapter) SortKey(tag string) []byte { return versionkey.Of(nil, false, tag) }

// Prerelease is false: a tag that is no ranked version is no pre-release.
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the tags a local repository serves of a name, newest push first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	tags, err := st.StoredTags(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: tags}, err
}

var _ formats.ViewSizer = (*Format)(nil)

// ViewSizes implements [formats.ViewSizer]: a tag's file is the manifest document, so the size the screens show for the version is the
// model's, the manifest with its config and layers, and of a model list its children's as well (R-OLL-018). The manifest names every
// size, so the size is known whether the layers are stored or not. One read answers for every tag asked for. A cloud model has nothing to
// download and shows no size (Q-OLL-66): a tag no larger than a config is read once more, its manifest and its config, to tell.
func (*Format) ViewSizes(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion) (map[formats.VersionID]formats.ViewSize, error) {
	out := make(map[formats.VersionID]formats.ViewSize, len(vs))
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
	}
	sizes, err := st.VersionSizes(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		n, ok := sizes[int64(v.ID)]
		if !ok {
			continue
		}
		size := formats.ViewSize{Bytes: n}
		if n <= maxConfigBytes {
			cloud, err := storedCloud(ctx, st, v)
			if err != nil {
				return nil, err
			}
			size = formats.ViewSize{Unknown: cloud}
			if !cloud {
				size.Bytes = n
			}
		}
		out[v.ID] = size
	}
	return out, nil
}

// storedCloud reports whether the stored tag of a version is a cloud model: a model of no layer whose stored config names a host.
func storedCloud(ctx context.Context, st Store, v formats.ViewVersion) (bool, error) {
	body, size, found, err := st.StoredFile(ctx, int64(v.ID), TagPath(v.Package, v.Version), MaxManifestBytes)
	if err != nil || !found || size > MaxManifestBytes {
		return false, err
	}
	m := parseStored(body)
	if m == nil || m.IsList() || len(m.Layers) > 0 || m.Config.Size > maxConfigBytes {
		return false, nil
	}
	config, _, found, err := st.StoredFile(ctx, int64(v.ID), BlobPath(v.Package, m.Config.Digest), maxConfigBytes)
	if err != nil || !found {
		return false, err
	}
	_, ok := cloudOf(config)
	return ok, nil
}

// Withheld returns the tags of the repositories that name a manifest the journal replay withheld (R-OLL-020): the screens list none of
// them.
func (viewAdapter) Withheld(ctx context.Context, ports formats.DataPorts, repos []string) ([]formats.VersionID, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.WithheldVersions(ctx, repos)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// Find has nothing to search beyond the name: a model has no description and no keywords.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

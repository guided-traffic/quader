package ollama

import (
	"context"
	"encoding/hex"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

var _ formats.ItemLinker = (*Format)(nil)

// How the files of a model name each other (formats.ItemLinker, architecture.md Q-ARCH-1533, Q-OLL-77): a tag names its manifest, a model's
// manifest its config and layers, a list's manifest its children, each stored as a blob of the name with the child's config and layers. The
// revocation journal therefore names the tag of a push by tag and the manifest of a push by digest, one object per push whatever the number
// of layers, and a backup's replay finds the rest from the rows the trash keeps.

// JournalsStored implements formats.ItemLinker: the tags and the manifests of a write, never a blob and not the manifest a pushed tag
// brought along.
func (*Format) JournalsStored(path string, lead bool) bool {
	_, kind, tail, ok := splitLayout(path)
	return ok && lead && tail != "" && (kind == dirTags || kind == dirManifests)
}

// PointsAt implements formats.ItemLinker: a tag's file holds the bytes of the manifest it points at. The restored repository may hold a
// model as a list's child alone, the blob of the name, when it was tagged after the backup: the manifest is then stored from it.
func (*Format) PointsAt(f formats.NamedFile) (formats.PointedFile, bool) {
	name, kind, tail, ok := splitLayout(f.Path)
	if !ok || kind != dirTags || tail == "" {
		return formats.PointedFile{}, false
	}
	return formats.PointedFile{
		NamedFile: formats.NamedFile{Path: ManifestPath(name, "sha256:"+f.SHA256), SHA256: f.SHA256},
		Twin:      BlobPath(name, "sha256:"+f.SHA256), MediaType: TypeModel, // a list's child is a model (readChildren)
	}, true
}

// NamedBy implements formats.ItemLinker over the manifests' references. A blob names files only as the child of a list that is live or
// among what is walked: the bytes of a model uploaded as a blob alone serve no model.
func (f *Format) NamedBy(ctx context.Context, tx formats.Tx, data any, repo formats.RepoRef, files []formats.NamedFile) ([]formats.NamedFile, error) {
	st, err := portOf(data)
	if err != nil {
		return nil, err
	}
	return formats.WalkNamed(files, func(step []formats.NamedFile) ([]formats.NamedFile, error) {
		var out []formats.NamedFile
		blobs := map[string][][32]byte{} // by name, those that may be a list's child
		for _, x := range step {
			if to, ok := f.PointsAt(x); ok {
				out = append(out, to.NamedFile)
				continue
			}
			name, kind, tail, ok := splitLayout(x.Path)
			d, isDigest := ParseDigest(tail)
			switch {
			case !ok || !isDigest:
			case kind == dirBlobs:
				blobs[name] = append(blobs[name], d)
			case kind == dirManifests:
				named, err := namedByManifest(ctx, tx, st, repo.ID, name, d)
				if err != nil {
					return nil, err
				}
				out = append(out, named...)
			}
		}
		for name, ds := range blobs {
			children, err := liveChildren(ctx, tx, st, repo.ID, name, ds)
			if err != nil {
				return nil, err
			}
			for _, d := range children {
				named, err := namedByManifest(ctx, tx, st, repo.ID, name, d)
				if err != nil {
					return nil, err
				}
				out = append(out, named...)
			}
		}
		return out, nil
	})
}

// namedByManifest are the blobs a manifest of the name names, a list's children with what they name in turn: lists do not nest.
func namedByManifest(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, d [32]byte) ([]formats.NamedFile, error) {
	refs, err := st.References(ctx, tx, repoID, name, d)
	if err != nil {
		return nil, err
	}
	var out []formats.NamedFile
	for _, r := range refs {
		out = append(out, formats.NamedFile{Path: BlobPath(name, DigestText(r.Target)), SHA256: hex.EncodeToString(r.Target[:])})
		if r.Kind != rows.KindChild {
			continue
		}
		of, err := namedByManifest(ctx, tx, st, repoID, name, r.Target)
		if err != nil {
			return nil, err
		}
		out = append(out, of...)
	}
	return out, nil
}

// liveChildren are the models among the digests that a live list of the name names as its children.
func liveChildren(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, ds [][32]byte) ([][32]byte, error) {
	models, err := st.ManifestsAmong(ctx, tx, repoID, name, ds)
	if err != nil || len(models) == 0 {
		return nil, err
	}
	lists, err := st.ReferencedByAny(ctx, tx, repoID, name, models)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, by := range lists {
		for _, l := range by {
			paths = append(paths, ManifestPath(name, DigestText(l)))
		}
	}
	live, err := st.ExistingItems(ctx, tx, repoID, paths)
	if err != nil {
		return nil, err
	}
	var out [][32]byte
	for _, d := range models {
		for _, l := range lists[d] {
			if _, ok := live[ManifestPath(name, DigestText(l))]; ok {
				out = append(out, d)
				break
			}
		}
	}
	return out, nil
}

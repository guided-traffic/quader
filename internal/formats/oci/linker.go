package oci

import (
	"context"
	"encoding/hex"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

var _ formats.ItemLinker = (*Format)(nil)

// How the files of an image name each other (formats.ItemLinker, architecture.md Q-ARCH-1533, Q-OCI-358): a tag names its manifest, an index
// its children, a manifest its config and layers. The revocation journal therefore names the tag of a push by tag and the manifest of a push
// by digest, one object per push whatever the number of layers, and a backup's replay finds the rest from the rows the trash keeps.

// JournalsStored implements formats.ItemLinker: the tags and the manifests of a write, never a blob, which nothing serves by itself, and
// not the manifest a pushed tag brought along.
func (*Format) JournalsStored(path string, lead bool) bool {
	_, kind, _, ok := splitLayout(path)
	return ok && lead && (kind == dirTags || kind == dirManifests)
}

// PointsAt implements formats.ItemLinker: a tag's file holds the bytes of the manifest it points at.
func (*Format) PointsAt(f formats.NamedFile) (formats.NamedFile, bool) {
	name, kind, _, ok := splitLayout(f.Path)
	if !ok || kind != dirTags {
		return formats.NamedFile{}, false
	}
	return formats.NamedFile{Path: ManifestPath(name, "sha256:"+f.SHA256), SHA256: f.SHA256}, true
}

// NamedBy implements formats.ItemLinker over the manifests' references. A subject is no part of it: a referrer is stored and served
// without its subject (R-OCI-016).
func (f *Format) NamedBy(ctx context.Context, tx formats.Tx, data any, repo formats.RepoRef, files []formats.NamedFile) ([]formats.NamedFile, error) {
	st, err := portOf(data)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(files))
	for _, x := range files {
		seen[x.Path] = true
	}
	var out []formats.NamedFile
	add := func(x formats.NamedFile) {
		if !seen[x.Path] {
			seen[x.Path] = true
			out = append(out, x)
		}
	}
	// out grows while it is read: what a file names is asked for what it names in turn.
	for i := 0; i < len(files)+len(out); i++ {
		x := formats.NamedFile{}
		if i < len(files) {
			x = files[i]
		} else {
			x = out[i-len(files)]
		}
		if to, ok := f.PointsAt(x); ok {
			add(to)
			continue
		}
		name, kind, tail, ok := splitLayout(x.Path)
		d, isDigest := digestFromText(tail)
		if !ok || kind != dirManifests || !isDigest {
			continue
		}
		refs, err := st.References(ctx, tx, repo.ID, name, d)
		if err != nil {
			return nil, err
		}
		for _, r := range refs {
			to := formats.NamedFile{Path: BlobPath(name, digestText(r.Target)), SHA256: hex.EncodeToString(r.Target[:])}
			if r.Kind == rows.KindManifest {
				to.Path = ManifestPath(name, digestText(r.Target))
			}
			add(to)
		}
	}
	return out, nil
}

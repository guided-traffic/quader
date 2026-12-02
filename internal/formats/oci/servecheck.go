package oci

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// ServeCheck runs before the core serves a stored item of a local repository on any route, /files/ and the cache view included
// (R-OCI-033, Q-OCI-33, Q-OCI-278). A manifest or a tag item is served only when the repository holds the row of its manifest and no
// tombstone withholds the digest: a manifest the journal replay withheld after a restore keeps its items and its bytes and is refused
// with the 404 of a missing manifest until an administrator reinstates it. A manifest without its row can only be a file that reached
// the repository around the format and fails closed. A blob of an image name that carries a tombstone is served only while a manifest
// of that name that is not withheld references it, and is otherwise the 404 of a missing blob: the withheld image's config and layers
// go with it, a blob a kept manifest shares stays.
//
// The item lookup of the download read these rows with the item when the route asked for them ([Format.ServeFactsKey]), so the check
// costs no statement of its own on the hottest route (R-ARCH-027); a blob of a name without a tombstone has no key and reads nothing.
// The check reads through the data port when the facts were not read for its key, and keeps no state of its own (R-ARCH-032).
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	p := formats.Path{Path: it.Path}
	key := f.ServeFactsKey(h, repo, p)
	switch {
	case key.Zero():
		return nil
	case key.Kind == formats.ServeOCILocalBlob:
		return blobServeCheck(ctx, h, repo, p, it.Facts, key)
	case it.Facts.For(key):
		if it.Facts.Tombstoned || !it.Facts.OCIManifest {
			return errManifestUnknown()
		}
		return nil
	}
	st, item, found, err := storedItem(ctx, h, repo, p)
	if err != nil {
		return err
	}
	if !found {
		return errManifestUnknown()
	}
	var digest [32]byte
	copy(digest[:], item.Digests.SHA256)
	if _, ok, err := st.Manifest(ctx, repo.ID, key.Package, digest); err != nil || !ok {
		if err != nil {
			return err
		}
		return errManifestUnknown()
	}
	if _, withheld, err := st.Tombstone(ctx, repo.ID, key.Package, digest); err != nil || withheld {
		if err != nil {
			return err
		}
		return errManifestUnknown()
	}
	return nil
}

// blobServeCheck decides a blob whose key the replica named: served when its image name carries no tombstone, or while a manifest of
// the name that is not withheld references it. The rows decide, so a replica whose set of names is stale or not read yet answers the
// same.
func blobServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, p formats.Path, facts formats.ServeFacts, key formats.ServeKey) error {
	if !facts.For(key) {
		st, item, found, err := storedItem(ctx, h, repo, p)
		if err != nil {
			return err
		}
		if !found {
			return errBlobUnknown()
		}
		// The read of the item is a lookup of its own, which read the facts when the host passed it the key.
		if facts = item.Ref.Facts; !facts.For(key) {
			var digest [32]byte
			copy(digest[:], item.Digests.SHA256)
			served, err := st.BlobServed(ctx, repo.ID, key.Package, digest)
			if err != nil {
				return err
			}
			facts = formats.ServeFacts{Key: key, OCIBlobServed: served}
		}
	}
	if !facts.OCIBlobServed {
		return errBlobUnknown()
	}
	return nil
}

// storedItem reads the item at the path, and the data port.
func storedItem(ctx context.Context, h formats.Host, repo formats.RepoRef, p formats.Path) (Store, formats.Item, bool, error) {
	st, ok := h.FormatData(ID).(Store)
	if !ok {
		return nil, formats.Item{}, false, errs.E(errs.Internal, errs.CodeInternal, "The OCI data port is not bound.")
	}
	item, found, err := h.Items().Stat(ctx, repo, p)
	return st, item, found, err
}

// ServeFactsKey implements [formats.ServeFactsKeyer]: the rows ServeCheck decides on for an item of a local repository, which the item
// lookup of the download reads with the item (R-ARCH-027). A manifest or a tag item always has its key. A blob has one only when its
// image name carries a tombstone, which the data port answers from the replica's memory (R-OCI-033, Q-OCI-278): every other blob read
// reads nothing more. A port that has not read its set of such names yet, or that is not bound, gives the key, so the lookup decides
// from the rows. The zero key is a path ServeCheck lets through, and a class it does not check: a remote repository's cache is not
// withheld by a journal (its rows go with the entry).
func (f *Format) ServeFactsKey(d formats.DataPorts, repo formats.RepoRef, p formats.Path) formats.ServeKey {
	if repo.Class != formats.Local {
		return formats.ServeKey{}
	}
	name, kind, _, ok := splitLayout(p.Path)
	if !ok || !ValidName(name) {
		return formats.ServeKey{}
	}
	switch kind {
	case dirManifests, dirTags:
		return formats.ServeKey{Kind: formats.ServeOCILocal, Package: name}
	case dirBlobs:
		if d != nil {
			if st, ok := d.FormatData(ID).(Store); ok {
				if withheld, known := st.NameWithheld(repo.ID, name); known && !withheld {
					return formats.ServeKey{}
				}
			}
		}
		return formats.ServeKey{Kind: formats.ServeOCILocalBlob, Package: name}
	}
	return formats.ServeKey{}
}

var _ formats.ServeFactsKeyer = (*Format)(nil)

func errManifestUnknown() error {
	return errs.E(errs.NotFound, errs.CodeOCIManifestUnknown, "No manifest with this reference is stored in the repository.")
}

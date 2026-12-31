package ollama

import (
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a manifest names, and what the push of one costs (R-OLL-009, Q-OLL-82): the cost follows the distinct models and blobs, however
// often a list names them, and what a list names together is bounded.

// The bounds of what a pushed list names together (Q-OLL-82).
const (
	// maxListModels bounds the different models of a list, which with the list itself are the manifests a copy takes (Q-OLL-61).
	maxListModels = maxClosureManifests - 1
	// maxListBlobs bounds the configs and layers of all of them, a file two models share counted for each: the rows a push writes, and a
	// copy with them.
	maxListBlobs = 100_000
	// maxListBytes bounds the length of their manifests.
	maxListBytes = 64 << 20
)

// What a push holds of each file it names until it ends, charged to the memory guard.
const (
	refBytes = 600 // a different file: its digest, its path in both checks and the row that answers it
	rowBytes = 200 // a row a model writes for it
)

// noSize is the size of a list's child that names none.
const noSize = -1

// reference is one digest a manifest names, with the size its descriptors declare or noSize.
type reference struct {
	digest string
	size   int64
}

// references are the digests a manifest names, each once, in the order of first appearance.
type references struct {
	list []reference
	at   map[[32]byte]int
}

// add notes a descriptor. A digest named before with another size is refused, since one reader would take the first and another the last.
func (r *references) add(digest string, sum [32]byte, size int64) error {
	i, seen := r.at[sum]
	switch {
	case !seen:
		if r.at == nil {
			r.at = map[[32]byte]int{}
		}
		r.at[sum] = len(r.list)
		r.list = append(r.list, reference{digest, size})
	case r.list[i].size == noSize:
		r.list[i].size = size
	case size != noSize && size != r.list[i].size:
		return invalidf("%s is named with two sizes, %d and %d bytes", digest, r.list[i].size, size)
	}
	return nil
}

// addBlobs notes the config and the layers of a model.
func (r *references) addBlobs(m *Manifest) error {
	for _, d := range m.Blobs() {
		if err := r.add(d.Digest, d.Sum, d.Size); err != nil {
			return err
		}
	}
	return nil
}

// namedBy are the files a manifest names itself: a model's config and layers, or a list's children.
func namedBy(m *Manifest) (references, error) {
	var r references
	for _, c := range m.Children {
		if err := r.add(c.Digest, c.Sum, noSize); err != nil {
			return r, err
		}
	}
	return r, r.addBlobs(m)
}

// contents are what a manifest brings with it, read before the commit (Q-OLL-8).
type contents struct {
	// children are the models of a list, each once, in the order the list first names them; nil for a model.
	children []*Manifest
	// refs are the files that must be stored under the name: a model's config and layers, or a list's children with theirs.
	refs []reference
	// release gives back what the children, their files and rows are charged to the memory guard.
	release func()
}

// listBounds are maxListBlobs and maxListBytes, which a test lowers.
type listBounds struct {
	blobs int
	bytes int64
}

// takes refuses a list whose models name n configs and layers together, past the bound.
func (b listBounds) takes(n int) error {
	if n <= b.blobs {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeOllamaManifestInvalid,
		"The models of the list name more than "+strconv.Itoa(b.blobs)+" configs and layers together.",
		errs.WithBound(errs.BoundModelLayers, int64(b.blobs), int64(n)))
}

var pushBounds = listBounds{blobs: maxListBlobs, bytes: maxListBytes}

// fileReader reads a small file of a repository; found is false for one that is not there or larger than a manifest.
type fileReader func(ctx context.Context, path string) (body []byte, found bool, err error)

// readContents reads, with read, each model of a list once, from the blob of the name it is stored as (Q-OLL-8): it must be a model, whose
// own blobs checkReferences then requires. A child that is not stored, or that is no model, is MANIFEST_BLOB_UNKNOWN naming it. The caller
// releases the contents when it is done with them.
func readContents(ctx context.Context, name string, m *Manifest, b listBounds, read fileReader) (_ *contents, err error) {
	refs, err := namedBy(m)
	if err != nil {
		return nil, err
	}
	held := workmem.NewMeter(ctx, 1) // exact: each charge is known before its work
	defer func() {
		if err != nil {
			held.Release()
		}
	}()
	if err := held.Add(int64(len(refs.list)) * (refBytes + rowBytes)); err != nil {
		return nil, err
	}
	c := &contents{refs: refs.list, release: held.Release}
	if !m.IsList() {
		return c, nil
	}
	named, blobs := refs.list, 0
	var total int64
	for _, x := range named {
		data, found, err := read(ctx, BlobPath(name, x.digest))
		if err != nil {
			return nil, err
		}
		if total += int64(len(data)); total > b.bytes {
			return nil, errs.E(errs.TooLarge, errs.CodeOllamaSizeInvalid, "The manifests of the models the list names are together larger than "+
				strconv.FormatInt(b.bytes>>20, 10)+" MiB.", errs.WithBound(errs.BoundModelManifestBytes, b.bytes, total))
		}
		var child *Manifest
		if found {
			if child, err = parseChild(ctx, held, data); err != nil {
				return nil, err
			}
		}
		if child == nil || child.Digest != x.digest {
			return nil, errs.E(errs.Invalid, errs.CodeOllamaManifestBlobUnknown,
				"The model list names the child "+x.digest+", which is no model stored under "+name+".")
		}
		own, err := namedBy(child)
		if err != nil {
			return nil, err
		}
		blobs += len(own.list)
		if err := b.takes(blobs); err != nil {
			return nil, err
		}
		before := len(refs.list)
		if err := refs.addBlobs(child); err != nil {
			return nil, err
		}
		if err := held.Add(int64(len(refs.list)-before)*refBytes + int64(len(own.list))*rowBytes); err != nil {
			return nil, err
		}
		c.children = append(c.children, child)
	}
	c.refs = refs.list
	return c, nil
}

// parseChild parses a list's child, nil for bytes that are no model; the error is the memory guard's refusal. A parsed child holds 1.4 to 1.8
// times its bytes (measured once, 10,000 layers), so twice the bytes stay charged to held.
func parseChild(ctx context.Context, held *workmem.Meter, data []byte) (*Manifest, error) {
	if err := held.Add(2 * int64(len(data))); err != nil {
		return nil, err
	}
	release, err := chargeParse(ctx, data)
	if err != nil {
		return nil, err
	}
	defer release()
	child, err := Parse(data, TypeModel)
	if err != nil {
		return nil, nil //nolint:nilerr // what is no model is the caller's MANIFEST_BLOB_UNKNOWN
	}
	return child, nil
}

// chargeParse charges the parse of a manifest to the request's memory guard, by the values it holds, as an OCI manifest's
// (workmem.JSONCost, architecture.md Q-ARCH-1080); release is called when the parse returns, since the tree it built is garbage then.
func chargeParse(ctx context.Context, data []byte) (release func(), err error) {
	return workmem.Charge(ctx, workmem.JSONCost(data))
}

// parseCharged parses a manifest under its charge.
func parseCharged(ctx context.Context, data []byte, mediaType string) (*Manifest, error) {
	release, err := chargeParse(ctx, data)
	if err != nil {
		return nil, err
	}
	defer release()
	return Parse(data, mediaType)
}

// checkReferences is R-OCI-013 step 4 with the types of R-OLL-004: every file of refs, each named once, must be stored under the name, at
// the size a descriptor declares. With a transaction the rows are held against a removal until it ends.
func checkReferences(ctx context.Context, st Store, tx formats.Tx, repoID int64, name string, refs []reference) error {
	paths := make([]string, len(refs))
	for i, x := range refs {
		paths[i] = BlobPath(name, x.digest)
	}
	stored, err := st.ExistingItems(ctx, tx, repoID, paths)
	if err != nil {
		return err
	}
	missing, first := 0, ""
	for i, p := range paths {
		if _, ok := stored[p]; !ok {
			if missing == 0 {
				first = refs[i].digest
			}
			missing++
		}
	}
	if missing > 0 {
		return errs.E(errs.Invalid, errs.CodeOllamaManifestBlobUnknown,
			"The manifest names "+strconv.Itoa(missing)+" blob that "+name+" does not hold; the first is "+first+".")
	}
	for i, x := range refs {
		if size := stored[paths[i]]; x.size != noSize && size != x.size {
			return errManifestInvalid("The manifest declares " + strconv.FormatInt(x.size, 10) + " bytes for " + x.digest +
				", which is stored with " + strconv.FormatInt(size, 10) + " bytes.")
		}
	}
	return nil
}

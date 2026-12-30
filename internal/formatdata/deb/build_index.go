package deb

import (
	"context"
	"encoding/hex"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/items"
)

// The index files of a suite on their way into the replica's spool (R-DEB-010, Q-DEB-53720): a build writes one Packages at a time, its
// paragraphs come a batch at a time, and the compressed files stay in the spool until the suite is published. The local build and the merge
// of a virtual repository (virtual_build.go) write them the same way.

// A batch of paragraphs takes rows up to both bounds, and one row whatever its size.
const (
	batchBytes = 4 << 20
	batchRows  = 2000
)

// entrySource reads the paragraphs of the files among items that are live now, by item id.
type entrySource func(ctx context.Context, items []int64) (map[int64]rows.IndexEntry, error)

// spooledFiles are the index files of a suite written so far: their entries in the Release's hash lists and their bodies by path.
type spooledFiles struct {
	listed, files []index.File
	bodies        map[string]*items.Spooled
}

// builtSuite is a rendered suite with the spooled bodies of its files.
type builtSuite struct {
	*index.Suite
	bodies map[string]*items.Spooled
}

// assemble writes the Release that lists the files.
func (f *spooledFiles) assemble(suite string, archs, comps []string, s index.Settings, date time.Time, validUntil *time.Time) (*builtSuite, error) {
	st, err := index.Assemble(suite, archs, comps, f.listed, f.files, s, date, validUntil)
	if err != nil {
		return nil, err
	}
	return &builtSuite{Suite: st, bodies: f.bodies}, nil
}

// packagesFile is one Packages being written: the stream writer and the spool files of its compressed variants, xz nil without that one.
type packagesFile struct {
	*index.PackagesWriter
	gz, xz *indexjob.SpoolFile
}

func newPackagesFile(ctx context.Context, spools *indexjob.Spools, withXZ bool) (*packagesFile, error) {
	f := &packagesFile{gz: spools.File(ctx)}
	var err error
	if withXZ {
		f.xz = spools.File(ctx)
		f.PackagesWriter, err = index.NewPackagesWriter(f.gz, f.xz)
	} else {
		f.PackagesWriter, err = index.NewPackagesWriter(f.gz, nil)
	}
	return f, err
}

// add ends a Packages and takes its compressed files, whose size and digests are the spool's. base is its path relative to dists/<suite>/.
func (f *spooledFiles) add(base string, p *packagesFile) error {
	listed, err := p.Close(base)
	if err != nil {
		return err
	}
	f.listed = append(f.listed, listed)
	if err := f.take(base+".gz", p.gz); err != nil || p.xz == nil {
		return err
	}
	return f.take(base+".xz", p.xz)
}

func (f *spooledFiles) take(path string, file *indexjob.SpoolFile) error {
	sp, err := file.Finish()
	if err != nil {
		return err
	}
	if f.bodies == nil {
		f.bodies = map[string]*items.Spooled{}
	}
	f.bodies[path] = sp
	f.files = append(f.files, index.File{Path: path, Size: sp.Size, SHA256: hex.EncodeToString(sp.SHA256[:]), MD5: hex.EncodeToString(sp.MD5[:])})
	return nil
}

// writeIndexes writes the indexes of a local suite, one per component and architecture and binary-all, from its keys, which it sorts.
func writeIndexes(ctx context.Context, spools *indexjob.Spools, keys []rows.IndexKey, archs, comps []string, withXZ bool, read entrySource) (*spooledFiles, error) {
	index.Sort(keys)
	out := &spooledFiles{}
	for _, comp := range comps {
		for _, arch := range append(slices.Clone(archs), index.All) {
			p, err := newPackagesFile(ctx, spools, withXZ)
			if err != nil {
				return nil, err
			}
			if err := writeParagraphs(ctx, p, keys, comp, arch, read); err != nil {
				return nil, err
			}
			if err := out.add(comp+"/binary-"+arch+"/Packages", p); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// writeParagraphs writes the paragraphs an index lists, read in batches outside every transaction. A file that is gone when its batch is
// read is left out: its removal raised the suite's change_seq, so the next build follows (R-DEB-010).
func writeParagraphs(ctx context.Context, w index.ParagraphSink, keys []rows.IndexKey, comp, arch string, read entrySource) error {
	var batch []int64
	var size int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		entries, err := read(ctx, batch)
		if err != nil {
			return err
		}
		for _, id := range batch {
			e, live := entries[id]
			if !live {
				continue
			}
			b, err := index.Paragraph(e)
			if err != nil {
				return err
			}
			if err := w.Paragraph(b); err != nil {
				return err
			}
		}
		batch, size = batch[:0], 0
		return nil
	}
	for k := range index.Listed(keys, comp, arch) {
		if len(batch) == batchRows || size+k.Bytes > batchBytes {
			if err := flush(); err != nil {
				return err
			}
		}
		batch, size = append(batch, k.ItemID), size+k.Bytes
	}
	return flush()
}

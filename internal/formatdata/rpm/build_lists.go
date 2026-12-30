package rpm

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The way of a root's primary, filelists and other from the packages' stored frames to the publication (R-RPM-012, Q-RPM-51830): a page
// of frames, a repodata.Writer per list, the replica's spool. No list is ever whole in memory.

// The most of a page of packages: the frames of its three lists together, and its rows. A package above pageBytes is a page of its own.
const (
	pageBytes = 8 << 20
	pageRows  = 2000
)

// spooledLists are a root's primary, filelists and other in the replica's spool, by their kind.
type spooledLists struct {
	data   build.Lists
	bodies [len(build.Lists{})]*items.Spooled
}

// generation is a rendered generation of a root with its lists.
type generation struct {
	build.Generation
	lists spooledLists
}

func assemble(lists spooledLists, attached []build.Attached, date time.Time) generation {
	return generation{Generation: build.Assemble(lists.data, attached, date), lists: lists}
}

// listFile is a list on its way into the spool.
type listFile struct {
	*repodata.Writer
	file *indexjob.SpoolFile
}

func newListFile(ctx context.Context, spools *indexjob.Spools, k repodata.Kind, count int) (listFile, error) {
	f := spools.File(ctx)
	w, err := repodata.NewWriter(f, k, count)
	return listFile{Writer: w, file: f}, err
}

// finish ends the list of kind k and takes its spooled body, which has to be the file the writer named.
func (l *spooledLists) finish(k repodata.Kind, f listFile) error {
	d, err := f.Close()
	if err != nil {
		return err
	}
	body, err := f.file.Finish()
	if err != nil {
		return err
	}
	if sum := hex.EncodeToString(body.SHA256[:]); sum != d.Checksum {
		return fmt.Errorf("rpm: the spool holds a %s with the SHA-256 %s, written with %s", k.Type(), sum, d.Checksum)
	}
	l.data[k], l.bodies[k] = d, body
	return nil
}

// framePages reads the packages of a root that follow a path, at most a page of them.
type framePages func(ctx context.Context, after string) ([]q.RpmRootFramesRow, error)

// writeLists writes the lists of a root of count packages, page by page, starting after the path after. It fails when the pages do not
// hold count packages, which the head of each list states.
func writeLists(ctx context.Context, spools *indexjob.Spools, count int, after string, next framePages) (spooledLists, error) {
	var out spooledLists
	var files [len(out.data)]listFile
	for k := range files {
		var err error
		if files[k], err = newListFile(ctx, spools, repodata.Kind(k), count); err != nil {
			return out, err
		}
	}
	for read := 0; read < count; {
		page, err := next(ctx, after)
		if err != nil {
			return out, err
		}
		if len(page) == 0 {
			break
		}
		for _, p := range page {
			frames := build.Frames{Primary: p.PrimaryXml, Filelists: p.FilelistsXml, Other: p.OtherXml}
			for k := range files {
				if err := files[k].Add(frames.Of(repodata.Kind(k))); err != nil {
					return out, err
				}
			}
		}
		read, after = read+len(page), page[len(page)-1].Path
	}
	for k := range files {
		if err := out.finish(repodata.Kind(k), files[k]); err != nil {
			return out, err
		}
	}
	return out, nil
}

// readLists writes the lists of a root of the snapshot qs reads in.
func readLists(ctx context.Context, qs *q.Queries, spools *indexjob.Spools, repoID int64, root string) (spooledLists, error) {
	count, err := qs.RpmRootPackages(ctx, q.RpmRootPackagesParams{RepoID: repoID, Root: root})
	if err != nil {
		return spooledLists{}, err
	}
	first, before := pathsOf(root)
	return writeLists(ctx, spools, int(count), first, func(ctx context.Context, after string) ([]q.RpmRootFramesRow, error) {
		return qs.RpmRootFrames(ctx, q.RpmRootFramesParams{
			RepoID: repoID, Root: root, After: after, Before: before, MaxRows: pageRows, MaxBytes: pageBytes,
		})
	})
}

// pathsOf are the bounds every path below a root lies between, both excluded, in the order of bytes the rows are read in: "0" follows
// "/", and "~" every byte a path starts with (Q-RPM-41).
func pathsOf(root string) (after, before string) {
	if root == "" {
		return "", "~"
	}
	return root + "/", root + "0"
}

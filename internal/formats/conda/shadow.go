package conda

import (
	"cmp"
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var (
	_ formats.NameServer  = remoteAdapter{}
	_ formats.NameIndexer = remoteAdapter{}
)

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member (R-CONDA-016, Q-CONDA-49): a channel
// has no document per package, so the check reads the versions the remote holds, also those its upstream no longer lists (R-REPO-029,
// Q-CONDA-46), and the indexes it stores, each subdir's shard index, or its classic index where it stores no shard index. A name none of
// them names is open while the remote stores no index of a subdir a first publish has to have read, whichever subdir the publish goes to
// (checkedSubdirs, Q-CONDA-8170), or the index the check reads of a subdir is lost: the check then has the remote fetch it (NameIndexes,
// Q-CONDA-36240). A further subdir is not asked (H-4110), and a stored index is not renewed. An index that cannot be read hides no other
// subdir's name; no other index of its subdir is read in its place, which may be older. Where the remote cannot fetch it, or it is not
// lost, its error is the answer. An offline remote serves what it stores, and a question without a path names no subdir; a
// path that is no package file's leaves the name open. A name is compared as written (R-CONDA-003). The view settings of the virtual repository name no scope:
// a conda client reads every subdir of its platform and noarch.
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return false, false, err
	}
	held, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1)
	if err != nil || len(held) > 0 {
		return len(held) > 0, err == nil, err
	}
	docs, err := st.RemoteIndexes(ctx, q.Remote.ID)
	if err != nil {
		return false, false, err
	}
	var failed []rows.StoredDocument
	var first error
	for _, d := range indexesToRead(docs) {
		found, err := documentNames(ctx, h.Readings(), st, d, q.Name)
		switch {
		case found:
			return true, true, nil
		case err != nil && ctx.Err() != nil:
			return false, false, err
		case err != nil:
			failed = append(failed, d)
			first = cmp.Or(first, err)
		}
	}
	if q.Offline || q.Path == "" {
		return false, first == nil, first
	}
	if first != nil {
		// A read that found an index's bytes lost has marked it: what is stored is asked once more.
		if docs, err = st.RemoteIndexes(ctx, q.Remote.ID); err != nil {
			return false, false, err
		}
		if !allLost(indexesToRead(docs), failed) {
			return false, false, first
		}
	}
	unread, ok := unreadSets(docs, q.Path)
	if !ok {
		return false, false, first
	}
	return false, len(unread) == 0, nil
}

// allLost reports whether each of the indexes that could not be read is marked lost and still one of docs, the indexes the check reads: one
// in whose place another stands by now says nothing of its subdir, which was not read.
func allLost(docs, failed []rows.StoredDocument) bool {
	return !slices.ContainsFunc(failed, func(f rows.StoredDocument) bool {
		return !slices.ContainsFunc(docs, func(d rows.StoredDocument) bool { return d.Lost && d.Path == f.Path && d.SHA256 == f.SHA256 })
	})
}

// NameIndexes implements [formats.NameIndexer]: the indexes of each subdir a first publish has to have read and of which the remote stores
// none, and of each whose stored index is lost, in the order a file's fetch reads them (fetchFor); none for an offline remote, a question without a path and a path that is no
// package file's.
func (remoteAdapter) NameIndexes(ctx context.Context, h formats.Host, q formats.NameQuery) ([][]formats.Path, error) {
	if q.Offline || q.Path == "" {
		return nil, nil
	}
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return nil, err
	}
	docs, err := st.RemoteIndexes(ctx, q.Remote.ID)
	if err != nil {
		return nil, err
	}
	sets, _ := unreadSets(docs, q.Path)
	return sets, nil
}

// checkedSubdirs are the subdirs a name's first publish is compared with: its own, then noarch and the platforms of the catalogue. Only the
// first publish of a name is compared, and a channel names no small list of its subdirs.
func checkedSubdirs(own string) []string {
	return append([]string{own}, slices.DeleteFunc(catalogueSubdirs(), func(sd string) bool { return sd == own })...)
}

// unreadSets are the indexes of each subdir of checkedSubdirs of which the stored indexes docs hold none, then of each subdir whose index
// the check reads (indexesToRead) is lost, whichever subdir that is, for a package file's path; ok is false for another path, which names
// no subdir.
func unreadSets(docs []rows.StoredDocument, path string) (sets [][]formats.Path, ok bool) {
	cp, ok := parsePath(path)
	if !ok || cp.kind != kindFile {
		return nil, false
	}
	for _, sd := range checkedSubdirs(cp.subdir) {
		set := indexesOf(sd)
		if !slices.ContainsFunc(docs, func(d rows.StoredDocument) bool { return slices.Contains(set, formats.Path{Path: d.Path}) }) {
			sets = append(sets, set)
		}
	}
	for _, d := range indexesToRead(docs) {
		if d.Lost {
			sd, _, _ := strings.Cut(d.Path, "/")
			sets = append(sets, indexesOf(sd))
		}
	}
	return sets, true
}

// indexesOf are the indexes of a subdir in the order a file's fetch reads them.
func indexesOf(subdir string) []formats.Path {
	return []formats.Path{{Path: subdir + "/" + FileShardIndex}, {Path: subdir + "/" + FileRepodataZst}, {Path: subdir + "/" + FileRepodata}}
}

// indexesToRead picks of a remote's stored indexes the one per subdir the check reads: the shard index, else the classic .zst, else the
// plain classic index.
func indexesToRead(docs []rows.StoredDocument) []rows.StoredDocument {
	rank := func(p string) int {
		switch {
		case strings.HasSuffix(p, "/"+FileShardIndex):
			return 0
		case strings.HasSuffix(p, "/"+FileRepodataZst):
			return 1
		}
		return 2
	}
	best := map[string]rows.StoredDocument{}
	var order []string
	for _, d := range docs {
		subdir, _, ok := strings.Cut(d.Path, "/")
		if !ok {
			continue
		}
		b, seen := best[subdir]
		if !seen {
			order = append(order, subdir)
		}
		if !seen || rank(d.Path) < rank(b.Path) {
			best[subdir] = d
		}
	}
	out := make([]rows.StoredDocument, 0, len(order))
	for _, s := range order {
		out = append(out, best[s])
	}
	return out
}

// documentNames reports whether a stored index lists name: a shard index by its names, read once per replica and kept for the remote's
// requests as well (keptIndex), whose waiters an error of opening or reading the stored bytes here does not answer (errs.Own); a classic
// index by a streaming scan of its file names, one whose record does not read among them, which stops at the first of the name.
func documentNames(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument, name string) (bool, error) {
	if subdir, ok := strings.CutSuffix(d.Path, "/"+FileShardIndex); ok {
		ix, err := keptIndex(ctx, c, subdir, d.SHA256, d.Size, func(ctx context.Context) ([]byte, error) {
			rc, err := st.OpenDocument(ctx, d)
			if err != nil {
				return nil, errs.Own(err)
			}
			defer rc.Close()
			b, err := readBounded(rc, MaxDocumentBytes, "shard index")
			return b, errs.Own(err)
		})
		if err != nil {
			return false, err
		}
		_, ok := ix.shards[name]
		return ok, nil
	}
	rc, err := st.OpenDocument(ctx, d)
	if err != nil {
		return false, err
	}
	defer rc.Close()
	r, done, err := classicReader(rc, strings.HasSuffix(d.Path, ".zst"))
	if err != nil {
		return false, invalidUpstream("classic index", err)
	}
	defer done()
	cr := repodata.NewReader(r, untrusted.DefaultLimits())
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		e, err := cr.NextAny()
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, invalidUpstream("classic index", err)
		}
		if fn, err := condapkg.ParseFileName(e.File); err == nil && fn.Name == name {
			return true, nil
		}
	}
}

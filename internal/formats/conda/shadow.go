package conda

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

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
// them names is open while the remote stores no index of the publish's own subdir: the check then has the remote fetch it (NameIndexes,
// Q-CONDA-36240). Another subdir the remote never read is not asked (H-4110). An offline remote serves what it stores, and a question
// without a path names no subdir. A name is compared as written (R-CONDA-003). The view settings of the virtual repository name no scope:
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
	for _, d := range indexesToRead(docs) {
		found, err := documentNames(ctx, h.Readings(), st, d, q.Name)
		if err != nil || found {
			return found, err == nil, err
		}
	}
	return false, q.Offline || len(unread(docs, q.Path)) == 0, nil
}

// NameIndexes implements [formats.NameIndexer]: the indexes of the subdir a package file is published to, in the order a file's fetch
// reads them (fetchFor), where the remote stores none of them; none for a path that is no package file's and for an offline remote.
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
	return unread(docs, q.Path), nil
}

// unread are the indexes of the subdir of a package file's path of which docs hold none; none for a path that is no package file's.
func unread(docs []rows.StoredDocument, path string) [][]formats.Path {
	cp, ok := parsePath(path)
	if !ok || cp.kind != kindFile {
		return nil
	}
	set := []formats.Path{
		{Path: cp.subdir + "/" + FileShardIndex}, {Path: cp.subdir + "/" + FileRepodataZst}, {Path: cp.subdir + "/" + FileRepodata},
	}
	if slices.ContainsFunc(docs, func(d rows.StoredDocument) bool { return slices.Contains(set, formats.Path{Path: d.Path}) }) {
		return nil
	}
	return [][]formats.Path{set}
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
// requests as well (keptIndex); a classic index by a streaming scan of its file names, one whose record does not read among them, which
// stops at the first of the name.
func documentNames(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument, name string) (bool, error) {
	if subdir, ok := strings.CutSuffix(d.Path, "/"+FileShardIndex); ok {
		ix, err := keptIndex(ctx, c, subdir, d.SHA256, d.Size, func(ctx context.Context) ([]byte, error) {
			rc, err := st.OpenDocument(ctx, d)
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return readBounded(rc, MaxDocumentBytes, "shard index")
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

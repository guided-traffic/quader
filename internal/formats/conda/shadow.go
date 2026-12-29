package conda

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var _ formats.NameServer = remoteAdapter{}

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member (R-CONDA-016, Q-CONDA-49): a channel
// has no document per package, so the check reads the indexes the remote stores, each subdir's shard index, or its classic index where
// it stores no shard index, and the versions the remote holds that its upstream no longer lists (R-REPO-029, Q-CONDA-46). It asks the
// upstream nothing, so the answer is always known: a remote that has read no index of the name's subdirs does not serve the name yet
// (H-4110). A name is compared as written (R-CONDA-003). The view settings of the virtual repository name no scope: a conda client reads
// every subdir of its platform and noarch.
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
		found, err := documentNames(ctx, st, d, q.Name)
		if err != nil || found {
			return found, err == nil, err
		}
	}
	return false, true, nil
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

// documentNames reports whether a stored index lists name: a shard index by its names, read within the bounds of a remote's read of it;
// a classic index by a streaming scan of its file names, one whose record does not read among them, which stops at the first of the name.
func documentNames(ctx context.Context, st Store, d rows.StoredDocument, name string) (bool, error) {
	rc, err := st.OpenDocument(ctx, d)
	if err != nil {
		return false, err
	}
	defer rc.Close()
	if strings.HasSuffix(d.Path, "/"+FileShardIndex) {
		ix, err := readStoredIndex(rc, d.Size)
		if err != nil {
			return false, err
		}
		_, ok := ix.Shards[name]
		return ok, nil
	}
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

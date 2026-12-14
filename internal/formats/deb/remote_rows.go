package deb

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// The rows a remote parsed from its indexes go with the last stored copy of the index (storage.md R-STOR-045, Q-STOR-787, Q-STOR-788).
// An index is stored as a metadata entry at its plain path, under any compression, as the by-hash file of the SHA-256 the parse read it
// by, or as the SHA-512 by-hash file a client fetched, whose stored bytes have that SHA-256 (Q-DEB-165); the cache cleanup removes the
// first through DropDocumentRows and the by-hash files through the item store (OnItemsRemoved). The
// release records stay, whose floor the anti-rollback rule needs, and the parse reads a release whose document is gone again before
// it reads an index (internal/formatdata/deb/remote_parse.go usableRelease). The suites and components recorded for a cached package
// file (R-DEB-025) and its row of deb_binaries (R-DEB-037) stay with the file.
//
//	index copies stored ──▶ deb_remote_indexes ──▶ deb_remote_entries, deb_remote_descriptions
//	the last copy removed ──▶ DropIndexes: the index's row, its entries and descriptions go (ON DELETE CASCADE)
//	a client's next update ──▶ the fill of an index copy enqueues the parse again (indexFilled, byHashFilled)

// DropDocumentRows implements [formats.DocumentRowsDropper]: the plain index copies the cache cleanup removes take the rows of their
// index when no other copy is stored. A release document, a patch and every other file recorded no row of its own.
func (a remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	var gone []rows.RemovedIndex
	for _, d := range e.Documents {
		if analyzeRemote(d.Path.Path).kind != rkIndex {
			continue
		}
		if base, _, ok := rows.IndexBase(d.Path.Path); ok {
			gone = append(gone, rows.RemovedIndex{Base: base})
		} else if base, _, ok := rows.TranslationBase(d.Path.Path); ok {
			gone = append(gone, rows.RemovedIndex{Base: base})
		}
	}
	return dropIndexes(ctx, tx, e.Repo.ID, e.Data, gone)
}

// dropRemovedByHash takes the rows of the indexes whose by-hash file a remote removed, when no other copy is stored: the SHA-256 copy the
// parse read the index by in an archive that serves by-hash (Q-REPO-272), and the SHA-512 copy APT fetches (Q-DEB-162), named by the
// SHA-256 of its stored bytes, which its fill verified against the digest of its path (Q-DEB-164, Q-DEB-165). The copies of an older
// release name another digest than the rows of the current one and drop nothing.
func dropRemovedByHash(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	var gone []rows.RemovedIndex
	for _, it := range e.Items {
		rp := analyzeRemote(it.Item.Path)
		if rp.kind != rkByHash {
			continue
		}
		var g rows.RemovedIndex
		switch rp.algo {
		case HashSHA256:
			if n, err := hex.Decode(g.SHA256[:], []byte(rp.digest)); err != nil || n != len(g.SHA256) {
				continue
			}
		case HashSHA512:
			if len(it.SHA256) != len(g.SHA256) {
				continue
			}
			copy(g.SHA256[:], it.SHA256)
		default:
			continue
		}
		// <folder>/by-hash/<algo>/<digest>, and by-hash/<algo>/<digest> at the root of a flat repository, whose folder is "".
		g.Folder = strings.TrimSuffix(strings.TrimSuffix(it.Item.Path, DirByHash+"/"+rp.algo+"/"+rp.digest), "/")
		gone = append(gone, g)
	}
	return dropIndexes(ctx, tx, e.Repo.ID, e.Data, gone)
}

func dropIndexes(ctx context.Context, tx formats.Tx, repoID int64, data any, gone []rows.RemovedIndex) error {
	if len(gone) == 0 {
		return nil
	}
	st, err := storeOf(data)
	if err != nil {
		return err
	}
	return st.DropIndexes(ctx, tx, repoID, gone)
}

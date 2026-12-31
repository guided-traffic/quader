package rpm

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Document reads an attached document of a root (R-RPM-011); found is false for a root that holds none of the name.
func (s *Store) Document(ctx context.Context, repoID int64, root, name string) (rows.Document, bool, error) {
	var out rows.Document
	var found bool
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmDocument(ctx, q.RpmDocumentParams{RepoID: repoID, Root: root, Name: name})
		if err != nil || len(rs) == 0 {
			return err
		}
		out = rows.Document{Body: rs[0].Body, UploadedAt: time.UnixMicro(rs[0].UploadedUs).UTC()}
		copy(out.SHA256[:], rs[0].Sha256)
		found = true
		return nil
	})
	return out, found, err
}

// PutDocument writes or replaces an attached document of a root in tx; created is false for a replacement. Its trigger marks the root
// changed and the build is enqueued at the commit.
func (s *Store) PutDocument(ctx context.Context, tx meta.Tx, repoID int64, root, name string, body []byte) (created bool, err error) {
	sum := sha256.Sum256(body)
	err = s.changing(ctx, tx, repoID, func(_ meta.Tx, qs *q.Queries) (err error) {
		created, err = qs.RpmPutDocument(ctx, q.RpmPutDocumentParams{RepoID: repoID, Root: root, Name: name, Body: body, Sha256: sum[:]})
		return err
	})
	return created, err
}

// DeleteDocument removes an attached document of a root in tx; found is false for a root that holds none of the name. Its trigger marks
// the root changed and the build is enqueued at the commit.
func (s *Store) DeleteDocument(ctx context.Context, tx meta.Tx, repoID int64, root, name string) (found bool, err error) {
	err = s.changing(ctx, tx, repoID, func(_ meta.Tx, qs *q.Queries) error {
		n, err := qs.RpmDeleteDocument(ctx, q.RpmDeleteDocumentParams{RepoID: repoID, Root: root, Name: name})
		found = n > 0
		return err
	})
	return found, err
}

// HoldDepth reads the folder depth the write of tx goes by and holds the write to it (Q-RPM-45): one that commits before a change of the
// depth is checked by it with every other row (DepthChanged), one that commits after it runs again and reads the new depth here.
func (s *Store) HoldDepth(ctx context.Context, tx meta.Tx, repoID int64) (int, error) {
	var depth int32
	err := s.runTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) (err error) {
		depth, err = s.heldDepth(ctx, tx, qs, repoID)
		return err
	})
	return int(depth), err
}

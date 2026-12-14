package items

import (
	"context"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Digests are the digests and the size of stored content (blob.Digests), as a linked commit takes them ([Store.CommitLinked]).
type Digests = blob.Digests

// Referrer is a live file that references a blob: the repository that holds it and its path.
type Referrer struct {
	RepoID int64
	Path   string
}

// Referrers reads what a deploy by checksum links to (storage.md R-STOR-008): the digests of the blob of sha256 while it is live and
// its content is ok, and at most limit live files that reference it. found is false when there is no such blob or no live file holds
// it; which of the files the caller may read is the caller's to decide.
func (s *Store) Referrers(ctx context.Context, sha256 [32]byte, limit int) (Digests, []Referrer, bool, error) {
	var (
		d   Digests
		out []Referrer
	)
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.ChecksumReferrers(ctx, q.ChecksumReferrersParams{Sha256: sha256[:], MaxRows: int32(max(min(limit, 1<<20), 1))}) //nolint:gosec // bounded above
		if err != nil || len(rows) == 0 {
			return err
		}
		d.SHA256, d.Size = sha256, rows[0].Size
		copy(d.SHA1[:], rows[0].Sha1)
		copy(d.MD5[:], rows[0].Md5)
		copy(d.SHA512[:], rows[0].Sha512)
		out = make([]Referrer, len(rows))
		for i, r := range rows {
			out[i] = Referrer{RepoID: r.RepoID, Path: r.Path}
		}
		return nil
	})
	return d, out, len(out) > 0, err
}

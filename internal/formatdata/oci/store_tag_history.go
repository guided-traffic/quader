package oci

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The earlier images of a tag (formats/oci.md R-OCI-058, Q-OCI-318; migration 00254): the storage hook records the manifest a moved
// or removed tag of a local repository named, in the commit's transaction, and the tag's version page reads them while the untagged
// retention keeps them. The key to oci_manifests removes a record with its manifest, so the retention alone bounds what is kept.

// RecordTagReplaced records that the tag named the manifest until now. A manifest the name holds no row of records nothing (a removal
// that took the manifest first), and a tag that named the digest before renews its record.
func (s *Store) RecordTagReplaced(ctx context.Context, tx meta.Tx, in rows.TagReplaced) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	_, err = qs.OCITagHistoryRecord(ctx, q.OCITagHistoryRecordParams{RepoID: in.RepoID, Name: in.Name, Tag: in.Tag, Digest: in.Digest[:], Actor: in.Actor})
	return err
}

// EarlierImages reads, for the tags with the given version ids, the manifests each named before and the repository still holds, newest
// first, at most limit each, with their number; of an index's platforms it names at most maxPlatforms. A remote's tag records none and is absent, as is a tag never moved. The day the
// retention removes an image at the earliest is counted with the repository's own retention, else the installation's.
func (s *Store) EarlierImages(ctx context.Context, versionIDs []int64, limit, maxPlatforms int) (map[int64]rows.EarlierImages, error) {
	out := map[int64]rows.EarlierImages{}
	if len(versionIDs) == 0 || limit <= 0 {
		return out, nil
	}
	var got []q.OCIEarlierImagesRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		got, err = qs.OCIEarlierImages(ctx, q.OCIEarlierImagesParams{VersionIds: versionIDs, PerVersion: rowLimit(limit), MaxPlatforms: rowLimit(maxPlatforms)})
		return err
	}); err != nil {
		return nil, err
	}
	var installation *time.Duration
	for _, r := range got {
		d, ok := digestOf(r.Digest)
		if !ok {
			continue
		}
		im := rows.EarlierImage{
			Digest: d, ReplacedAt: r.ReplacedAt.Time.UTC(), ReplacedBy: r.ReplacedBy, Platforms: r.PlatformNames, MorePlatforms: int(r.PlatformNamesMore),
			Size: rows.TagSize{
				ContentSize: r.ContentSize,
				Children:    r.Children, ChildrenStored: r.ChildrenStored, ChildrenSize: r.ChildrenSize,
				Platforms: r.Platforms, PlatformsStored: r.PlatformsStored, PlatformsSize: r.PlatformsSize,
			},
		}
		if !r.Tagged {
			window := time.Duration(r.RetentionDays) * 24 * time.Hour
			if r.RetentionDays <= 0 {
				if installation == nil {
					u, err := s.UntaggedRetention(ctx)
					if err != nil {
						return nil, err
					}
					w := u.Window()
					installation = &w
				}
				window = *installation
			}
			until := r.KeptFrom.Time.UTC().Add(window)
			im.KeptUntil = &until
		}
		e := out[r.VersionID]
		e.Images, e.Total = append(e.Images, im), int(r.Total)
		out[r.VersionID] = e
	}
	return out, nil
}

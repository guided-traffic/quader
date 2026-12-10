package store

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// OCIRepositoriesWithoutImages returns the repositories of images that hold manifests none of which is a container image or an index: they
// hold only other artifacts (charts, signatures), so nothing of theirs is scanned (R-VULN-021, Q-VULN-346). One statement however many.
func (a *API) OCIRepositoriesWithoutImages(ctx context.Context, repos []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(repos) == 0 {
		return out, nil
	}
	var rows []q.VulnOCIRepositoryImagesRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnOCIRepositoryImages(ctx, repos)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("repositories without images: %w", err)
	}
	for _, r := range rows {
		if r.Holds && !r.Images {
			out[r.RepoID] = true
		}
	}
	return out, nil
}

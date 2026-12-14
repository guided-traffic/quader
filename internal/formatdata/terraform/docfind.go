package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// DocFind implements the port: the ids of at most limit versions of the repositories whose documentation names a resource or a data
// source name (R-API-029, Q-TF-82), slugs the slugs name can end in.
func (s *Store) DocFind(ctx context.Context, repos []string, name string, slugs []string, limit int) ([]int64, error) {
	if len(repos) == 0 || len(slugs) == 0 || limit <= 0 {
		return nil, nil
	}
	var out []int64
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.TerraformDocFind(ctx, q.TerraformDocFindParams{
			Slugs: slugs, Repos: repos, Name: name, MaxRows: int32(min(limit, 1<<30)), //nolint:gosec // bounded
		})
		return err
	})
	return out, err
}

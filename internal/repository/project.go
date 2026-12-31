package repository

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The project side of the repository writes (R-AUTHZ-026, Q-REPO-212). A repository belongs to the
// project of its path from its creation; a move is the project service's.

// lockProject locks the project a create adds the repository to and returns its id. The project is
// held FOR SHARE: a concurrent delete of the project (FOR UPDATE, which counts the repositories under
// that lock) waits for this transaction, so the new repository is counted or the project is gone. A
// project that does not exist answers 404 like a missing repository.
func lockProject(ctx context.Context, qs *q.Queries, project string) (id, level string, err error) {
	rows, err := shareProject(ctx, qs, project)
	if err != nil {
		return "", "", err
	}
	if len(rows) == 0 {
		return "", "", errs.E(errs.NotFound, errs.CodeNotFound, "The project does not exist.")
	}
	return rows[0].ID, rows[0].Visibility, nil
}

// MaxProjectRepositories is how many active repositories a project holds (R-REPO-009, Q-REPO-121430): the number of its
// service accounts, bounded as they and its policies are.
const MaxProjectRepositories = 1000

// CheckProjectLimit is the 409 of a project that holds more than MaxProjectRepositories with the repository the caller just created in
// it or moved into it; the refusal rolls the write back. movedInto is the key of a move's target project, empty for a create. A
// create locks the project FOR SHARE alone, so creates at the same moment do not see each other and may pass the bound by their number.
func CheckProjectLimit(ctx context.Context, qs *q.Queries, projectID, movedInto string) error {
	n, err := qs.CountProjectRepositories(ctx, projectID)
	if err != nil || n <= MaxProjectRepositories {
		return err
	}
	project, helps := "The project", "Delete one first, or use another project."
	if movedInto != "" {
		project, helps = fmt.Sprintf("The project %q", movedInto), "Delete one there first."
	}
	return errs.E(errs.Conflict, errs.CodeRepositoryLimitReached,
		fmt.Sprintf("%s holds %d repositories; %d is the most. %s", project, n-1, MaxProjectRepositories, helps))
}

// projectKeys maps the id of every project to its key.
func projectKeys(ctx context.Context, qs *q.Queries) (map[string]string, error) {
	rows, err := qs.RepositoryProjectKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Key
	}
	return out, nil
}

// projectKeyOf resolves the project of a row to its key.
func projectKeyOf(ctx context.Context, qs *q.Queries, row q.Repository) (string, error) {
	keys, err := projectKeys(ctx, qs)
	if err != nil {
		return "", err
	}
	return keys[row.ProjectID.String()], nil
}

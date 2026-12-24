package v1

import (
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// noRepository is an ID no repository has: IDs are positive, and 0 is a statement's "no filter".
const noRepository int64 = -1

// repositoryIDFilter reads the filter `repository` of a list that every signed-in caller may ask and that narrows its rows to what the
// caller reads: 0 without a filter, the repository's ID, and noRepository for a name no repository has. The list then runs the same
// statements for a missing repository as for one the caller does not read, and answers both with the empty page (R-AUTHZ-016,
// Q-API-630). A text that is no name is refused.
func repositoryIDFilter(ctx context.Context, repos repository.Reader, name string) (int64, error) {
	if name == "" {
		return 0, nil
	}
	key, err := qname.ParseRepo(name)
	if err != nil {
		return 0, refusedParam(errs.InvalidValue("repository", errs.ReasonPattern, "must be a repository name <project>/<key>"))
	}
	if repos == nil {
		return 0, unavailable("The repository snapshot")
	}
	repo, err := repos.ByName(ctx, key)
	if errs.KindOf(err) == errs.NotFound {
		return noRepository, nil
	}
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(repo.ID, 10, 64)
	if err != nil {
		return 0, errs.Wrap(err, "api.repositoryIDFilter")
	}
	return id, nil
}

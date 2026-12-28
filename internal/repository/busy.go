package repository

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The locks a write of a repository waits for, each taken by a function that words a wait that runs out on a request
// (postgres.LockWait, Q-ARCH-41250, Q-ARCH-48850). The advisory locks word theirs in internal/cluster.

// repositoriesInUse words the wait for the repository locks of a first publish's step, which wait for the changes and the publishes of
// what is served together with its repository.
const repositoriesInUse = "The repository, or one served together with it, is being written to or changed"

// servedTogether words the wait for the repository locks of a virtual save or of a delete (lockVirtualSaves): the first publishes that
// hold them are into a repository below one of the virtual repositories the write changes.
func servedTogether(name qname.Repo) string {
	return "The repository " + name.String() + ", or one served together with it, is being written to"
}

// changing is the wait for the row of the repository name in a lock that only other changes of it stand in the way of.
func changing(name qname.Repo) postgres.LockWait {
	return postgres.RepositoryWait("The repository " + name.String() + " is being changed")
}

// lockRow locks the row of the repository name FOR UPDATE for its save or its delete; no row when it does not exist.
func lockRow(ctx context.Context, qs *q.Queries, name qname.Repo) ([]q.Repository, error) {
	return postgres.TakeRows(ctx, postgres.RepositoryWait("The repository "+name.String()+" is being written to"), func() ([]q.Repository, error) {
		return qs.LockRepositoryByName(ctx, q.LockRepositoryByNameParams{Project: name.Project, Key: name.Key})
	})
}

// lockReferencing locks the rows of the virtual repositories that list the repository id, called name, and returns them.
func lockReferencing(ctx context.Context, qs *q.Queries, id int64, name qname.Repo) ([]q.ListReferencingVirtualsRow, error) {
	return postgres.TakeRows(ctx, postgres.RepositoryWait("A virtual repository that lists "+name.String()+" is being written to"),
		func() ([]q.ListReferencingVirtualsRow, error) { return qs.ListReferencingVirtuals(ctx, id) })
}

// shareProject locks the row of the project key FOR SHARE; no row when it does not exist.
func shareProject(ctx context.Context, qs *q.Queries, key string) ([]q.RepositoryProjectShareRow, error) {
	return postgres.TakeRows(ctx, postgres.ProjectWait(key), func() ([]q.RepositoryProjectShareRow, error) {
		return qs.RepositoryProjectShare(ctx, key)
	})
}

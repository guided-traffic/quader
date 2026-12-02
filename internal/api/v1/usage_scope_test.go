package v1

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// listedRepos is a repository reader that lists a fixed set.
type listedRepos struct {
	repository.Reader
	all []repository.Repository
}

func (l listedRepos) List(context.Context) ([]repository.Repository, error) { return l.all, nil }

// R-LIM-029: an Owner reads its project's usage, the export included (GET /api/v1/projects/{projectKey}/usage/export), and nothing
// of another project's repositories. The scope of the project's list and export holds the IDs of the project's repositories only,
// compared by the whole key: a project whose key starts with the Owner's is another project. Unit, under a millisecond.
func TestR_LIM_029_AProjectsUsageIsScopedToItsOwnRepositories(t *testing.T) {
	repo := func(id, project, key string) repository.Repository {
		return repository.Repository{ID: id, Name: qname.Repo{Project: project, Key: key}}
	}
	l := LimitsServices{Repos: listedRepos{all: []repository.Repository{
		repo("1", "web", "npm-local"), repo("2", "web", "oci-local"), repo("3", "webshop", "npm-local"), repo("4", "shop", "web"),
	}}}
	s := &Server{}
	for _, c := range []struct {
		project, repo string
		want          []int64
	}{
		{"web", "", []int64{1, 2}},
		{"web", "oci-local", []int64{2}},
		{"webshop", "", []int64{3}},
		{"we", "", []int64{-1}},            // a project without repositories has no rows
		{"web", "missing", []int64{-1}},    // nor has a repository the project lacks
		{"shop", "npm-local", []int64{-1}}, // the key of another project's repository
	} {
		sc, err := s.projectScope(context.Background(), l, c.project, c.repo)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sc.Repos, c.want) {
			t.Errorf("project %q repository %q: the scope holds %v, want %v", c.project, c.repo, sc.Repos, c.want)
		}
	}
}

package v1

import (
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_ANS_063_TheNearestRepositoriesAreLookedInFirst: a fragment's collection is looked for in the documentation's own repository, then in
// the members of the virtual repositories the reader gets the version through, then in the project's others, then in every other Ansible
// repository. Unit, microseconds.
func TestR_ANS_063_TheNearestRepositoriesAreLookedInFirst(t *testing.T) {
	repo := func(id int, project, format string, class repository.Class) repository.Repository {
		return repository.Repository{ID: fmt.Sprint(id), Name: qname.Repo{Project: project, Key: fmt.Sprintf("r%d", id)}, Class: class, Format: format, Lifecycle: repository.Active}
	}
	own, sibling, member := repo(1, "it", "ansible", repository.Local), repo(2, "it", "ansible", repository.Local), repo(3, "ops", "ansible", repository.Remote)
	all := repository.Assemble(repo(6, "it", "ansible", repository.Virtual), []repository.Repository{own, member}, nil, 0)
	topo := view.NewTopology([]repository.Repository{repo(4, "ops", "ansible", repository.Local), repo(5, "it", "npm", repository.Local), member, sibling, own, all})
	if got := fmt.Sprint(fragmentTiers(topo, own, []qname.Repo{all.Name})); got != "[[1] [3] [2] [4]]" {
		t.Errorf("through the virtual repository: %s", got)
	}
	if got := fmt.Sprint(fragmentTiers(topo, own, nil)); got != "[[1] [] [2] [3 4]]" && got != "[[1] [] [2] [4 3]]" {
		t.Errorf("without a virtual repository: %s", got)
	}
}

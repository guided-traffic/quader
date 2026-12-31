package wellknown_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_REPO_009_TheDeclaredRepositoriesFitTheirProject: the project upstream has no exemption from the bound of a project
// (Q-REPO-121430), so what the product declares there stays far below it: at half of it the bound or the declarations are looked at again.
func TestR_REPO_009_TheDeclaredRepositoriesFitTheirProject(t *testing.T) {
	n := len(wellknown.Declared(nil))
	if n == 0 || n > repository.MaxProjectRepositories/2 {
		t.Errorf("the product declares %d repositories in one project, which holds %d", n, repository.MaxProjectRepositories)
	}
}

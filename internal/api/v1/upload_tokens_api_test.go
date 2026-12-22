package v1

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_ANS_061_TheScreensUploadLandsInALocalRepositoryOrAVirtualOnesDeploymentTarget: the upload from the screen into a virtual
// repository lands in its deployment target, and the upload token names the virtual repository and the target, so that the publish
// through the virtual repository's route is the client's (R-ANS-061, Q-ANS-140); a local repository's token names it alone. A virtual
// repository without a deployment target, a remote repository and a format that its client alone publishes get no token. What the
// publish then does through the virtual repository (the shadowing refusal of R-REPO-048 included) is the client's and is tested with
// the client's token (TestR_ANS_024 of test/integration/ansiblevirtual); the token's issue to a session is
// TestR_ANS_061_TheScreensPublishRunsOnTheRolesTheChartRuns. Unit, microseconds.
func TestR_ANS_061_TheScreensUploadLandsInALocalRepositoryOrAVirtualOnesDeploymentTarget(t *testing.T) {
	repo := func(id, key, format string, class repository.Class) repository.Repository {
		return repository.Repository{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: format, Lifecycle: repository.Active}
	}
	local := repo("11", "ans-team", "ansible", repository.Local)
	remote := repo("13", "ans-up", "ansible", repository.Remote)
	byKey := map[string]repository.Repository{
		"ans-team": local, "ans-up": remote,
		"ans-all":  repository.Assemble(repo("12", "ans-all", "ansible", repository.Virtual), []repository.Repository{local, remote}, &local, 0),
		"ans-read": repository.Assemble(repo("14", "ans-read", "ansible", repository.Virtual), []repository.Repository{remote}, nil, 0),
		"files":    repo("15", "files", "generic", repository.Local),
	}
	s := &Server{}
	s.o.Repositories.Reader = fakeReader{byKey}
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	at := func(key string) qname.Repo { return qname.Repo{Project: "it", Key: key} }

	for _, c := range []struct {
		name, key string
		scope     []string
	}{
		{"a virtual repository's upload lands in its deployment target, and its token names both", "ans-all", []string{"it/ans-all", "it/ans-team"}},
		{"a local repository's upload lands in it, and its token names it alone", "ans-team", []string{"it/ans-team"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			holder, f, err := s.screenPublishTarget(r, at(c.key))
			if err != nil || holder.Name != local.Name || f == nil || f.Descriptor().ID != "ansible" {
				t.Fatalf("holder %s, format %v, %v; want it/ans-team of ansible", holder.Name, f, err)
			}
			if got := uploadScopeRepositories(at(c.key), holder); !slices.Equal(got, c.scope) {
				t.Errorf("the token's repositories %v, want %v", got, c.scope)
			}
		})
	}
	for key, code := range map[string]string{"ans-read": errs.CodeNoDeployTarget, "ans-up": errs.CodeNotApplicable, "files": errs.CodeNotApplicable} {
		t.Run("no token for "+key, func(t *testing.T) {
			_, _, err := s.screenPublishTarget(r, at(key))
			want := 422
			if code == errs.CodeNoDeployTarget {
				want = 405
			}
			if e, ok := errs.As(err); !ok || e.Status() != want || e.Code != code {
				t.Errorf("%v, want %d %s", err, want, code)
			}
		})
	}
}

package rawfiles

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// targetRepos holds generic-local and files-all, a virtual repository whose deploy target it is.
type targetRepos struct{ repos }

func (targetRepos) ByName(ctx context.Context, name qname.Repo) (repository.Repository, error) {
	local, err := repos{}.ByName(ctx, qr("generic-local"))
	if err != nil || name != qr("files-all") {
		return repos{}.ByName(ctx, name)
	}
	v := repository.Repository{ID: "9", Name: name, Class: repository.Virtual, Format: "generic"}
	return repository.Assemble(v, []repository.Repository{local}, &local, 0), nil
}

// TestR_REPO_021_ADeployThroughAVirtualRepositoryAnswersWithTheTargetsAddress: a PUT through /files/ to a virtual repository answers
// as its deploy target's write (R-REPO-021, R-STOR-007, Q-REPO-544): Location names the file in the target, and so does the answer of a
// checksum file's upload (R-STOR-010).
func TestR_REPO_021_ADeployThroughAVirtualRepositoryAnswersWithTheTargetsAddress(t *testing.T) {
	svc, err := files.New(files.Options{Items: &store{}, Repos: targetRepos{}})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Service: svc, Decider: &decider{}})
	for _, c := range []struct{ name, path, body string }{
		{"a file", "up/x.bin", "x"},
		{"a checksum file", "up/x.bin.sha256", strings.Repeat("ab", 32)},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/files/it/files-all/"+c.path, strings.NewReader(c.body)))
			if rec.Code != http.StatusCreated || !strings.HasSuffix(rec.Header().Get("Location"), "/files/it/generic-local/"+c.path) {
				t.Fatalf("%d, Location %q: %s", rec.Code, rec.Header().Get("Location"), rec.Body)
			}
			var item struct{ Repository string }
			if c.path == "up/x.bin" && (json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Repository != "it/generic-local") {
				t.Fatalf("the answer names no item of the target: %s", rec.Body)
			}
		})
	}
}

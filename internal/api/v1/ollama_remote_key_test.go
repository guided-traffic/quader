package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

type fakeOllamaKeys struct{ asked []int64 }

func (f *fakeOllamaKeys) RemoteKey(_ context.Context, repoID int64) (rows.RemoteKey, error) {
	f.asked = append(f.asked, repoID)
	return rows.RemoteKey{PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5", Fingerprint: "SHA256:x", CreatedAt: time.Unix(0, 0).UTC()}, nil
}

type fakeOllamaRepos struct{ repository.Reader }

func (fakeOllamaRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	switch name.Key {
	case "ollama-remote":
		return repository.Repository{ID: "8", Name: name, Class: repository.Remote, Format: "ollama"}, nil
	case "ollama-local":
		return repository.Repository{ID: "9", Name: name, Class: repository.Local, Format: "ollama"}, nil
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
}

// TestR_OLL_011_TheAPIAnswersTheRemotesPublicKey: the read answers the public half of an Ollama remote's key and nothing else; a
// repository that is no Ollama remote answers 422 not_applicable without asking the data port. Microseconds.
func TestR_OLL_011_TheAPIAnswersTheRemotesPublicKey(t *testing.T) {
	store := &fakeOllamaKeys{}
	o := Options{OllamaRemoteKeys: store}
	o.Repositories.Reader = fakeOllamaRepos{}
	s := New(o)
	get := func(key string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.GetOllamaRemoteKey(w, httptest.NewRequest(http.MethodGet, "/x", nil), "team", key)
		return w
	}
	w := get("ollama-remote")
	var body map[string]any
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(body) != 3 || body["publicKey"] != "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5" || body["fingerprint"] != "SHA256:x" || body["createdAt"] == nil {
		t.Errorf("answer %v, want the public key, its fingerprint and its time alone", body)
	}
	if len(store.asked) != 1 || store.asked[0] != 8 {
		t.Errorf("asked %v, want the remote's id", store.asked)
	}
	if w := get("ollama-local"); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "not_applicable") {
		t.Errorf("a local repository: %d %s", w.Code, w.Body)
	}
	if len(store.asked) != 1 {
		t.Errorf("the data port was asked for a local repository")
	}
}

package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// The own key of an Ollama remote (formats/ollama.md R-OLL-011, Q-OLL-10). The permission is declared in api/openapi.yaml and enforced
// before the handler runs: `read`. The data port answers the public half; the private half never leaves it.

// OllamaRemoteKeyStore is the part of the Ollama data port the key's read uses.
type OllamaRemoteKeyStore interface {
	RemoteKey(ctx context.Context, repoID int64) (rows.RemoteKey, error)
}

// GetOllamaRemoteKey implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/ollama/remote-key. A repository that is not an
// Ollama remote answers 422 not_applicable.
func (s *Server) GetOllamaRemoteKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	const op = "api.getOllamaRemoteKey"
	store := s.o.OllamaRemoteKeys
	if store == nil || s.o.Repositories.Reader == nil {
		httpserver.Problem(w, r, unavailable("The key of an Ollama remote"))
		return
	}
	name := qname.Repo{Project: projectKey, Key: repoKey}
	v, err := s.o.Repositories.Reader.ByName(r.Context(), name)
	if err == nil && (v.Format != "ollama" || string(v.Class) != "remote") {
		err = errs.E(errs.Unprocessable, errs.CodeNotApplicable, "Only an Ollama remote repository has a key of its own; "+
			name.String()+" is a "+string(v.Class)+" "+v.Format+" repository.")
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, op))
		return
	}
	k, err := store.RemoteKey(r.Context(), v.NumericID())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, op))
		return
	}
	writeJSON(w, r, http.StatusOK, gen.OllamaRemoteKey{PublicKey: k.PublicKey, Fingerprint: k.Fingerprint, CreatedAt: k.CreatedAt})
}

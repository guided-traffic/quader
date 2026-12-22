package v1

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// UpstreamSignatureService reads what the remote repositories of one format stored of their upstream's signatures (api-and-ui.md
// Q-UI-2379): the roots whose stored signature a key could check while the repository holds no upstream keys. The composition root
// offers one per such format (Options.UpstreamSignatures). It reads what the remote stored and asks no upstream.
type UpstreamSignatureService interface {
	// Setting is the JSON pointer of the format's upstream keys in a repository document.
	Setting() string
	// Unchecked lists the roots of the repository, whose document is config, that sign while no key checks them.
	Unchecked(ctx context.Context, repoID int64, config json.RawMessage) ([]string, error)
}

// GetUpstreamSignatures implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-signatures (Q-UI-2379): the notice
// of a remote's settings page that its upstream signs while it holds no keys.
func (s *Server) GetUpstreamSignatures(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	body, err := s.upstreamSignatures(r.Context(), projectKey, repoKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, body)
}

func (s *Server) upstreamSignatures(ctx context.Context, projectKey, repoKey string) (gen.UpstreamSignatures, error) {
	if s.o.Packages.Reader == nil || s.o.UpstreamSignatures == nil {
		return gen.UpstreamSignatures{}, unavailable("The upstream signatures")
	}
	repo, err := s.o.Packages.Reader.ByName(ctx, qname.Repo{Project: projectKey, Key: repoKey})
	if err != nil {
		return gen.UpstreamSignatures{}, err
	}
	svc := s.o.UpstreamSignatures[repo.Format]
	if svc == nil || repo.Class != repository.Remote {
		return gen.UpstreamSignatures{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"The upstream signatures are read from a remote repository of a format whose remotes store them.")
	}
	repoID, err := parseRepositoryID(repo.ID)
	if err != nil {
		return gen.UpstreamSignatures{}, err
	}
	roots, err := svc.Unchecked(ctx, repoID, json.RawMessage(repo.Config))
	if err != nil {
		return gen.UpstreamSignatures{}, err
	}
	if roots == nil {
		roots = []string{}
	}
	return gen.UpstreamSignatures{Setting: svc.Setting(), UncheckedRoots: roots}, nil
}

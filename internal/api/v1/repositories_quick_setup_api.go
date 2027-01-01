package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// Quick setup of a repository set (R-REPO-015, Q-REPO-579): a local, a remote and a virtual repository of one format in one request.
// The domain service (internal/repository/quicksetup.go) runs each part as the single create in a savepoint of the request's
// transaction; this file reads the parts as batch-create reads its documents and renders the set. The operation declares the
// create's permission on the path's project, so each part passes the authorization of a create.

// quickSetupBody is the body of quick-setup, read strictly; each part is read like a document of batch-create.
type quickSetupBody struct {
	Format  string          `json:"format"`
	Local   json.RawMessage `json:"local"`
	Remote  json.RawMessage `json:"remote"`
	Virtual json.RawMessage `json:"virtual"`
}

// quickSetupSet is the answer of quick-setup.
type quickSetupSet struct {
	Local   repositoryRep `json:"local"`
	Remote  repositoryRep `json:"remote"`
	Virtual repositoryRep `json:"virtual"`
}

// QuickSetupRepositories implements POST /api/v1/projects/{projectKey}/repositories/quick-setup (R-REPO-015).
func (s *Server) QuickSetupRepositories(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.QuickSetupRepositoriesParams) {
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The repository service")
	}
	var in quickSetupBody
	var raw []byte
	if err == nil {
		raw, err = ReadBody(w, r, MediaJSON, int64(s.o.API.Config.MaxConfigurationBodyBytes))
	}
	if err == nil {
		err = StrictUnmarshal(raw, &in)
	}
	var cfg bool
	if err == nil {
		cfg, err = s.readsConfig(r.Context(), projectKey)
	}
	var caller repository.Caller
	if err == nil {
		caller, err = s.writeCaller(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	set := repository.QuickSetup{
		Format:  in.Format,
		Local:   setPart(in.Local, projectKey),
		Remote:  setPart(in.Remote, projectKey),
		Virtual: setPart(in.Virtual, projectKey),
	}
	err = svc.WithShadowing(r.Context(), caller, func(caller repository.Caller) error {
		return s.idem.Do(w, r, raw, IdempotentOp{Hold: repository.HoldQuickSetup(in.Format), Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			st, err := svc.QuickSetupTx(ctx, tx, caller, projectKey, set)
			if err != nil {
				return Outcome{}, err
			}
			var out quickSetupSet
			bases := s.uncommittedBases(ctx)
			for _, p := range []struct {
				dst *repositoryRep
				st  repository.Stored
			}{{&out.Local, st.Local}, {&out.Remote, st.Remote}, {&out.Virtual, st.Virtual}} {
				*p.dst = toRep(bases, s.listedBastions(p.st), "", cfg, true) // a new repository has no picture
				p.dst.TermsConfirmation = termsConfirmation(p.st, cfg, internalCaller(ctx))
				// The creates have not committed: the markers are read in their transaction (R-TFP-013).
				if p.dst.ManagedBy, err = markerInTx(ctx, tx, managed.Repository(p.st.Repository.ID)); err != nil {
					return Outcome{}, err
				}
			}
			return Outcome{Status: http.StatusCreated, Body: out}, nil
		}})
	})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// setPart reads one part of quick-setup as batchDocument reads a document of batch-create; an absent or null part is the empty
// document.
func setPart(raw json.RawMessage, project string) repository.BatchCreate {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return repository.BatchCreate{}
	}
	body, err := batchDocument(raw, project)
	return repository.BatchCreate{Body: body, Err: err}
}

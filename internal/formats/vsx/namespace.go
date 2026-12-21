package vsx

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
)

const pathNamespaceCreate = "api/-/namespace/create"

// handleNamespaceCreate is POST api/-/namespace/create with {"name"}, as `ovsx create-namespace` sends it (Q-VSX-27): Quader keeps no
// namespaces, so nothing is created, and the 201 to a caller who may deploy lets a script written for Open VSX run on. Who may publish
// under a namespace is a claim of <ns>.* in the repository's details (R-REPO-023).
func (f *Format) handleNamespaceCreate(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: pathNamespaceCreate, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := readJSONBody(rq.Body, &in); err != nil {
		return errs.E(errs.Invalid, errs.CodeInvalid, `The body names the namespace: {"name": "<namespace>"}.`, errs.WithCause(err))
	}
	if err := names.ValidNamespace(in.Name); err != nil {
		return err
	}
	return writeResult(w, http.StatusCreated, successBody{
		Success: rq.Repo.Name.String() + " keeps no namespaces; " + in.Name + " needs none.",
	})
}

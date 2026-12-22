package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// maxSignatureBody bounds the body of a posted signature: the armored signature of at most 64 KiB and its JSON.
const maxSignatureBody = 80 << 10

type ansibleSignature struct {
	Fingerprint string `json:"fingerprint"`
	Signature   string `json:"signature"`
}

// AddAnsibleVersionSignature implements POST
// /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures (signatures.md
// R-SIG-031): a detached signature of the version's MANIFEST.json, checked as far as no key is needed and stored for signatures[] of
// the version document and for the signature store's check. Through a virtual repository it is stored in the deployment target,
// decided there as a publish through the virtual repository is (signatureTarget).
func (s *Server) AddAnsibleVersionSignature(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, collection, ver string) {
	if !version.Valid(ver) {
		httpserver.Problem(w, r, refusedParam(errs.InvalidValue("version", errs.ReasonVersion, "is not a semantic version")))
		return
	}
	store, repo, err := s.signatureTarget(r, qname.Repo{Project: projectKey, Key: repoKey}, collection, ver)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.addAnsibleVersionSignature"))
		return
	}
	var in gen.AnsibleSignatureInput
	err = DecodeJSON(w, r, &in, maxSignatureBody)
	if err == nil && in.Signature == "" {
		err = errs.E(errs.Invalid, errs.CodeValidation, `The body is {"signature": "<armored OpenPGP signature of MANIFEST.json>"}.`,
			errs.WithFields(errs.Required("/signature", "the armored OpenPGP signature of MANIFEST.json")))
	}
	var got rows.PostedSignature
	if err == nil {
		got, err = store.AddSignature(r.Context(), rows.SignatureInput{
			RepoID: repo.NumericID(), Name: collection, Version: ver, Signature: in.Signature, Audit: ansibleAudit(r, repo),
		})
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.addAnsibleVersionSignature"))
		return
	}
	writeJSON(w, r, http.StatusCreated, ansibleSignature{Fingerprint: got.Fingerprint, Signature: got.Signature})
}

// signatureTarget is the local repository a posted signature is stored in, with the store: the addressed repository when it is a local
// Ansible Galaxy repository (the dispatcher decided deploy on the collection there), the deployment target of a virtual one. A virtual
// repository's target is decided by the format as a publish of the version through it is (ansible.SignatureTarget: deploy on the
// archive in the target, its include and exclude patterns, 405 no_deploy_target without a local target) on the request's index, which
// learns the target first. Any other repository is 422 not_applicable.
func (s *Server) signatureTarget(r *http.Request, key qname.Repo, collection, ver string) (AnsibleStore, repository.Repository, error) {
	store := s.o.Ansible
	if store == nil || s.o.Repositories.Reader == nil {
		return nil, repository.Repository{}, unavailable("The Ansible Galaxy repository operations")
	}
	ctx := r.Context()
	v, err := s.o.Repositories.Reader.ByName(ctx, key)
	if err != nil {
		return nil, repository.Repository{}, err
	}
	if v.Format == "ansible" && v.Class == repository.Local {
		return store, v, nil
	}
	if v.Format != "ansible" || v.Class != repository.Virtual {
		return nil, repository.Repository{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"The operation applies to a local Ansible Galaxy repository or a virtual one with a deployment target; "+key.String()+" is a "+
				string(v.Class)+" "+v.Format+" repository.")
	}
	var host formats.Host
	if s.o.AnsibleHost != nil {
		host = s.o.AnsibleHost()
	}
	if host == nil {
		return nil, repository.Repository{}, unavailable("A signature through a virtual repository")
	}
	ctx, acc, err := requestHolder(ctx, s.o.Authz.Engine, key)
	if err != nil {
		return nil, repository.Repository{}, err
	}
	if acc == nil {
		return nil, repository.Repository{}, errNoDecisionPoint()
	}
	if t, ok := v.DeployTarget(); ok {
		if err := acc.Know(ctx, t.Name); err != nil {
			return nil, repository.Repository{}, err
		}
	}
	rq := &formats.Request{
		Request: r.WithContext(ctx), Repo: &v,
		Route:   &formats.Route{Name: "api.ansible.signature", Method: r.Method, Action: authz.Deploy, Kind: formats.Admin},
		Subject: acc.Subject, Index: acc.Index(), Endpoint: formats.EndpointFacts{Name: acc.Subject.Endpoint},
		Host: host, Log: httpserver.Logger(ctx),
	}
	defer host.Begin(rq)()
	trq, err := ansible.SignatureTarget(rq.Context(), rq, collection, ver)
	if err != nil {
		return nil, repository.Repository{}, err
	}
	return store, *trq.Repo, nil
}

// RemoveAnsibleVersionSignature implements DELETE
// /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures/{fingerprint}
// (R-SIG-031).
func (s *Server) RemoveAnsibleVersionSignature(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, collection, ver, fingerprint string) {
	store, repo, ok := s.ansibleTarget(w, r, projectKey, repoKey, false)
	if !ok {
		return
	}
	if !version.Valid(ver) {
		httpserver.Problem(w, r, refusedParam(errs.InvalidValue("version", errs.ReasonVersion, "is not a semantic version")))
		return
	}
	found, err := store.RemoveSignature(r.Context(), repo.NumericID(), collection, ver, fingerprint, ansibleAudit(r, repo))
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The version "+version.Number(ver)+" of "+collection+" holds no signature of the key "+fingerprint+".")
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.removeAnsibleVersionSignature"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

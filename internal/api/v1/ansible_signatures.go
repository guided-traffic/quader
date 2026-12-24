package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// maxSignatureBody bounds the body of a posted signature: the armored signature of at most 64 KiB and its JSON.
const maxSignatureBody = 80 << 10

type ansibleSignature struct {
	Fingerprint string `json:"fingerprint"`
	Signature   string `json:"signature"`
}

// signatureChange is where a change of a version's signatures is made: the local repository that stores them, the collection's normalized
// name and the ownership rule of the collection, which the store asks in the transaction of the change (R-SIG-031, R-AUTHZ-018).
type signatureChange struct {
	store AnsibleStore
	repo  repository.Repository
	name  string
	own   func(ctx context.Context, tx meta.Tx) error
}

// signatureOwnership is the ownership rule of a change of a version's signatures (Q-SIG-610): an owner of the collection or a holder of
// manage passes, and nothing is claimed. c names the repository the signatures are stored in.
func signatureOwnership(owners *authz.Ownership, acc *edge.Access, c authz.Coordinate) func(context.Context, meta.Tx) error {
	return func(ctx context.Context, tx meta.Tx) error {
		_, err := owners.EnforceTx(ctx, tx, acc.Index(), acc.Subject, c, authz.OwnershipWrite{})
		return err
	}
}

// versionArchive is the coordinate of a version's archive in a repository, on which a change of the version's signatures is decided.
func versionArchive(repo qname.Repo, collection, ver string, action authz.Action) (authz.Coordinate, error) {
	name, archive, err := ansible.VersionArchive(collection, ver)
	return authz.Coordinate{Repository: repo, Package: name, Version: ver, Path: archive, Kind: authz.KindWrite, Actions: []authz.Action{action}}, err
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
	to, err := s.signatureTarget(r, qname.Repo{Project: projectKey, Key: repoKey}, collection, ver)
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
		got, err = to.store.AddSignature(r.Context(), rows.SignatureInput{
			RepoID: to.repo.NumericID(), Name: to.name, Version: ver, Signature: in.Signature, Audit: ansibleAudit(r, to.repo),
		}, to.own)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.addAnsibleVersionSignature"))
		return
	}
	writeJSON(w, r, http.StatusCreated, ansibleSignature{Fingerprint: got.Fingerprint, Signature: got.Signature})
}

// signatureTarget is where a posted signature is stored: the addressed repository when it is a local Ansible Galaxy repository, where
// deploy is decided on the version's archive as a publish is, the deployment target of a virtual one. A virtual
// repository's target is decided by the format as a publish of the version through it is (ansible.SignatureTarget: deploy on the
// archive in the target, its include and exclude patterns, 405 no_deploy_target without a local target) on the request's index, which
// learns the target first. Any other repository is 422 not_applicable.
func (s *Server) signatureTarget(r *http.Request, key qname.Repo, collection, ver string) (signatureChange, error) {
	to := signatureChange{store: s.o.Ansible}
	if to.store == nil || s.o.Repositories.Reader == nil {
		return to, unavailable("The Ansible Galaxy repository operations")
	}
	v, err := s.o.Repositories.Reader.ByName(r.Context(), key)
	if err != nil {
		return to, err
	}
	if v.Format != "ansible" || v.Class != repository.Local && v.Class != repository.Virtual {
		return to, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"The operation applies to a local Ansible Galaxy repository or a virtual one with a deployment target; "+key.String()+" is a "+
				string(v.Class)+" "+v.Format+" repository.")
	}
	ctx, owners, acc, err := s.ownership(r.Context(), key)
	if err != nil {
		return to, err
	}
	c, err := versionArchive(key, collection, ver, authz.Deploy)
	if err != nil {
		return to, err
	}
	to.repo, to.name = v, c.Package
	if v.Class == repository.Virtual {
		if to.repo, err = s.virtualSignatureTarget(ctx, r, acc, v, collection, ver); err != nil {
			return to, err
		}
		c.Repository = to.repo.Name
	} else if err := acc.Decide(ctx, c).Err(); err != nil {
		return to, err
	}
	to.own = signatureOwnership(owners, acc, c)
	return to, nil
}

// virtualSignatureTarget is the deployment target of a virtual repository, decided by the format (ansible.SignatureTarget).
func (s *Server) virtualSignatureTarget(ctx context.Context, r *http.Request, acc *edge.Access, v repository.Repository, collection, ver string) (repository.Repository, error) {
	var host formats.Host
	if s.o.AnsibleHost != nil {
		host = s.o.AnsibleHost()
	}
	if host == nil {
		return repository.Repository{}, unavailable("A signature through a virtual repository")
	}
	if t, ok := v.DeployTarget(); ok {
		if err := acc.Know(ctx, t.Name); err != nil {
			return repository.Repository{}, err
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
		return repository.Repository{}, err
	}
	return *trq.Repo, nil
}

// RemoveAnsibleVersionSignature implements DELETE
// /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures/{fingerprint}
// (R-SIG-031): delete on the version's archive and the collection's ownership, on a local repository.
func (s *Server) RemoveAnsibleVersionSignature(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, collection, ver, fingerprint string) {
	store, repo, ok := s.ansibleTarget(w, r, projectKey, repoKey, false)
	if !ok {
		return
	}
	if !version.Valid(ver) {
		httpserver.Problem(w, r, refusedParam(errs.InvalidValue("version", errs.ReasonVersion, "is not a semantic version")))
		return
	}
	ctx, owners, acc, err := s.ownership(r.Context(), repo.Name)
	var c authz.Coordinate
	if err == nil {
		c, err = versionArchive(repo.Name, collection, ver, authz.Delete)
	}
	if err == nil {
		err = acc.Decide(ctx, c).Err()
	}
	found := false
	if err == nil {
		found, err = store.RemoveSignature(ctx, repo.NumericID(), c.Package, ver, fingerprint, ansibleAudit(r, repo), signatureOwnership(owners, acc, c))
	}
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The version "+version.Number(ver)+" of "+c.Package+" holds no signature of the key "+fingerprint+".")
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.removeAnsibleVersionSignature"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// The signing-key operations of a repository whose format signs its index (R-API-089, R-REPO-080), one set for every format that declares
// keys. The permission of each is declared in api/openapi.yaml and enforced before the handler runs: `read` for the list, `manage` for
// every change. The handlers are thin: the custody (internal/repokeys) checks the repository, validates, seals, writes and records. No
// answer, error or log line holds a private key; the passphrase of an import is used once and not kept.

// SigningKeyCustody is the part of the key custody the operations use.
type SigningKeyCustody interface {
	List(ctx context.Context, repoID int64) (repokeys.Listing, error)
	CreateNext(ctx context.Context, in repokeys.NewKey) (repokeys.Key, error)
	Promote(ctx context.Context, repoID int64, actor string) (repokeys.Listing, error)
	Retire(ctx context.Context, repoID int64, fingerprint, actor string) error
	Reinstate(ctx context.Context, repoID int64, fingerprint, actor string) (repokeys.Key, error)
}

// signingKeyTarget resolves the repository of a key operation. Whether it has keys (a local or virtual repository of a format that
// declares them, else 422 not_applicable) is the custody's answer.
func (s *Server) signingKeyTarget(w http.ResponseWriter, r *http.Request, project, repo string) (SigningKeyCustody, int64, bool) {
	custody := s.o.SigningKeys
	if custody == nil || s.o.Repositories.Reader == nil {
		httpserver.Problem(w, r, unavailable("The signing keys"))
		return nil, 0, false
	}
	v, err := s.o.Repositories.Reader.ByName(r.Context(), qname.Repo{Project: project, Key: repo})
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.signingKeys"))
		return nil, 0, false
	}
	return custody, v.NumericID(), true
}

// signingKeyRep is a key as an answer shows it: who created, promoted and retired it is told only where names is set, which is
// internalCaller; when is told to every reader (Q-API-652).
func signingKeyRep(k repokeys.Key, names bool) gen.SigningKey {
	return gen.SigningKey{
		Kind: gen.SigningKeyKind(k.Kind), Fingerprint: k.Fingerprint, KeyName: optString(k.KeyName), KeyId: optString(keyID(k)),
		SshFingerprint: optString(sshFingerprint(k)),
		Algorithm:      k.Algorithm, Bits: k.Bits,
		KeyCreatedAt: k.KeyCreated, BoundSince: optTime(k.BoundSince), State: gen.SigningKeyState(k.State),
		Origin: gen.SigningKeyOrigin(k.Origin), PublicKey: k.PublicKey, CreatedAt: k.CreatedAt, CreatedBy: nameFor(names, k.CreatedBy),
		PromotedAt: k.PromotedAt, PromotedBy: nameFor(names, k.PromotedBy), WithheldAt: k.WithheldAt, RetiredAt: k.RetiredAt,
		RetiredBy: nameFor(names, k.RetiredBy),
	}
}

// keyID is the key id an apk index's signature names, for a key of the kind rsa (Q-API-610); "" for every other kind.
func keyID(k repokeys.Key) string {
	if k.Kind != repokeys.KindRSA {
		return ""
	}
	return repokeys.RSAKeyIDOf(k.PublicKey)
}

// sshFingerprint is the fingerprint Mix prints of a key of the kind rsa (formats/hex.md R-HEX-006); "" for every other kind.
func sshFingerprint(k repokeys.Key) string {
	if k.Kind != repokeys.KindRSA {
		return ""
	}
	return repokeys.RSASSHFingerprintOf(k.PublicKey)
}

func signingKeyListRep(l repokeys.Listing, names bool) gen.SigningKeyList {
	out := gen.SigningKeyList{Kind: gen.SigningKeyListKind(l.Kind), Rotation: gen.SigningKeyListRotation(l.Rotation), Keys: make([]gen.SigningKey, 0, len(l.Keys))}
	for _, k := range l.Keys {
		out.Keys = append(out.Keys, signingKeyRep(k, names))
	}
	return out
}

func signingKeyActor(r *http.Request) string {
	return ActorFrom(httpcaller.PrincipalFrom(r.Context())).ID
}

// ListSigningKeys implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys.
func (s *Server) ListSigningKeys(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	custody, id, ok := s.signingKeyTarget(w, r, projectKey, repoKey)
	if !ok {
		return
	}
	l, err := custody.List(r.Context(), id)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listSigningKeys"))
		return
	}
	writeJSON(w, r, http.StatusOK, signingKeyListRep(l, internalCaller(r.Context())))
}

// CreateNextSigningKey implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys.
func (s *Server) CreateNextSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	custody, id, ok := s.signingKeyTarget(w, r, projectKey, repoKey)
	if !ok {
		return
	}
	var body gen.SigningKeyCreate
	if err := DecodeJSON(w, r, &body, s.bodyLimit()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	generate := body.Generate != nil && *body.Generate
	imported := body.PrivateKey != nil && strings.TrimSpace(*body.PrivateKey) != ""
	if generate == imported {
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeValidation, `Give either {"generate": true} or a "privateKey" to import, not both and not neither.`,
			errs.WithFields(errs.InvalidValue("/privateKey", errs.ReasonExactlyOne, "excludes generate, and one of the two is given"))))
		return
	}
	in := repokeys.NewKey{RepoID: id, Generate: generate, Actor: signingKeyActor(r)}
	if imported {
		in.Armored = []byte(*body.PrivateKey)
		if body.Passphrase != nil {
			in.Passphrase = []byte(*body.Passphrase)
		}
	}
	k, err := custody.CreateNext(r.Context(), in)
	clear(in.Armored)
	clear(in.Passphrase)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.createNextSigningKey"))
		return
	}
	writeJSON(w, r, http.StatusCreated, signingKeyRep(k, internalCaller(r.Context())))
}

// PromoteSigningKey implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys/promote.
func (s *Server) PromoteSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	custody, id, ok := s.signingKeyTarget(w, r, projectKey, repoKey)
	if !ok {
		return
	}
	l, err := custody.Promote(r.Context(), id, signingKeyActor(r))
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.promoteSigningKey"))
		return
	}
	writeJSON(w, r, http.StatusOK, signingKeyListRep(l, internalCaller(r.Context())))
}

// RetireSigningKey implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys/{fingerprint}: it retires the
// next key, or confirms the retirement of a withheld one. The primary key and a retired one answer 409 signing_key_state.
func (s *Server) RetireSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, fingerprint gen.KeyFingerprint) {
	custody, id, ok := s.signingKeyTarget(w, r, projectKey, repoKey)
	if !ok {
		return
	}
	if err := custody.Retire(r.Context(), id, fingerprint, signingKeyActor(r)); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.retireSigningKey"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ReinstateSigningKey implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys/{fingerprint}/reinstate.
func (s *Server) ReinstateSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, fingerprint gen.KeyFingerprint) {
	custody, id, ok := s.signingKeyTarget(w, r, projectKey, repoKey)
	if !ok {
		return
	}
	k, err := custody.Reinstate(r.Context(), id, fingerprint, signingKeyActor(r))
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.reinstateSigningKey"))
		return
	}
	writeJSON(w, r, http.StatusOK, signingKeyRep(k, internalCaller(r.Context())))
}

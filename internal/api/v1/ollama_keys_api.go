package v1

import (
	"context"
	"errors"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/ollamakey"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Ollama keys of /api/v1/ollama-keys (identity-and-authentication.md R-AUTH-049): the public key of an Ollama server as a user's
// credential, a row of api_token of the type olk that the token service's rules govern. The token routes see the same rows (R-AUTH-028,
// R-AUTH-029), so an administrator reaches every user's keys there.

// publicKeyRefusal is the 422 of a public key line that is no ssh-ed25519 key.
func publicKeyRefusal(err error) error {
	detail := "the line of ~/.ollama/id_ed25519.pub: ssh-ed25519 AAAA… [comment]"
	if errors.Is(err, ollamakey.ErrAlgorithm) {
		detail = "an ssh-ed25519 key; Ollama makes no other"
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "1 field is invalid.",
		errs.WithFields(errs.InvalidValue("/publicKey", errs.ReasonPublicKey, detail)))
}

// keyTTL turns the lifetime members of a registration into the service's form.
func keyTTL(in gen.CreateOllamaKeyRequest) token.TTLRequest {
	var out token.TTLRequest
	if in.TtlSeconds != nil {
		out.Seconds = refTo(int64(*in.TtlSeconds))
	}
	if in.ExpiresAt != nil {
		t := in.ExpiresAt.UTC()
		out.ExpiresAt = &t
	}
	return out
}

// CreateOllamaKey implements POST /api/v1/ollama-keys (R-AUTH-049): the caller registers an Ollama server's public key, through a
// session with recent authentication (the shared step's x-quader-recent-auth) or a personal access token under the derivation rule.
func (s *Server) CreateOllamaKey(w http.ResponseWriter, r *http.Request, _ gen.CreateOllamaKeyParams) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.CreateOllamaKeyRequest
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	var key ollamakey.Key
	if err == nil {
		var perr error
		if key, perr = ollamakey.ParsePublicKey(in.PublicKey); perr != nil {
			err = publicKeyRefusal(perr)
		}
	}
	var scope []byte
	if err == nil {
		scope, err = scopeBytes(in.Scope)
	}
	if err == nil {
		err = refuseBreakGlass(p)
	}
	if err == nil {
		err = s.refusePathPatterns(ctx, selfOwner(p), scope)
	}
	var parent *token.Info
	if err == nil {
		parent, err = s.presenting(ctx, p)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	req := token.CreateRequest{
		Caller: s.caller(r), Type: token.TypeOLK, OwnerID: p.ID, Description: in.Description, Scope: scope, TTL: keyTTL(in),
		Via: via(p), Parent: parent, Key: &token.Key{Hash: key.Hash(), Fingerprint: key.Fingerprint(), Line: key.Line()},
	}
	err = s.idem.Do(w, r, body, IdempotentOp{
		Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			created, err := s.o.Auth.Tokens.CreateTx(ctx, tx, req)
			if err != nil {
				return Outcome{}, identityErr(err)
			}
			return Outcome{
				Status: http.StatusCreated, Body: s.toOllamaKey(created.Record),
				Header: map[string]string{"Location": location(r, "/api/v1/tokens/"+created.Record.ID)},
			}, nil
		},
	})
	if err != nil {
		failIdentity(w, r, err)
	}
}

// ListOllamaKeys implements GET /api/v1/ollama-keys (R-AUTH-049): the caller's keys, newest first. A token whose scope does not
// inherit its owner's rights lists the keys of its line, as it lists tokens (Q-AUTH-199).
func (s *Server) ListOllamaKeys(w http.ResponseWriter, r *http.Request, _ gen.ListOllamaKeysParams) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	lq, err := ParseList(r, ListSpec{Filters: []string{"state"}}, s.o.API.Config)
	if err == nil {
		err = oneOf("state", lq.First("state"), "active", "expired", "revoked", "all")
	}
	f := token.ListFilter{OwnerID: p.ID, Type: token.TypeOLK, State: lq.First("state"), Limit: lq.FetchLimit()}
	if err == nil && len(lq.After) > 0 {
		if len(lq.After) != 1 || !principal.IsID(lq.After[0]) {
			err = invalidCursor()
		} else {
			f.After = lq.After[0]
		}
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	if narrowedToken(p) {
		f.Line = p.Credential.TokenID
	}
	var rows []token.Record
	if p.ID != "" {
		if rows, err = s.o.Auth.Tokens.List(ctx, f); err != nil {
			failIdentity(w, r, err)
			return
		}
	}
	page := NewPage(lq, rows, func(t token.Record) []string { return []string{t.ID} })
	WritePage(w, r, MapPage(page, s.toOllamaKey))
}

// RevokeOllamaKey implements DELETE /api/v1/ollama-keys/{id} (R-AUTH-049, R-AUTH-029): the owner revokes a key; a holder of
// tokens:revoke reaches it too, as through the token route. An ID that names no Ollama key is a 404, like a hidden one.
func (s *Server) RevokeOllamaKey(w http.ResponseWriter, r *http.Request, id string) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	rec, err := s.loadVisible(ctx, p, id, "tokens:revoke", false)
	if err == nil && rec.Type != token.TypeOLK {
		err = principal.NotFound("The Ollama key")
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	reason := token.ReasonAdmin
	if rec.Owner.ID == p.ID {
		reason = token.ReasonOwner
	}
	if _, err := s.o.Auth.Tokens.Revoke(ctx, s.caller(r), rec.ID, reason); err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// toOllamaKey renders an Ollama key's row; the comment is read from its stored line.
func (s *Server) toOllamaKey(r token.Record) gen.OllamaKey {
	comment := ""
	if k, err := ollamakey.ParsePublicKey(r.PublicKey); err == nil {
		comment = k.Comment
	}
	return gen.OllamaKey{
		Id: uuidOf(r.ID), Fingerprint: r.Hint, PublicKey: r.PublicKey, Comment: comment, Description: r.Description,
		Scope: toScope(r.Scope), UnknownEndpoints: s.unknownEndpoints(r.Scope.Endpoints), CreatedAt: utc(r.CreatedAt),
		CreatedVia: r.CreatedVia, ExpiresAt: optTime(deref1(r.ExpiresAt)), LastUsedAt: optTime(deref1(r.LastUsedAt)),
		LastUsedAddr: optString(r.LastUsedAddr), State: gen.OllamaKeyState(r.State), RevokedAt: optTime(deref1(r.RevokedAt)),
		RevocationReason: optString(r.RevocationReason),
	}
}

package token

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The token of the SCIM connector (R-AUTH-039, Q-AUTH-661): the secrets of the technical token scim of the service account quader
// migrate marked. Declared in the values (auth.scim.token_file), it is the connector's one token, stored by quader migrate without
// an expiry and created_via configuration, and the API answers 409 managed_by_config to revoking it or issuing another; not
// declared, the settings page issues one with the lifetime of the service-account maximum, and a second issue replaces the first.

// SCIMTechnicalName is the name of the connector's technical token.
const SCIMTechnicalName = "scim"

// connectorScope is the scope of every token of the SCIM connector's account (Q-AUTH-1360): it admits nothing, so that outside SCIM
// the identity provider's token reads public content alone, whatever level a repository has and whatever is granted to the account. The
// SCIM routes admit by the principal, not by the scope.
func connectorScope() scope.Scope { return scope.Scope{} }

// scopeForAccount gives the request of a secret of the account id the scope the account's tokens must have: a token of the SCIM connector
// carries connectorScope, and a request that names one is 422 invalid_scope. Every other account's request stays as it is.
func scopeForAccount(ctx context.Context, tx meta.Tx, id string, r CreateRequest) (CreateRequest, error) {
	connector, err := principal.Queries(tx).ScimIsConnector(ctx, id)
	if err != nil || !connector {
		return r, principal.DBErr("token.connector_scope", err)
	}
	if named := bytes.TrimSpace(r.Scope); len(named) > 0 && string(named) != "null" {
		return r, errs.E(errs.Unprocessable, errs.CodeInvalidScope,
			"The scope is invalid: the account is the SCIM connector, whose tokens carry none. They manage users and groups through SCIM and read public content alone; leave the scope out.")
	}
	r.Scope = connectorScope().Marshal()
	return r, nil
}

// errSCIMDeclared is the refusal of an issue or a revocation beside a declared connector token.
func errSCIMDeclared() error {
	return errs.E(errs.Conflict, errs.CodeManagedByConfig,
		"The SCIM connector's token is declared in auth.scim of the Helm configuration (scim.token.existingSecret): put a new value into its Secret and roll out; the migration replaces this one.")
}

// ParseDeclaredSCIM checks a value auth.scim.token_file holds: a service-account token in the format Quader issues (qdr_sat_, 57
// characters, the checksum of R-AUTH-022). It returns its hash and hint; the error names no part of the value.
func ParseDeclaredSCIM(raw string) (DeclaredBastionToken, error) {
	if typ, err := Check(raw); err != nil || typ != TypeSAT {
		return DeclaredBastionToken{}, errors.New("the value is not a service-account token (qdr_sat_, 57 characters, its checksum)")
	}
	return DeclaredBastionToken{Hash: Hash(raw), Hint: Hint(raw)}, nil
}

// SCIMDeclaredResult is what [Service.ApplyDeclaredSCIMTx] did.
type SCIMDeclaredResult struct {
	Stored, Kept bool
	// Revoked are the secrets it revoked: the declared value the Secret replaced, one no longer declared, and the secrets issued on
	// the screen beside a declared one.
	Revoked int
}

// ApplyDeclaredSCIMTx makes the connector's secrets follow the declaration inside tx (Q-AUTH-661): with a declared value it is the
// one live secret (stored when new, every other live secret revoked with reason rotated); without one, a secret the configuration
// stored earlier is revoked with reason admin and the issued ones stay. acct is the connector.
func (s *Service) ApplyDeclaredSCIMTx(ctx context.Context, tx meta.Tx, c principal.Caller, acct principal.ServiceAccount, declared *DeclaredBastionToken) (SCIMDeclaredResult, error) {
	qs := principal.Queries(tx)
	if _, err := lockOwner(ctx, qs, acct.ID, TypeSAT); err != nil {
		return SCIMDeclaredResult{}, err
	}
	ttID, err := lockedTechnical(ctx, qs, acct.ID, SCIMTechnicalName)
	if err != nil {
		return SCIMDeclaredResult{}, err
	}
	live, err := qs.ScimConnectorSecrets(ctx)
	if err != nil {
		return SCIMDeclaredResult{}, err
	}
	var out SCIMDeclaredResult
	for _, sec := range live {
		keep := declared != nil && string(sec.SecretSha256) == string(declared.Hash[:]) && sec.CreatedVia == ViaConfiguration
		if keep {
			out.Kept = true
			continue
		}
		if declared == nil && sec.CreatedVia != ViaConfiguration {
			continue // an issued secret stays while nothing is declared
		}
		reason := ReasonRotated
		if declared == nil {
			reason = ReasonAdmin
		}
		if _, err := s.revokeTree(ctx, tx, qs, c, sec.ID, reason, false); err != nil {
			return SCIMDeclaredResult{}, err
		}
		out.Revoked++
	}
	if declared == nil || out.Kept {
		return out, nil
	}
	if used, err := qs.ScimTokenHashUsed(ctx, declared.Hash[:]); err != nil {
		return SCIMDeclaredResult{}, err
	} else if used {
		// A value that was revoked (perhaps as leaked) or expired, or that is another token's, is never made valid again.
		return SCIMDeclaredResult{}, errors.New("the declared value is a token Quader revoked, that expired or that belongs to another account; put a new value into the Secret (quader admin scim token generate)")
	}
	if ttID == "" {
		if ttID, err = s.createSCIMTechnicalTx(ctx, tx, qs, c, acct); err != nil {
			return SCIMDeclaredResult{}, err
		}
	}
	sc := connectorScope()
	id := principal.NewID()
	issuer, err := IssuerOf(ctx, qs, c.Actor)
	if err != nil {
		return SCIMDeclaredResult{}, err
	}
	// No description and no expiry: the values file declares it, and the settings page words it from its declaration (R-UI-214).
	if _, err := qs.IdentityInsertToken(ctx, q.IdentityInsertTokenParams{
		ID: id, Type: string(TypeSAT), SecretSha256: declared.Hash[:], Hint: declared.Hint, PrincipalID: acct.ID, Description: "",
		Scope: string(sc.Marshal()), CreatedBy: c.Actor.ID, CreatedVia: ViaConfiguration, TtlSecs: -1, TechnicalTokenID: ttID,
		IssuerID: issuer.ID, IssuerWasExternal: issuer.WasExternal,
	}); err != nil {
		return SCIMDeclaredResult{}, err
	}
	if err := s.notifyValid(tx, id, declared.Hash); err != nil {
		return SCIMDeclaredResult{}, err
	}
	out.Stored = true
	return out, s.o.Recorder.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventTokenCreated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "token", ID: id, Name: declared.Hint},
		Details: mustJSON(map[string]any{
			"type": string(TypeSAT), "owner": "sa:" + acct.Name, "scope": json.RawMessage(sc.Marshal()), "expiresAt": nil,
			"createdVia": ViaConfiguration, "description": "", "technicalToken": SCIMTechnicalName, "tokenId": id,
		}),
	})
}

// createSCIMTechnicalTx creates the connector's technical token scim and returns its ID.
func (s *Service) createSCIMTechnicalTx(ctx context.Context, tx meta.Tx, qs *q.Queries, c principal.Caller, acct principal.ServiceAccount) (string, error) {
	id := principal.NewID()
	rows, err := qs.IdentityInsertTechnicalToken(ctx, q.IdentityInsertTechnicalTokenParams{
		ID: id, AccountID: acct.ID, Name: SCIMTechnicalName, Description: "", CreatedBy: c.Actor.ID,
	})
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", errors.New("the connector's technical token " + SCIMTechnicalName + " was created by another transaction at the same time")
	}
	return id, s.o.Recorder.RecordTx(ctx, tx, technicalEvent(audit.EventTechnicalTokenCreated, c, acct, id, SCIMTechnicalName, nil))
}

// IssueSCIM issues the connector's token from the settings page (Q-AUTH-661): 409 managed_by_config while a declared one exists;
// otherwise every live secret of the connector is revoked with reason rotated and a new one is issued with the lifetime of the
// service-account maximum. The value is in the result, once.
func (s *Service) IssueSCIM(ctx context.Context, c principal.Caller, acct principal.ServiceAccount, via string) (Created, error) {
	eff, err := s.o.Settings.Effective(ctx)
	if err != nil {
		return Created{}, err
	}
	secs := int64(eff.SATMaxTTL.Seconds())
	req := CreateRequest{Caller: c, TTL: TTLRequest{Seconds: &secs}, Via: via, Admin: true}
	var created Created
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs := principal.Queries(tx)
		if _, err := lockOwner(ctx, qs, acct.ID, TypeSAT); err != nil {
			return err
		}
		existing, err := lockedTechnical(ctx, qs, acct.ID, SCIMTechnicalName)
		if err != nil {
			return err
		}
		live, err := qs.ScimConnectorSecrets(ctx)
		if err != nil {
			return err
		}
		for _, sec := range live {
			if sec.CreatedVia == ViaConfiguration {
				return errSCIMDeclared()
			}
			if _, err := s.revokeTree(ctx, tx, qs, c, sec.ID, ReasonRotated, false); err != nil {
				return err
			}
		}
		if existing != "" {
			created, err = s.NewSecretTx(ctx, tx, acct, SCIMTechnicalName, req)
			return err
		}
		created, err = s.CreateTechnicalTx(ctx, tx, acct, TechnicalCreate{Request: req, Name: SCIMTechnicalName})
		return err
	})
	return created, principal.DBErr("token.issue_scim", err)
}

// SCIMSecrets lists the connector's live secrets, newest first.
func (s *Service) SCIMSecrets(ctx context.Context) ([]q.ScimConnectorSecretsRow, error) {
	var out []q.ScimConnectorSecretsRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		out, err = q.New(db).ScimConnectorSecrets(ctx)
		return err
	})
	return out, principal.DBErr("token.scim_secrets", err)
}

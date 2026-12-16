package ci

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The revoker of CI tokens (R-CI-017, R-CI-020), work package W5. Every revocation runs in one transaction, the
// caller's for a mapping or an issuer (W1 and W3 call it in the transaction that disables or deletes the
// object), its own for the bulk revoke: it locks the token rows FOR UPDATE, sets revoked_at, revoked_by and the
// reason, records the change of the area auth with the token IDs and hashes (R-AUTH-023: the writing replica
// evicts at once, Valkey carries an early eviction, the change-log poll applies it on every replica whatever
// Valkey does, so every replica refuses the tokens within auth.revocation_bound), and writes ci.token.revoked
// with the cause, at most 1,000 token IDs per event, each with its journal entry (R-HA-054 revokes each again on
// replay). One token by ID and the token itself (DELETE /api/v1/tokens/current) are revoked by the token service
// (internal/auth/token), which writes the same event with the causes single and self. A mapping's end revokes only the
// tokens left without a live contribution; in the others it ends the mapping's contribution through the same path
// (RevokeMappingTx, Q-CI-70), with the cause contribution, which a replay leaves to the mapping's own entry.
//
// The reason on the token row is one of the token table's (Q-CI-38): mapping_deleted for a mapping disabled or
// deleted, admin for an issuer and for the bulk revoke; the event's cause tells them apart.

// RevokerOptions configure [NewRevoker].
type RevokerOptions struct {
	// DB runs the bulk revoke's transaction.
	DB meta.Runner
	// Changes records the change of the area auth in the transaction (*cluster.Changes).
	Changes principal.Notifier
	// Recorder records ci.token.revoked in the transaction.
	Recorder audit.Recorder
}

// TokenRevoker implements [Revoker].
type TokenRevoker struct{ o RevokerOptions }

var _ Revoker = (*TokenRevoker)(nil)

// NewRevoker creates the revoker.
func NewRevoker(o RevokerOptions) (*TokenRevoker, error) {
	if o.DB == nil || o.Changes == nil {
		return nil, errors.New("ci: the revoker needs the database and the change log")
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	return &TokenRevoker{o: o}, nil
}

// Revocation reasons of the token rows (the CHECK of api_token.revocation_reason, Q-CI-38).
const (
	reasonMapping = "mapping_deleted"
	reasonAdmin   = token.ReasonAdmin
)

// victim is a token a revocation ends: its ID and its hash.
type victim struct {
	id   string
	hash []byte
}

// RevokeMappingTx ends a mapping's contribution in every unexpired token that carries it, in the caller's transaction
// (R-CI-017, Q-CI-47, Q-CI-70): a disable, a delete or an edit that is not a pure widening. A token in which no other
// contribution is live is revoked. A token with another live contribution is not: the ended contribution leaves its
// bundle, and when the mapping owned the token its ownership passes to the longest remaining contribution, the expiry
// capped at that contribution's window (endContribution). Both are changes of the area auth, so every replica reads
// the token again within auth.revocation_bound, and both write ci.token.revoked: the revoked tokens with the caller's
// cause, the others with the cause contribution.
func (r *TokenRevoker) RevokeMappingTx(ctx context.Context, tx meta.Tx, actor Actor, m Mapping, cause RevokeCause) (Revoked, error) {
	if m.ID == "" || m.PrincipalID == "" || m.IssuerID == "" {
		return Revoked{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithOp("ci.revoke_mapping"), errs.WithCause(errors.New("a mapping without its IDs")))
	}
	qs, err := queriesOf(tx)
	if err != nil {
		return Revoked{}, err
	}
	rows, err := qs.CiIssuanceTokensOfMapping(ctx, q.CiIssuanceTokensOfMappingParams{PrincipalID: m.PrincipalID, IssuerID: m.IssuerID, MappingID: m.ID})
	if err != nil {
		return Revoked{}, err
	}
	bundles := make([]*claims.Frozen, len(rows))
	var ids []string
	for i, row := range rows {
		// A bundle that does not decode is refused at every use (Q-CI-17); it stays nil and the token is revoked.
		if f, err := claims.DecodeFrozen(row.CiContext); err == nil {
			bundles[i] = f
			ids = append(ids, f.MappingIDs...)
		}
	}
	live, err := liveMappings(ctx, qs, ids)
	if err != nil {
		return Revoked{}, err
	}
	var vs []victim
	var ends []passing
	for i, row := range rows {
		e := contributionEnd{revoke: true}
		if bundles[i] != nil {
			e = endContribution(*bundles[i], m.ID, row.PrincipalID, row.ExpiresAt.Time, row.DbNow.Time, live)
		}
		switch {
		case e.revoke:
			vs = append(vs, victim{id: row.ID, hash: row.SecretSha256})
		case e.changed:
			ends = append(ends, passing{id: row.ID, end: e})
		}
	}
	out, err := r.end(ctx, tx, qs, actor, vs, reasonMapping, revocationEvent{issuer: m.Issuer, mapping: m.ShortName(), cause: cause})
	if err != nil {
		return Revoked{}, err
	}
	out.Ended, err = r.endContributions(ctx, tx, qs, actor, ends, revocationEvent{issuer: m.Issuer, mapping: m.ShortName(), cause: CauseContribution})
	return out, err
}

// liveMapping is a mapping whose contributions still count: enabled, with an active principal (CiMappingsLive).
type liveMapping struct {
	principalID  string
	grantVersion int64
}

// liveMappings reads which of the mappings are live, by ID.
func liveMappings(ctx context.Context, qs *q.Queries, ids []string) (map[string]liveMapping, error) {
	out := map[string]liveMapping{}
	if len(ids) == 0 {
		return out, nil
	}
	slices.Sort(ids)
	rows, err := qs.CiMappingsLive(ctx, slices.Compact(ids))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = liveMapping{principalID: row.PrincipalID, grantVersion: row.GrantVersion}
	}
	return out, nil
}

// contributionEnd is what the end of one mapping's contribution does to one token (R-CI-017, Q-CI-70): revoke it, or
// keep it with bundle, owner (a mapping's principal ID) and expiresAt, or leave it as it is (neither).
type contributionEnd struct {
	revoke, changed bool
	bundle          claims.Frozen
	owner           string
	expiresAt       time.Time
}

// passing is a token whose contribution ends while it lives on.
type passing struct {
	id  string
	end contributionEnd
}

// endContribution ends the contribution of the mapping mappingID in a token with the bundle f, the owner principal owner
// and the expiry expiresAt, at now on the database clock that the bundle's windows count on (Q-CI-47). The token keeps
// the contributions that still count: another mapping's, within its window, whose mapping live holds at the grant
// version the contribution carries. None left: the token is revoked. The owner's contribution among them: the owner
// and the expiry stay. Otherwise ownership passes to the longest remaining contribution (the one whose window ends
// last; one without a window of its own lasts as long as the token; a tie goes to the first in evaluation order, as at
// the exchange), and the expiry is capped at its window, so the token never outlives its owner's contribution
// (Q-CI-70). A token that does not carry the mapping's contribution and whose owner's counts is left as it is. The end of a
// provisioning contribution revokes the token, whatever else it carries (R-CI-040, Q-CI-128): the job asked for admin, and
// what it got beside it was issued for that one exchange.
func endContribution(f claims.Frozen, mappingID, owner string, expiresAt, now time.Time, live map[string]liveMapping) contributionEnd {
	if slices.ContainsFunc(f.Contributions, func(c claims.FrozenMapping) bool { return c.ID == mappingID && c.Provisioning != nil }) {
		return contributionEnd{revoke: true}
	}
	kept := f
	kept.Contributions, kept.Mappings, kept.MappingIDs = nil, nil, nil
	ownerKept := false
	for _, c := range f.Contributions {
		l, ok := live[c.ID]
		if c.ID == mappingID || c.ExpiredAt(now) || !ok || l.grantVersion != c.GrantVersion {
			continue
		}
		kept.Add(c)
		ownerKept = ownerKept || l.principalID == owner
	}
	switch {
	case len(kept.Contributions) == 0:
		return contributionEnd{revoke: true}
	case ownerKept && !slices.Contains(f.MappingIDs, mappingID):
		return contributionEnd{}
	}
	out := contributionEnd{changed: true, bundle: kept, owner: owner, expiresAt: expiresAt}
	if !ownerKept {
		next := kept.Contributions[0]
		for _, c := range kept.Contributions[1:] {
			if windowEnd(c, expiresAt).After(windowEnd(next, expiresAt)) {
				next = c
			}
		}
		out.owner = live[next.ID].principalID
		out.expiresAt = windowEnd(next, expiresAt)
	}
	return out
}

// windowEnd is when a contribution ends in a token that expires at expiresAt.
func windowEnd(c claims.FrozenMapping, expiresAt time.Time) time.Time {
	if c.ExpiresAt != nil && c.ExpiresAt.Before(expiresAt) {
		return *c.ExpiresAt
	}
	return expiresAt
}

// endContributions writes the tokens that lost a contribution and live on: their bundle, owner and expiry (the issuance
// record's expiry with it), the change of the area auth, so every replica reads them again within
// auth.revocation_bound, and ci.token.revoked with the cause contribution. A token revoked meanwhile is left alone.
func (r *TokenRevoker) endContributions(ctx context.Context, tx meta.Tx, qs *q.Queries, actor Actor, ps []passing, ev revocationEvent) ([]string, error) {
	var refs []principal.TokenRef
	var ids []string
	for _, p := range ps {
		bundle, err := json.Marshal(p.end.bundle)
		if err != nil {
			return nil, err
		}
		rows, err := qs.CiTokenEndContribution(ctx, q.CiTokenEndContributionParams{
			ID: p.id, OwnerID: p.end.owner, CiContext: bundle, ExpiresUs: p.end.expiresAt.UnixMicro(),
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			refs = append(refs, principal.TokenRef{ID: row.ID, Hash: hex.EncodeToString(row.SecretSha256)})
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if err := principal.NotifyTokens(r.o.Changes, tx, refs...); err != nil {
		return nil, err
	}
	return ids, token.RecordCIRevoked(ctx, r.o.Recorder, tx, actorOf(actor), audit.Source{}, ev.issuer, ev.mapping, string(ev.cause), ids, ev.filter)
}

// RevokeIssuerTx revokes every unexpired token issued through an issuer, in the caller's transaction (disable,
// delete, and the removal from ci.issuers that `quader migrate` applies).
func (r *TokenRevoker) RevokeIssuerTx(ctx context.Context, tx meta.Tx, actor Actor, issuerID, issuerName string, cause RevokeCause) (Revoked, error) {
	qs, err := queriesOf(tx)
	if err != nil {
		return Revoked{}, err
	}
	rows, err := qs.CiIssuanceTokensOfIssuer(ctx, issuerID)
	if err != nil {
		return Revoked{}, err
	}
	vs := make([]victim, 0, len(rows))
	for _, row := range rows {
		vs = append(vs, victim{id: row.ID, hash: row.SecretSha256})
	}
	return r.end(ctx, tx, qs, actor, vs, reasonAdmin, revocationEvent{issuer: issuerName, cause: cause})
}

// RevokeMatching is the bulk revoke of POST /api/v1/ci/issuances/revoke (R-CI-020): issuer is required and at
// least one of projectId, pipelineId, jobId, mapping (422 otherwise); an unknown issuer is 404. One transaction.
func (r *TokenRevoker) RevokeMatching(ctx context.Context, actor Actor, f RevokeFilter) (Revoked, error) {
	if err := checkRevokeFilter(f); err != nil {
		return Revoked{}, err
	}
	var out Revoked
	err := r.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		known, err := qs.CiIssuerIDByName(ctx, f.Issuer)
		if err != nil {
			return err
		}
		if len(known) == 0 {
			return errs.E(errs.NotFound, errs.CodeNotFound, "No CI issuer "+f.Issuer+" exists.")
		}
		rows, err := qs.CiIssuanceTokensToRevoke(ctx, q.CiIssuanceTokensToRevokeParams{
			Issuer: f.Issuer, RepositoryID: f.RepositoryID, RunID: f.RunID, JobID: f.JobID, Mapping: f.Mapping,
		})
		if err != nil {
			return err
		}
		vs := make([]victim, 0, len(rows))
		for _, row := range rows {
			vs = append(vs, victim{id: row.TokenID, hash: row.SecretSha256})
		}
		out, err = r.end(ctx, tx, qs, actor, vs, reasonAdmin, revocationEvent{issuer: f.Issuer, cause: CauseBulk, filter: f.record()})
		return err
	})
	return out, err
}

// checkRevokeFilter is the rule of the bulk revoke's body (R-CI-020).
func checkRevokeFilter(f RevokeFilter) error {
	var fields []errs.FieldError
	if f.Issuer == "" {
		fields = append(fields, errs.FieldError{Pointer: "/issuer", Code: "required", Detail: "issuer is required"})
	}
	if f.RepositoryID == "" && f.RunID == "" && f.JobID == "" && f.Mapping == "" {
		fields = append(fields, errs.FieldError{Pointer: "", Code: "filter_required", Detail: "name at least one of repositoryId, runId, jobId, mapping"})
	}
	if len(fields) == 0 {
		return nil
	}
	return errs.E(errs.Unprocessable, errs.CodeValidation, "The revoke filter is incomplete.", errs.WithFields(fields...))
}

// record is the filter as the event shows it: the members that were given.
func (f RevokeFilter) record() map[string]string {
	out := map[string]string{"issuer": f.Issuer}
	for k, v := range map[string]string{"repositoryId": f.RepositoryID, "runId": f.RunID, "jobId": f.JobID, "mapping": f.Mapping} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

// revocationEvent is what ci.token.revoked names beside the token IDs.
type revocationEvent struct {
	issuer, mapping string
	cause           RevokeCause
	filter          map[string]string
}

// end revokes the locked tokens, records the change of the area auth and the events. A revocation that finds
// nothing writes nothing.
func (r *TokenRevoker) end(ctx context.Context, tx meta.Tx, qs *q.Queries, actor Actor, vs []victim, reason string, ev revocationEvent) (Revoked, error) {
	if len(vs) == 0 {
		return Revoked{}, nil
	}
	ids := make([]string, 0, len(vs))
	for _, v := range vs {
		ids = append(ids, v.id)
	}
	by := ""
	if !actor.Anonymous && principal.IsID(actor.ID) {
		by = actor.ID
	}
	done, err := qs.CiRevokeTokens(ctx, q.CiRevokeTokensParams{Ids: ids, Reason: reason, RevokedBy: by})
	if err != nil {
		return Revoked{}, err
	}
	if len(done) == 0 {
		return Revoked{}, nil
	}
	refs := make([]principal.TokenRef, 0, len(done))
	out := Revoked{TokenIDs: make([]string, 0, len(done))}
	for _, d := range done {
		refs = append(refs, principal.TokenRef{ID: d.ID, Hash: hex.EncodeToString(d.SecretSha256)})
		out.TokenIDs = append(out.TokenIDs, d.ID)
	}
	if err := principal.NotifyTokens(r.o.Changes, tx, refs...); err != nil {
		return Revoked{}, err
	}
	err = token.RecordCIRevoked(ctx, r.o.Recorder, tx, actorOf(actor), audit.Source{}, ev.issuer, ev.mapping, string(ev.cause), out.TokenIDs, ev.filter)
	return out, err
}

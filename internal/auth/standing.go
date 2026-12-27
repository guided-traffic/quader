package auth

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TokenStanding reads a token by its ID as it is now ([token.Service.Standing]).
type TokenStanding interface {
	Standing(ctx context.Context, id string) (token.Info, error)
}

// SessionStanding reads whether a session still stands and returns its principal ([session.Standing] over the replica's database).
type SessionStanding func(ctx context.Context, id string) (principalID string, err error)

// JobStanding reads the standing of the subject a job carries for the request that queued it (Q-AUTHZ-260): whether the principal is
// still active and of the job's kind, its name and groups now, and what its credential holds now. It is the authentication stage's
// question asked again for a request that is over, without the secret: the principal from the principal cache under the freshness
// gate, so a disable, a rename or a membership change reaches the job within auth.revocation_bound as it reaches a request
// (R-AUTH-023); the token and the session by their ID from PostgreSQL, so a revocation or a withdrawal that committed before the read
// is seen at once. A principal that is no longer active, and a credential that was withdrawn, refuse with the 401 a request would get
// now (Q-AUTHZ-261, Q-AUTHZ-262); a credential whose row is gone refuses with a reason of its own (Q-STOR-194); a token that expired
// and a session that timed out do not refuse, because no one withdrew them. [JobStanding.Reauthenticate] asks the same question for a
// write whose body has arrived (Q-AUTH-612).
type JobStanding struct {
	principals principal.Store
	tokens     TokenStanding
	sessions   SessionStanding
}

// NewJobStanding creates the reader.
func NewJobStanding(principals principal.Store, tokens TokenStanding, sessions SessionStanding) *JobStanding {
	return &JobStanding{principals: principals, tokens: tokens, sessions: sessions}
}

// voice is the wording of a withdrawal: what the credential did and what follows from its end.
type voice struct {
	// did completes "The token that …": what the credential asked for.
	did string
	// end is what the refusal ends.
	end string
	// opts are the options of the error: the challenge of a request's 401.
	opts []errs.Option
}

var (
	jobVoice = voice{did: "asked for this delete", end: "the job stopped"}
	// writeVoice is the wording of a write whose body arrived: nothing of it is stored, and the client is told to authenticate again
	// (R-AUTH-002; httpserver.PackageChallenge gives a package client the Basic challenge).
	writeVoice = voice{did: "sent this write", end: "nothing of it was stored", opts: []errs.Option{errs.WithChallenge("Bearer")}}
)

func (v voice) withdrawn(code, what string) error {
	return errs.E(errs.Unauthenticated, code, what+"; "+v.end+".", v.opts...)
}

// Standing reads the standing of j. An error of kind Unauthenticated is a withdrawal; any other error is a store that did not answer.
func (s *JobStanding) Standing(ctx context.Context, j authz.JobSubject) (authz.Standing, error) {
	if j.Anonymous {
		// An anonymous caller has no principal and no credential; the decision point reads the runtime switch of R-AUTH-037 itself.
		return authz.Standing{}, nil
	}
	p, err := s.principal(ctx, j.ID, j.Kind, jobVoice)
	if err != nil {
		return authz.Standing{}, err
	}
	groups, err := s.principals.Groups(ctx, j.ID)
	if err != nil {
		return authz.Standing{}, unavailable(err)
	}
	out := authz.Standing{Kind: p.Kind, Name: p.Name, Groups: groups, External: p.External}
	switch {
	case j.TokenID != "":
		info, err := s.token(ctx, j, jobVoice)
		if err != nil {
			return authz.Standing{}, err
		}
		sc, ci := info.Scope, info.CI
		out.Scope, out.CI, out.TechnicalTokenID = &sc, ci, info.TechnicalTokenID
		// A technical token reads as external while the user who issued it is (Q-AUTHZ-430).
		if out.External, err = tokenExternal(ctx, s.principals, out.External, info); err != nil {
			return authz.Standing{}, err
		}
		if out.CIPrincipals, err = ciPrincipals(ctx, s.principals, ci); err != nil {
			return authz.Standing{}, err
		}
	case j.SessionID != "":
		if err := s.session(ctx, j, jobVoice); err != nil {
			return authz.Standing{}, err
		}
	default:
		// Every request that is not anonymous carries a token or a session; a subject that names neither cannot be asked again.
		return authz.Standing{}, withdrawn(errs.CodeInvalidToken, "The delete job names no credential that can be checked again; the job stopped.")
	}
	return out, nil
}

// Reauthenticate asks again, for a write whose body has arrived and before it commits, whether the credential of the request's
// subject still stands (R-AUTHZ-015, Q-AUTH-612): the principal active and of the subject's kind (the principal cache, within
// auth.revocation_bound), the token or the session by its ID from PostgreSQL. A revoked token is 401 invalid_token, an ended session
// 401 session_expired, a principal disabled or deleted 401 principal_disabled; a token that expired or a session that timed out while
// the body arrived does not refuse, as for a job. A subject without a token or a session (the anonymous caller, a client certificate,
// a system subject) has no credential to ask again and passes unchanged; none of them holds a session or a token a person can
// withdraw, nor a group.
//
// The subject returned holds the principal's groups and external status as the same cache entry holds them now ([authz.Subject.Renewed]):
// the reads the authentication stage makes for a new request (Stage.groups, Stage.external), so a member removed from a group while
// the body arrived is decided without it, within auth.revocation_bound. A CI token's principal is its mapping, which is no group's
// member: its groups stay empty, as the stage's, and its bundle's groups are decided on the new index; the triggering users and
// service accounts its bundle names are read again (ciPrincipals, Q-AUTH-666).
func (s *JobStanding) Reauthenticate(ctx context.Context, sub authz.Subject) (authz.Subject, error) {
	if sub.Anonymous || (sub.TokenID == "" && sub.SessionID == "") {
		return sub, nil
	}
	p, err := s.principal(ctx, sub.ID, sub.Kind, writeVoice)
	if err != nil {
		return sub, err
	}
	j := authz.JobSubjectOf(sub)
	external := p.External
	if j.TokenID != "" {
		var info token.Info
		if info, err = s.token(ctx, j, writeVoice); err == nil {
			// A technical token reads as external while the user who issued it is (Q-AUTHZ-430).
			external, err = tokenExternal(ctx, s.principals, external, info)
		}
	} else {
		err = s.session(ctx, j, writeVoice)
	}
	if err != nil {
		return sub, err
	}
	groups, err := s.principals.Groups(ctx, sub.ID)
	switch {
	case errors.Is(err, principal.ErrNotFound): // deleted between the two reads
		return sub, writeVoice.withdrawn(errs.CodePrincipalDisabled, "The principal that "+writeVoice.did+" no longer exists")
	case err != nil:
		return sub, unavailable(err)
	}
	renewed := sub.Renewed(groups, external)
	if sub.CI != nil {
		// The triggering users and service accounts of the bundle as they are now (Q-AUTH-666): a user disabled while the body
		// arrived bounds the write to nothing.
		ps, err := ciPrincipals(ctx, s.principals, sub.CI)
		if err != nil {
			return sub, err
		}
		renewed = renewed.WithCIPrincipals(ps)
	}
	return renewed, nil
}

// principal reads the principal of id: active and of kind, or the refusal in v's words.
func (s *JobStanding) principal(ctx context.Context, id string, kind principal.Kind, v voice) (principal.Principal, error) {
	p, err := s.principals.ByID(ctx, id)
	switch {
	case errors.Is(err, principal.ErrNotFound):
		return principal.Principal{}, v.withdrawn(errs.CodePrincipalDisabled, "The principal that "+v.did+" no longer exists")
	case err != nil:
		return principal.Principal{}, unavailable(err)
	case p.Status != principal.StatusActive:
		return principal.Principal{}, v.withdrawn(errs.CodePrincipalDisabled, "The principal that "+v.did+" is no longer active")
	case p.Kind != kind:
		return principal.Principal{}, v.withdrawn(errs.CodePrincipalDisabled, "The principal that "+v.did+" is no longer of the kind it was")
	}
	return p, nil
}

// token reads the token of j: its scope, a CI token's bundle and its issuer, or the refusal of a revoked, purged or foreign token.
func (s *JobStanding) token(ctx context.Context, j authz.JobSubject, v voice) (token.Info, error) {
	info, err := s.tokens.Standing(ctx, j.TokenID)
	switch {
	case errors.Is(err, token.ErrRevoked):
		return token.Info{}, v.withdrawn(errs.CodeInvalidToken, "The token that "+v.did+" was revoked")
	case errors.Is(err, token.ErrUnknown):
		return token.Info{}, v.withdrawn(errs.CodeInvalidToken,
			"The token that "+v.did+" no longer exists: its row was removed after it ended, so it can no longer be checked")
	case err != nil:
		return token.Info{}, unavailable(err)
	case info.Owner.ID != j.ID:
		return token.Info{}, v.withdrawn(errs.CodeInvalidToken, "The token that "+v.did+" belongs to another principal")
	}
	return info, nil
}

// session reads the session of j: nothing when it still stands, else the refusal of a withdrawn, purged or foreign session.
func (s *JobStanding) session(ctx context.Context, j authz.JobSubject, v voice) error {
	owner, err := s.sessions(ctx, j.SessionID)
	switch {
	case errors.Is(err, session.ErrWithdrawn):
		return v.withdrawn(errs.CodeSessionExpired, "The session that "+v.did+" was ended")
	case errors.Is(err, session.ErrPurged):
		return v.withdrawn(errs.CodeSessionExpired,
			"The session that "+v.did+" no longer exists: its row was removed after it ended, so it can no longer be checked")
	case err != nil:
		return unavailable(err)
	case owner != j.ID:
		return v.withdrawn(errs.CodeSessionExpired, "The session that "+v.did+" belongs to another principal")
	}
	return nil
}

// Hold reads the token or the session of j again in tx and holds its row until tx ends (file-transfer.md, R-STOR-018): a batch of the
// delete job asks it in its transaction before it removes anything, so a revocation or a withdrawal that committed before refuses as
// Standing does, and one that comes after waits for the batch's commit. The principal is not read again: its disable and a change of
// its groups keep the bound of the principal cache (R-AUTH-023).
func (s *JobStanding) Hold(ctx context.Context, tx meta.Tx, j authz.JobSubject) error {
	if j.Anonymous || (j.TokenID == "" && j.SessionID == "") {
		return nil // nothing to hold; Standing refused a subject that names no credential
	}
	db, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("auth: the batch's transaction is not one of PostgreSQL")
	}
	if j.TokenID != "" {
		owner, err := token.Held(ctx, db, j.TokenID)
		switch {
		case errors.Is(err, token.ErrRevoked):
			return withdrawn(errs.CodeInvalidToken, "The token that asked for this delete was revoked; the job stopped.")
		case errors.Is(err, token.ErrUnknown):
			return withdrawn(errs.CodeInvalidToken, "The token that asked for this delete no longer exists; the job stopped.")
		case err != nil:
			return unavailable(err)
		case owner != j.ID:
			return withdrawn(errs.CodeInvalidToken, "The token that asked for this delete belongs to another principal; the job stopped.")
		}
		return nil
	}
	owner, err := session.Held(ctx, db, j.SessionID)
	switch {
	case errors.Is(err, session.ErrWithdrawn), errors.Is(err, session.ErrPurged):
		return withdrawn(errs.CodeSessionExpired, "The session that asked for this delete was ended; the job stopped.")
	case err != nil:
		return unavailable(err)
	case owner != j.ID:
		return withdrawn(errs.CodeSessionExpired, "The session that asked for this delete belongs to another principal; the job stopped.")
	}
	return nil
}

func withdrawn(code, detail string) error { return errs.E(errs.Unauthenticated, code, detail) }

// unavailable passes on an error of the stores' own kind and turns any other into a 503, so a store that does not answer fails the
// attempt and never the job.
func unavailable(err error) error {
	if _, ok := errs.As(err); ok {
		return err
	}
	return errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The principal cannot be resolved right now.", errs.WithCause(err))
}

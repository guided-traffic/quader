package authz

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// JobSubject is the subject a job carries for the request that queued it: who asked, with which credential, and on which endpoint,
// but none of what the request was decided with (Q-AUTHZ-260). The job that finishes a large delete (R-STOR-018) decides every batch
// on [JobSubject.Subject] with the [Standing] read at that batch, so a group the principal left, a revoked token and a disabled
// principal narrow or stop the job as they narrow or stop a request. It holds no secret.
type JobSubject struct {
	Anonymous bool           `json:"anonymous,omitempty"`
	Kind      principal.Kind `json:"kind,omitempty"`
	// ID is the principal-table ID; empty when anonymous.
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	// TokenID and SessionID name the credential the request was authenticated with; at most one is set, neither for an anonymous
	// request. They are what the standing is read for.
	TokenID    string `json:"tokenId,omitempty"`
	SessionID  string `json:"sessionId,omitempty"`
	AuthMethod string `json:"authMethod,omitempty"`
	// Endpoint and CacheFill are the request's endpoint and its cache_fill setting: the exposure ceiling stays the request's
	// (R-EP-013, H-166).
	Endpoint  string `json:"endpoint,omitempty"`
	CacheFill bool   `json:"cacheFill,omitempty"`
}

// JobSubjectOf is the job's form of the subject of a request: its identity, its credential and its endpoint. The groups, the token
// scope and the CI bundle are left out; the job reads them again for every batch ([Standing]).
func JobSubjectOf(s Subject) JobSubject {
	return JobSubject{
		Anonymous: s.Anonymous, Kind: s.Kind, ID: s.ID, Name: s.Name,
		TokenID: s.TokenID, SessionID: s.SessionID, AuthMethod: s.AuthMethod,
		Endpoint: s.Endpoint, CacheFill: s.CacheFill,
	}
}

// Standing is what the principal and the credential of a [JobSubject] hold at the moment it was read: the principal's kind and name
// and its groups as they are now (R-AUTHZ-002), and the token's scope and a CI token's frozen bundle as its row holds them. The
// authentication layer reads it and refuses to when the principal is no longer active, is no longer of the job's kind, or the
// credential was withdrawn (Q-AUTHZ-261, Q-AUTHZ-262). A session carries no scope and no bundle.
type Standing struct {
	// Kind and Name are the principal's as the principal table holds them now: a rename reaches the job, so an ownership that is
	// decided by name (R-AUTHZ-018) is decided on the current one. Empty for an anonymous caller.
	Kind   principal.Kind
	Name   string
	Groups []principal.GroupRef
	// External is the user's status as the principal cache derives it now (R-AUTH-044): a flag set or a marked group joined
	// after the request was queued narrows the job as it narrows a request.
	External bool
	Scope    *scope.Scope
	CI       *claims.Frozen
	// TechnicalTokenID is the technical token a service account's token is a secret of (R-AUTH-045): the subject the download limits
	// charge what the job fetches to (usage-and-limits.md R-LIM-001). Empty for every other credential. No decision reads it.
	TechnicalTokenID string
	// CIPrincipals are the triggering users and service accounts a CI token's bundle names, as the principal cache holds them now
	// (Q-AUTH-666): a user disabled after the job was queued bounds its contributions to nothing.
	CIPrincipals []CIPrincipal
}

// Subject is the subject a batch of the job decides on: the identity, credential and endpoint the job carries, with the kind, the
// name, the groups, the scope ceiling and the CI bundle of the standing read for the batch. A CI token's principal set is the
// mappings of its bundle, as for a request (R-AUTHZ-002).
func (j JobSubject) Subject(now Standing) Subject {
	kind, name := j.Kind, j.Name
	if now.Kind != "" {
		kind, name = now.Kind, now.Name
	}
	s := Subject{
		Anonymous: j.Anonymous, Kind: kind, ID: j.ID, Name: name, External: now.External,
		Groups: slices.Clone(now.Groups), Scope: now.Scope, CI: now.CI,
		TokenID: j.TokenID, SessionID: j.SessionID, AuthMethod: j.AuthMethod,
		Endpoint: j.Endpoint, CacheFill: j.CacheFill,
	}
	if now.CI != nil {
		s.Mappings, s.CIPrincipals = slices.Clone(now.CI.Mappings), slices.Clone(now.CIPrincipals)
	}
	return s
}

// Reauthenticator asks again whether the credential a request's subject was authenticated with still stands, for a write whose body
// has arrived, before the write is decided again and commits (R-AUTHZ-015, identity-and-authentication.md Q-AUTH-612): a token
// revoked, a session ended or a principal disabled since the request began refuses with the 401 a new request would get. It returns
// the subject the write is decided on, renewed with the groups and the external status the principal holds now ([Subject.Renewed]).
// The authentication layer implements it (auth.JobStanding); the decision point does not authenticate.
type Reauthenticator interface {
	Reauthenticate(ctx context.Context, s Subject) (Subject, error)
}

// Renewed is s with the groups and the external status its principal holds now, read with its credential at the commit-time re-check
// of a write (R-AUTHZ-002, Q-AUTH-612): a membership ended or an external mark set while the body arrived narrows the write as it
// narrows a new request, and a group joined widens it. What the request was authenticated with and the result does not hold is
// kept in Narrowed, so a refusal it causes names it; renewing a renewed subject keeps the loss counted from the request's start.
func (s Subject) Renewed(groups []principal.GroupRef, external bool) Subject {
	began, wasExternal := s.Groups, s.External
	if s.Narrowed != nil {
		began = append(slices.Clone(s.Groups), s.Narrowed.Left...)
		wasExternal = s.External && !s.Narrowed.External
	}
	var n Narrowing
	for _, g := range began {
		if !slices.ContainsFunc(groups, func(h principal.GroupRef) bool { return h.ID == g.ID }) &&
			!slices.ContainsFunc(n.Left, func(h principal.GroupRef) bool { return h.ID == g.ID }) {
			n.Left = append(n.Left, g)
		}
	}
	n.External = external && !wasExternal
	s.Groups, s.External, s.Narrowed = slices.Clone(groups), external, nil
	if len(n.Left) > 0 || n.External {
		s.Narrowed = &n
	}
	return s
}

// WithCIPrincipals is s with the triggering users and service accounts of its bundle as the commit-time re-check of a write read
// them (Q-AUTH-666): a user disabled while the body arrived bounds the write as it bounds a new request.
func (s Subject) WithCIPrincipals(ps []CIPrincipal) Subject {
	s.CIPrincipals = ps
	return s
}

// began is the subject as the request was authenticated, before [Subject.Renewed]: the groups it left back, the external mark it
// gained taken away.
func (s Subject) began() Subject {
	if s.Narrowed == nil {
		return s
	}
	n := *s.Narrowed
	s.Groups = append(slices.Clone(s.Groups), n.Left...)
	if n.External {
		s.External = false
	}
	s.Narrowed = nil
	return s
}

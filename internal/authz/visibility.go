package authz

import (
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// Level is a visibility level (R-AUTHZ-033), ordered from the most restrictive. A level names who reads a part of a repository
// besides the members of its project and the principals a grant names; it never grants a write, a role, a capability or an
// owner record (R-AUTHZ-033 rule 6).
type Level uint8

// The levels, in the order of the database function visibility_rank.
const (
	// LevelPrivate admits nobody besides members and grants.
	LevelPrivate Level = iota
	// LevelInternal admits every internal subject: every authenticated subject but an external user (R-AUTHZ-030).
	LevelInternal
	// LevelPublic admits every request, also one without a credential (R-AUTHZ-003).
	LevelPublic
)

// ParseLevel reads the name of a level as the API and the database spell it.
func ParseLevel(s string) (Level, bool) {
	switch s {
	case "private":
		return LevelPrivate, true
	case "internal":
		return LevelInternal, true
	case "public":
		return LevelPublic, true
	}
	return LevelPrivate, false
}

// String renders the level as the API and the database spell it; a value outside the order renders as private, the most
// restrictive level.
func (l Level) String() string {
	switch l {
	case LevelInternal:
		return "internal"
	case LevelPublic:
		return "public"
	}
	return "private"
}

// Part is the part of a repository a coordinate reads (R-AUTHZ-034). The zero value is the artifacts, so every existing
// coordinate keeps its meaning.
type Part uint8

// The parts.
const (
	// PartArtifacts is what package clients resolve, install and download, and the documents and searches that describe it.
	PartArtifacts Part = iota
	// PartWiki is the documentation of a repository's packages that quader serves or shows apart from their files.
	PartWiki
)

// String renders the part.
func (p Part) String() string {
	if p == PartWiki {
		return "wiki"
	}
	return "artifacts"
}

// Internal reports R-AUTHZ-030: every authenticated subject - a user (or the break-glass administrator) through a session or
// a personal token, a service account's technical token (of the instance, a project or a repository), a CI token of a private
// issuer - except an external user (its own flag or a group that marks its members external, R-AUTH-044), whose tokens carry the
// status with it. The anonymous subject is not internal, and neither is a Bastion registration, which reads nothing on its own
// credential (Q-AUTHZ-320), nor the token of a public CI issuer (Q-AUTHZ-268 as changed on 2026-12-10). The channel plays no part:
// a request through a Bastion is decided as any other. A CI token whose every contribution is bound to the triggering user is
// internal only while one of them is bound to an active internal user (Q-AUTHZ-423): the bound only narrows, so it can turn the
// status off and never on.
func (s Subject) Internal() bool {
	if s.Anonymous || s.Kind == principal.KindAnonymous || s.External || isSystem(s) || isCertificate(s) || isLink(s) {
		return false // a system subject, the certificate subject and the link subject are never internal or external (R-AUTHZ-002)
	}
	if kindOf(s) == kindCI {
		return s.CI != nil && s.ciInternal() // without its bundle a token holds nothing, no level either (Q-AUTHZ-541)
	}
	return kindOf(s) != kindBastion
}

// ciInternal is Internal for a CI token with its bundle (Q-AUTHZ-423): false for the token of a public issuer (anyone can run a job
// there, Q-AUTHZ-268); otherwise true when a contribution that has not ended and whose writer allows it is unbound, or bound to a user the
// stage read as an active user who is not external. A mapping's end takes its contribution out of the bundle (Q-CI-70); one past its own
// expiry stays in it and does not count (claims.FrozenMapping.ExpiredAt).
func (s Subject) ciInternal() bool {
	if s.CI.PublicIssuer {
		return false
	}
	now := time.Now()
	for _, m := range s.CI.Contributions {
		if m.ExpiredAt(now) || !s.writerInternal(m.Writer, m.WriterWasExternal) {
			continue
		}
		if m.TriggeringUser == nil {
			return true
		}
		if p, ok := s.ciPrincipal(*m.TriggeringUser); ok && p.Active && p.Kind == principal.KindUser && !p.External {
			return true
		}
	}
	return false
}

// writerInternal is Q-AUTHZ-430 for one contribution: the user who last wrote its mapping is not external as the stage read it, was
// not external when it was deleted, and is known to the stage; a mapping that records no writer reads as before. A writer the stage
// did not find was deleted after the exchange, and the contribution reads as external until the token ends: the next exchange
// reads the mapping's row again.
func (s Subject) writerInternal(writer string, wasExternal bool) bool {
	if wasExternal {
		return false
	}
	if writer == "" {
		return true
	}
	p, ok := s.ciPrincipal(writer)
	return ok && !p.External
}

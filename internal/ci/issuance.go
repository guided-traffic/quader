package ci

import (
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// Issuance is the record of one exchange (R-CI-020): the link between a CI token and the verified
// job identity it was issued to, in the normalised roles of R-CI-031. It holds an allowlisted claim snapshot,
// never a token or a hash.
type Issuance struct {
	TokenID      string
	Issuer       string // the issuer's name
	IssuerID     string
	MappingIDs   []string
	MappingNames []string
	JTI          string

	RepositoryID   string
	RepositoryPath string
	TenantID       string
	RunID          string
	JobID          string
	Ref            string
	RefType        string
	RefProtected   *bool
	Event          string
	Environment    string
	SHA            string
	ActorID        string
	ActorLogin     string
	Workflow       string

	Claims map[string]any
	// Grants is the frozen use-time bundle: the same value api_token.ci_context holds (Q-CI-17).
	Grants claims.Frozen
	// Groups are the groups the bundle lists by ID ([claims.Frozen.Groups]) and then the claim groups of R-CI-024 that are not
	// listed as well, marked FromClaim, each once with its name now; a group deleted since has none. The bundle keeps IDs
	// (R-AUTHZ-002), so a reader sees the names only through the read.
	Groups []IssuanceGroup
	// Derived is what the bundle derived from the job's subject besides the claim groups (R-CI-024, Q-CI-107).
	Derived IssuanceDerived
	// ClaimGroupsIgnored are the names groups_from_claim rendered that gave no group, each with its reason (R-CI-024,
	// Q-CI-107); nil when none was ignored and in a project's view. The bundle holds the claim groups that count, by ID.
	ClaimGroupsIgnored *ClaimGroupsIgnored
	RequestedScope     string
	GrantedScope       string
	IssuedAt           time.Time
	ExpiresAt          time.Time
	ClientIP           string
	UserAgent          string

	// RevokedAt is read from the token row, which the record joins; a token row that is gone has none.
	RevokedAt *time.Time
	// State is the state the database computed for the record (Q-CI-52), one of the State constants. The
	// filter ?active= and the representation read the same value.
	State string
}

// IssuanceGroup is a group of an issuance's bundle: its principal ID and its name, empty when the group no longer exists, and
// whether groups_from_claim named it rather than a mapping's list (R-CI-024).
type IssuanceGroup struct {
	ID        string
	Name      string
	FromClaim bool
}

// IssuancePrincipal is a user or a service account of an issuance's bundle: its principal ID and its name now, empty when the
// principal no longer exists.
type IssuancePrincipal struct {
	ID   string
	Name string
}

// IssuanceDerived is what an issuance's bundle froze of the job's subject besides the claim groups (R-CI-024): whether a
// contribution is bound to the triggering user, that user, and the service accounts. A project's view keeps only the bound flag
// of its own contributions and never names the user (Q-CI-107).
type IssuanceDerived struct {
	TriggeringUserBound bool
	// TriggeringUser is the user the first bound contribution is bound to; nil when none is bound, and in a project's view. The
	// contributions of one token come from one job, so they name one user.
	TriggeringUser  *IssuancePrincipal
	ServiceAccounts []IssuancePrincipal
}

// derivedOf is the IssuanceDerived of a bundle, with IDs and without names.
func derivedOf(f claims.Frozen) IssuanceDerived {
	var d IssuanceDerived
	for _, m := range f.Contributions {
		if m.TriggeringUser != nil {
			d.TriggeringUserBound = true
			if d.TriggeringUser == nil {
				d.TriggeringUser = &IssuancePrincipal{ID: *m.TriggeringUser}
			}
		}
		for _, id := range m.ServiceAccounts {
			if !slices.ContainsFunc(d.ServiceAccounts, func(p IssuancePrincipal) bool { return p.ID == id }) {
				d.ServiceAccounts = append(d.ServiceAccounts, IssuancePrincipal{ID: id})
			}
		}
	}
	return d
}

// The states of an issuance record (R-CI-020, Q-CI-52). Only StateActive is active.
const (
	// StateActive: the token row exists, is unrevoked and the record is unexpired.
	StateActive = "active"
	// StateRevoked: the token row carries a revocation.
	StateRevoked = "revoked"
	// StateExpired: the record's expiry has passed (the token row may be deleted by its retention task).
	StateExpired = "expired"
	// StateRemoved: the token row is gone while the record is unexpired, because it went with the principal of
	// a deleted mapping (api_token.principal_id cascades).
	StateRemoved = "removed"
)

// Active reports whether the record's token can still be used: its state is StateActive.
func (i Issuance) Active() bool { return i.State == StateActive }

// IssuanceFilter is the query of GET /api/v1/ci/issuances (R-CI-020), newest first.
type IssuanceFilter struct {
	Issuer         string
	RepositoryID   string
	RepositoryPath string
	RunID          string
	JobID          string
	Mapping        string
	// Active selects unexpired and unrevoked records (true) or the others (false); nil both.
	Active   *bool
	From, To *time.Time
	// Cursor and Limit page the list (R-API-005).
	Cursor string
	Limit  int
}

// IssuancePage is one page of a list.
type IssuancePage struct {
	Items      []Issuance
	NextCursor string
}

// Usage is the usage summary of one record, read from the audit store (R-CI-020). AuditedRequests and LastAuditedAt are of the
// requests the audit log holds: allowed reads are among them only while authz.audit.reads is all (Q-CI-7080).
type Usage struct {
	AuditedRequests  int64
	LastAuditedAt    *time.Time
	PackagesDeployed []string
}

// RevokeFilter selects the tokens of the bulk revoke (R-CI-020): Issuer is required and at least one
// of RepositoryID, RunID, JobID, Mapping.
type RevokeFilter struct {
	Issuer       string
	RepositoryID string
	RunID        string
	JobID        string
	Mapping      string
}

// RevokeCause is the cause a ci.token.revoked event carries (R-CI-020).
type RevokeCause string

// The causes of a revocation of a CI token (R-CI-017).
const (
	CauseMapping RevokeCause = "mapping"
	CauseIssuer  RevokeCause = "issuer"
	CauseBulk    RevokeCause = "bulk"
	CauseSingle  RevokeCause = "single"
	CauseSelf    RevokeCause = "self"
	// CauseContribution names the tokens in which a mapping's disable, delete or narrowing ended that mapping's
	// contribution without revoking the token, because another contribution of the token is live (R-CI-017, Q-CI-70).
	CauseContribution RevokeCause = "contribution"
)

// Revoked is the result of a revocation: the IDs of the tokens it ended, and of the tokens that lost a contribution
// and live on with the others (Ended).
type Revoked struct {
	TokenIDs []string
	Ended    []string
}

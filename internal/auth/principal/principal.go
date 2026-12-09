package principal

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
)

// Kind is the kind of a principal-table row (R-AUTHZ-002). The values match
// httpserver.PrincipalKind.
type Kind string

// The kinds.
const (
	KindUser           Kind = "user"
	KindGroup          Kind = "group"
	KindServiceAccount Kind = "service_account"
	// KindCI is a CI identity mapping row (M4).
	KindCI Kind = "ci"
	// KindBastion is a Bastion registration (R-BAS-004): the owner of Bastion tokens, never a subject of the
	// decision point and never a holder of a grant, role, ownership or membership.
	KindBastion Kind = "bastion"
	// KindAnonymous is the built-in row that is the actor of a request without a credential (R-AUTHZ-003); there is no
	// built-in principal "authenticated" (Q-AUTHZ-263).
	KindAnonymous Kind = "anonymous"
	// KindBreakGlass is the break-glass administrator (R-AUTH-014). It is a user
	// row whose origin is break-glass; it is a separate kind here because
	// authorization treats it differently (R-AUTHZ-010).
	KindBreakGlass Kind = "break_glass"
	// KindSystem is work of the product itself (R-AUTHZ-002): never a row of the principal table, a grant, a role, a
	// membership or an owner record. The system subjects a request carries are vuln-scanner-trivy, the subject of a scan
	// token on the scan listener (R-OCI-037), which the decision point decides by a fixed rule (internal/authz system.go), and
	// malware-scanner-clamav, the subject of a blob token, which its route decides (R-MAL-006).
	KindSystem Kind = "system"
	// KindCertificate is the certificate subject (R-AUTHZ-002, formats/clamav.md R-CLAMAV-010): a request without a token on an
	// endpoint that takes the client certificate its listener verified as a credential. Never a row of the principal table, a grant,
	// a role, a membership or an owner record; its name is the certificate's subject, and the decision point decides it by a fixed
	// rule (internal/authz certificate.go).
	KindCertificate Kind = "certificate"
	// KindLink is the link subject (storage.md R-STOR-113, R-AUTHZ-044): a request on /files/-/<link>/<name>. Never a row of the
	// principal table, a grant, a role, a membership or an owner record; its name is the link's public hint, and the decision point
	// decides it by a fixed rule: read of the one file the link opens (internal/authz link.go).
	KindLink Kind = "link"
)

// Status is the lifecycle state of a principal. Authentication refuses the
// credentials of any principal that is not active; authorization never sees
// them (R-AUTHZ-002).
type Status string

// The statuses.
const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
	StatusLocked   Status = "locked"
)

// Principal is a row of the principal table in the form other packages need.
type Principal struct {
	// ID is the immutable ID.
	ID     string
	Kind   Kind
	Name   string
	Status Status
	// External is the status of a user (R-AUTH-044): its own flag or a group that marks its members external, derived with the
	// groups into the same cache entry; false for the break-glass account and every other kind.
	External bool
}

// GroupRef names a group.
type GroupRef struct {
	ID   string
	Name string
}

// ErrNotFound is returned by a Store when the principal does not exist.
var ErrNotFound = errors.New("principal: not found")

// Store is the read side other packages use. Lookups are answered from the
// replica's auth_principals cache and are invalidated through the change area
// auth (R-AUTH-023); they never go to Valkey.
type Store interface {
	// ByID returns the principal, or ErrNotFound.
	ByID(ctx context.Context, id string) (Principal, error)
	// ByName returns the principal of a kind by its name, or ErrNotFound.
	ByName(ctx context.Context, kind Kind, name string) (Principal, error)
	// Groups returns every group of the principal: local memberships plus the
	// ones synchronized from the identity provider's group claim (R-AUTH-008),
	// resolved when called, never when a token was issued (R-AUTHZ-002).
	Groups(ctx context.Context, id string) ([]GroupRef, error)
}

// GroupClaimState says whether the provider's group claim was usable
// (R-AUTH-008).
type GroupClaimState string

// The states of the group claim.
const (
	// ClaimPresent: the claim was a string or an array of strings, possibly empty.
	ClaimPresent GroupClaimState = ""
	// ClaimAbsent: the claim is in neither the ID token nor userinfo.
	ClaimAbsent GroupClaimState = "absent"
	// ClaimWrongType: the claim has another type.
	ClaimWrongType GroupClaimState = "wrong_type"
	// ClaimOverage: the claim is replaced by an overage marker.
	ClaimOverage GroupClaimState = "overage"
)

// LoginClaims is what an OIDC login hands to the provisioner (R-AUTH-006,
// R-AUTH-007, R-AUTH-008). The login flow has applied the provider's claim
// mapping, the gates that need the raw claims (require_verified_email,
// login_requires_groups) and the group mapping rules; the provisioner applies the
// result to the principal tables. The fields after Groups carry the provider
// policy the provisioner needs (Q-AUTH-21, Q-AUTH-36).
type LoginClaims struct {
	// Provider is the provider ID; Issuer is its issuer and Subject the stable
	// "sub": the pair is the identity key (R-AUTH-007).
	Provider string
	Issuer   string
	Subject  string
	// Username is the mapped username (NFC, lower case, prefix applied).
	Username      string
	Email         string
	EmailVerified bool
	// DisplayName is the user's name for display.
	DisplayName string
	// Groups are the quader group names the provider's mapping rules produced from
	// the group claim (R-AUTH-008); the provisioner makes the user's
	// oidc:<provider> memberships exactly this set.
	Groups []string
	// SkippedGroups are the results of the mapping rules that are no valid group
	// name (R-AUTH-018) and give no membership. user.groups.result_skipped
	// records them when the identity's stored set of them changes to another set
	// that is not empty, not at every sign-in (R-AUTH-008).
	SkippedGroups []string

	// GroupSync is false when group_sync.enabled is off for the provider: the
	// memberships are not touched.
	GroupSync bool
	// ClaimState says whether the group claim was usable. With a missing claim
	// the memberships are cleared, or kept with KeepOnMissing (on_missing_claim);
	// user.groups.claim_missing and user.groups.claim_returned record a change
	// of the identity's stored state of the claim, not every sign-in. The deny
	// policy is the login flow's: it never calls the provisioner.
	ClaimState    GroupClaimState
	KeepOnMissing bool
	// CreateGroups creates a missing target group with origin oidc
	// (group_sync.create_groups).
	CreateGroups bool
	// JIT lets an unknown identity become a user (provider jit).
	JIT bool
	// PublicIssuer is the provider's public_issuer: anyone can obtain an account and choose its name there, so the name alone
	// claims no pending link (R-AUTH-007, Q-AUTH-667).
	PublicIssuer bool
	// SyncUsername renames the user to a changed mapped username (sync_username).
	SyncUsername bool
	// SCIMByClaim is set for a login of auth.scim.login_provider with link_by external_id_claim (R-AUTH-039): the pending link
	// of a SCIM user is claimed by SCIMExternalID, the value of the configured claim, and never by the username.
	SCIMByClaim    bool
	SCIMExternalID string

	// Source is where the login came from, for the audit events.
	Source audit.Source
}

// Provisioner is the seam between the OIDC login flow (package oidc) and the
// principal tables: it creates or updates the user just in time, synchronizes
// groups and records the user.* and user.groups.synced events in its own
// transaction. A refused sign-in is [ErrUsernameTaken], [ErrPendingLinkUnverified],
// [ErrNotProvisioned], [ErrUserDisabled] or [ErrUsernameInvalid]; the login maps each to the reason
// of its failure event and error page. Any other error is a failure of the
// system.
type Provisioner interface {
	SignIn(ctx context.Context, c LoginClaims) (Principal, error)
}

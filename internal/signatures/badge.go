package signatures

// The states of the member signatures of a file and a version (R-SIG-034), and of the badge (R-SIG-009).
const (
	BadgeVerifiedInternal = "verified_internal"
	BadgeVerifiedPublic   = "verified_public"
	BadgeUntrusted        = "untrusted"
	BadgeInvalid          = "invalid"
	BadgeNotChecked       = "not_checked"
	BadgeCheckFailed      = "check_failed"
	BadgeUnsupported      = "unsupported"
	BadgeNone             = "none"
)

// Why a badge is untrusted (R-SIG-009, Q-SIG-8370): the note beside **Signed**.
const (
	UntrustedSignerUnknown = "signer_unknown"
	UntrustedSignerBlocked = "signer_blocked"
	UntrustedExpired       = "expired"
)

// The states of a trust row (R-SIG-008), as internal/signatures/trust names them.
const (
	TrustPublic    = "public"
	TrustInternal  = "internal"
	TrustUntrusted = "untrusted"
	TrustBlocked   = "blocked"
	// TrustExpired is no stored state: a valid signature nobody blocked reads it once the end date its signer set has passed (Notation's
	// signed expiry), whatever anchors know the signer (R-SIG-007, Q-SIG-28240).
	TrustExpired = "expired"
)

// Counted is what the badge rule reads of one signature: its role, its integrity state, its trust state in the reader's scope ("" when
// it has no trust row) and whether that row is stale.
type Counted struct {
	Role  string
	State State
	Trust string
	Stale bool
}

// Verdict is what the badge says of an artifact: its state, why it is untrusted ("" for every other state) and whether a trust row
// that decides it lags a change of anchors (H-1175).
type Verdict struct {
	State           string
	UntrustedReason string
	Stale           bool
}

// Badge is the verdict on an artifact (R-SIG-009, Q-SIG-25): over the signatures of the roles publisher and provenance, in this order,
// one internal is verified_internal, one public verified_public, one untrusted, expired, blocked or no_key untrusted, one invalid invalid;
// otherwise not_checked (pending), check_failed (failed, Q-SIG-36110), unsupported (unsupported, malformed) or none. A registry signature and an attestation never
// decide it. A valid signature whose trust row is not computed yet reads untrusted.
func Badge(sigs []Counted) Verdict {
	v := Verdict{State: BadgeNone}
	var fell []Counted
	for _, c := range sigs {
		if c.Role != RolePublisher && c.Role != RoleProvenance {
			continue
		}
		s := badgeOf(c)
		if s == BadgeUntrusted {
			fell = append(fell, c)
		}
		switch r := badgeRank(s); {
		case r < badgeRank(v.State):
			v.State, v.Stale = s, c.Stale
		case r == badgeRank(v.State):
			v.Stale = v.Stale || c.Stale
		}
	}
	switch v.State {
	case BadgeVerifiedInternal, BadgeVerifiedPublic:
	case BadgeUntrusted:
		v.UntrustedReason = untrustedReason(fell)
	default:
		v.Stale = false
	}
	return v
}

// untrustedReason is why the signatures that make an untrusted badge do not verify it (Q-SIG-8370): expired when each is past the end
// date its signer set, signer_blocked when a block took at least one of them and the date the rest, else signer_unknown: one signer
// nobody knows is what a person can act on.
func untrustedReason(fell []Counted) string {
	reason := UntrustedExpired
	for _, c := range fell {
		switch c.Trust {
		case TrustExpired:
		case TrustBlocked:
			reason = UntrustedSignerBlocked
		default:
			return UntrustedSignerUnknown
		}
	}
	return reason
}

// badgeRank orders the states of the rule of R-SIG-009: the lower wins.
func badgeRank(s string) int {
	switch s {
	case BadgeVerifiedInternal:
		return 0
	case BadgeVerifiedPublic:
		return 1
	case BadgeUntrusted:
		return 2
	case BadgeInvalid:
		return 3
	case BadgeNotChecked:
		return 4
	case BadgeCheckFailed:
		return 5
	case BadgeUnsupported:
		return 6
	}
	return 7
}

// badgeOf is the state one signature would give the artifact alone.
func badgeOf(c Counted) string {
	switch c.State {
	case StateValid:
		switch c.Trust {
		case TrustInternal:
			return BadgeVerifiedInternal
		case TrustPublic:
			return BadgeVerifiedPublic
		}
		return BadgeUntrusted
	case StateNoKey:
		return BadgeUntrusted
	case StateInvalid:
		return BadgeInvalid
	case StatePending:
		return BadgeNotChecked
	case StateFailed:
		return BadgeCheckFailed
	case StateUnsupported, StateMalformed:
		return BadgeUnsupported
	}
	return BadgeNone
}

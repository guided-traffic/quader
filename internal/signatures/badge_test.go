package signatures

import "testing"

// TestR_SIG_009_TheBadgeIsTheBestCountingSignature: the rule of R-SIG-009 as a table of signature sets to the badge (Q-SIG-25).
func TestR_SIG_009_TheBadgeIsTheBestCountingSignature(t *testing.T) {
	pub := signedBy
	cases := []struct {
		name  string
		sigs  []Counted
		want  string
		stale bool
	}{
		{"empty", nil, BadgeNone, false},
		{"one pending", []Counted{pub(StatePending, "")}, BadgeNotChecked, false},
		{"one failed", []Counted{pub(StateFailed, "")}, BadgeCheckFailed, false},
		{"one failed and one pending", []Counted{pub(StateFailed, ""), pub(StatePending, "")}, BadgeNotChecked, false},
		{"one unsupported and one failed", []Counted{pub(StateUnsupported, ""), pub(StateFailed, "")}, BadgeCheckFailed, false},
		{"one unsupported", []Counted{pub(StateUnsupported, "")}, BadgeUnsupported, false},
		{"one malformed", []Counted{pub(StateMalformed, "")}, BadgeUnsupported, false},
		{"one invalid", []Counted{pub(StateInvalid, "")}, BadgeInvalid, false},
		{"one invalid and one public", []Counted{pub(StateInvalid, ""), pub(StateValid, TrustPublic)}, BadgeVerifiedPublic, false},
		{"one public and one internal", []Counted{pub(StateValid, TrustPublic), pub(StateValid, TrustInternal)}, BadgeVerifiedInternal, false},
		{"one registry only", []Counted{{Role: RoleRegistry, State: StateValid, Trust: TrustPublic}}, BadgeNone, false},
		{"one attestation only", []Counted{{Role: RoleAttestation, State: StateValid, Trust: TrustInternal}}, BadgeNone, false},
		{"one blocked", []Counted{pub(StateValid, TrustBlocked)}, BadgeUntrusted, false},
		{"one expired", []Counted{pub(StateValid, TrustExpired)}, BadgeUntrusted, false},
		{"one expired and one public", []Counted{pub(StateValid, TrustExpired), pub(StateValid, TrustPublic)}, BadgeVerifiedPublic, false},
		{"one no_key", []Counted{pub(StateNoKey, TrustUntrusted)}, BadgeUntrusted, false},
		{"one valid without its trust row", []Counted{pub(StateValid, "")}, BadgeUntrusted, false},
		{"provenance counts", []Counted{{Role: RoleProvenance, State: StateValid, Trust: TrustInternal}}, BadgeVerifiedInternal, false},
		{"invalid beats pending", []Counted{pub(StatePending, ""), pub(StateInvalid, "")}, BadgeInvalid, false},
		{"a stale deciding row", []Counted{{Role: RolePublisher, State: StateValid, Trust: TrustInternal, Stale: true}}, BadgeVerifiedInternal, true},
		{"a stale row that does not decide", []Counted{pub(StateValid, TrustInternal), {Role: RolePublisher, State: StateValid, Trust: TrustPublic, Stale: true}}, BadgeVerifiedInternal, false},
	}
	for _, c := range cases {
		got := Badge(c.sigs)
		if got.State != c.want || got.Stale != c.stale {
			t.Errorf("%s: Badge = %s, stale %v; want %s, stale %v", c.name, got.State, got.Stale, c.want, c.stale)
		}
	}
}

// TestR_SIG_009_AnUntrustedBadgeSaysWhy: the reason beside untrusted as a table, and none beside any other state (Q-SIG-8370).
func TestR_SIG_009_AnUntrustedBadgeSaysWhy(t *testing.T) {
	expired, blocked := signedBy(StateValid, TrustExpired), signedBy(StateValid, TrustBlocked)
	unknown := signedBy(StateValid, TrustUntrusted)
	for _, c := range []struct {
		name string
		sigs []Counted
		want string
	}{
		{"one expired", []Counted{expired}, UntrustedExpired},
		{"one blocked", []Counted{blocked}, UntrustedSignerBlocked},
		{"one blocked without a key", []Counted{signedBy(StateNoKey, TrustBlocked)}, UntrustedSignerBlocked},
		{"a blocked one beside an expired one", []Counted{expired, blocked}, UntrustedSignerBlocked},
		{"an unknown one beside an expired one", []Counted{expired, unknown}, UntrustedSignerUnknown},
		{"an unknown one beside a blocked one", []Counted{unknown, blocked}, UntrustedSignerUnknown},
		{"no key", []Counted{signedBy(StateNoKey, "")}, UntrustedSignerUnknown},
		{"no trust row yet", []Counted{signedBy(StateValid, "")}, UntrustedSignerUnknown},
		{"an invalid one beside an expired one", []Counted{signedBy(StateInvalid, ""), expired}, UntrustedExpired},
		{"a registry's of an unknown key beside an expired one", []Counted{{Role: RoleRegistry, State: StateNoKey}, expired}, UntrustedExpired},
		{"a verified one beside an expired one", []Counted{expired, signedBy(StateValid, TrustPublic)}, ""},
		{"one invalid", []Counted{signedBy(StateInvalid, "")}, ""},
		{"none", nil, ""},
	} {
		if got := Badge(c.sigs).UntrustedReason; got != c.want {
			t.Errorf("%s: the reason is %q, want %q", c.name, got, c.want)
		}
	}
}

// signedBy is a publisher's signature in an integrity state under a trust state.
func signedBy(state State, trust string) Counted {
	return Counted{Role: RolePublisher, State: state, Trust: trust}
}

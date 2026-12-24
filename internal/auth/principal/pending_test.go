package principal

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_007_APendingLinkAtAPublicIssuerNeedsAVerifiedEqualAddress: at a private issuer the name claims a pending link; at a
// public one only a login with email_verified true and the stored address does (Q-AUTH-667). The case of the
// domain's ASCII letters means nothing; every other character of the address is compared as written.
func TestR_AUTH_007_APendingLinkAtAPublicIssuerNeedsAVerifiedEqualAddress(t *testing.T) {
	login := func(public, verified bool, email string) LoginClaims {
		return LoginClaims{PublicIssuer: public, EmailVerified: verified, Email: email}
	}
	cases := []struct {
		name   string
		c      LoginClaims
		stored string
		want   bool
	}{
		{"private issuer, another unverified address", login(false, false, "mallory@elsewhere.example"), "carla@corp.example", true},
		{"public issuer, another unverified address", login(true, false, "mallory@elsewhere.example"), "carla@corp.example", false},
		{"public issuer, the address unverified", login(true, false, "carla@corp.example"), "carla@corp.example", false},
		{"public issuer, another verified address", login(true, true, "mallory@elsewhere.example"), "carla@corp.example", false},
		{"public issuer, the verified address", login(true, true, "carla@corp.example"), "carla@corp.example", true},
		{"public issuer, the domain in other case", login(true, true, "carla@CORP.Example"), "carla@corp.example", true},
		{"public issuer, a domain with the other sigma", login(true, true, "a@σοφος.example"), "a@σοφοσ.example", false},
		{"public issuer, a domain with a capital outside ASCII", login(true, true, "carla@Ölmann.example"), "carla@ölmann.example", false},
		{"public issuer, the same domain outside ASCII", login(true, true, "carla@ölmann.Example"), "carla@ölmann.example", true},
		{"public issuer, the local part in other case", login(true, true, "Carla@corp.example"), "carla@corp.example", false},
		{"public issuer, no stored address", login(true, true, "carla@corp.example"), "", false},
		{"public issuer, no address in the login", login(true, true, ""), "", false},
	}
	for _, c := range cases {
		if got := pendingClaimable(c.c, c.stored); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	for _, bad := range []string{"carla", "@corp.example", "carla@", ""} {
		if SameAddress(bad, bad) {
			t.Errorf("%q names a mailbox", bad)
		}
	}
}

// TestR_AUTH_016_APendingLinkAtAPublicIssuerNeedsAnAddressOrASubject: a new user with a pending link at a public issuer and no
// address answers 422 subject_or_email_required before anything is written; an address, a subject or a private issuer passes.
func TestR_AUTH_016_APendingLinkAtAPublicIssuerNeedsAnAddressOrASubject(t *testing.T) {
	public := PendingIdentity{Provider: "gitlab", Issuer: "https://gitlab.com", PublicIssuer: true}
	e, ok := errs.As(NewManager(ManagerOptions{}).checkNewUser(NewUser{Name: "carla", Identities: []PendingIdentity{public}}))
	if !ok || e.Status() != 422 || e.Code != errs.CodeSubjectOrEmailRequired || e.Fields[0].Pointer != "/email" {
		t.Fatalf("%+v", e)
	}
	withSubject := public
	withSubject.Subject = "4711"
	private := PendingIdentity{Provider: "corp", Issuer: "https://idp.example.com"}
	for _, ok := range []NewUser{
		{Name: "carla", Email: "carla@corp.example", Identities: []PendingIdentity{public}},
		{Name: "carla", Identities: []PendingIdentity{withSubject}},
		{Name: "carla", Identities: []PendingIdentity{private}},
	} {
		if err := checkPublicLinks(ok.Email, ok.Identities); err != nil {
			t.Errorf("%+v: %v", ok, err)
		}
	}
}

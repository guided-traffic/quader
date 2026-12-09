//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_007_APendingLinkAtAPublicIssuerIsNotClaimedByTheName: at a public issuer, where anyone chooses a username, the login
// whose name matches a pre-provisioned user but whose subject is another and whose address is another and unverified claims nothing
// and leaves the stored address; the login with the verified stored address claims the link; a subject the administrator gave links
// at once, so the login of that subject is the user's and the subject cannot be given to a second user (Q-AUTH-667). At a private
// issuer the name claims, as TestR_AUTH_007_JustInTimeProvisioning shows.
func TestR_AUTH_007_APendingLinkAtAPublicIssuerIsNotClaimedByTheName(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	const issuer = "https://accounts.example.com"
	public := func(name, sub string, mut ...func(*principal.LoginClaims)) principal.LoginClaims {
		return claims(name, sub, append([]func(*principal.LoginClaims){func(c *principal.LoginClaims) {
			c.Provider, c.Issuer, c.PublicIssuer, c.JIT = "open", issuer, true, false
		}}, mut...)...)
	}
	create := func(name, email, subject string) principal.User {
		t.Helper()
		u, err := a.manager.CreateUser(ctx, admin, principal.NewUser{
			Name: name, Email: email, EmailVerified: email != "",
			Identities: []principal.PendingIdentity{{Provider: "open", Issuer: issuer, Subject: subject, PublicIssuer: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}

	carla := create("carla", "carla@corp.example", "")
	_, err := a.provisioner.SignIn(ctx, public("carla", "sub-mallory", func(c *principal.LoginClaims) {
		c.Email, c.EmailVerified = "mallory@elsewhere.example", false
	}))
	if !errors.Is(err, principal.ErrUsernameTaken) {
		t.Fatalf("the name alone claimed the link: %v", err)
	}
	if u, _ := a.manager.GetUser(ctx, "carla"); u.Identities[0].Linked || u.Email != "carla@corp.example" || !u.EmailVerified {
		t.Fatalf("%+v", u)
	}

	p, err := a.provisioner.SignIn(ctx, public("carla", "sub-carla", func(c *principal.LoginClaims) { c.Email = "carla@CORP.example" }))
	if err != nil || p.ID != carla.ID {
		t.Fatalf("the verified address did not claim the link: %+v %v", p, err)
	}

	dora := create("dora", "", "sub-dora")
	if !dora.Identities[0].Linked {
		t.Fatalf("%+v", dora)
	}
	p, err = a.provisioner.SignIn(ctx, public("dora.renamed", "sub-dora", func(c *principal.LoginClaims) { c.Email, c.EmailVerified = "", false }))
	if err != nil || p.ID != dora.ID {
		t.Fatalf("the subject did not sign the user in: %+v %v", p, err)
	}
	_, err = a.manager.CreateUser(ctx, admin, principal.NewUser{
		Name: "eve", Identities: []principal.PendingIdentity{{Provider: "open", Issuer: issuer, Subject: "sub-dora"}},
	})
	if pe, ok := errs.As(err); !ok || pe.Code != errs.CodeIdentityAlreadyLinked {
		t.Fatalf("a linked subject was given to a second user: %v", err)
	}
	if _, err := a.manager.GetUser(ctx, "eve"); err == nil {
		t.Fatal("the refused create left the user")
	}

	// A patch that takes the address of a user with a public pending link is refused in its transaction.
	create("finn", "finn@corp.example", "")
	none := ""
	_, err = a.manager.UpdateUser(ctx, admin, "finn", principal.UserPatch{Email: &none, PublicProviders: []string{"open"}, Expected: errs.AnyRevision})
	if pe, ok := errs.As(err); !ok || pe.Code != errs.CodeSubjectOrEmailRequired {
		t.Fatalf("the address of a public pending link was taken: %v", err)
	}
	if u, _ := a.manager.GetUser(ctx, "finn"); u.Email != "finn@corp.example" {
		t.Fatalf("%+v", u)
	}
}

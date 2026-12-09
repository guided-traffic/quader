//go:build integration

package identity

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_007_APendingLinkAtAPublicIssuerIsNotClaimedByTheName: at a public issuer, where anyone chooses a username, the login
// whose name matches a pre-provisioned user but whose subject is another and whose address is another and unverified claims nothing,
// leaves the stored address and fails with a reason of its own (Q-AUTH-671); the login with the verified stored address claims the
// link; a subject the administrator gave links at once, at the create or by a patch of the pending user, so the login of that
// subject is the user's and the subject cannot be given to a second user (Q-AUTH-667, Q-AUTH-671). At a private issuer the name
// claims, as TestR_AUTH_007_JustInTimeProvisioning shows.
func TestR_AUTH_007_APendingLinkAtAPublicIssuerIsNotClaimedByTheName(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead, auditDB: true})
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
	if !errors.Is(err, principal.ErrPendingLinkUnverified) {
		t.Fatalf("the name alone claimed the link, or the refusal is not the pending link's: %v", err)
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

	// Q-AUTH-671: a patch with the subject links the pending user without creating it again; the pending link it replaced is in the
	// journal entry, so a replay cannot bring back the link by the address. The same subject again changes nothing; a subject of
	// another user, or another subject for a linked identity, is refused and leaves the pending link.
	gina := create("gina", "gina@corp.example", "")
	link := func(name, sub string) error {
		ids := []principal.PendingIdentity{{Provider: "open", Issuer: issuer, Subject: sub, PublicIssuer: true}}
		_, err := a.manager.UpdateUser(ctx, admin, name, principal.UserPatch{Identities: &ids, PublicProviders: []string{"open"}, Expected: errs.AnyRevision})
		return err
	}
	if err := link("gina", "sub-gina"); err != nil {
		t.Fatal(err)
	}
	if u, _ := a.manager.GetUser(ctx, "gina"); !u.Identities[0].Linked {
		t.Fatalf("the patch did not link: %+v", u)
	}
	if got := e.outboxEntries("user.updated"); !slices.Equal(names(got[len(got)-1]["pendingLinksRemoved"]), []string{"open"}) {
		t.Fatalf("the replaced pending link is not in the entry: %v", got)
	}
	p, err = a.provisioner.SignIn(ctx, public("gina", "sub-gina", func(c *principal.LoginClaims) { c.Email, c.EmailVerified = "", false }))
	if err != nil || p.ID != gina.ID {
		t.Fatalf("the linked subject did not sign the user in: %+v %v", p, err)
	}
	if err := link("gina", "sub-gina"); err != nil {
		t.Fatalf("the same subject again: %v", err)
	}
	create("hugo", "hugo@corp.example", "")
	for _, c := range []struct{ name, sub string }{{"hugo", "sub-dora"}, {"carla", "sub-other"}} {
		err := link(c.name, c.sub)
		if pe, ok := errs.As(err); !ok || pe.Code != errs.CodeIdentityAlreadyLinked || pe.Fields[0].Pointer != "/identities/0/subject" {
			t.Fatalf("%s took %s: %v", c.name, c.sub, err)
		}
	}
	if u, _ := a.manager.GetUser(ctx, "hugo"); len(u.Identities) != 1 || u.Identities[0].Linked {
		t.Fatalf("the refused patch changed the pending link: %+v", u)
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

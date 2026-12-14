package registrytoken

import (
	"errors"
	"testing"
	"time"
)

// xetRequest is a Xet read of the model acme/tiny for the PAT of patClaims.
func xetRequest() XetRequest {
	c := patClaims()
	return XetRequest{
		PrincipalKind: c.PrincipalKind, PrincipalID: c.PrincipalID, Binding: c.Binding, Endpoint: "default",
		Repo: webRepo, Model: "acme/tiny", Access: XetRead,
	}
}

// TestR_HF_029_AXetTokenIsARegistryTokenOfItsOwnKind (formats/huggingface.md R-HF-029, Q-HF-69): a Xet token is a registry token whose
// readable claims are a, exp, g and x alone, with one grant entry, the model with pull for a read and push for an upload; it lives 900 s
// whatever oci.token_lifetime says, never past the Quader token it narrows, and none is issued for a token that expires within the second;
// the verifier reads the kind and holds its span to 900 s. Unit tier, microseconds; no data.
func TestR_HF_029_AXetTokenIsARegistryTokenOfItsOwnKind(t *testing.T) {
	s := signerFor(t, time.Minute, "k1", keyFile(t, t.TempDir(), "k1", 1))
	tok, exp, err := s.IssueXet(xetRequest(), t0.Add(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Equal(t0.Add(XetLifetime)) {
		t.Errorf("expires %s, want 900 s after the second of issue", exp)
	}
	_, readable, _ := readablePart(t, payloadOf(t, tok))
	for k := range readable {
		if k != "a" && k != "exp" && k != "g" && k != "x" {
			t.Errorf("the readable claims name %q", k)
		}
	}
	if string(readable["x"]) != "true" {
		t.Errorf("the claim x is %s", readable["x"])
	}
	c, err := s.Verify(tok, "default", t0.Add(899*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	want := Entry{Repo: webRepo, Name: "acme/tiny", Actions: Pull}
	if !c.Xet || len(c.Grant.Entries) != 1 || c.Grant.Entries[0] != want || c.PrincipalID != xetRequest().PrincipalID ||
		c.Binding.TokenID != xetRequest().Binding.TokenID {
		t.Fatalf("claims %+v", c)
	}
	if _, err := s.Verify(tok, "default", t0.Add(XetLifetime)); !errors.Is(err, ErrExpired) {
		t.Errorf("at its end: %v", err)
	}

	up := xetRequest()
	up.Access = XetWrite
	tok, _, err = s.IssueXet(up, t0)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := s.Verify(tok, "default", t0); err != nil || c.Grant.Entries[0].Actions != Push {
		t.Errorf("an upload's token: %+v %v", c, err)
	}

	narrowed := xetRequest()
	end := t0.Add(2*time.Minute + 700*time.Millisecond)
	narrowed.NarrowedExpiresAt = &end
	if _, exp, err := s.IssueXet(narrowed, t0); err != nil || !exp.Equal(t0.Add(2*time.Minute)) {
		t.Errorf("narrowed: %s %v", exp, err)
	}
	soon := t0.Add(400 * time.Millisecond)
	narrowed.NarrowedExpiresAt = &soon
	if _, _, err := s.IssueXet(narrowed, t0); !errors.Is(err, ErrLifetime) {
		t.Errorf("a Quader token that expires within the second: %v", err)
	}
	bad := xetRequest()
	bad.Access = 0
	if _, _, err := s.IssueXet(bad, t0); !errors.Is(err, ErrXetAccess) {
		t.Errorf("no access: %v", err)
	}

	anon := XetRequest{Anonymous: true, Endpoint: "default", Repo: webRepo, Model: "acme/tiny", Access: XetRead, PrincipalID: "ignored"}
	tok, _, err = s.IssueXet(anon, t0)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := s.Verify(tok, "default", t0); err != nil || !c.Anonymous || c.PrincipalID != "" || !c.Xet {
		t.Errorf("anonymous: %+v %v", c, err)
	}
}

// TestR_HF_029_AXetTokenOutsideItsRuleIsRefused: claims of the kind Xet with two entries, pull and push, the catalog, a system subject,
// a span above 900 s or push for an anonymous caller (an upload always has a writer) are refused at issue and, forged with a valid signature, at verification; a span of 900 s is above what
// oci.token_lifetime allows another registry token (R-HF-029, Q-HF-69). Unit tier, microseconds; no data.
func TestR_HF_029_AXetTokenOutsideItsRuleIsRefused(t *testing.T) {
	s := signerFor(t, time.Minute, "k1", keyFile(t, t.TempDir(), "k1", 1))
	base := func() Claims {
		c := patClaims()
		c.Xet, c.ExpiresAt = true, t0.Add(XetLifetime)
		c.Grant.Entries[0].Actions = Pull
		return c
	}
	if _, err := s.Issue(base()); err != nil {
		t.Fatalf("the rule's own claims: %v", err)
	}
	plain := patClaims()
	plain.ExpiresAt = t0.Add(XetLifetime)
	if _, err := s.Issue(plain); !errors.Is(err, ErrLifetime) {
		t.Errorf("a registry token of 900 s on a signer of one minute: %v", err)
	}
	for name, edit := range map[string]func(c *Claims){
		"two entries": func(c *Claims) {
			c.Grant.Entries = append(c.Grant.Entries, Entry{Repo: webRepo, Name: "other", Actions: Pull})
		},
		"pull and push": func(c *Claims) { c.Grant.Entries[0].Actions = Pull | Push },
		"delete":        func(c *Claims) { c.Grant.Entries[0].Actions = Delete },
		"no entry":      func(c *Claims) { c.Grant.Entries = nil },
		"the catalog":   func(c *Claims) { c.Grant.Catalog = true },
		"a system":      func(c *Claims) { c.System = ScanSubject },
		"901 s":         func(c *Claims) { c.ExpiresAt = t0.Add(XetLifetime + time.Second) },
		"anonymous push": func(c *Claims) {
			*c = Claims{Anonymous: true, Xet: true, Endpoint: "default", IssuedAt: t0, ExpiresAt: t0.Add(time.Minute), Grant: c.Grant}
			c.Grant.Entries[0].Actions = Push
		},
	} {
		c := base()
		edit(&c)
		if _, err := s.Issue(c); err == nil {
			t.Errorf("%s: issued", name)
		}
		if _, err := s.Verify(forge(t, s, c), "default", t0.Add(time.Second)); err == nil {
			t.Errorf("%s: verified", name)
		}
	}
}

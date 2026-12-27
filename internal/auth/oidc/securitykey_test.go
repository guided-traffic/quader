package oidc

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/oidc/securitykeytest"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The second factor of the local administrator without a database (R-AUTH-048): the verification of an assertion against the
// declared keys, the sealed challenge cookie and the refusals that cost no lockout count and no verification slot. The sign-in over
// several replicas, the claim of a challenge and the end of a removed key's sessions are in test/integration/login.

const (
	keyRPID   = "quader.example.com"
	keyOrigin = "https://quader.example.com"
)

func assertion(a securitykeytest.Assertion) *SecurityKeyAssertion {
	return &SecurityKeyAssertion{CredentialID: a.CredentialID, ClientDataJSON: a.ClientDataJSON, AuthenticatorData: a.AuthenticatorData, Signature: a.Signature}
}

func verifierFor(t *testing.T, auths map[string]*securitykeytest.Authenticator) *keyVerifier {
	t.Helper()
	cfg := config.AuthBreakGlass{}
	for name, a := range auths {
		cfg.SecurityKeys = append(cfg.SecurityKeys, a.Declared(name))
	}
	keys, err := cfg.ParsedSecurityKeys()
	if err != nil {
		t.Fatal(err)
	}
	return newKeyVerifier(keyRPID, keys)
}

func TestR_AUTH_048_AnAssertionOfADeclaredKeyIsVerified(t *testing.T) {
	auths := map[string]*securitykeytest.Authenticator{}
	for _, alg := range []string{config.SecurityKeyES256, config.SecurityKeyEdDSA, config.SecurityKeyRS256} {
		a, err := securitykeytest.New(alg)
		if err != nil {
			t.Fatal(err)
		}
		auths["key-"+alg] = a
	}
	v := verifierFor(t, auths)
	challenge := make([]byte, challengeSize)
	_, _ = rand.Read(challenge)

	for name, a := range auths {
		t.Run("R-AUTH-048 a "+a.Algorithm+" assertion for the challenge, the origin and the RP ID names its key", func(t *testing.T) {
			got, err := a.Assert(challenge, keyRPID, keyOrigin, nil)
			if err != nil {
				t.Fatal(err)
			}
			key, refusal := v.verify(assertion(got), challenge, keyOrigin)
			if refusal != nil || key.name != name || !bytes.Equal(key.credentialID, a.CredentialID) || key.signCount != 1 {
				t.Fatalf("key %+v refusal %v, want %q with its credential and the counter 1", key, refusal, name)
			}
		})
	}

	es := auths["key-"+config.SecurityKeyES256]
	other := make([]byte, challengeSize)
	_, _ = rand.Read(other)
	for _, tc := range []struct {
		name, check string
		mut         func(*securitykeytest.Ceremony)
		origin      string
	}{
		{"another origin than the request's", keyCheckOrigin, func(c *securitykeytest.Ceremony) { c.Origin = "https://evil.example.com" }, ""},
		{"a cross-origin ceremony", keyCheckOrigin, func(c *securitykeytest.Ceremony) { c.CrossOrigin = true }, ""},
		{"another relying party", keyCheckRPID, func(c *securitykeytest.Ceremony) { c.RPID = "evil.example.com" }, ""},
		{"a registration's client data (webauthn.create)", keyCheckType, func(c *securitykeytest.Ceremony) { c.Type = "webauthn.create" }, ""},
		{"no user presence", keyCheckPresence, func(c *securitykeytest.Ceremony) { c.Flags = 0x04 }, ""},
		{"another challenge than the cookie's", keyCheckChallenge, func(c *securitykeytest.Ceremony) { c.Challenge = other }, ""},
		{"a signature of another key", keyCheckSignature, func(c *securitykeytest.Ceremony) { c.Signer = es.Other() }, ""},
		{"an undeclared credential", keyCheckUnknown, func(c *securitykeytest.Ceremony) { c.CredentialID = []byte("not-declared") }, ""},
		{"the right assertion at an additional base URL's origin", keyCheckOrigin, nil, "https://artifacts.example.org"},
	} {
		t.Run("R-AUTH-048 refused: "+tc.name, func(t *testing.T) {
			got, err := es.Assert(challenge, keyRPID, keyOrigin, tc.mut)
			if err != nil {
				t.Fatal(err)
			}
			origin := keyOrigin
			if tc.origin != "" {
				origin = tc.origin
			}
			if _, refusal := v.verify(assertion(got), challenge, origin); refusal == nil || refusal.check != tc.check {
				t.Fatalf("refusal %v, want the check %s", refusal, tc.check)
			}
		})
	}

	t.Run("R-AUTH-048 refused: a member that is not base64url, and no assertion at all", func(t *testing.T) {
		got, _ := es.Assert(challenge, keyRPID, keyOrigin, nil)
		got.Signature = "not base64url!"
		if _, refusal := v.verify(assertion(got), challenge, keyOrigin); refusal == nil || refusal.check != keyCheckMalformed {
			t.Fatalf("refusal %v", refusal)
		}
		if _, refusal := v.verify(nil, challenge, keyOrigin); refusal == nil || refusal.check != keyCheckMissing {
			t.Fatalf("refusal %v", refusal)
		}
	})

	t.Run("R-AUTH-048 user verification is not required: an assertion with UP and UV signs in, and so does one with UP alone", func(t *testing.T) {
		got, _ := es.Assert(challenge, keyRPID, keyOrigin, func(c *securitykeytest.Ceremony) { c.Flags = 0x05 })
		if _, refusal := v.verify(assertion(got), challenge, keyOrigin); refusal != nil {
			t.Fatal(refusal)
		}
	})

	t.Run("R-AUTH-048 the challenge lists the declared credentials as base64url", func(t *testing.T) {
		ids := v.credentialIDs()
		if len(ids) != 3 {
			t.Fatalf("%v", ids)
		}
		for _, id := range ids {
			if _, err := base64.RawURLEncoding.DecodeString(id); err != nil {
				t.Fatalf("%q: %v", id, err)
			}
		}
	})
}

func ring(t *testing.T, id string) *secrets.KeyRing {
	t.Helper()
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	file := filepath.Join(t.TempDir(), id+".key")
	if err := os.WriteFile(file, []byte(base64.StdEncoding.EncodeToString(key)), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{file}, ActiveKeyID: id})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestR_AUTH_048_TheChallengeTravelsSealedInItsCookie(t *testing.T) {
	cs, err := newChallengeSealer(ring(t, "k1"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	challenge, sealed, err := cs.newChallenge(now)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("R-AUTH-048 the cookie opens to its challenge until it expires two minutes later", func(t *testing.T) {
		got, expires, refusal := cs.open(sealed, now.Add(ChallengeTTL-time.Second))
		if refusal != nil || string(got) != string(challenge) || !expires.Equal(now.Add(ChallengeTTL)) {
			t.Fatalf("%x %s %v", got, expires, refusal)
		}
		if _, _, refusal := cs.open(sealed, now.Add(ChallengeTTL)); refusal == nil || refusal.check != keyCheckChallenge {
			t.Fatalf("an expired challenge opened: %v", refusal)
		}
	})

	t.Run("R-AUTH-048 a forged, foreign or missing cookie is refused", func(t *testing.T) {
		raw := []byte(sealed)
		raw[len(raw)-3] ^= 'A' ^ 'B'
		other, _ := newChallengeSealer(ring(t, "k1"))
		_, foreign, _ := other.newChallenge(now)
		for name, v := range map[string]string{
			"tampered": string(raw), "of another key ring": foreign, "empty": "", "without a key ID": "abc", "of an unknown key": "k9:" + sealed[3:],
		} {
			if _, _, refusal := cs.open(v, now); refusal == nil || refusal.check != keyCheckChallenge {
				t.Errorf("%s: %v", name, refusal)
			}
		}
	})

	t.Run("R-AUTH-048 the cookie is Secure, HttpOnly, SameSite=Strict, scoped to /auth/local/ and lives two minutes", func(t *testing.T) {
		c := challengeCookie(sealed)
		if c.Name != "__Secure-qdr_local_challenge" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode ||
			c.Path != "/auth/local/" || c.MaxAge != 120 || c.Domain != "" {
			t.Fatalf("%+v", c)
		}
		if cl := ClearingChallengeCookie(); cl.MaxAge != -1 || cl.Path != c.Path || cl.Name != c.Name {
			t.Fatalf("%+v", cl)
		}
	})
}

func TestR_AUTH_048_RPID(t *testing.T) {
	for in, want := range map[string]string{
		"https://Quader.Example.com":       "quader.example.com",
		"https://quader.example.com:8443/": "quader.example.com",
		"https://localhost:8443":           "localhost",
		"":                                 "",
	} {
		if got := RPID(in); got != want {
			t.Errorf("RPID(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR_AUTH_048_ARefusedKeyCostsNoStatementNoSlotAndNoCount: a sign-in whose second factor fails is refused before the attempt is
// reserved and before a verification slot is taken (Q-AUTH-617). The break-glass account here has no database (a statement would
// panic) and its only slot is taken (a verification would wait 1 s and answer 503): the refusals still answer 401 at once.
func TestR_AUTH_048_ARefusedKeyCostsNoStatementNoSlotAndNoCount(t *testing.T) {
	a, err := securitykeytest.New(config.SecurityKeyES256)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := newChallengeSealer(ring(t, "k1"))
	if err != nil {
		t.Fatal(err)
	}
	spy := &eventSpy{}
	s := &Service{o: Options{Audit: spy, Now: func() time.Time { return time.Unix(1_800_000_000, 0) }}}
	b := &BreakGlass{
		s: s, cfg: config.AuthBreakGlass{Username: "admin"}, slots: make(chan struct{}, 1), log: slog.New(slog.DiscardHandler),
		keys: verifierFor(t, map[string]*securitykeytest.Authenticator{"safe-a": a}), challenges: cs,
	}
	b.slots <- struct{}{}
	challenge, sealed, _ := cs.newChallenge(s.now())
	wrong, _ := a.Assert(challenge, keyRPID, keyOrigin, func(c *securitykeytest.Ceremony) { c.Signer = a.Other() })

	for _, tc := range []struct {
		name, code, check string
		in                LocalLoginInput
	}{
		{"no assertion", errs.CodeSecurityKeyRequired, keyCheckMissing, LocalLoginInput{Username: "admin", Challenge: sealed, Origin: keyOrigin}},
		{"no challenge cookie", errs.CodeInvalidCredentials, keyCheckChallenge, LocalLoginInput{Username: "admin", SecurityKey: assertion(wrong), Origin: keyOrigin}},
		{"a wrong signature", errs.CodeInvalidCredentials, keyCheckSignature, LocalLoginInput{Username: "admin", SecurityKey: assertion(wrong), Challenge: sealed, Origin: keyOrigin}},
	} {
		t.Run("R-AUTH-048 "+tc.name+" answers 401 "+tc.code+" at once", func(t *testing.T) {
			spy.events = nil
			start := time.Now()
			_, err := b.checkKey(context.Background(), tc.in)
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Unauthenticated || e.Code != tc.code {
				t.Fatalf("%v", err)
			}
			if took := time.Since(start); took > slotWait/2 {
				t.Fatalf("took %s: the refusal waited for a verification slot", took)
			}
			if len(spy.events) != 1 || spy.events[0].Type != audit.EventAuthBreakGlassLogin || spy.events[0].Outcome != audit.Failure {
				t.Fatalf("events %+v", spy.events)
			}
			d := string(spy.events[0].Details)
			if !strings.Contains(d, `"factor":"security_key"`) || !strings.Contains(d, `"check":"`+tc.check+`"`) {
				t.Fatalf("details %s", d)
			}
		})
	}

	t.Run("R-AUTH-048 the answer to a wrong key is the answer to a wrong password", func(t *testing.T) {
		_, keyErr := b.checkKey(context.Background(), LocalLoginInput{Username: "admin", SecurityKey: assertion(wrong), Challenge: sealed, Origin: keyOrigin})
		ke, _ := errs.As(keyErr)
		pe, _ := errs.As(b.invalid())
		if ke.Code != pe.Code || ke.Detail != pe.Detail || ke.Kind != pe.Kind {
			t.Fatalf("key %+v, password %+v", ke, pe)
		}
	})

	t.Run("R-AUTH-048 a counter that did not grow marks the key, counts and refuses nothing", func(t *testing.T) {
		reg := prometheus.NewRegistry()
		m, err := principal.NewMetrics(reg)
		if err != nil {
			t.Fatal(err)
		}
		cb := &BreakGlass{s: &Service{m: m}, log: slog.New(slog.DiscardHandler)}
		stalled := func() float64 {
			mfs, _ := reg.Gather()
			for _, mf := range mfs {
				if mf.GetName() == "quader_auth_security_key_counter_stalled_total" {
					return mf.GetMetric()[0].GetCounter().GetValue()
				}
			}
			t.Fatal("the counter has no series before the first stalled key: the alert would miss it")
			return 0
		}
		key := usedKey{name: "safe-a", signCount: 8}
		if cb.noteCounter(&key, true); key.stalled || stalled() != 0 {
			t.Fatalf("%+v, %v counted: a grown counter", key, stalled())
		}
		if cb.noteCounter(&key, false); !key.stalled || stalled() != 1 {
			t.Fatalf("%+v, %v counted: a counter that did not grow", key, stalled())
		}
	})

	t.Run("R-AUTH-048 without a declared key the second factor passes with no key", func(t *testing.T) {
		plain := &BreakGlass{s: s, cfg: config.AuthBreakGlass{Username: "admin"}}
		if key, err := plain.checkKey(context.Background(), LocalLoginInput{Username: "admin"}); key.name != "" || err != nil {
			t.Fatalf("%+v %v", key, err)
		}
		if _, err := s.LocalChallenge(); err == nil {
			t.Fatal("a challenge without a declared key")
		} else if e, _ := errs.As(err); e.Code != errs.CodeSecurityKeyNotDeclared || e.Kind != errs.Conflict {
			t.Fatalf("%v", err)
		}
	})
}

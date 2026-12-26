package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/qname"
)

// R-OCI-005: named in the test name by WP3 once /v2/ is mounted and the grant check runs.
func TestTheRegistryGrantCrossesTheSeam(t *testing.T) {
	repo := qname.Repo{Project: "web", Key: "docker-local"}
	exp := time.Date(2026, 11, 8, 10, 5, 0, 0, time.UTC)
	grant := &registrytoken.Grant{Entries: []registrytoken.Entry{{Repo: repo, Name: "app", Actions: registrytoken.Pull | registrytoken.Delete}}, Catalog: true}

	t.Run("a registry token of a principal keeps its quader token's facts and gains the grant", func(t *testing.T) {
		p := principalFromResult(auth.Result{
			Principal:  principal.Principal{ID: "u1", Kind: principal.KindUser, Name: "alice"},
			Credential: auth.Credential{Method: auth.MethodBearer, TokenID: "t1", TokenType: "pat", ExpiresAt: &exp, Registry: grant},
		})
		g := p.Credential.Registry
		if p.Credential.TokenID != "t1" || g == nil || !g.Catalog || !g.Allows(repo, "app", "pull") || !g.Allows(repo, "app", "delete") ||
			g.Allows(repo, "app", "push") || g.Allows(repo, "other", "pull") {
			t.Fatalf("principal %+v grant %+v", p, g)
		}
	})
	t.Run("an anonymous registry token stays anonymous and keeps its grant", func(t *testing.T) {
		res := auth.Result{Anonymous: true, Credential: auth.Credential{Method: auth.MethodBearer, ExpiresAt: &exp, Registry: &registrytoken.Grant{}}}
		p := principalFromResult(res)
		if !p.Anonymous || p.Credential.Registry == nil || p.Credential.Registry.Allows(repo, "app", "pull") {
			t.Fatalf("principal %+v", p)
		}
	})
	t.Run("every other credential has no grant: nil, not an empty one", func(t *testing.T) {
		if p := principalFromResult(auth.Result{Credential: auth.Credential{Method: auth.MethodBasic, TokenID: "t1"}}); p.Credential.Registry != nil {
			t.Fatal("a direct credential carries a grant")
		}
		if p := principalFromResult(auth.Result{Anonymous: true}); p.Credential.Registry != nil {
			t.Fatal("a request without a credential carries a grant")
		}
		var none *registrytoken.Grant
		if registryGrant(none, nil) != nil {
			t.Fatal("a nil grant converted to one")
		}
	})
}

// TestR_EP_021_TheTokensHashCrossesTheSeamAndRendersNothing: the hash of a presented token's secret, which a download grant of the
// request is bound to, reaches the format host, and no print or JSON document of the principal shows it; a credential without a token
// holds none.
func TestR_EP_021_TheTokensHashCrossesTheSeamAndRendersNothing(t *testing.T) {
	sum := [32]byte{0xab, 0xcd, 0xef, 31: 0xab}
	p := principalFromResult(auth.Result{Credential: auth.Credential{Method: auth.MethodBearer, TokenID: "t1", TokenType: "pat", SecretSHA256: sum}})
	if got, ok := p.Credential.TokenHash.Sum(); !ok || got != sum {
		t.Fatalf("the hash at the edge: %x %v", got, ok)
	}
	doc, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{fmt.Sprintf("%v", p), fmt.Sprintf("%+v", p), fmt.Sprintf("%#v", p), string(doc)} {
		if low := strings.ToLower(out); strings.Contains(low, "abcdef") || strings.Contains(low, "171") || strings.Contains(low, "0xab") {
			t.Errorf("the principal renders its token's hash: %s", out)
		}
	}
	if _, ok := principalFromResult(auth.Result{Credential: auth.Credential{Method: auth.MethodSession, SessionID: "s1"}}).Credential.TokenHash.Sum(); ok {
		t.Error("a session carries a token's hash")
	}
}

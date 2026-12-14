package iface_test

import (
	"crypto/sha256"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_BAS_021_TheAskForASourceHasOneSpelling: the ask for a route's source (Q-BAS-570) is written as "max-size=<n>" and read back;
// a size below 1 writes nothing, and every other spelling, a second value and a size out of range read as no ask.
func TestR_BAS_021_TheAskForASourceHasOneSpelling(t *testing.T) {
	h := http.Header{}
	iface.SourceAsk{MaxSize: 2 << 30}.Set(h)
	if got, ok := iface.SourceAskFrom(h); !ok || got.MaxSize != 2<<30 || h.Get(iface.HeaderSource) != "max-size=2147483648" {
		t.Fatalf("round trip: %+v %v %q", got, ok, h.Get(iface.HeaderSource))
	}
	none := http.Header{}
	iface.SourceAsk{}.Set(none)
	if len(none) != 0 {
		t.Fatalf("a size of 0 wrote %v", none)
	}
	for _, v := range [][]string{
		{"max-size=0"},
		{"max-size=-1"},
		{"max-size=01"},
		{"max-size="},
		{"max-size= 1"},
		{"Max-Size=1"},
		{"1"},
		{"max-size=99999999999999999999"},
		{"max-size=1", "max-size=2"},
	} {
		if got, ok := iface.SourceAskFrom(http.Header{iface.HeaderSource: v}); ok {
			t.Errorf("%q reads as %+v", v, got)
		}
	}
}

// TestR_BAS_052_AXetTokenIsReadAsTheTokenServiceWritesIt: RegistryTokenXet reads the claim x of a Xet token from the real encoder
// (R-HF-029, Q-BAS-570); a registry token of the token service, an anonymous one and forged claims without x, with x false or of
// another payload version read as no Xet token.
func TestR_BAS_052_AXetTokenIsReadAsTheTokenServiceWritesIt(t *testing.T) {
	s := issuer(t)
	tok, _, err := s.IssueXet(registrytoken.XetRequest{
		PrincipalKind: "user", PrincipalID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Endpoint: "default",
		Binding: registrytoken.Binding{TokenID: "0192f0c4-0000-7000-8000-000000000001", TokenType: "pat", SecretSHA256: sha256.Sum256([]byte("qdr_pat_x"))},
		Repo:    qname.Repo{Project: "web", Key: "hf-local"}, Model: "acme/tiny", Access: registrytoken.XetRead,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !iface.RegistryTokenWellFormed(tok) || !iface.RegistryTokenXet(tok) {
		t.Fatal("the token service's Xet token is not read as one")
	}
	user, anonymous := tokens(t)
	for name, tok := range map[string]string{
		"a registry token":   user,
		"an anonymous token": anonymous,
		"no x":               forged(`3:k1:{"exp":1893456000}:-`),
		"x false":            forged(`3:k1:{"x":false}:-`),
		"x no boolean":       forged(`3:k1:{"x":"yes"}:-`),
		"payload version 2":  forged(`2:k1:{"x":true}:-`),
	} {
		if iface.RegistryTokenXet(tok) {
			t.Errorf("%s reads as a Xet token", name)
		}
	}
	if !iface.RegistryTokenXet(forged(`3:k1:{"x":true}:-`)) {
		t.Error("forged claims with x true read as no Xet token: the Bastion forwards them, the main installation refuses their MAC")
	}
}

package repository

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// TestR_HEX_016_ARemotesKeysAreRequiredAndRead: a Hex remote without a key of its upstream, or with one that does not read, is refused at
// the member's pointer, the missing one with a code of its own; hex.pm's root keys, one RSA key and both together are taken. A connection test needs no key, a local repository's
// member is not checked. One upstream's keys made for the test.
func TestR_HEX_016_ARemotesKeysAreRequiredAndRead(t *testing.T) {
	const blank = `{"upstreamRootKeys":" ","upstreamPublicKey":""}`
	quoted := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	// ofBits is an RSA key of that many bits: only the size is judged, no key here signs.
	ofBits := func(bits uint) string {
		n := new(big.Int).Lsh(big.NewInt(1), bits-1)
		der := x509.MarshalPKCS1PublicKey(&rsa.PublicKey{N: n.SetBit(n, 0, 1), E: 65537})
		return `{"upstreamPublicKey":` + quoted(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: der}))) + `}`
	}
	root, public := quoted(registry.HexPMRootKeysPEM()), quoted(hextest.NewSigner().PublicKeyPEM())
	codeOf := func(member string) string {
		if member == "" || member == blank {
			return errs.CodeHexUpstreamKeyRequired
		}
		if member == ofBits(2047) {
			return errs.ReasonWeakKey.String()
		}
		return errs.ReasonPublicKey.String()
	}
	check := func(class Class, member string, probe bool) []string {
		d := &Document{Class: class, Format: hexFormat, probeOnly: probe}
		if member != "" {
			d.Hex = json.RawMessage(member)
		}
		v := &validation{}
		validateHex(v, catalog.Entry{ID: hexFormat}, d)
		var at []string
		for _, f := range v.fields {
			if want := codeOf(member); f.Rule() != want {
				t.Errorf("%s: the code %s", member, f.Code)
			}
			at = append(at, f.Pointer)
		}
		return at
	}
	for _, c := range []struct{ what, member, want string }{
		{"no member", "", hexPublicKeyPointer},
		{"blank keys", blank, hexPublicKeyPointer},
		{"root keys that do not read", `{"upstreamRootKeys":"a key"}`, hexRootKeysPointer},
		{"an RSA key among the root keys", `{"upstreamRootKeys":` + public + `}`, hexRootKeysPointer},
		{"root keys as the public key", `{"upstreamPublicKey":` + root + `}`, hexPublicKeyPointer},
		{"hex.pm's root keys", `{"upstreamRootKeys":` + root + `}`, ""},
		{"one RSA key", `{"upstreamPublicKey":` + public + `}`, ""},
		{"an RSA key of 2047 bits", ofBits(2047), hexPublicKeyPointer},
		{"an RSA key of 8192 bits", ofBits(8192), ""},
		{"an RSA key of 8193 bits", ofBits(8193), hexPublicKeyPointer},
		{"both", `{"upstreamRootKeys":` + root + `,"upstreamPublicKey":` + public + `}`, ""},
	} {
		if got := check(Remote, c.member, false); len(got) > 1 || c.want != "" && (len(got) != 1 || got[0] != c.want) || c.want == "" && len(got) != 0 {
			t.Errorf("%s: refused at %v, want %q", c.what, got, c.want)
		}
	}
	if got := check(Remote, "", true); len(got) != 0 {
		t.Errorf("a connection test without a key: refused at %v", got)
	}
	if got := check(Local, `{"upstreamRootKeys":"a key"}`, false); len(got) != 0 {
		t.Errorf("a local repository: refused at %v", got)
	}
}

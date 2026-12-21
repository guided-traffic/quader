package repokeys

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// noKeyType fails when s is, or holds in a field reflection reaches, a private key: the method set is Public and Sign alone, no
// assertion to a key type holds, and every field is a public key or a function.
func noKeyType(t *testing.T, s crypto.Signer) {
	t.Helper()
	switch s.(type) {
	case *rsa.PrivateKey, *ecdsa.PrivateKey, ed25519.PrivateKey, *ed25519.PrivateKey:
		t.Fatalf("the signer is the key type %T", s)
	}
	if _, ok := s.(interface{ Equal(crypto.PrivateKey) bool }); ok {
		t.Fatal("the signer has a private key's Equal")
	}
	typ := reflect.TypeOf(s)
	var methods []string
	for i := range typ.NumMethod() {
		methods = append(methods, typ.Method(i).Name)
	}
	if strings.Join(methods, ",") != "Public,Sign" {
		t.Fatalf("the signer's methods are %v, want Public and Sign", methods)
	}
	v := reflect.ValueOf(s).Elem()
	for i := range v.NumField() {
		f := v.Field(i)
		switch {
		case f.Kind() == reflect.Func:
		case f.Kind() == reflect.Interface && !f.IsNil():
			switch f.Elem().Type() {
			case reflect.TypeFor[*rsa.PublicKey](), reflect.TypeFor[*ecdsa.PublicKey](), reflect.TypeFor[ed25519.PublicKey]():
			default:
				t.Fatalf("the field %s holds a %s", v.Type().Field(i).Name, f.Elem().Type())
			}
		default:
			t.Fatalf("the field %s is a %s", v.Type().Field(i).Name, f.Type())
		}
	}
}

// TestR_REPO_080_AnOpenedKeyIsHandedOutAsASignerThatIsNoKeyType: Opaque of an RSA, an ECDSA and an Ed25519 key is no key type, prints no
// private number, and signs as the key does: byte for byte where the algorithm is deterministic (RSA PKCS #1 v1.5, Ed25519), verified for
// ECDSA. Keys made in the test (one RSA key of 2048 bits); well under a second.
func TestR_REPO_080_AnOpenedKeyIsHandedOutAsASignerThatIsNoKeyType(t *testing.T) {
	rk := rsaKey(t, 2048)
	ek, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, dk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	eb, err := ek.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("an index"))
	for _, c := range []struct {
		name   string
		key    crypto.Signer
		secret string
		msg    []byte
		opts   crypto.SignerOpts
		same   bool
	}{
		{"rsa", rk, rk.D.String(), digest[:], crypto.SHA256, true},
		{"ecdsa", ek, hex.EncodeToString(eb), digest[:], crypto.SHA256, false},
		{"ed25519", dk, hex.EncodeToString(dk.Seed()), []byte("an index"), crypto.Hash(0), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := Opaque(c.key)
			noKeyType(t, s)
			if !reflect.DeepEqual(s.Public(), c.key.Public()) {
				t.Fatal("the public part differs from the key's")
			}
			for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%d"} {
				if out := fmt.Sprintf(verb, s); strings.Contains(out, c.secret) {
					t.Fatalf("%s prints the private key: %s", verb, out)
				}
			}
			got, err := s.Sign(rand.Reader, c.msg, c.opts)
			if err != nil {
				t.Fatal(err)
			}
			want, err := c.key.Sign(rand.Reader, c.msg, c.opts)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case c.same && !bytes.Equal(got, want):
				t.Fatal("the signature differs from the key's own")
			case !c.same && !ecdsa.VerifyASN1(&ek.PublicKey, c.msg, got):
				t.Fatal("the signature does not verify with the key's public part")
			}
		})
	}
	if Opaque(nil) != nil {
		t.Error("Opaque(nil) is not nil")
	}
}

// TestR_REPO_080_OpenRSASignerReadsTheSecretAndClearsIt: the custody's secret of an RSA key (PKCS #8 PEM) opens as a signer that is no
// key type and signs as the key does; the secret is zero afterwards, also when it is refused (an ECDSA key, no PEM). Milliseconds beside
// the key of the test above.
func TestR_REPO_080_OpenRSASignerReadsTheSecretAndClearsIt(t *testing.T) {
	rk := rsaKey(t, 2048)
	secretOf := func(k any) []byte {
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	}
	secret := secretOf(rk)
	s, err := OpenRSASigner(secret)
	if err != nil {
		t.Fatal(err)
	}
	noKeyType(t, s)
	if !bytes.Equal(secret, make([]byte, len(secret))) {
		t.Error("the secret was not cleared")
	}
	digest := sha256.Sum256([]byte("an index"))
	got, err := s.Sign(rand.Reader, digest[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := rsa.SignPKCS1v15(nil, rk, crypto.SHA256, digest[:]); !bytes.Equal(got, want) {
		t.Error("the signature differs from the key's own")
	}
	ek, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{"an ECDSA key": secretOf(ek), "no PEM": []byte("not a key")} {
		if _, err := OpenRSASigner(bad); err == nil {
			t.Errorf("%s: opened", name)
		}
		if !bytes.Equal(bad, make([]byte, len(bad))) {
			t.Errorf("%s: the secret was not cleared", name)
		}
	}
}

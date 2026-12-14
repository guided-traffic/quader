package clientcerts

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// issued is a certificate generated for a test: its DER form and its key.
type issued struct {
	der []byte
	key crypto.Signer
}

func (c issued) certPEM() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.der}))
}

func pkcs8(t *testing.T, k crypto.Signer) string {
	t.Helper()
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b}))
}

// issue creates a certificate for cn with key, signed by parent (nil: self-signed).
func issue(t *testing.T, cn string, key crypto.Signer, parent *issued, ca bool) issued {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2027, 6, 30, 12, 0, 0, 0, time.UTC),
		IsCA: ca, BasicConstraintsValid: ca, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	signer, parentCert := key, tmpl
	if parent != nil {
		p, err := x509.ParseCertificate(parent.der)
		if err != nil {
			t.Fatal(err)
		}
		signer, parentCert = parent.key, p
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parentCert, key.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	return issued{der: der, key: key}
}

func ecKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// codeOf is the problem code and the first field's pointer and code of err.
func codeOf(t *testing.T, err error) string {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("not an errs.Error: %v", err)
	}
	if len(e.Fields) == 0 {
		return e.Code
	}
	return e.Code + " " + e.Fields[0].Pointer + " " + e.Fields[0].Code
}

// TestR_REPO_034_AnUploadIsAChainAndItsUnencryptedKey: the three key forms are read, the chain keeps its order without the key, the
// facts are the leaf's, and every bundle that is not one leaf-first chain with its one unencrypted key is refused with the code that
// says why.
func TestR_REPO_034_AnUploadIsAChainAndItsUnencryptedKey(t *testing.T) {
	ca := issue(t, "Test CA", ecKey(t), nil, true)
	leafEC := issue(t, "quader-client", ecKey(t), &ca, false)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	leafRSA := issue(t, "quader-rsa", rsaKey, &ca, false)
	ecDER, err := x509.MarshalECPrivateKey(leafEC.key.(*ecdsa.PrivateKey))
	if err != nil {
		t.Fatal(err)
	}
	sec1 := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: ecDER}))
	pkcs1 := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)}))

	t.Run("the three key forms, the chain in its order and the leaf's facts", func(t *testing.T) {
		for name, bundle := range map[string]string{
			"PKCS #8": leafEC.certPEM() + ca.certPEM() + pkcs8(t, leafEC.key),
			"SEC 1":   sec1 + leafEC.certPEM() + ca.certPEM(),
			"PKCS #1": leafRSA.certPEM() + ca.certPEM() + pkcs1,
		} {
			b, err := ParseBundle([]byte(bundle), "/pem/value")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			leaf := leafEC
			if name == "PKCS #1" {
				leaf = leafRSA
			}
			sum := sha256.Sum256(leaf.der)
			if b.Leaf.Fingerprint != hex.EncodeToString(sum[:]) || b.Leaf.Issuer != "CN=Test CA" ||
				!b.Leaf.NotAfter.Equal(time.Date(2027, 6, 30, 12, 0, 0, 0, time.UTC)) {
				t.Fatalf("%s: facts %+v", name, b.Leaf)
			}
			if string(b.ChainPEM) != leaf.certPEM()+ca.certPEM() || strings.Contains(string(b.ChainPEM), "PRIVATE") {
				t.Fatalf("%s: chain %q", name, b.ChainPEM)
			}
			if !strings.Contains(string(b.KeyPEM), "PRIVATE KEY") {
				t.Fatalf("%s: key %q", name, b.KeyPEM)
			}
		}
	})

	encrypted := string(pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte{1, 2, 3}}))
	legacy := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Headers: map[string]string{
		"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-256-CBC,00112233445566778899AABBCCDDEEFF",
	}, Bytes: []byte{1, 2, 3}}))
	var eleven strings.Builder
	for range MaxChain + 1 {
		eleven.WriteString(ca.certPEM())
	}
	refused := []struct{ name, bundle, want string }{
		{"a PKCS #8 key with a password", leafEC.certPEM() + encrypted, "encrypted_key_unsupported /pem/value encrypted_key_unsupported"},
		{"a traditional key with a password", leafRSA.certPEM() + legacy, "encrypted_key_unsupported /pem/value encrypted_key_unsupported"},
		{"the key of another certificate", leafEC.certPEM() + pkcs1, "key_mismatch /pem/value key_mismatch"},
		{"the CA first", ca.certPEM() + leafEC.certPEM() + pkcs8(t, leafEC.key), "key_mismatch /pem/value key_mismatch"},
		{"no certificate", pkcs8(t, leafEC.key), "validation_failed /pem/value invalid_certificate"},
		{"no key", leafEC.certPEM(), "validation_failed /pem/value invalid_certificate"},
		{"two keys", leafEC.certPEM() + pkcs8(t, leafEC.key) + sec1, "validation_failed /pem/value invalid_certificate"},
		{"more certificates than a chain", eleven.String() + pkcs8(t, ca.key), "validation_failed /pem/value invalid_certificate"},
		{"another PEM block", leafEC.certPEM() + pkcs8(t, leafEC.key) + "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n", "validation_failed /pem/value invalid_certificate"},
		{"not PEM at all", "hello", "validation_failed /pem/value invalid_certificate"},
		{"more than the bound", leafEC.certPEM() + pkcs8(t, leafEC.key) + strings.Repeat("#", MaxPEMBytes), "validation_failed /pem/value invalid_certificate"},
	}
	for _, c := range refused {
		_, err := ParseBundle([]byte(c.bundle), "/pem/value")
		if err == nil {
			t.Errorf("%s: accepted", c.name)
			continue
		}
		if got := codeOf(t, err); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}

	for name, ok := range map[string]bool{"partner-ca.2027": true, "a": true, "Upper": false, "-lead": false, "": false, strings.Repeat("a", 65): false} {
		if err := validateName(name); (err == nil) != ok {
			t.Errorf("name %q: %v", name, err)
		}
	}
}

// TestR_REPO_034_ACertificateNamesTheHostsItGoesTo: the hosts of a new certificate are required, at most MaxHosts, each a host pattern
// in the spelling of extraHosts, kept in lower case and once each (Q-REPO-593). Unit tier, no I/O.
func TestR_REPO_034_ACertificateNamesTheHostsItGoesTo(t *testing.T) {
	got, err := checkHosts([]string{" Registry.Partner.Example ", "*.cdn.partner.example", "registry.partner.example", "10.0.0.7"})
	if err != nil || strings.Join(got, ",") != "registry.partner.example,*.cdn.partner.example,10.0.0.7" {
		t.Fatalf("got %v %v", got, err)
	}
	many := make([]string, MaxHosts+1)
	for i := range many {
		many[i] = "h" + strings.Repeat("x", i) + ".example"
	}
	for name, tc := range map[string]struct {
		in      []string
		pointer string
		code    string
	}{
		"none":            {nil, "/hosts", "required"},
		"too many":        {many, "/hosts", "too_many"},
		"a port":          {[]string{"registry.partner.example:8443"}, "/hosts/0", "invalid_pattern"},
		"a path":          {[]string{"ok.example", "registry.partner.example/v2"}, "/hosts/1", "invalid_pattern"},
		"a broken class":  {[]string{"[a-.example"}, "/hosts/0", "invalid_pattern"},
		"an empty string": {[]string{" "}, "/hosts/0", "invalid_pattern"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := checkHosts(tc.in)
			var e *errs.Error
			if !errors.As(err, &e) || len(e.Fields) == 0 || e.Fields[0].Pointer != tc.pointer || e.Fields[0].Code != tc.code {
				t.Fatalf("got %v", err)
			}
		})
	}
}

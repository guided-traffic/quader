package config

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"testing"
)

// spki is the base64 of a public key's SubjectPublicKeyInfo, as the registration page writes it.
func spki(t *testing.T, pub crypto.PublicKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func keyEntry(name, id, pub string) string {
	return fmt.Sprintf("      - name: %s\n        credential_id: %s\n        public_key: %s\n", name, id, pub)
}

func TestR_AUTH_048_TheSecurityKeysAreValidated(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ec384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	ed, _, _ := ed25519.GenerateKey(rand.Reader)
	rsa2048, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsa1024, _ := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec // G403: the key the rule refuses
	const base = "server:\n  base_url: https://quader.example.com\nauth:\n  break_glass:\n    enabled: true\n    password_file: /x\n    security_keys:\n"

	t.Run("R-AUTH-048 P-256, Ed25519 and RSA 2048 keys load, each with the algorithm its type decides", func(t *testing.T) {
		y := base + keyEntry("safe-a", "AAEC", spki(t, &ec.PublicKey)) + keyEntry("phone", "AwQF", spki(t, ed)) +
			keyEntry("old-token", "BgcI", spki(t, &rsa2048.PublicKey))
		l, err := loadLogin(t, y)
		if err != nil {
			t.Fatal(err)
		}
		bg := l.Config.Auth.BreakGlass
		keys, err := bg.ParsedSecurityKeys()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, k := range keys {
			got = append(got, k.Name+"="+k.Algorithm+fmt.Sprintf("/%x", k.CredentialID))
		}
		if strings.Join(got, ",") != "safe-a=ES256/000102,phone=EdDSA/030405,old-token=RS256/060708" ||
			strings.Join(bg.SecurityKeyNames(), ",") != "safe-a,phone,old-token" {
			t.Fatal(got)
		}
	})

	t.Run("R-AUTH-048 the default is no key", func(t *testing.T) {
		l, err := loadLogin(t, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(l.Config.Auth.BreakGlass.SecurityKeys) != 0 {
			t.Fatalf("%+v", l.Config.Auth.BreakGlass.SecurityKeys)
		}
	})

	var seventeen strings.Builder
	for i := range 17 {
		seventeen.WriteString(keyEntry(fmt.Sprintf("k%d", i), base64.RawURLEncoding.EncodeToString([]byte{byte(i)}), spki(t, ed)))
	}
	for _, c := range []struct{ name, yaml, want string }{
		{"an RSA key below 2048 bits", base + keyEntry("weak", "AAEC", spki(t, &rsa1024.PublicKey)), "security_keys[0] (weak) public_key is an RSA key of 1024 bits"},
		{
			"an RSA key above 8192 bits", base + keyEntry("large", "AAEC", spki(t, &rsa.PublicKey{N: new(big.Int).SetBit(big.NewInt(1), 8192, 1), E: 65537})),
			"security_keys[0] (large) public_key is an RSA key of 8193 bits; at most 8192 are admitted",
		},
		{"an ECDSA key on P-384", base + keyEntry("p384", "AAEC", spki(t, &ec384.PublicKey)), "only P-256 (ES256) is admitted"},
		{"a public key that is no SubjectPublicKeyInfo", base + keyEntry("junk", "AAEC", "bm90IGEga2V5"), "public_key is not a SubjectPublicKeyInfo"},
		{"a name outside the rule", base + keyEntry("Safe_A", "AAEC", spki(t, ed)), `security_keys[0] (Safe_A).name "Safe_A" must match`},
		{"a name used twice", base + keyEntry("safe", "AAEC", spki(t, ed)) + keyEntry("safe", "AwQF", spki(t, ed)), `"safe" is the name of security_keys[0] too`},
		{"a credential declared twice", base + keyEntry("a", "AAEC", spki(t, ed)) + keyEntry("b", "AAEC", spki(t, ed)), "security_keys[1] (b).credential_id is the credential ID of security_keys[0] too"},
		{"a credential ID that is not base64url", base + keyEntry("a", "'a+b/c'", spki(t, ed)), "credential_id is not base64url"},
		{"more than 16 keys", base + seventeen.String(), "declares 17 keys; at most 16"},
		{"keys without server.base_url", strings.Replace(base, "server:\n  base_url: https://quader.example.com\n", "", 1) + keyEntry("a", "AAEC", spki(t, ed)), "auth.break_glass.security_keys need server.base_url"},
	} {
		t.Run("R-AUTH-048 "+c.name+" stops the load and names the key", func(t *testing.T) {
			_, err := loadLogin(t, c.yaml)
			if err == nil || !strings.Contains(strings.Join(issuesOf(t, err), "\n"), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}

	t.Run("R-AUTH-048 the list comes from the environment as JSON", func(t *testing.T) {
		l, err := loadLogin(t, "server:\n  base_url: https://quader.example.com\n",
			`QUADER_AUTH_BREAK_GLASS_SECURITY_KEYS=[{"name":"safe-a","credential_id":"AAEC","public_key":"`+spki(t, ed)+`"}]`)
		if err != nil {
			t.Fatal(err)
		}
		if k := l.Config.Auth.BreakGlass.SecurityKeys; len(k) != 1 || k[0].Name != "safe-a" {
			t.Fatalf("%+v", k)
		}
	})
}

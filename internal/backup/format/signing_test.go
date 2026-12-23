package format

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// signedID is the backup of sampleManifest.
const signedID ID = "20261028T020000Z-7f3a"

func seedKey(t *testing.T, b byte) *SigningKey {
	t.Helper()
	k, err := ParseSigningKey(bytes.Repeat([]byte{b}, signingSeed))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func trust(t *testing.T, keys ...*SigningKey) *TrustedKeys {
	t.Helper()
	var lines []string
	for _, k := range keys {
		lines = append(lines, k.Public().String())
	}
	trusted, err := ParseTrustedKeys(lines)
	if err != nil {
		t.Fatal(err)
	}
	return trusted
}

func TestR_BAK_033_TheSigningKeyRoundTrips(t *testing.T) {
	k, err := GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "signing.key")
	if err := os.WriteFile(path, k.KeyFile(), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := LoadSigningKey(path)
	if err != nil || !again.Public().equal(k.Public()) || again.Public().ID() != k.Public().ID() {
		t.Fatalf("the key file gives another key: %v", err)
	}
	pub, err := ParsePublicKey(k.Public().String() + "\n")
	if err != nil || !pub.equal(k.Public()) || pub.ID() != k.Public().ID() {
		t.Fatalf("the public line gives another key: %v", err)
	}
	// 64 bytes of a secret generator are a key as they are, white space at the ends included.
	raw := bytes.Repeat([]byte{'\n'}, signingSeed)
	if _, err := ParseSigningKey(raw); err != nil {
		t.Fatalf("64 raw bytes: %v", err)
	}
	// The identifier and the derivation of both keys are part of the format: another value would refuse every backup made before.
	if got := seedKey(t, 7).Public().ID(); got != "bk-874863730f33a7c2" {
		t.Fatalf("the key of a fixed seed has the identifier %s", got)
	}
}

func TestR_BAK_033_AMalformedKeyIsRefusedWithoutShowingIt(t *testing.T) {
	k := seedKey(t, 7)
	line := strings.TrimSpace(string(k.KeyFile()))
	secret := strings.TrimPrefix(line, signingKeyPrefix)
	for name, in := range map[string]string{
		"empty": "", "a cut line": line[:len(line)-8], "without the prefix": secret, "no base64": signingKeyPrefix + "§" + secret,
		"65 bytes": strings.Repeat("x", signingSeed+1), "a public key": k.Public().String(),
	} {
		_, err := ParseSigningKey([]byte(in))
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), secret[:16]) {
			t.Errorf("%s: the error shows the key: %v", name, err)
		}
	}
	pub := k.Public().String()
	for name, in := range map[string]string{"empty": "", "a cut line": pub[:200], "a cut line of whole base64 groups": pub[:len(pub)-8], "no base64": publicKeyPrefix + "§"} {
		if _, err := ParseTrustedKeys([]string{pub, in}); err == nil || !strings.HasPrefix(err.Error(), "element 1: ") {
			t.Errorf("trusted key, %s: %v", name, err)
		}
	}
	// The mistake that leaks: the private line pasted where the public one belongs.
	if _, err := ParseTrustedKeys([]string{line}); err == nil || !strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), secret[:16]) {
		t.Errorf("a private key as a trusted one: %v", err)
	}
	if ids := trust(t, k, k).IDs(); len(ids) != 1 {
		t.Errorf("a key listed twice counts %d times", len(ids))
	}
	big := filepath.Join(t.TempDir(), "big")
	if err := os.WriteFile(big, make([]byte, maxSigningKeyFile+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSigningKey(big); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("a large file: %v", err)
	}
}

func TestR_BAK_033_ASigningKeyRendersNothing(t *testing.T) {
	k := seedKey(t, 'A')
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("x", "key", k)
	js, err := json.Marshal(map[string]any{"key": k})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fmt.Sprint(k), fmt.Sprintf("%+v %#v %s %q", k, k, k, k), log.String(), string(js)} {
		if !strings.Contains(s, redacted) || strings.Contains(s, "AAAA") || strings.Contains(s, "QUFB") || strings.Contains(s, "65 65") {
			t.Errorf("rendered: %s", s)
		}
	}
}

// signedManifest is a small manifest and its signature by the key.
func signedManifest(t *testing.T, k *SigningKey) (raw, sig []byte) {
	t.Helper()
	raw, err := sampleManifest().Encode()
	if err != nil {
		t.Fatal(err)
	}
	if sig, err = k.SignManifest(raw); err != nil {
		t.Fatal(err)
	}
	return raw, sig
}

func TestR_BAK_034_OpenManifestRefusesWhatNoTrustedKeySigned(t *testing.T) {
	key, other := seedKey(t, 1), seedKey(t, 2)
	raw, sig := signedManifest(t, key)
	_, otherSig := signedManifest(t, other)
	// mix takes one of the two signatures from the other key's signature over the same bytes.
	mix := func(edit func(mine, theirs *manifestSignature)) []byte {
		var mine, theirs manifestSignature
		if err := errors.Join(json.Unmarshal(sig, &mine), json.Unmarshal(otherSig, &theirs)); err != nil {
			t.Fatal(err)
		}
		edit(&mine, &theirs)
		b, err := json.Marshal(mine)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	trusted := trust(t, key)
	for _, c := range []struct {
		name     string
		id       ID
		raw, sig []byte
		trusted  *TrustedKeys
		state    SignatureState
		says     string
		// opens are the requirements that hand the manifest out.
		opens []Requirement
	}{
		{"signed with the trusted key", signedID, raw, sig, trusted, SignatureVerified, "", []Requirement{RequireVerified, RequireVerifiedIfTrusting, AcceptUnauthenticated}},
		{"signed with one of two trusted keys", signedID, raw, sig, trust(t, other, key), SignatureVerified, "", []Requirement{RequireVerified, RequireVerifiedIfTrusting, AcceptUnauthenticated}},
		{"changed after signing", signedID, bytes.Replace(raw, []byte("quader-copy"), []byte("quader-evil"), 1), sig, trusted, SignatureInvalid, "changed", []Requirement{AcceptUnauthenticated}},
		{"white space added after signing", signedID, append(bytes.Clone(raw), '\n'), sig, trusted, SignatureInvalid, "changed", []Requirement{AcceptUnauthenticated}},
		{"unsigned", signedID, raw, nil, trusted, SignatureUnsigned, "not signed", []Requirement{AcceptUnauthenticated}},
		{"an unknown key", signedID, raw, otherSig, trusted, SignatureUnknownKey, other.Public().ID(), []Requirement{AcceptUnauthenticated}},
		{"the Ed25519 signature of another key", signedID, raw, mix(func(m, o *manifestSignature) { m.Ed25519 = o.Ed25519 }), trusted, SignatureInvalid, key.Public().ID(), []Requirement{AcceptUnauthenticated}},
		{"the ML-DSA-65 signature of another key", signedID, raw, mix(func(m, o *manifestSignature) { m.MLDSA65 = o.MLDSA65 }), trusted, SignatureInvalid, key.Public().ID(), []Requirement{AcceptUnauthenticated}},
		{"no Ed25519 signature", signedID, raw, mix(func(m, _ *manifestSignature) { m.Ed25519 = nil }), trusted, SignatureInvalid, "both signatures", []Requirement{AcceptUnauthenticated}},
		{"no ML-DSA-65 signature", signedID, raw, mix(func(m, _ *manifestSignature) { m.MLDSA65 = nil }), trusted, SignatureInvalid, "both signatures", []Requirement{AcceptUnauthenticated}},
		{"a key identifier with a control character", signedID, raw, mix(func(m, _ *manifestSignature) { m.KeyID = "bk-\x1b[2Jaaaaaaaaaaaa" }), trusted, SignatureInvalid, "no key identifier", []Requirement{AcceptUnauthenticated}},
		{"a signature of a later format", signedID, raw, mix(func(m, _ *manifestSignature) { m.Format = 2 }), trusted, SignatureInvalid, "format is 2", []Requirement{AcceptUnauthenticated}},
		{"an empty signature object", signedID, raw, []byte{}, trusted, SignatureInvalid, "no signature object", []Requirement{AcceptUnauthenticated}},
		{"a signature object that is too large", signedID, raw, bytes.Repeat([]byte{' '}, MaxSignature+1), trusted, SignatureInvalid, "larger", []Requirement{AcceptUnauthenticated}},
		{"moved below another backup's identifier", "20261029T020000Z-7f3a", raw, sig, trusted, SignatureInvalid, "manifest of backup " + string(signedID), nil},
		{"unsigned, no trusted key", signedID, raw, nil, nil, SignatureUnsigned, "not signed", []Requirement{RequireVerifiedIfTrusting, AcceptUnauthenticated}},
		{"signed, no trusted key", signedID, raw, sig, nil, SignatureNotChecked, key.Public().ID(), []Requirement{RequireVerifiedIfTrusting, AcceptUnauthenticated}},
	} {
		t.Run("R-BAK-034 "+c.name, func(t *testing.T) {
			for _, req := range []Requirement{RequireVerified, RequireVerifiedIfTrusting, AcceptUnauthenticated} {
				opens := slices.Contains(c.opens, req)
				m, a, err := OpenManifest(c.id, c.raw, c.sig, c.trusted, req)
				if a.State != c.state || !strings.Contains(a.Reason(), c.says) || (a.Reason() == "") != a.Verified() {
					t.Fatalf("requirement %d: %+v, %q", req, a, a.Reason())
				}
				if opens != (err == nil) || (m != nil) != opens {
					t.Fatalf("requirement %d: manifest %v, err %v", req, m != nil, err)
				}
				var refused *AuthenticityError
				if !opens && req != AcceptUnauthenticated && (!errors.As(err, &refused) || refused.BackupID != c.id) {
					t.Fatalf("requirement %d: %v is no refusal by the signature", req, err)
				}
			}
		})
	}
}

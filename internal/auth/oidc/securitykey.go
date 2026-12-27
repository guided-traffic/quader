package oidc

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The second factor of the local administrator (R-AUTH-048): a WebAuthn assertion of a security key or passkey whose public key is
// declared in auth.break_glass.security_keys. The server never parses an attestation: the registration page reads the public key
// with the browser's getPublicKey() and the operator declares it, so verifying an assertion needs no CBOR (Q-AUTH-618). The
// challenge travels in a sealed cookie, as a browser sign-in's flow does (Q-AUTH-611): the challenge route writes no row.

const (
	// ChallengeSealInfo is the HKDF info of the keys that seal the challenge cookie (secrets.KeyRing.Derive, R-ARCH-021).
	ChallengeSealInfo = "quader break-glass challenge v1"
	// ChallengeCookieName is the cookie of a local sign-in's challenge. __Secure- makes the browser refuse one without Secure;
	// __Host- is out, as it requires Path=/.
	ChallengeCookieName = "__Secure-qdr_local_challenge"
	// ChallengeCookiePath is the one path prefix the browser sends the challenge cookie to: /auth/local/challenge and
	// /auth/local/login.
	ChallengeCookiePath = "/auth/local/"
	// ChallengeTTL is the lifetime of a challenge, of its cookie and the timeout the browser's ceremony is given.
	ChallengeTTL = 2 * time.Minute
	// challengeSize is the challenge's length in bytes (WebAuthn asks for at least 16).
	challengeSize = 32
	// challengeVersion is the first byte of a sealed challenge's plaintext.
	challengeVersion = 1
	// challengeAAD binds a sealed challenge to its purpose, so no other sealed value of the ring opens as one.
	challengeAAD = "quader break-glass challenge"
)

// SecurityKeyAssertion is the answer of navigator.credentials.get() a local sign-in carries (R-AUTH-048), each member base64url as
// the browser hands it out.
type SecurityKeyAssertion struct {
	CredentialID      string `json:"credentialId"`
	ClientDataJSON    string `json:"clientDataJSON"`
	AuthenticatorData string `json:"authenticatorData"`
	Signature         string `json:"signature"`
}

// LocalChallenge is the answer of POST /auth/local/challenge (R-AUTH-048): what navigator.credentials.get() needs, and the sealed
// cookie that carries the challenge to the sign-in.
type LocalChallenge struct {
	Challenge string   `json:"challenge"`
	RPID      string   `json:"rpId"`
	TimeoutMs int64    `json:"timeoutMs"`
	Keys      []string `json:"keys"`
	// Cookie is the Set-Cookie of the sealed challenge; never part of the JSON body.
	Cookie *http.Cookie `json:"-"`
}

// The checks of an assertion that can fail, named in the details of auth.breakglass.login (R-AUTH-041) as check: which one refused.
const (
	keyCheckMissing   = "missing"
	keyCheckChallenge = "challenge"
	keyCheckUnknown   = "unknown_key"
	keyCheckMalformed = "malformed"
	keyCheckType      = "type"
	keyCheckOrigin    = "origin"
	keyCheckRPID      = "rp_id"
	keyCheckPresence  = "user_presence"
	keyCheckSignature = "signature"
	keyCheckReplayed  = "replayed"
)

// keyRefusal is an assertion that did not prove a declared key, with the check that refused it.
type keyRefusal struct {
	check string
	err   error
}

func (r *keyRefusal) Error() string { return "security key: " + r.check + ": " + r.err.Error() }

func refuse(check, format string, args ...any) *keyRefusal {
	return &keyRefusal{check: check, err: fmt.Errorf(format, args...)}
}

// RPID is the WebAuthn relying party ID of an installation (R-AUTH-048): the host of server.base_url, without the port, in lower case;
// "" when the base URL names no host. It is derived, not a setting.
func RPID(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// keyVerifier verifies assertions against the declared keys for one relying party ID.
type keyVerifier struct {
	rpID   string
	rpHash [32]byte
	keys   []config.ParsedSecurityKey
}

func newKeyVerifier(rpID string, keys []config.ParsedSecurityKey) *keyVerifier {
	return &keyVerifier{rpID: rpID, rpHash: sha256.Sum256([]byte(rpID)), keys: keys}
}

// credentialIDs are the base64url credential IDs of the declared keys, in the order of the configuration: the allowCredentials of the
// ceremony.
func (v *keyVerifier) credentialIDs() []string {
	out := make([]string, 0, len(v.keys))
	for _, k := range v.keys {
		out = append(out, base64.RawURLEncoding.EncodeToString(k.CredentialID))
	}
	return out
}

// clientData is the part of the CollectedClientData (WebAuthn §5.8.1) the verification reads.
type clientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

// flagUserPresent is the UP bit of the authenticator data's flags (WebAuthn §6.1).
const flagUserPresent = 0x01

// usedKey is the declared key an assertion was made with, and what the accepted assertion said of it.
type usedKey struct {
	name         string
	credentialID []byte
	// signCount is the authenticator's signature counter (WebAuthn §6.1.1); 0 for one that keeps none, as synchronized passkeys do.
	signCount uint32
	// stalled says that the counter did not grow over the highest one stored for the credential (Q-AUTH-20124).
	stalled bool
}

// verify checks an assertion (WebAuthn §7.2, the steps that apply without an attestation; the signature counter is the caller's, which
// stores it): the
// credential is a declared key; the client data is a webauthn.get for this challenge from origin, not cross-origin; the authenticator
// data names this relying party and the user was present; the signature over the authenticator data and the hash of the client data
// is the key's. User verification is not required: the password is the knowledge factor (Q-AUTH-617). It returns the key's name,
// and with an accepted assertion its credential ID and signature counter.
func (v *keyVerifier) verify(a *SecurityKeyAssertion, challenge []byte, origin string) (usedKey, *keyRefusal) {
	if a == nil {
		return usedKey{}, refuse(keyCheckMissing, "no assertion")
	}
	id, err := decodeB64URL(a.CredentialID)
	if err != nil {
		return usedKey{}, refuse(keyCheckMalformed, "credentialId: %v", err)
	}
	var key *config.ParsedSecurityKey
	for i := range v.keys {
		if bytes.Equal(v.keys[i].CredentialID, id) {
			key = &v.keys[i]
			break
		}
	}
	if key == nil {
		return usedKey{}, refuse(keyCheckUnknown, "the credential is not declared")
	}
	cdj, err1 := decodeB64URL(a.ClientDataJSON)
	authData, err2 := decodeB64URL(a.AuthenticatorData)
	sig, err3 := decodeB64URL(a.Signature)
	if err := errors.Join(err1, err2, err3); err != nil {
		return usedKey{name: key.Name}, refuse(keyCheckMalformed, "%v", err)
	}
	var cd clientData
	if err := json.Unmarshal(cdj, &cd); err != nil {
		return usedKey{name: key.Name}, refuse(keyCheckMalformed, "clientDataJSON: %v", err)
	}
	if cd.Type != "webauthn.get" {
		return usedKey{name: key.Name}, refuse(keyCheckType, "the client data's type is %q, not webauthn.get", cd.Type)
	}
	got, err := decodeB64URL(cd.Challenge)
	if err != nil || subtle.ConstantTimeCompare(got, challenge) != 1 {
		return usedKey{name: key.Name}, refuse(keyCheckChallenge, "the client data's challenge is not the cookie's")
	}
	if cd.Origin != origin || cd.CrossOrigin {
		return usedKey{name: key.Name}, refuse(keyCheckOrigin, "the client data's origin %q (crossOrigin %t) is not %q", cd.Origin, cd.CrossOrigin, origin)
	}
	if len(authData) < 37 {
		return usedKey{name: key.Name}, refuse(keyCheckMalformed, "the authenticator data has %d bytes, fewer than 37", len(authData))
	}
	if subtle.ConstantTimeCompare(authData[:32], v.rpHash[:]) != 1 {
		return usedKey{name: key.Name}, refuse(keyCheckRPID, "the authenticator data names another relying party than %q", v.rpID)
	}
	if authData[32]&flagUserPresent == 0 {
		return usedKey{name: key.Name}, refuse(keyCheckPresence, "the authenticator did not report the user present")
	}
	cdHash := sha256.Sum256(cdj)
	signed := make([]byte, 0, len(authData)+len(cdHash))
	signed = append(append(signed, authData...), cdHash[:]...)
	if !verifySignature(key, signed, sig) {
		return usedKey{name: key.Name}, refuse(keyCheckSignature, "the signature is not the key's")
	}
	return usedKey{name: key.Name, credentialID: id, signCount: binary.BigEndian.Uint32(authData[33:37])}, nil
}

// verifySignature checks sig over signed with the key: ES256 (ECDSA P-256 with SHA-256, ASN.1 DER), EdDSA (Ed25519) or RS256
// (RSASSA-PKCS1-v1_5 with SHA-256), as WebAuthn §6.5.6 encodes them.
func verifySignature(k *config.ParsedSecurityKey, signed, sig []byte) bool {
	switch pub := k.Key.(type) {
	case *ecdsa.PublicKey:
		h := sha256.Sum256(signed)
		return ecdsa.VerifyASN1(pub, h[:], sig)
	case ed25519.PublicKey:
		return ed25519.Verify(pub, signed, sig)
	case *rsa.PublicKey:
		h := sha256.Sum256(signed)
		return rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], sig) == nil
	}
	return false
}

// decodeB64URL decodes base64url with or without padding, as browsers and libraries write it.
func decodeB64URL(s string) ([]byte, error) {
	if s == "" {
		return nil, errors.New("empty")
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, errors.New("not base64url")
	}
	return b, nil
}

// challengeSealer seals and opens challenge cookies under the keys derived from every key of the ring: the active key's seals, every
// key's opens, so a rotation of the ring ends no sign-in in progress.
type challengeSealer struct{ keys *secrets.DerivedKeys }

func newChallengeSealer(ring *secrets.KeyRing) (*challengeSealer, error) {
	keys, err := ring.Derive(ChallengeSealInfo, 32)
	if err != nil {
		return nil, err
	}
	return &challengeSealer{keys: keys}, nil
}

// newChallenge draws a challenge and seals it with its expiry. The value is "<key id>:<base64url of nonce, ciphertext and tag>".
func (cs *challengeSealer) newChallenge(now time.Time) (challenge []byte, sealed string, err error) {
	challenge = make([]byte, challengeSize)
	if _, err := rand.Read(challenge); err != nil {
		return nil, "", fmt.Errorf("oidc: challenge: %w", err)
	}
	plain := make([]byte, 0, 1+8+challengeSize)
	plain = append(plain, challengeVersion)
	plain = binary.BigEndian.AppendUint64(plain, uint64(now.Add(ChallengeTTL).Unix())) //nolint:gosec // G115: an expiry after 1970
	plain = append(plain, challenge...)
	kid, key := cs.keys.Active()
	aead, err := flowAEAD(key)
	if err != nil {
		return nil, "", err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plain)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", fmt.Errorf("oidc: challenge nonce: %w", err)
	}
	return challenge, kid + ":" + base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, []byte(challengeAAD))), nil
}

// open reads a challenge cookie: a missing, malformed, tampered or foreign one, one of a key the ring no longer holds, and one past its
// expiry at now all refuse. It returns the challenge and its expiry.
func (cs *challengeSealer) open(value string, now time.Time) ([]byte, time.Time, *keyRefusal) {
	if value == "" {
		return nil, time.Time{}, refuse(keyCheckChallenge, "the browser presented no challenge cookie")
	}
	kid, b64, ok := strings.Cut(value, ":")
	raw, err := base64.RawURLEncoding.DecodeString(b64)
	if !ok || err != nil {
		return nil, time.Time{}, refuse(keyCheckChallenge, "the challenge cookie is malformed")
	}
	key, ok := cs.keys.Key(kid)
	if !ok {
		return nil, time.Time{}, refuse(keyCheckChallenge, "the challenge cookie names key %q, which the ring does not hold", kid)
	}
	aead, err := flowAEAD(key)
	if err != nil || len(raw) < aead.NonceSize()+aead.Overhead() {
		return nil, time.Time{}, refuse(keyCheckChallenge, "the challenge cookie is malformed")
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(challengeAAD))
	if err != nil || len(plain) != 1+8+challengeSize || plain[0] != challengeVersion {
		return nil, time.Time{}, refuse(keyCheckChallenge, "the challenge cookie failed authentication")
	}
	expires := time.Unix(int64(binary.BigEndian.Uint64(plain[1:9])), 0) //nolint:gosec // G115: written by newChallenge
	if !now.Before(expires) {
		return nil, time.Time{}, refuse(keyCheckChallenge, "the challenge expired at %s", expires.UTC().Format(time.RFC3339))
	}
	return plain[9:], expires, nil
}

// challengeCookie is the Set-Cookie of a challenge: Secure, HttpOnly, SameSite=Strict (the sign-in is a request of the UI's own
// origin), host-only, path /auth/local/, Max-Age the challenge's lifetime.
func challengeCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name: ChallengeCookieName, Value: value, Path: ChallengeCookiePath, Secure: true, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(ChallengeTTL / time.Second),
	}
}

// ClearingChallengeCookie is the Set-Cookie that removes the challenge cookie; a sign-in writes it whatever its outcome, as the
// challenge is spent either way.
func ClearingChallengeCookie() *http.Cookie {
	return &http.Cookie{
		Name: ChallengeCookieName, Path: ChallengeCookiePath, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1,
	}
}

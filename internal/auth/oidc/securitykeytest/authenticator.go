// Package securitykeytest is a software authenticator for the tests of the local administrator's second factor (R-AUTH-048): it
// holds a key pair of one of the admitted algorithms, declares its public key as auth.break_glass.security_keys takes it, and signs
// assertions the way a WebAuthn authenticator and a browser build them, with switches that break one check at a time. Only tests
// import it.
package securitykeytest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/config"
)

// Authenticator is one credential: its ID and its private key.
type Authenticator struct {
	Algorithm    string
	CredentialID []byte
	signer       crypto.Signer
	// signCount is the signature counter, which grows with every assertion.
	signCount atomic.Uint32
}

// New draws a credential of the algorithm (config.SecurityKeyES256, SecurityKeyEdDSA or SecurityKeyRS256; RSA with 2048 bits).
func New(algorithm string) (*Authenticator, error) {
	a := &Authenticator{Algorithm: algorithm, CredentialID: make([]byte, 16)}
	if _, err := rand.Read(a.CredentialID); err != nil {
		return nil, err
	}
	var err error
	switch algorithm {
	case config.SecurityKeyES256:
		a.signer, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case config.SecurityKeyEdDSA:
		_, a.signer, err = ed25519.GenerateKey(rand.Reader)
	case config.SecurityKeyRS256:
		a.signer, err = rsa.GenerateKey(rand.Reader, 2048)
	default:
		return nil, fmt.Errorf("securitykeytest: unknown algorithm %q", algorithm)
	}
	return a, err
}

// Declared is the entry of auth.break_glass.security_keys for the credential, as the registration page writes it.
func (a *Authenticator) Declared(name string) config.AuthSecurityKey {
	der, err := x509.MarshalPKIXPublicKey(a.signer.Public())
	if err != nil {
		panic(err) // every key New draws marshals
	}
	return config.AuthSecurityKey{
		Name: name, CredentialID: base64.RawURLEncoding.EncodeToString(a.CredentialID), PublicKey: base64.StdEncoding.EncodeToString(der),
	}
}

// Ceremony is what one assertion states; [Authenticator.Assert] fills it from the challenge and the origin, and a test changes a
// field to break one check.
type Ceremony struct {
	Type        string
	Challenge   []byte
	Origin      string
	CrossOrigin bool
	RPID        string
	// Flags is the authenticator data's flags byte: 0x01 user present (the default), 0x04 user verified.
	Flags byte
	// SignCount is the signature counter the assertion reports; the authenticator's own, one more than before, by default.
	SignCount uint32
	// CredentialID is the credential the assertion names; the authenticator's own by default.
	CredentialID []byte
	// Signer signs the assertion; the authenticator's own key by default.
	Signer crypto.Signer
}

// Assertion is the answer of navigator.credentials.get() as the sign-in's body carries it, every member base64url.
type Assertion struct {
	CredentialID      string `json:"credentialId"`
	ClientDataJSON    string `json:"clientDataJSON"`
	AuthenticatorData string `json:"authenticatorData"`
	Signature         string `json:"signature"`
}

// Assert answers challenge for rpID at origin, after mut (nil: none) has changed the ceremony.
func (a *Authenticator) Assert(challenge []byte, rpID, origin string, mut func(*Ceremony)) (Assertion, error) {
	c := Ceremony{Type: "webauthn.get", Challenge: challenge, Origin: origin, RPID: rpID, Flags: 0x01, SignCount: a.signCount.Add(1), CredentialID: a.CredentialID, Signer: a.signer}
	if mut != nil {
		mut(&c)
	}
	cd := map[string]any{"type": c.Type, "challenge": base64.RawURLEncoding.EncodeToString(c.Challenge), "origin": c.Origin}
	if c.CrossOrigin {
		cd["crossOrigin"] = true
	}
	cdj, err := json.Marshal(cd)
	if err != nil {
		return Assertion{}, err
	}
	rpHash := sha256.Sum256([]byte(c.RPID))
	authData := binary.BigEndian.AppendUint32(append(rpHash[:], c.Flags), c.SignCount)
	cdHash := sha256.Sum256(cdj)
	signed := append(append([]byte{}, authData...), cdHash[:]...)
	var sig []byte
	if _, ok := c.Signer.(ed25519.PrivateKey); ok {
		sig, err = c.Signer.Sign(rand.Reader, signed, crypto.Hash(0))
	} else {
		h := sha256.Sum256(signed)
		sig, err = c.Signer.Sign(rand.Reader, h[:], crypto.SHA256)
	}
	if err != nil {
		return Assertion{}, err
	}
	enc := base64.RawURLEncoding.EncodeToString
	return Assertion{CredentialID: enc(c.CredentialID), ClientDataJSON: enc(cdj), AuthenticatorData: enc(authData), Signature: enc(sig)}, nil
}

// Other is a key of the same algorithm that is not the authenticator's: an assertion it signs carries a wrong signature.
func (a *Authenticator) Other() crypto.Signer {
	o, err := New(a.Algorithm)
	if err != nil {
		panic(err)
	}
	return o.signer
}

package oidc

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The flow cookie of a browser sign-in (R-AUTH-005, Q-AUTH-611): the state of one flow, sealed under a key derived from the key
// ring, held by the browser instead of a row. One cookie per flow, named after its state, so parallel sign-ins in several tabs
// keep their own; the path is the provider's callback, so no other request carries it.
const (
	// FlowSealInfo is the HKDF info of the keys that seal the flow cookie (secrets.KeyRing.Derive, R-ARCH-021).
	FlowSealInfo = "quader oidc flow v1"
	// flowCookiePrefix is the start of a flow cookie's name; the rest is [flowNameChars] characters of the base64url SHA-256
	// of the flow's state. __Secure- makes the browser refuse one without Secure; __Host- is out, as it requires Path=/.
	flowCookiePrefix = "__Secure-qdr_oidc_flow_"
	flowNameChars    = 16
	// flowVersion is the first byte of a sealed flow's plaintext.
	flowVersion = 1
	// flowFixed is the plaintext before the three strings: version, expiry, binding hash, verifier, nonce hash, purpose.
	flowFixed = 1 + 8 + 32 + 32 + 32 + 1
)

// MaxReturnTo is the longest return path a sign-in keeps (R-AUTH-005); [SafeReturnTo] replaces a longer one with /ui/, as it
// does any path it refuses. It bounds the flow cookie: with the longest provider ID and key ID the cookie's name and value
// stay under 2 KiB, so several sign-ins in parallel tabs fit the request header limits of common proxies (8 KiB a line).
const MaxReturnTo = 1024

// flowState is what the callback needs of its flow (R-AUTH-006).
type flowState struct {
	ProviderID    string
	BindingSha256 []byte
	CodeVerifier  string
	NonceSha256   []byte
	Purpose       string
	// ReauthSessionID is the session a purpose=reauth flow proves the identity of (R-AUTH-011), "" for a login.
	ReauthSessionID string
	ReturnTo        string
	Expires         time.Time
}

// flowSealer seals and opens flow cookies under the keys derived from every key of the ring: the active key's seals, every
// key's opens, so a rotation of the ring ends no flow in progress.
type flowSealer struct{ keys *secrets.DerivedKeys }

func newFlowSealer(ring *secrets.KeyRing) (*flowSealer, error) {
	keys, err := ring.Derive(FlowSealInfo, 32)
	if err != nil {
		return nil, err
	}
	return &flowSealer{keys: keys}, nil
}

// FlowCookieName is the name of the cookie that carries the flow of state, "" for a state that is not well formed.
func FlowCookieName(state string) string {
	if !session.WellFormed(state) {
		return ""
	}
	sum := sha256.Sum256([]byte(state))
	return flowCookiePrefix + base64.RawURLEncoding.EncodeToString(sum[:])[:flowNameChars]
}

// flowCookiePath is the callback of the provider: the one path the browser sends the flow cookie to.
func flowCookiePath(providerID string) string { return "/auth/oidc/" + providerID + "/callback" }

// flowCookie is the Set-Cookie of a flow: Secure, HttpOnly, SameSite=Lax (the callback is a top-level navigation from the
// provider), host-only, path-scoped to the callback, Max-Age the flow's lifetime.
func flowCookie(providerID, state, value string, maxAge time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: FlowCookieName(state), Value: value, Path: flowCookiePath(providerID), Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(maxAge / time.Second),
	}
}

// ClearingFlowCookie is the Set-Cookie that removes the flow cookie of state at the provider's callback, nil for a state that
// is not well formed. The callback writes it after it opened the flow, so a reload of the callback finds no flow.
func ClearingFlowCookie(providerID, state string) *http.Cookie {
	if FlowCookieName(state) == "" {
		return nil
	}
	return &http.Cookie{
		Name: FlowCookieName(state), Path: flowCookiePath(providerID), Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: -1,
	}
}

// seal encodes f and seals it under the active key, with the SHA-256 of state as additional data, so the cookie opens for its
// own state only. The value is "<key id>:<base64url of nonce, ciphertext and tag>".
func (fs *flowSealer) seal(state string, f flowState) (string, error) {
	plain, err := encodeFlow(f)
	if err != nil {
		return "", err
	}
	kid, key := fs.keys.Active()
	aead, err := flowAEAD(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plain)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("oidc: flow nonce: %w", err)
	}
	return kid + ":" + base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, session.Hash(state))), nil
}

// open reads a flow cookie of state. A missing, malformed, tampered or foreign cookie, one of a key the ring no longer holds,
// and one past its expiry at now are all flow_expired: the browser holds no live flow for this state.
func (fs *flowSealer) open(state, value string, now time.Time) (flowState, *loginError) {
	if !session.WellFormed(state) {
		return flowState{}, fail(ReasonFlowExpired, errors.New("no well-formed state parameter"))
	}
	if value == "" {
		return flowState{}, fail(ReasonFlowExpired, errors.New("the browser presented no flow cookie for this state"))
	}
	kid, b64, ok := strings.Cut(value, ":")
	raw, err := base64.RawURLEncoding.DecodeString(b64)
	if !ok || err != nil {
		return flowState{}, fail(ReasonFlowExpired, errors.New("the flow cookie is malformed"))
	}
	key, ok := fs.keys.Key(kid)
	if !ok {
		return flowState{}, fail(ReasonFlowExpired, fmt.Errorf("the flow cookie names key %q, which the ring does not hold", kid))
	}
	aead, err := flowAEAD(key)
	if err != nil || len(raw) < aead.NonceSize()+aead.Overhead() {
		return flowState{}, fail(ReasonFlowExpired, errors.New("the flow cookie is malformed"))
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], session.Hash(state))
	if err != nil {
		return flowState{}, fail(ReasonFlowExpired, errors.New("the flow cookie failed authentication (tampered, or of another state)"))
	}
	f, err := decodeFlow(plain)
	if err != nil {
		return flowState{}, fail(ReasonFlowExpired, err)
	}
	if !now.Before(f.Expires) {
		return flowState{}, fail(ReasonFlowExpired, fmt.Errorf("the flow expired at %s", f.Expires.UTC().Format(time.RFC3339)))
	}
	return f, nil
}

func flowAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("oidc: flow key: %w", err)
	}
	return cipher.NewGCM(block)
}

// encodeFlow writes the plaintext: version, expiry (Unix seconds), binding hash, the verifier's 32 bytes, nonce hash, purpose
// (0 login, 1 reauth), then provider ID and reauth session ID with a length byte each and the return path with two.
func encodeFlow(f flowState) ([]byte, error) {
	verifier, err := base64.RawURLEncoding.DecodeString(f.CodeVerifier)
	switch {
	case err != nil || len(verifier) != 32:
		return nil, errors.New("oidc: the verifier is not 32 bytes in base64url")
	case len(f.BindingSha256) != 32 || len(f.NonceSha256) != 32:
		return nil, errors.New("oidc: a flow hash is not 32 bytes")
	case len(f.ProviderID) > 255 || len(f.ReauthSessionID) > 255 || len(f.ReturnTo) > MaxReturnTo:
		return nil, errors.New("oidc: a flow string is too long")
	}
	b := make([]byte, 0, flowFixed+4+len(f.ProviderID)+len(f.ReauthSessionID)+len(f.ReturnTo))
	b = append(b, flowVersion)
	b = binary.BigEndian.AppendUint64(b, uint64(f.Expires.Unix())) //nolint:gosec // G115: an expiry after 1970
	b = append(b, f.BindingSha256...)
	b = append(b, verifier...)
	b = append(b, f.NonceSha256...)
	purpose := byte(0)
	if f.Purpose == purposeReauth {
		purpose = 1
	}
	b = append(b, purpose, byte(len(f.ProviderID))) //nolint:gosec // G115: at most 255, checked above
	b = append(b, f.ProviderID...)
	b = append(b, byte(len(f.ReauthSessionID))) //nolint:gosec // G115: at most 255, checked above
	b = append(b, f.ReauthSessionID...)
	b = binary.BigEndian.AppendUint16(b, uint16(len(f.ReturnTo))) //nolint:gosec // G115: bounded by MaxReturnTo above
	return append(b, f.ReturnTo...), nil
}

// decodeFlow reads a plaintext of [encodeFlow] strictly: the version, every length, and no byte left over.
func decodeFlow(b []byte) (flowState, error) {
	bad := errors.New("the flow cookie's content is malformed")
	if len(b) < flowFixed+1 || b[0] != flowVersion || b[flowFixed-1] > 1 {
		return flowState{}, bad
	}
	f := flowState{
		Expires:       time.Unix(int64(binary.BigEndian.Uint64(b[1:9])), 0), //nolint:gosec // G115: written by encodeFlow
		BindingSha256: b[9:41],
		CodeVerifier:  base64.RawURLEncoding.EncodeToString(b[41:73]),
		NonceSha256:   b[73:105],
		Purpose:       purposeLogin,
	}
	if b[flowFixed-1] == 1 {
		f.Purpose = purposeReauth
	}
	rest := b[flowFixed:]
	str := func(width int) (string, bool) {
		if len(rest) < width {
			return "", false
		}
		n := int(rest[0])
		if width == 2 {
			n = int(binary.BigEndian.Uint16(rest))
		}
		if len(rest) < width+n {
			return "", false
		}
		s := string(rest[width : width+n])
		rest = rest[width+n:]
		return s, true
	}
	var ok1, ok2, ok3 bool
	f.ProviderID, ok1 = str(1)
	f.ReauthSessionID, ok2 = str(1)
	f.ReturnTo, ok3 = str(2)
	if !ok1 || !ok2 || !ok3 || len(rest) != 0 || (f.Purpose == purposeReauth) != (f.ReauthSessionID != "") {
		return flowState{}, bad
	}
	return f, nil
}

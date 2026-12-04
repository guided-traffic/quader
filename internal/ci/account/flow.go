package account

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The flow cookie of a connect (R-AUTH-047, as the sign-in's of Q-AUTH-611): the state of one flow, sealed under a key derived from
// the key ring and held by the browser, so the callback works on any replica without a row. It is named after the flow's state and
// sent only to the connection's callback.
const (
	// FlowSealInfo is the HKDF info of the keys that seal the connect flow cookie (secrets.KeyRing.Derive, R-ARCH-021).
	FlowSealInfo = "quader ci-account flow v1"
	// AccessSealInfo is the purpose of the session seal of a connected account's access (secrets.SessionSealer).
	AccessSealInfo = "quader ci-account v1"

	flowCookiePrefix = "__Secure-qdr_ci_flow_"
	flowNameChars    = 16
	// FlowTTL is how long a connect may take at the provider.
	FlowTTL = 10 * time.Minute
)

// flowState is what the callback needs of its flow: the connection, the session and the user that started it, the PKCE verifier
// and where the browser returns.
type flowState struct {
	Provider  string    `json:"p"`
	SessionID string    `json:"s"`
	Principal string    `json:"u"`
	Verifier  string    `json:"v,omitempty"`
	ReturnTo  string    `json:"r"`
	Expires   time.Time `json:"e"`
}

type flowSealer struct{ keys *secrets.DerivedKeys }

func newFlowSealer(ring *secrets.KeyRing) (*flowSealer, error) {
	keys, err := ring.Derive(FlowSealInfo, 32)
	if err != nil {
		return nil, err
	}
	return &flowSealer{keys: keys}, nil
}

// FlowCookieName is the name of the cookie that carries the connect flow of state, "" for a state that is not well formed.
func FlowCookieName(state string) string {
	if !session.WellFormed(state) {
		return ""
	}
	sum := sha256.Sum256([]byte(state))
	return flowCookiePrefix + base64.RawURLEncoding.EncodeToString(sum[:])[:flowNameChars]
}

// CallbackPath is the path of a connection's callback, the one path the flow cookie is sent to.
func CallbackPath(provider string) string { return "/auth/connect/" + provider + "/callback" }

func flowCookie(provider, state, value string) *http.Cookie {
	return &http.Cookie{
		Name: FlowCookieName(state), Value: value, Path: CallbackPath(provider), Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(FlowTTL / time.Second),
	}
}

// ClearingFlowCookie removes the flow cookie of state at the callback, nil for a state that is not well formed.
func ClearingFlowCookie(provider, state string) *http.Cookie {
	if FlowCookieName(state) == "" {
		return nil
	}
	return &http.Cookie{Name: FlowCookieName(state), Path: CallbackPath(provider), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1}
}

func (fs *flowSealer) seal(state string, f flowState) (string, error) {
	plain, err := json.Marshal(f)
	if err != nil {
		return "", err
	}
	kid, key := fs.keys.Active()
	aead, err := gcm(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plain)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return kid + ":" + base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, session.Hash(state))), nil
}

var errFlow = errors.New("no live connect flow for this state")

func (fs *flowSealer) open(state, value string, now time.Time) (flowState, error) {
	if !session.WellFormed(state) || value == "" {
		return flowState{}, errFlow
	}
	kid, b64, ok := strings.Cut(value, ":")
	raw, err := base64.RawURLEncoding.DecodeString(b64)
	if !ok || err != nil {
		return flowState{}, errFlow
	}
	key, ok := fs.keys.Key(kid)
	if !ok {
		return flowState{}, errFlow
	}
	aead, err := gcm(key)
	if err != nil || len(raw) < aead.NonceSize()+aead.Overhead() {
		return flowState{}, errFlow
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], session.Hash(state))
	if err != nil {
		return flowState{}, errFlow
	}
	var f flowState
	if err := json.Unmarshal(plain, &f); err != nil || !now.Before(f.Expires) {
		return flowState{}, errFlow
	}
	return f, nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// challenge is the S256 code challenge of a verifier (RFC 7636).
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

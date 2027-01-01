package account

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"

	"github.com/guided-traffic/quader/internal/auth/session"
)

const (
	// StartKeyParam is the query parameter of a connect's start that holds its key.
	StartKeyParam = "key"
	// startKeyPurpose separates the key from anything else made of a session cookie's value.
	startKeyPurpose = "connect-start"
	startKeyBytes   = 16
)

// StartPath is the address that starts a connect at provider for the session of cookie: it carries a key made of both, so that it is
// known only to who read it in an answer of this session (R-AUTH-047, Q-AUTH-58710). It is "" without a session's cookie, which no
// connect can do without. The caller adds return_to.
func StartPath(provider, cookie string) string {
	key := startKey(provider, cookie)
	if key == "" {
		return ""
	}
	return "/auth/connect/" + provider + "/start?" + url.Values{StartKeyParam: {key}}.Encode()
}

// StartKeyFits reports, in constant time, whether key is the one [StartPath] gives out for the connection and the session.
func StartKeyFits(provider, cookie, key string) bool {
	want := startKey(provider, cookie)
	return want != "" && hmac.Equal([]byte(want), []byte(key))
}

// startKey is the first 16 bytes of HMAC-SHA256(cookie, "connect-start" || 0x00 || provider) in base64url, "" for a cookie that is no
// session's. Nothing is stored for it, so it holds on every replica and ends with the session.
func startKey(provider, cookie string) string {
	if !session.WellFormed(cookie) {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(cookie))
	mac.Write([]byte(startKeyPurpose + "\x00" + provider))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:startKeyBytes])
}

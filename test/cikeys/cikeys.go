// Package cikeys decides which Valkey keys and values R-CI-029 refuses: Valkey holds no ID token, no jti, no CI token and no hash of
// one, and the only keys of the CI exchange are the counters of the limiters ci_exchange_address and ci_exchange_subject. It needs
// neither Valkey nor a cluster; the integration test and the end-to-end test hand it what valkey-cli lists.
//
// A key is judged by the names in it and by the tokens the test handed in, never by letters found anywhere in it: most of a key is a
// hash in base64url, and any short run of letters turns up in one sooner or later. So a counter of another mechanism passes whatever
// its hash spells, and a new limit needs no entry here.
package cikeys

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Limiters are the limiters of the exchange (R-CI-021), the only CI state in Valkey.
var Limiters = []string{"ci_exchange_address", "ci_exchange_subject"}

var (
	keyspace = regexp.MustCompile(`^[0-9a-f]{12}$`)
	version  = regexp.MustCompile(`^v[0-9]+$`)
	// name matches a part of a key that somebody named: a mechanism, a limiter, a figure. A hash in hex matches too but has no i, so it
	// never spells the word ci; a SHA-256 in base64url has a capital letter but for one in billions.
	name = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)
)

// parts are the parts of a key after its prefix and its keyspace; of a key without a keyspace, all of them.
func parts(key string) []string {
	p := strings.Split(key, ":")
	if i := slices.IndexFunc(p, keyspace.MatchString); i >= 0 {
		return p[i+1:]
	}
	return p
}

// Mechanism is the mechanism of a key with its encoding version ("rl:v1", "lock:fetch:v1"), the key family of R-ARCH-030.
func Mechanism(key string) string {
	p := parts(key)
	if i := slices.IndexFunc(p, version.MatchString); i >= 0 {
		p = p[:i+1]
	}
	return strings.Join(p, ":")
}

// Limiter is the limiter of the exchange whose counter the key is, or "" for every other key.
func Limiter(key string) string {
	p := parts(key)
	if len(p) == 5 && p[0] == "rl" && version.MatchString(p[1]) && slices.Contains(Limiters, p[2]) {
		return p[2]
	}
	return ""
}

// namesCI reports whether one of the key's names has the word ci, as every name of the CI federation does.
func namesCI(key string) bool {
	for _, p := range parts(key) {
		if name.MatchString(p) && slices.Contains(strings.FieldsFunc(p, func(r rune) bool { return strings.ContainsRune("_.-", r) }), "ci") {
			return true
		}
	}
	return false
}

// Handled are the tokens a test exchanged and got. The zero value is ready to use; it is not safe for concurrent use.
type Handled struct {
	forms []form
}

// form is a text that gives a token away, and what it is.
type form struct{ text, what string }

// add watches for a value and its SHA-256. Of a hash the first 16 bytes are enough, so a shortened one is found as well.
func (h *Handled) add(value, what string) {
	sum := sha256.Sum256([]byte(value))
	h.forms = append(h.forms,
		form{value, what},
		form{hex.EncodeToString(sum[:16]), "the hash of " + what},
		form{base64.RawURLEncoding.EncodeToString(sum[:])[:21], "the hash of " + what})
}

// IDToken watches for an ID token: its signature, the hash of the whole and its jti.
func (h *Handled) IDToken(raw string) error {
	seg := strings.Split(raw, ".")
	if len(seg) != 3 || seg[2] == "" {
		return errors.New("the ID token is not a signed JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(seg[1])
	if err != nil {
		return fmt.Errorf("the ID token's claims: %w", err)
	}
	var claims struct {
		JTI string `json:"jti"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return fmt.Errorf("the ID token's claims: %w", err)
	}
	if claims.JTI == "" {
		return errors.New("the ID token has no jti")
	}
	h.add(raw, "an ID token")
	h.forms = append(h.forms, form{seg[2], "the signature of an ID token"})
	h.add(claims.JTI, "the jti of an ID token")
	return nil
}

// CIToken watches for an issued CI token. Its hash is what PostgreSQL stores (secret_sha256). The throttle marker of R-AUTH-038 is the
// hash of that hash and no finding: nothing can be looked up with it.
func (h *Handled) CIToken(raw string) error {
	if raw == "" {
		return errors.New("the CI token is empty")
	}
	h.add(raw, "a CI token")
	return nil
}

// Held says what of the handled tokens the text holds, each finding once.
func (h *Handled) Held(text string) []string {
	var out []string
	for _, f := range h.forms {
		if strings.Contains(text, f.text) && !slices.Contains(out, f.what) {
			out = append(out, f.what)
		}
	}
	return out
}

// Refused judges the listed keys and says for each refused one why.
func (h *Handled) Refused(keys []string) []string {
	var out []string
	for _, k := range keys {
		if held := h.Held(k); len(held) > 0 {
			out = append(out, fmt.Sprintf("Valkey key %q holds %s", k, strings.Join(held, " and ")))
			continue
		}
		if Limiter(k) == "" && namesCI(k) {
			out = append(out, fmt.Sprintf("Valkey key %q is the CI exchange's and not a counter of %s", k, strings.Join(Limiters, " or ")))
		}
	}
	return out
}

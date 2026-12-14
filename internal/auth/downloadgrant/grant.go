// Package downloadgrant is the download grant of endpoints.md R-EP-021 (Q-EP-100): a short-lived query a URL carries for a client that
// sends its credential to a registry's API and none to the files the API names (Terraform's and OpenTofu's archives, provider zips,
// SHA256SUMS and its signature), and the upload grant of ADR-486 in the same form under keys of its own (the URLs a Hugging Face client
// writes an LFS object to). The grant names a token by its ID and carries no authority of its own: the authentication stage
// verifies its MAC and expiry without a lookup and then decides the request as the token's own request.
//
// The form is qdr_exp=<unix seconds>&qdr_tid=<token ID>&qdr_sig=v1.<key ID>.<base64url HMAC-SHA-256>. The MAC covers the host name,
// the escaped path, qdr_exp and qdr_tid, under a key derived with HKDF-SHA-256 from the stored-secret key <key ID> with the info
// [KeyInfo] (secrets.KeyRing.Derive, R-ARCH-021): the active key signs, every key of the ring verifies, so a rotation keeps
// outstanding grants valid until they expire.
package downloadgrant

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/secrets"
)

// KeyInfo is the HKDF info of the grant's MAC keys (R-EP-021). The content origin's grant of R-ARCH-029 uses another info, so neither
// grant is the other's.
const KeyInfo = "quader download-grant v1"

// The query parameters of a grant.
const (
	ParamExpires   = "qdr_exp"
	ParamToken     = "qdr_tid"
	ParamSignature = "qdr_sig"
)

// MaxTTL is the longest lifetime server.download_grant_ttl may set (R-EP-021).
const MaxTTL = time.Hour

// UploadKeyInfo is the HKDF info of the upload grant's MAC keys (ADR-486): the grant of the URLs a client writes to without its
// credential (Hugging Face's LFS objects, formats/huggingface.md R-HF-028) has this form under keys of its own, so that no download
// grant is an upload grant and no upload grant a download grant.
const UploadKeyInfo = "quader upload-grant v1"

// MaxUploadTTL is the longest lifetime of an upload grant (ADR-486): the rest of an upload session's life, at most 24 hours.
const MaxUploadTTL = 24 * time.Hour

const (
	sigVersion = "v1"
	keySize    = 32
	// maxTokenID bounds qdr_tid: a token ID is a UUID; anything longer is no grant.
	maxTokenID = 64
)

// The refusals of [Signer.Verify]. The stage answers every one with 401 invalid_grant; the error names the reason for the metrics.
var (
	ErrMalformed  = errors.New("downloadgrant: the query is no grant")
	ErrUnknownKey = errors.New("downloadgrant: the grant names a key that is not in the key ring")
	ErrSignature  = errors.New("downloadgrant: the grant's signature does not verify")
	ErrExpired    = errors.New("downloadgrant: the grant has expired")
)

// Signer mints and verifies grants with the keys derived from the key ring. It is immutable and safe for concurrent use.
type Signer struct {
	keys *secrets.DerivedKeys
	ttl  time.Duration
	now  func() time.Time
}

// NewSigner derives the MAC keys from every key of the ring. ttl is server.download_grant_ttl, between 1 s and [MaxTTL]; now is the
// clock a grant is minted and checked against (nil is time.Now).
func NewSigner(ring *secrets.KeyRing, ttl time.Duration, now func() time.Time) (*Signer, error) {
	return newSigner(ring, KeyInfo, ttl, MaxTTL, now)
}

// NewUploadSigner is [NewSigner] for the upload grant (ADR-486): its keys derived with [UploadKeyInfo], ttl between 1 s and
// [MaxUploadTTL].
func NewUploadSigner(ring *secrets.KeyRing, ttl time.Duration, now func() time.Time) (*Signer, error) {
	return newSigner(ring, UploadKeyInfo, ttl, MaxUploadTTL, now)
}

func newSigner(ring *secrets.KeyRing, info string, ttl, maxTTL time.Duration, now func() time.Time) (*Signer, error) {
	if ring == nil {
		return nil, errors.New("downloadgrant: no key ring")
	}
	if ttl < time.Second || ttl > maxTTL {
		return nil, fmt.Errorf("downloadgrant: the lifetime %s is not between 1s and %s", ttl, maxTTL)
	}
	keys, err := ring.Derive(info, keySize)
	if err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &Signer{keys: keys, ttl: ttl, now: now}, nil
}

// TTL is the configured lifetime of a grant.
func (s *Signer) TTL() time.Duration { return s.ttl }

// Mint returns the grant's query for the token tokenID on host and the escaped path: qdr_exp is now plus life, never later than
// tokenExpires (nil: the token does not expire), in whole seconds. life is the route's own (R-EP-023, at most 24 hours, which
// Register holds); zero is the configured lifetime.
func (s *Signer) Mint(host, escapedPath, tokenID string, life time.Duration, tokenExpires *time.Time) string {
	if life <= 0 {
		life = s.ttl
	}
	exp := s.now().Add(life)
	if tokenExpires != nil && tokenExpires.Before(exp) {
		exp = *tokenExpires
	}
	expires := strconv.FormatInt(exp.Unix(), 10)
	kid, key := s.keys.Active()
	sig := base64.RawURLEncoding.EncodeToString(mac(key, host, escapedPath, expires, tokenID))
	return ParamExpires + "=" + expires + "&" + ParamToken + "=" + tokenID + "&" + ParamSignature + "=" + sigVersion + "." + kid + "." + sig
}

// Present reports whether a raw query carries a parameter of a grant. A name is read as sent: an escaped name (qdr%5Fsig) is no
// grant's, as [Signer.Verify] reads it.
func Present(rawQuery string) bool {
	if !strings.Contains(rawQuery, "qdr_") {
		return false
	}
	for part := range strings.SplitSeq(rawQuery, "&") {
		name, _, _ := strings.Cut(part, "=")
		if name == ParamExpires || name == ParamToken || name == ParamSignature {
			return true
		}
	}
	return false
}

// Verify checks the grant of a raw query for a request on host and the escaped path and returns the ID of the token it names. It
// makes no lookup: the form, the key, the MAC and then the expiry. Each of the three parameters must be there once, as minted; the
// query's other parameters are not covered and are ignored.
func (s *Signer) Verify(host, escapedPath, rawQuery string) (string, error) {
	expires, tokenID, sig, err := parse(rawQuery)
	if err != nil {
		return "", err
	}
	kid, raw, err := splitSignature(sig)
	if err != nil {
		return "", err
	}
	key, ok := s.keys.Key(kid)
	if !ok {
		return "", ErrUnknownKey
	}
	if !hmac.Equal(raw, mac(key, host, escapedPath, expires, tokenID)) {
		return "", ErrSignature
	}
	exp, _ := strconv.ParseInt(expires, 10, 64) // parse checked the digits and the range
	if !s.now().Before(time.Unix(exp, 0)) {
		return "", ErrExpired
	}
	return tokenID, nil
}

// parse reads the three parameters of a grant from a raw query, each exactly once and in the form Mint writes it.
func parse(rawQuery string) (expires, tokenID, sig string, err error) {
	seen := map[string]bool{}
	for part := range strings.SplitSeq(rawQuery, "&") {
		name, value, _ := strings.Cut(part, "=")
		switch name {
		case ParamExpires, ParamToken, ParamSignature:
		default:
			continue
		}
		if seen[name] {
			return "", "", "", fmt.Errorf("%w: %s is given twice", ErrMalformed, name)
		}
		seen[name] = true
		switch name {
		case ParamExpires:
			expires = value
		case ParamToken:
			tokenID = value
		case ParamSignature:
			sig = value
		}
	}
	switch {
	case !digits(expires) || len(expires) > 18:
		return "", "", "", fmt.Errorf("%w: %s is no number of seconds", ErrMalformed, ParamExpires)
	case tokenID == "" || len(tokenID) > maxTokenID || strings.ContainsFunc(tokenID, notIDRune):
		return "", "", "", fmt.Errorf("%w: %s is no token ID", ErrMalformed, ParamToken)
	case sig == "":
		return "", "", "", fmt.Errorf("%w: %s is missing", ErrMalformed, ParamSignature)
	}
	return expires, tokenID, sig, nil
}

// splitSignature reads v1.<key ID>.<base64url MAC>. A key ID may hold dots, so the MAC is the part after the last one.
func splitSignature(sig string) (kid string, raw []byte, err error) {
	rest, ok := strings.CutPrefix(sig, sigVersion+".")
	i := strings.LastIndexByte(rest, '.')
	if !ok || i <= 0 {
		return "", nil, fmt.Errorf("%w: %s is not v1.<key ID>.<MAC>", ErrMalformed, ParamSignature)
	}
	raw, err = base64.RawURLEncoding.DecodeString(rest[i+1:])
	if err != nil || len(raw) != sha256.Size {
		return "", nil, fmt.Errorf("%w: the MAC of %s is not 32 bytes of base64url", ErrMalformed, ParamSignature)
	}
	return rest[:i], raw, nil
}

// mac is the HMAC-SHA-256 over the host, the escaped path, qdr_exp and qdr_tid. None of them can hold a NUL byte (a host name, an
// escaped path, digits and a token ID), so the joined input is unambiguous.
func mac(key []byte, host, escapedPath, expires, tokenID string) []byte {
	h := hmac.New(sha256.New, key)
	for i, p := range []string{strings.ToLower(host), escapedPath, expires, tokenID} {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write([]byte(p))
	}
	return h.Sum(nil)
}

func digits(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

func notIDRune(r rune) bool {
	return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && r != '-'
}

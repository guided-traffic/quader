package clilogin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// userCodeAlphabet is the alphabet of RFC 8628 §6.1: twenty consonants without the vowels and the letters that are easily
// confused, so a user code spells no word and survives a reading aloud (R-AUTH-036).
const userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"

// userCodeLength is the number of characters of a user code: 20^8, about 2^34.6 codes, of which a user may try
// auth.rate_limit.device_code_failures within auth.cli_login.ttl.
const userCodeLength = 8

// randomSecret returns n random bytes in base64url without padding: a public ID (16 bytes) or a poll secret, which is the device
// code too (32 bytes).
func randomSecret(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil { // crypto/rand does not fail on supported platforms
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashOf is the SHA-256 the table stores of a public ID or a poll secret; neither is stored itself.
func hashOf(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

// newUserCode draws a user code, stored without its hyphen: eight characters of the alphabet, each from one random byte by
// rejection, so every character is equally likely.
func newUserCode() string {
	var out [userCodeLength]byte
	buf := make([]byte, 16)
	for i := 0; i < userCodeLength; {
		if _, err := rand.Read(buf); err != nil {
			panic(err)
		}
		for _, c := range buf {
			// 240 = 12 × 20: the bytes above it would favour the first letters.
			if c >= 240 || i == userCodeLength {
				continue
			}
			out[i] = userCodeAlphabet[int(c)%len(userCodeAlphabet)]
			i++
		}
	}
	return string(out[:])
}

// FormatUserCode writes a stored user code as the user reads it: two groups of four joined by a hyphen, "WDJB-MJHT".
func FormatUserCode(code string) string {
	if len(code) != userCodeLength {
		return code
	}
	return code[:4] + "-" + code[4:]
}

// NormalizeUserCode reads a typed user code: case-insensitive, and hyphens and spaces the user typed or copied are ignored
// (RFC 8628 §6.1). ok is false for a text that cannot be a user code.
func NormalizeUserCode(typed string) (code string, ok bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(typed) {
		switch {
		case r == '-' || r == ' ':
			continue
		case strings.ContainsRune(userCodeAlphabet, r):
			b.WriteRune(r)
		default:
			return "", false
		}
	}
	if b.Len() != userCodeLength {
		return "", false
	}
	return b.String(), true
}

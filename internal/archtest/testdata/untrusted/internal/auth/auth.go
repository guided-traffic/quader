// Package auth compares secrets, some in constant time and some not.
package auth

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
)

// Equal compares a presented token with == : a violation.
func Equal(token, want string) bool { return token == want }

// Empty compares a token with a constant: no secret is compared.
func Empty(token string) bool { return token == "" }

// MAC compares a MAC with bytes.Equal: a violation, named by the function that computes it.
func MAC(key, payload, got []byte) bool { return bytes.Equal(got, mac(key, payload)) }

// MACFine compares a MAC in constant time.
func MACFine(key, payload, got []byte) bool { return hmac.Equal(got, mac(key, payload)) }

// Hashed compares the hash of a presented token with !=: a violation, named by the argument.
func Hashed(token string, want []byte) bool { return string(hash(token)) != string(want) }

// DerivedKey compares a derived key with bytes.Equal: a violation, a byte slice named key.
func DerivedKey(key, stored []byte) bool { return bytes.Equal(key, stored) }

// RepoKey compares two repository keys, strings: no secret.
func RepoKey(repoKey, other string) bool { return repoKey == other }

// Fine compares a password in constant time.
func Fine(password, want []byte) bool { return subtle.ConstantTimeCompare(password, want) == 1 }

// Allowed compares something named like a secret that is none; the test allows it.
func Allowed(signature, other string) bool { return signature == other }

func mac(key, payload []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(payload)
	return m.Sum(nil)
}

func hash(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// A session-bound column holds values sealed with a key that needs three parts (identity-and-authentication.md R-AUTH-047,
// Q-AUTH-613): the row in PostgreSQL, a salt derived from the key ring, and the secret of the user's session cookie, which only the
// browser holds (PostgreSQL keeps its SHA-256). The database and the key ring together do not open such a value; nor do a cookie and
// a dump of the row without the ring. So no walk over the stored values may count on opening one: the per-key counts of the start-up
// check (RequireKeys), the key-ring status, the re-encryption job and the backup's key IDs read [Columns], which does not list them.
// A value whose ring key was removed, or whose session ended, is simply gone: the session ends with it.

// ErrNoSessionSecret marks a seal or open without the session cookie's secret.
var ErrNoSessionSecret = errors.New("a session-bound value needs the secret of the session cookie")

var sessionBound = struct {
	cols []Column
}{}

// RegisterSessionBound adds a session-bound column and returns its handle. It panics like [Register] on a name that is not a
// lower-case SQL identifier, on a duplicate and after [Freeze]. The column is not one of [Columns]: [KeyRing.Seal] and
// [KeyRing.Open] refuse it, and only a [SessionSealer] seals and opens it.
func RegisterSessionBound(table, primaryKey, column string) Column {
	c := Column{table: table, pk: primaryKey, column: column, sessionBound: true}
	if !c.valid() {
		panic(fmt.Sprintf("secrets: RegisterSessionBound(%q, %q, %q) needs lower-case identifiers", table, primaryKey, column))
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if reg.frozen {
		panic(fmt.Sprintf("secrets: RegisterSessionBound(%s) after Freeze: sealed columns are registered at start-up", c))
	}
	for _, x := range sessionBound.cols {
		if x == c {
			panic(fmt.Sprintf("secrets: session-bound column %s registered twice", c))
		}
	}
	sessionBound.cols = append(sessionBound.cols, c)
	return c
}

// SessionBoundColumns returns the registered session-bound columns, sorted: what the key-ring status names apart from [Columns].
func SessionBoundColumns() []Column {
	reg.mu.Lock()
	out := append([]Column(nil), sessionBound.cols...)
	reg.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func sessionBoundRegistered(c Column) bool {
	if !c.sessionBound {
		return false
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	for _, x := range sessionBound.cols {
		if x == c {
			return true
		}
	}
	return false
}

// SessionSealer seals and opens the values of session-bound columns for one purpose. The key of a value is
// HKDF-SHA-256(ikm = the session cookie's secret, salt = the key ring's derivation for the purpose under the envelope's key ID,
// info = the purpose and the binding parts), and the additional data are the table, the column, the row key and the binding parts:
// a value opens only with the cookie of its session, for its row and for the binding it was sealed with.
type SessionSealer struct {
	purpose string
	salts   *DerivedKeys
}

// SessionSealer derives the salts of a purpose from every key of the ring (the active one seals, every one opens).
func (r *KeyRing) SessionSealer(purpose string) (*SessionSealer, error) {
	salts, err := r.Derive(purpose, 32)
	if err != nil {
		return nil, err
	}
	return &SessionSealer{purpose: purpose, salts: salts}, nil
}

// minSessionSecret is the shortest cookie secret a seal accepts: a session secret is 43 characters of base64url (32 bytes).
const minSessionSecret = 32

// Seal encrypts plaintext for the row of a session-bound column under the cookie secret and the binding parts, with the ring's
// active key ID in the envelope v1:<key id>:<base64(nonce‖ciphertext‖tag)>.
func (s *SessionSealer) Seal(c Column, row RowKey, cookieSecret string, binding []string, plaintext []byte) (string, error) {
	kid, salt := s.salts.Active()
	aead, err := s.aead(c, row, cookieSecret, salt, binding)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secrets: nonce: %w", err)
	}
	out := aead.Seal(nonce, nonce, plaintext, sessionAAD(c, row, binding))
	return envelopeVersion + ":" + kid + ":" + base64.StdEncoding.EncodeToString(out), nil
}

// Open decrypts a value of [SessionSealer.Seal]. A wrong cookie, another row, another binding or a tampered value is
// ErrAuthentication; a key ID the ring no longer holds is ErrUnknownKey.
func (s *SessionSealer) Open(c Column, row RowKey, cookieSecret string, binding []string, sealed string) ([]byte, error) {
	keyID, payload, err := parse(sealed)
	if err != nil {
		return nil, err
	}
	salt, ok := s.salts.Key(keyID)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKey, keyID)
	}
	aead, err := s.aead(c, row, cookieSecret, salt, binding)
	if err != nil {
		return nil, err
	}
	if len(payload) < aead.NonceSize()+aead.Overhead() {
		return nil, fmt.Errorf("%w: too short", ErrMalformed)
	}
	pt, err := aead.Open(nil, payload[:aead.NonceSize()], payload[aead.NonceSize():], sessionAAD(c, row, binding))
	if err != nil {
		return nil, ErrAuthentication
	}
	return pt, nil
}

func (s *SessionSealer) aead(c Column, row RowKey, cookieSecret string, salt []byte, binding []string) (cipher.AEAD, error) {
	if !sessionBoundRegistered(c) {
		return nil, fmt.Errorf("%w: %s is not a session-bound column", ErrUnregistered, c)
	}
	if err := checkRow(c, row); err != nil {
		return nil, err
	}
	if len(cookieSecret) < minSessionSecret {
		return nil, ErrNoSessionSecret
	}
	key, err := hkdf.Key(sha256.New, []byte(cookieSecret), salt, string(lengthPrefixed(append([]string{s.purpose}, binding...))), keyBytes)
	if err != nil {
		return nil, fmt.Errorf("secrets: derive a session-bound key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// sessionAAD is the AAD of a ring-sealed value (table, column, row) followed by the binding parts, each length-prefixed.
func sessionAAD(c Column, row RowKey, binding []string) []byte {
	return append(aad(c, row), lengthPrefixed(binding)...)
}

// lengthPrefixed writes the count of parts and each part with its length, so no two lists encode alike.
func lengthPrefixed(parts []string) []byte {
	var b bytes.Buffer
	put := func(n uint64) {
		var l [binary.MaxVarintLen64]byte
		b.Write(l[:binary.PutUvarint(l[:], n)])
	}
	put(uint64(len(parts)))
	for _, p := range parts {
		put(uint64(len(p)))
		b.WriteString(p)
	}
	return b.Bytes()
}

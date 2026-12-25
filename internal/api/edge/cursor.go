package edge

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/config"
)

// The seal of a list cursor (R-API-010, Q-API-2110): the position is the last row a page read, which may be a row the caller is not
// shown, so it leaves the server encrypted, and only a cursor this installation sealed opens. A cursor is one base64url text of
//
//	length of the key ID (1 byte) | key ID | nonce (12 bytes) | AES-256-GCM(body)
//
// The nonce is the start of an HMAC of the body under a key of its own, so the same position gives the same cursor and a nonce repeats
// only with the same body. The list's fingerprint is part of the body for that reason: as additional data it would let one nonce meet
// two inputs.

// The purposes under which the key ring derives the keys of a list cursor (KeyRing.Derive, R-ARCH-021), and the size of each key.
const (
	CursorSealInfo  = "quader list cursor v1"
	CursorNonceInfo = "quader list cursor nonce v1"
	CursorKeySize   = 32
)

// CursorKeys are the keys of one of the two purposes: secrets.DerivedKeys of the ring. The active key seals, every key of the ring opens.
type CursorKeys interface {
	Active() (id string, key []byte)
	Key(id string) ([]byte, bool)
}

// Paging is what every list endpoint reads its request with ([ParseList]): the page sizes and the seal of its cursors. The composition
// root makes one per replica with the ring every replica holds, so a cursor of one replica opens on every other. The zero value reads no
// list: [ParseList] answers 503.
type Paging struct {
	def, max int
	seal     *cursorSeal
}

// NewPaging returns the paging of the api section with the ring's keys under [CursorSealInfo] and [CursorNonceInfo].
func NewPaging(cfg config.API, seal, nonce CursorKeys) (Paging, error) {
	if seal == nil || nonce == nil {
		return Paging{}, errors.New("list cursors: no keys")
	}
	id, key := seal.Active()
	aead, err := cursorCipher(key)
	if err != nil {
		return Paging{}, err
	}
	nonceID, nonceKey := nonce.Active()
	if nonceID != id || id == "" || len(id) > 255 || len(nonceKey) != CursorKeySize {
		return Paging{}, errors.New("list cursors: the keys of the seal and of its nonce are not of one ring")
	}
	return Paging{def: cfg.PageSizeDefault, max: cfg.PageSizeMax, seal: &cursorSeal{id: id, aead: aead, nonceKey: nonceKey, keys: seal}}, nil
}

// WithSizes returns the paging of a list whose own page names other sizes.
func (p Paging) WithSizes(def, most int) Paging {
	p.def, p.max = def, most
	return p
}

type cursorSeal struct {
	id       string
	aead     cipher.AEAD // of the active key
	nonceKey []byte      // of the active key
	keys     CursorKeys
}

func cursorCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != CursorKeySize {
		return nil, fmt.Errorf("list cursors: a key has %d bytes, not %d", CursorKeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// cursorPad is what a body's length is rounded up to, with spaces after its JSON: a cursor's length tells no more than this about the
// length of a hidden row's name.
const cursorPad = 64

func (s *cursorSeal) seal(body []byte) string {
	if n := len(body) % cursorPad; n != 0 {
		body = append(body, bytes.Repeat([]byte{' '}, cursorPad-n)...)
	}
	mac := hmac.New(sha256.New, s.nonceKey)
	mac.Write(body)
	nonce := mac.Sum(nil)[:s.aead.NonceSize()]
	out := append([]byte{byte(len(s.id))}, s.id...) //nolint:gosec // G115: NewPaging keeps an ID to 255 bytes
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(append(out, nonce...), nonce, body, nil))
}

// open returns the body of a cursor a key of the ring sealed; false for every other text.
func (s *cursorSeal) open(cursor string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(raw) == 0 || len(raw) <= int(raw[0]) {
		return nil, false
	}
	id, rest := string(raw[1:1+int(raw[0])]), raw[1+int(raw[0]):]
	key, ok := s.keys.Key(id)
	if !ok {
		return nil, false
	}
	aead, err := cursorCipher(key)
	if err != nil || len(rest) < aead.NonceSize() {
		return nil, false
	}
	body, err := aead.Open(nil, rest[:aead.NonceSize()], rest[aead.NonceSize():], nil)
	return body, err == nil
}

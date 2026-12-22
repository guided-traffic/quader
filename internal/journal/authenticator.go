package journal

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"
)

// The derivation of the journal's keys from the key ring (secrets.KeyRing.Derive, architecture.md R-ARCH-021): a purpose of its own, so
// that no other use of the ring's keys can make or check a signature of an entry.
const (
	KeyPurpose = "quader revocation journal v1"
	KeySize    = sha256.Size
)

// Keys are the journal's keys, one per key of the key ring: the active one signs, every one verifies. *secrets.DerivedKeys is one.
type Keys interface {
	Active() (id string, key []byte)
	Key(id string) (key []byte, ok bool)
}

// Authenticator signs the objects the shipper writes and opens the ones a replay reads (ha-and-helm.md Q-HA-588). Whoever holds the
// runtime S3 credential can put any object below the journal's prefix; without the key ring none of them opens.
//
// A signature binds an entry to its installation, its ID, its time, its event and its content. It does not bind the object's place:
// the reader compares the key with the ID and the time ([Key]). Nor does it bind the connection, since every connection holds the same
// entries, or the incarnation, since a restore replays the entries of the incarnations before it (Q-HA-588).
type Authenticator struct {
	keys         Keys
	installation string
}

// NewAuthenticator builds the authenticator of one installation, whose ID (system_state installation_id, a backup's manifest) its
// entries carry.
func NewAuthenticator(keys Keys, installation string) (*Authenticator, error) {
	if keys == nil || installation == "" {
		return nil, errors.New("journal: signing and checking entries needs the key ring and the installation's id")
	}
	return &Authenticator{keys: keys, installation: installation}, nil
}

// envelope is the stored form: the entry as the text that was signed, with the signature and the ID of the key that made it. The text
// is kept whole and is decoded only once its signature holds, so what is checked and what is read are the same bytes.
type envelope struct {
	KeyID  string `json:"keyId"`
	MAC    []byte `json:"mac"`
	Signed string `json:"signed"`
}

// Sign returns the stored form of an entry, signed with the active key, and the ID of that key. The signed text depends only on the row
// and the installation, so a row shipped twice under one active key gives the same bytes.
func (a *Authenticator) Sign(o Object) (body []byte, keyID string, err error) {
	o.V, o.Installation = Version, a.installation
	if err := o.Validate(); err != nil {
		return nil, "", err
	}
	text, err := plainJSON(o)
	if err != nil {
		return nil, "", err
	}
	if !utf8.Valid(text) {
		return nil, "", errors.New("entry is not UTF-8") // encoding the text would replace the bytes that were signed
	}
	keyID, key := a.keys.Active()
	body, err = plainJSON(envelope{KeyID: keyID, MAC: mac(key, string(text)), Signed: string(text)})
	return body, keyID, err
}

// plainJSON is json.Marshal without the escapes for HTML: the signed text is a string inside the stored object, and escapes inside
// escapes could take a large entry past the size a reader accepts.
func plainJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// ErrUnknownVersion is a signed entry of another version than this binary reads: a newer Quader wrote it.
var ErrUnknownVersion = errors.New("journal: the entry has a version this Quader does not read")

// Open returns the entry of a stored object. An object that is not this installation's entry is a [*RefusedError], which says why;
// nothing of it may be used, its key ID aside. An entry that opens was written by a holder of the key ring; a handler still checks it
// against the restored database (R-HA-054).
func (a *Authenticator) Open(raw []byte) (Object, error) {
	var e envelope
	if json.Unmarshal(raw, &e) != nil || len(e.MAC) == 0 || e.Signed == "" || !keyIDPattern.MatchString(e.KeyID) {
		return Object{}, &RefusedError{Refusal: RefusedUnsigned}
	}
	key, ok := a.keys.Key(e.KeyID)
	if !ok {
		return Object{}, &RefusedError{Refusal: RefusedUnknownKey, KeyID: e.KeyID}
	}
	if !hmac.Equal(e.MAC, mac(key, e.Signed)) {
		return Object{}, &RefusedError{Refusal: RefusedMismatch, KeyID: e.KeyID}
	}
	var o Object
	if err := json.Unmarshal([]byte(e.Signed), &o); err != nil {
		return Object{}, fmt.Errorf("journal: %w", err)
	}
	if o.V != Version {
		return Object{}, fmt.Errorf("%w: v %d", ErrUnknownVersion, o.V)
	}
	if o.Installation != a.installation {
		return Object{}, &RefusedError{Refusal: RefusedInstallation, KeyID: e.KeyID}
	}
	if err := o.Validate(); err != nil {
		return Object{}, fmt.Errorf("journal: %w", err)
	}
	o.KeyID = e.KeyID
	return o, nil
}

func mac(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}

// keyIDPattern is the form of a key ID of the key ring (internal/secrets). Another text names no key anybody could add to a ring, so an
// object that carries one is unsigned.
var keyIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

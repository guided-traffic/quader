package items

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
)

// CursorKeyInfo is the purpose under which the key ring derives the key that seals a listing's hidden position (KeyRing.Derive).
const CursorKeyInfo = "quader listing cursor v1"

// CursorKeySize is the size of that key.
const CursorKeySize = 32

// CursorKeys are the keys a store seals and opens a hidden position with: secrets.DerivedKeys of the ring under CursorKeyInfo.
type CursorKeys interface {
	Active() (id string, key []byte)
	Key(id string) ([]byte, bool)
}

// processKeys is the key of a store built without the ring (the restore's, the unit tests'): a random key of this process, so a
// hidden position it hands out opens only here.
type processKeys struct{ key []byte }

func newProcessKeys() processKeys {
	k := make([]byte, CursorKeySize)
	_, _ = rand.Read(k)
	return processKeys{key: k}
}

func (p processKeys) Active() (string, []byte) { return "process", p.key }

func (p processKeys) Key(id string) ([]byte, bool) { return p.key, id == "process" }

// The seal of a hidden position (file-transfer.md, R-STOR-017): the id of the last row a page scanned, the ID of the ring's key and an
// HMAC-SHA-256 over the repository, the listed folder and the id, cut to 16 bytes. A client can read the id, but cannot write the id of
// another item into a cursor: the server opens only a position it sealed for this repository and folder, so a forged cursor tells
// nothing about where a hidden item sorts.
const sealBytes = 16

func positionMAC(key []byte, rid int64, prefix string, id int64) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(strconv.FormatInt(rid, 10)))
	m.Write([]byte{0})
	m.Write([]byte(prefix))
	m.Write([]byte{0})
	m.Write([]byte(strconv.FormatInt(id, 10)))
	return m.Sum(nil)[:sealBytes]
}

// sealPosition is the cursor of a hidden position: hiddenPosition, then "<id>.<key id>.<mac>".
func sealPosition(keys CursorKeys, rid int64, prefix string, id int64) string {
	kid, key := keys.Active()
	return hiddenPosition + strconv.FormatInt(id, 10) + "." + kid + "." +
		base64.RawURLEncoding.EncodeToString(positionMAC(key, rid, prefix, id))
}

// openPosition reads the id of a sealed position; false when it is malformed, names a key the ring no longer holds or was not sealed
// for this repository and folder.
func openPosition(keys CursorKeys, rid int64, prefix, pos string) (int64, bool) {
	idText, rest, ok := strings.Cut(pos, ".")
	if !ok {
		return 0, false
	}
	i := strings.LastIndexByte(rest, '.')
	if i < 0 {
		return 0, false
	}
	kid, macText := rest[:i], rest[i+1:]
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return 0, false
	}
	mac, err := base64.RawURLEncoding.DecodeString(macText)
	if err != nil {
		return 0, false
	}
	key, ok := keys.Key(kid)
	if !ok || !hmac.Equal(mac, positionMAC(key, rid, prefix, id)) {
		return 0, false
	}
	return id, true
}

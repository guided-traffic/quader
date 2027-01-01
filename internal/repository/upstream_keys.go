package repository

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The upstream keys of a remote in every format that has them: what names a key in the part upstreamKeysRemoved of repository.narrowed,
// and the setting's text without the keys a replay takes out (R-REPO-061, Q-REPO-61180).

// upstreamKeySetting is one setting that holds public keys of the upstream.
type upstreamKeySetting struct {
	format, member string
	// read reads the stored text, which the save that stored it checked.
	read func(text string) (upstreamKeySet, error)
}

// upstreamKeySet is the keys of one setting.
type upstreamKeySet struct {
	// ids names each key in the order it is saved: an OpenPGP key by its fingerprint, an apk key by its key ID as apk.upstreamKeyList
	// shows it, a key of another format by the SHA-256 of its SubjectPublicKeyInfo.
	ids []string
	// keep writes the keys at the given places as the setting's text, with the read-only list beside it, nil for a format without one.
	keep func(places []int) (text string, list json.RawMessage)
}

const (
	hexRootKeys = "upstreamRootKeys"
	// upstreamKeysMember is the key setting the check of a stored package's signature reads (signatures.md R-SIG-006), in every format that
	// has one; Hex's two keys check its documents alone.
	upstreamKeysMember = "upstreamKeys"
)

// upstreamKeySettings are the key settings of a format's remotes, none for a format whose remotes have none.
func upstreamKeySettings(format string) []upstreamKeySetting {
	const keys = upstreamKeysMember
	switch format {
	case debFormat:
		return []upstreamKeySetting{{debFormat, keys, func(text string) (upstreamKeySet, error) { return openPGPKeys(text) }}}
	case rpmFormat:
		return []upstreamKeySetting{{rpmFormat, keys, func(text string) (upstreamKeySet, error) { return openPGPKeys(text) }}}
	case apkFormat:
		return []upstreamKeySetting{{apkFormat, keys, apkKeys}}
	case vsxFormat:
		return []upstreamKeySetting{{vsxFormat, keys, pemKeys}}
	case hexFormat:
		return []upstreamKeySetting{{hexFormat, hexRootKeys, pemKeys}, {hexFormat, "upstreamPublicKey", pemKeys}}
	}
	return nil
}

func openPGPKeys(text string) (upstreamKeySet, error) {
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(text), openpgp.Limits{}, openpgp.KeyPolicy{})
	if err != nil {
		return upstreamKeySet{}, err
	}
	set := upstreamKeySet{keep: func(places []int) (string, json.RawMessage) {
		kept := at(certs, places)
		return string(openpgp.ArmorCertificates(kept...)), archiveKeyListOf(kept)
	}}
	for _, c := range certs {
		set.ids = append(set.ids, c.Fingerprint)
	}
	return set, nil
}

func apkKeys(text string) (upstreamKeySet, error) {
	keys, err := adb.ParsePublicKeys([]byte(text))
	if err != nil {
		return upstreamKeySet{}, err
	}
	blocks := pemBlocks(text) // one for each key: the parser takes nothing else
	set := upstreamKeySet{keep: func(places []int) (string, json.RawMessage) {
		return joinPEM(at(blocks, places)), apkKeyListOf(at(keys, places))
	}}
	for _, k := range keys {
		set.ids = append(set.ids, hex.EncodeToString(k.ID[:]))
	}
	return set, nil
}

// pemKeys reads the public keys of a PEM text.
func pemKeys(text string) (upstreamKeySet, error) {
	blocks := pemBlocks(text)
	set := upstreamKeySet{keep: func(places []int) (string, json.RawMessage) { return joinPEM(at(blocks, places)), nil }}
	for _, b := range blocks {
		pub, err := x509.ParsePKIXPublicKey(b.Bytes)
		if err != nil {
			if pub, err = x509.ParsePKCS1PublicKey(b.Bytes); err != nil {
				return upstreamKeySet{}, err
			}
		}
		der, err := x509.MarshalPKIXPublicKey(pub)
		if err != nil {
			return upstreamKeySet{}, err
		}
		sum := sha256.Sum256(der)
		set.ids = append(set.ids, hex.EncodeToString(sum[:]))
	}
	if len(blocks) == 0 {
		return upstreamKeySet{}, errors.New("no PEM block")
	}
	return set, nil
}

func pemBlocks(text string) []*pem.Block {
	var out []*pem.Block
	for block, rest := pem.Decode([]byte(text)); block != nil; block, rest = pem.Decode(rest) {
		out = append(out, block)
	}
	return out
}

func joinPEM(blocks []*pem.Block) string {
	var out []byte
	for _, b := range blocks {
		out = append(out, pem.EncodeToMemory(b)...)
	}
	return string(out)
}

func at[T any](all []T, places []int) []T {
	out := make([]T, len(places))
	for i, p := range places {
		out[i] = all[p]
	}
	return out
}

// keyTextOf is a key setting's text of a format's member, "" for none or null.
func keyTextOf(member map[string]json.RawMessage, name string) string {
	var s *string
	if raw, ok := member[name]; ok && json.Unmarshal(raw, &s) == nil && s != nil {
		return trimKeys(*s)
	}
	return ""
}

// upstreamKeysOf is the text of upstreamKeys of a document's format, "" for none and for a format without it.
func upstreamKeysOf(d *Document) string {
	m, ok := formatMemberOf(d.Format)
	if !ok {
		return ""
	}
	return keyTextOf(objectMembers(m.read(&d.Settings)), upstreamKeysMember)
}

// upstreamKeyIDs names the keys of every key setting of a document's format; a text that does not read names none.
func upstreamKeyIDs(d *Document) []string {
	m, ok := formatMemberOf(d.Format)
	if !ok {
		return nil
	}
	member := objectMembers(m.read(&d.Settings))
	var out []string
	for _, k := range upstreamKeySettings(d.Format) {
		if text := keyTextOf(member, k.member); text != "" {
			set, err := k.read(text)
			if err != nil {
				continue
			}
			out = append(out, set.ids...)
		}
	}
	return out
}

// upstreamKeysRemoved lists the keys an update takes out of the upstream keys of a remote repository: those of the stored document that
// the new one lacks (Q-DEB-42).
func upstreamKeysRemoved(cur, nd *Document) []string {
	if cur.Class != Remote {
		return nil
	}
	after := upstreamKeyIDs(nd)
	var out []string
	for _, id := range upstreamKeyIDs(cur) {
		if !slices.Contains(after, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// validKeyID reports whether s names a key as upstreamKeySet.ids does: 40 upper-case hexadecimal digits of an OpenPGP fingerprint, or 32 or
// 64 lower-case ones.
func validKeyID(s string) bool {
	if validFingerprint(s) {
		return true
	}
	if len(s) != 32 && len(s) != 64 {
		return false
	}
	return !slices.ContainsFunc([]byte(s), func(c byte) bool { return (c < '0' || c > '9') && (c < 'a' || c > 'f') })
}

package semver

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The bytes of a key's parts (Key): a dev- branch before every other version, then a version's parts in version_compare's order of
// special forms (dev < alpha < beta < RC < a number < patch, R-COMPOSER-004), where the end of a version stands between RC and a
// number, as version_compare compares a version's missing part.
const (
	keyBranch   byte = 0x01
	keyNumbered byte = 0x02

	keyUnknown byte = 0x0F
	keyDev     byte = 0x10
	keyAlpha   byte = 0x11
	keyBeta    byte = 0x12
	keyRC      byte = 0x13
	keyEnd     byte = 0x14
	keyNumber  byte = 0x15
	keyPatch   byte = 0x16
)

// Key is the stored sort key of a version as written (api-and-ui.md R-API-029): its bytewise order is Compare's order of the versions'
// normalized forms, a version that does not normalize is no version (versionkey.NotVersion) and sorts first by its bytes, and the
// version as written breaks a tie, so that two spellings of one version ("1.2.0" and "v1.2.0") are two keys next to each other.
func Key(version string) []byte {
	n, err := Normalize(version)
	if err != nil {
		return versionkey.Of(nil, false, version)
	}
	return versionkey.Of(normalizedKey(n), true, version)
}

// normalizedKey encodes a normalized version: a branch by its name, which Compare orders by strings.Compare, and any other version
// part by part as php_version_compare reads its canonical form. Two parts version_compare finds equal ("a" and "alpha", "01" and "1")
// have one encoding, and the end of the version is a part of its own, so no key is a prefix of another.
func normalizedKey(n string) []byte {
	if IsBranch(n) {
		return versionkey.Text([]byte{keyBranch}, n)
	}
	k := []byte{keyNumbered}
	if c := cstring(n); c != "" {
		for p := range strings.SplitSeq(canonicalize(c), ".") {
			if p != "" && isDigit(p[0]) {
				k = versionkey.Number(append(k, keyNumber), p)
				continue
			}
			k = append(k, specialKey(p))
		}
	}
	return append(k, keyEnd)
}

// specialKey is the byte of a part that is no number: its rank among version_compare's special forms.
func specialKey(part string) byte {
	switch specialOrder(part) {
	case 0:
		return keyDev
	case 1:
		return keyAlpha
	case 2:
		return keyBeta
	case 3:
		return keyRC
	case 4:
		return keyNumber // "#", which version_compare ranks as a number; a normalized version holds none
	case 5:
		return keyPatch
	}
	return keyUnknown
}

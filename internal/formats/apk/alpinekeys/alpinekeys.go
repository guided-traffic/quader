// Package alpinekeys holds the public keys Alpine Linux signs its indexes and packages with (formats/alpine.md R-APK-017): the 18
// files of /usr/share/apk/keys of the image alpine:3.25.1, which the package alpine-keys ships and apk trusts, unchanged. The format
// gives them to its preset alpine as apk.upstreamKeys (Q-APK-8), and the signatures ship them as the anchor alpine-keys (R-APK-024,
// package APK-7). It embeds the files and nothing else, so that both a format (the edge) and the signatures (the domain) can import it.
//
// fetch.sh copied them; TestR_APK_017_AlpinesKeysArePinned of this package pins every key id. A key change of Alpine is a release of
// Quader (Q-REPO-379's rule, R-APK-017).
package alpinekeys

import (
	"embed"
	"io/fs"
	"slices"
)

//go:embed keys/*.rsa.pub
var files embed.FS

// Key is one key file: the name apk finds it by in /etc/apk/keys, which a v2 index's signature names, and its PEM.
type Key struct {
	Name string
	PEM  []byte
}

// Keys returns the keys in the order of their names, copies.
func Keys() []Key {
	names, err := fs.Glob(files, "keys/*.rsa.pub")
	if err != nil {
		panic("alpinekeys: " + err.Error()) // the pattern is a constant
	}
	slices.Sort(names)
	out := make([]Key, 0, len(names))
	for _, n := range names {
		b, err := files.ReadFile(n)
		if err != nil {
			panic("alpinekeys: " + err.Error()) // an embedded file reads
		}
		out = append(out, Key{Name: n[len("keys/"):], PEM: b})
	}
	return out
}

// PEM returns every key, one PEM block after the other in the order of Keys: the value of apk.upstreamKeys of the preset alpine.
func PEM() string {
	var b []byte
	for _, k := range Keys() {
		b = append(b, k.PEM...)
	}
	return string(b)
}

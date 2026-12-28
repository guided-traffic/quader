// Package openwrtkeys holds the public keys OpenWrt signs its apk indexes with (formats/alpine.md R-APK-017): the two ECDSA P-256 files
// of apk/ in OpenWrt's keyring repository at the commit OpenWrt 25.12's package openwrt-keyring pins, openwrt-25.12.pem (the releases
// 25.12.x) and openwrt-snapshots.pem (the snapshots), unchanged. The format gives them to its preset openwrt as apk.upstreamKeys (Q-APK-8).
// It embeds the files and nothing else, as alpinekeys does.
//
// fetch.sh copied them; TestR_APK_017_OpenWrtsKeysArePinned of this package pins every key id. A key change of OpenWrt, a new release
// line's key included, is a release of Quader (Q-REPO-379's rule, R-APK-017).
package openwrtkeys

import (
	"embed"
	"io/fs"
	"slices"
)

//go:embed keys/*.pem
var files embed.FS

// Key is one key file: the name OpenWrt installs it under in /etc/apk/keys, and its PEM.
type Key struct {
	Name string
	PEM  []byte
}

// Keys returns the keys in the order of their names, copies.
func Keys() []Key {
	names, err := fs.Glob(files, "keys/*.pem")
	if err != nil {
		panic("openwrtkeys: " + err.Error()) // the pattern is a constant
	}
	slices.Sort(names)
	out := make([]Key, 0, len(names))
	for _, n := range names {
		b, err := files.ReadFile(n)
		if err != nil {
			panic("openwrtkeys: " + err.Error()) // an embedded file reads
		}
		out = append(out, Key{Name: n[len("keys/"):], PEM: b})
	}
	return out
}

// PEM returns every key, one PEM block after the other in the order of Keys: the value of apk.upstreamKeys of the preset openwrt.
func PEM() string {
	var b []byte
	for _, k := range Keys() {
		b = append(b, k.PEM...)
	}
	return string(b)
}

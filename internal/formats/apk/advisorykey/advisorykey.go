// Package advisorykey names what an apk package is matched by against the advisories of OSV's ecosystem Alpine
// (docs/spec/formats/alpine.md R-APK-023, Q-APK-11, Q-APK-65; vulnerability-scanning.md R-VULN-009).
//
// Alpine's records (Alpine's SecDB as osv.dev converts it) name a source package in one release branch: the entry's ecosystem is
// "Alpine:v3.25", its name "proftpd", its versions apk versions. A stored package file names its source package as its origin and stands
// in a directory whose path names the branch: "v3.25/main/x86_64". Both sides meet in one key, "<branch>/<origin>" ("v3.25/proftpd"); the
// version of the key is the package's own, since a subpackage carries its origin's version.
//
// It is a leaf: the format's adapter maps the advisory side with it, the scanning's evaluation and report the stored side, so both spell
// one key.
package advisorykey

import (
	"net/url"
	"strings"
)

// Ecosystem is OSV's name of Alpine's advisory data; an entry of a release branch is "Alpine:v<major>.<minor>".
const Ecosystem = "Alpine"

// EcosystemOfUpstream is the ecosystem a remote whose upstream is the URL is matched in: none for OpenWrt's host downloads.openwrt.org and
// its other hosts below openwrt.org, whose packages no OSV ecosystem lists (H-4022); Alpine for every other host, whose packages the
// branch of their path decides (Q-APK-65).
func EcosystemOfUpstream(upstreamURL string) string {
	u, err := url.Parse(upstreamURL)
	if err != nil {
		return Ecosystem
	}
	if h := strings.ToLower(u.Hostname()); h == "openwrt.org" || strings.HasSuffix(h, ".openwrt.org") {
		return ""
	}
	return Ecosystem
}

// Key is the key of a source package in a branch: "v3.25/proftpd".
func Key(branch, origin string) string { return branch + "/" + origin }

// SplitKey splits a key into its branch and its source package; false for a string that is no key.
func SplitKey(key string) (branch, origin string, ok bool) {
	branch, origin, ok = strings.Cut(key, "/")
	if !ok || !IsBranch(branch) || origin == "" {
		return "", "", false
	}
	return branch, origin, true
}

// ReleaseOf is the branch an advisory entry's qualifier names: "v3.25" of "Alpine:v3.25"; false for a qualifier that is no branch
// ("edge" has no records).
func ReleaseOf(qualifier string) (string, bool) {
	if !IsBranch(qualifier) {
		return "", false
	}
	return qualifier, true
}

// IsBranch reports whether s names a release branch of Alpine: "v", a major and a minor number, each of one to four digits ("v3.25").
func IsBranch(s string) bool {
	major, minor, ok := strings.Cut(strings.TrimPrefix(s, "v"), ".")
	return ok && len(s) > 0 && s[0] == 'v' && digits(major) && digits(minor)
}

// BranchOf is the branch a package stands in: the first directory of the form v<major>.<minor> of the remote's upstream URL's path
// followed by the package's directory ("https://dl-cdn.alpinelinux.org/alpine/" and "v3.25/main/x86_64" give v3.25, as do
// "https://dl-cdn.alpinelinux.org/alpine/v3.25/main/" and "x86_64"). upstreamURL is "" for a local repository. false for a path that
// names none: edge, latest-stable, OpenWrt's trees, a layout of the repository's own (H-4021, H-4022).
func BranchOf(upstreamURL, dir string) (string, bool) {
	var dirs []string
	if upstreamURL != "" {
		if u, err := url.Parse(upstreamURL); err == nil {
			dirs = strings.Split(u.Path, "/")
		}
	}
	for _, d := range append(dirs, strings.Split(dir, "/")...) {
		if IsBranch(d) {
			return d, true
		}
	}
	return "", false
}

// KeyOf is the key a stored package file is matched under: the branch of its directory and its origin, its name when it names none.
// false for a directory that names no branch.
func KeyOf(upstreamURL, dir, name, origin string) (string, bool) {
	branch, ok := BranchOf(upstreamURL, dir)
	if !ok {
		return "", false
	}
	if origin == "" {
		origin = name
	}
	return Key(branch, origin), true
}

// Released reports whether any of a version's directories names a branch that has says the advisory data covers: a version that stands
// only in directories that name none (edge), or one the data has no entry of (a branch older than its records, a directory of the
// publisher's own that is only named like one), is compared with nothing, which the report says by its own state (R-VULN-039 no_release,
// Q-APK-11840).
func Released(upstreamURL string, dirs []string, has func(branch string) bool) bool {
	for _, d := range dirs {
		if b, ok := BranchOf(upstreamURL, d); ok && has(b) {
			return true
		}
	}
	return false
}

// digits reports whether s is one to four decimal digits.
func digits(s string) bool {
	if s == "" || len(s) > 4 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Package advisorykey names what an RPM package is matched by against the advisories of OSV's ecosystems `Rocky Linux` and `AlmaLinux`
// (docs/spec/formats/rpm.md R-RPM-027, Q-RPM-32; vulnerability-scanning.md R-VULN-009).
//
// Both distributions' records name a binary package in one major release: the entry's ecosystem is "Rocky Linux:9" or "AlmaLinux:10",
// its name "kernel-core", its versions an <EVR> in rpm's order. A stored package names its major release in its release, `.el9` or
// `.el10_1`. Both sides meet in one key, "<major>/<name>" ("9/kernel-core"); the version of the key is the stored <EVR>.
//
// It is a leaf: the format's adapter maps the advisory side with it, the scanning's evaluation the stored side, so both spell one key.
package advisorykey

import (
	"net/url"
	"strings"
)

// The ecosystems of OSV whose records Quader imports for RPM, as OSV spells them.
const (
	RockyLinux = "Rocky Linux"
	AlmaLinux  = "AlmaLinux"
)

// Ecosystems are the ecosystems of RPM, Rocky Linux first.
func Ecosystems() []string { return []string{RockyLinux, AlmaLinux} }

// EcosystemOfUpstream is the ecosystem a remote whose upstream is the URL is matched in, by the hosts of the presets of Rocky Linux and
// AlmaLinux (R-RPM-015, R-RPM-027); "" for another host (H-4003).
func EcosystemOfUpstream(upstreamURL string) string {
	u, err := url.Parse(upstreamURL)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "dl.rockylinux.org":
		return RockyLinux
	case "repo.almalinux.org":
		return AlmaLinux
	}
	return ""
}

// Key is the key of a package name in a major release: "9/kernel-core".
func Key(major, name string) string { return major + "/" + name }

// SplitKey splits a key into its major release and its package name; false for a string that is no key.
func SplitKey(key string) (major, name string, ok bool) {
	major, name, ok = strings.Cut(key, "/")
	if !ok || !number(major) || name == "" {
		return "", "", false
	}
	return major, name, true
}

// ReleaseOf is the major release an advisory entry's qualifier names: "9" of "Rocky Linux:9"; false for a qualifier that is no major
// release.
func ReleaseOf(qualifier string) (string, bool) {
	if !number(qualifier) {
		return "", false
	}
	return strings.TrimLeft(qualifier, "0"), true
}

// Major is the major release an <EVR>'s release names: the digits after the last "el" that follows a "." or a "+" ("503.el9" is 9,
// "611.54.6.el9_7" is 9, "3.module+el8.9.0+1234+abcd" is 8); false for a release that names none (a package rebuilt for no enterprise
// release, H-4003).
func Major(evr string) (string, bool) {
	cut := strings.LastIndexByte(evr, '-')
	if cut < 0 {
		return "", false
	}
	release := evr[cut+1:]
	for i := len(release) - 2; i > 0; i-- {
		if release[i] != 'e' || release[i+1] != 'l' || (release[i-1] != '.' && release[i-1] != '+') {
			continue
		}
		j := i + 2
		for j < len(release) && release[j] >= '0' && release[j] <= '9' {
			j++
		}
		if d := release[i+2 : j]; number(d) {
			return strings.TrimLeft(d, "0"), true
		}
	}
	return "", false
}

// KeyOf is the key a stored package of the name and <EVR> is matched under; false for a release that names no major release.
func KeyOf(name, evr string) (string, bool) {
	major, ok := Major(evr)
	if !ok {
		return "", false
	}
	return Key(major, name), true
}

// number reports whether s is a decimal number of at most four digits that is not 0: a major release.
func number(s string) bool {
	if s == "" || len(s) > 4 || strings.TrimLeft(s, "0") == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

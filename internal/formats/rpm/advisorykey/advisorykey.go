// Package advisorykey names what an RPM package is matched by against the advisories of OSV's ecosystems `Rocky Linux`, `AlmaLinux` and
// `openSUSE` (docs/spec/formats/rpm.md R-RPM-027, Q-RPM-32, Q-RPM-13820 to Q-RPM-13860; vulnerability-scanning.md R-VULN-009).
//
// The three name a binary package in one release: the entry's ecosystem is "Rocky Linux:9", "AlmaLinux:10" or "openSUSE:Leap 15.6", its
// versions are in rpm's order. A package of the first two names its major release in its own release, `.el9` or `.el10_1`; a package of
// openSUSE stands below a path that names it, `update/leap/15.6/oss/`. Both sides meet in one key, "<release>/<name>" ("9/kernel-core",
// "Leap 15.6/netty").
//
// It is a leaf: the format's adapter maps the advisory side with it, the scanning's evaluation and report the stored side, so all spell
// one key.
package advisorykey

import (
	"net/url"
	"strings"
)

// The ecosystems of OSV whose records Quader imports for RPM, as OSV spells them.
const (
	RockyLinux = "Rocky Linux"
	AlmaLinux  = "AlmaLinux"
	OpenSUSE   = "openSUSE"
)

// The releases of openSUSE as its records name them; a Leap and a Leap Micro are followed by their number.
const (
	tumbleweed = "Tumbleweed"
	leap       = "Leap "
	leapMicro  = "Leap Micro "
)

// The distributions a repository's setting rpm.distribution names.
const (
	DistributionRocky    = "rocky"
	DistributionAlma     = "alma"
	DistributionOpenSUSE = "opensuse"
)

// Ecosystems are the ecosystems of RPM, Rocky Linux first.
func Ecosystems() []string { return []string{RockyLinux, AlmaLinux, OpenSUSE} }

// EcosystemOfDistribution is the ecosystem of a distribution as rpm.distribution names it; "" for no such name.
func EcosystemOfDistribution(distribution string) string {
	switch distribution {
	case DistributionRocky:
		return RockyLinux
	case DistributionAlma:
		return AlmaLinux
	case DistributionOpenSUSE:
		return OpenSUSE
	}
	return ""
}

// EcosystemOf is the ecosystem a local or a remote repository is matched in: that of the distribution its settings name, which a person
// wrote, else that of its upstream's host; "" for neither (R-RPM-027, Q-RPM-85340). A local repository has no upstream ("").
func EcosystemOf(distribution, upstreamURL string) string {
	if eco := EcosystemOfDistribution(distribution); eco != "" {
		return eco
	}
	return EcosystemOfUpstream(upstreamURL)
}

// EcosystemOfUpstream is the ecosystem a remote whose upstream is the URL is matched in, by the hosts that serve the trees of the
// presets of Rocky Linux, AlmaLinux and openSUSE (R-RPM-015, R-RPM-027); "" for another host (H-4003).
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
	case "downloadcontentcdn.opensuse.org", "download.opensuse.org":
		return OpenSUSE
	}
	return ""
}

// ReleaseIn is the release a package of a repository of the ecosystem stands in: of openSUSE the one the upstream URL's path followed by the
// package's path names, of the others the one its <EVR> names (Major).
func ReleaseIn(ecosystem, upstreamURL, path, evr string) (string, bool) {
	if ecosystem == OpenSUSE {
		return PathRelease(upstreamURL, path)
	}
	return Major(evr)
}

// PathRelease is the release of openSUSE a path names, in the layout of its download hosts (Q-RPM-13840): "tumbleweed" is Tumbleweed,
// "leap/15.6" is Leap 15.6, "leap-micro/5.5" is Leap Micro 5.5. The path is the upstream URL's followed by the one below it. False for a
// path that names none, for one below "repositories", whose projects build packages of their own, and for one below "non-oss", whose
// packages Quader keeps no advisories of (Q-RPM-13840).
func PathRelease(upstreamURL, path string) (string, bool) {
	var dirs []string
	if u, err := url.Parse(upstreamURL); err == nil {
		dirs = strings.Split(strings.Trim(u.Path, "/"), "/")
	}
	dirs = append(dirs, strings.Split(path, "/")...)
	release := ""
	for i, d := range dirs {
		number := ""
		if i+1 < len(dirs) && pointRelease(dirs[i+1]) {
			number = dirs[i+1]
		}
		switch {
		case d == "repositories" || d == "non-oss":
			return "", false
		case release != "":
		case d == "tumbleweed":
			release = tumbleweed
		case d == "leap" && number != "":
			release = leap + number
		case d == "leap-micro" && number != "":
			release = leapMicro + number
		}
	}
	return release, release != ""
}

// Key is the key of a package name in a release: "9/kernel-core".
func Key(release, name string) string { return release + "/" + name }

// SplitKey splits a key into its release and its package name; false for a string that is no key.
func SplitKey(key string) (release, name string, ok bool) {
	release, name, ok = strings.Cut(key, "/")
	if of, is := ReleaseOf(release); !ok || !is || of != release || name == "" {
		return "", "", false
	}
	return release, name, true
}

// ReleaseOf is the release an advisory entry's qualifier names: "9" of "Rocky Linux:9", "Leap 15.6" of "openSUSE:Leap 15.6"; false for a
// qualifier that is none, "Leap 15.6 NonFree" among them (Q-RPM-13840).
func ReleaseOf(qualifier string) (string, bool) {
	if number(qualifier) {
		return strings.TrimLeft(qualifier, "0"), true
	}
	for _, line := range []string{leapMicro, leap} {
		if n, ok := strings.CutPrefix(qualifier, line); ok {
			return qualifier, pointRelease(n)
		}
	}
	return qualifier, qualifier == tumbleweed
}

// Major is the major release an <EVR>'s release names: the digits after the last "el" that follows a ".", a "+" or a "_" ("503.el9" is 9,
// "611.54.6.el9_7" is 9, a module build's "3.module+el8.9.0+1234+abcd" and, as AlmaLinux writes it, "9.module_el8.10.0+4249+5ffd6db7" are
// 8); false for a release that names none (a package rebuilt for no enterprise
// release, H-4003).
func Major(evr string) (string, bool) {
	cut := strings.LastIndexByte(evr, '-')
	if cut < 0 {
		return "", false
	}
	release := evr[cut+1:]
	for i := len(release) - 2; i > 0; i-- {
		if release[i] != 'e' || release[i+1] != 'l' || !strings.ContainsRune(".+_", rune(release[i-1])) {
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

// KeyOf is the key a stored package of Rocky Linux or AlmaLinux is matched under, by its name and <EVR>; false for a release that names no
// major release.
func KeyOf(name, evr string) (string, bool) {
	major, ok := Major(evr)
	if !ok {
		return "", false
	}
	return Key(major, name), true
}

// KeyIn is the key and the version a stored package of a repository of the ecosystem is matched under; false for a package that stands in no
// release (ReleaseIn). A version of openSUSE is read without its epoch (WithoutEpoch).
func KeyIn(ecosystem, upstreamURL, path, name, evr string) (key, version string, ok bool) {
	release, ok := ReleaseIn(ecosystem, upstreamURL, path, evr)
	if !ok {
		return "", "", false
	}
	if ecosystem == OpenSUSE {
		evr = WithoutEpoch(evr)
	}
	return Key(release, name), evr, true
}

// Released reports whether a package stands in a release that has says the advisory data covers: one that names no release, or one the
// data has no entry of, is compared with nothing, which the report says by its own state (R-VULN-039 no_release, Q-RPM-13860).
func Released(ecosystem, upstreamURL, path, evr string, has func(release string) bool) bool {
	r, ok := ReleaseIn(ecosystem, upstreamURL, path, evr)
	return ok && has(r)
}

// WithoutEpoch is an <EVR> without its epoch, the form openSUSE's records name a version in (Q-RPM-13850).
func WithoutEpoch(evr string) string {
	_, rest := cutEpoch(evr)
	return rest
}

// AlignEpoch is an advisory's <EVR> with the epoch of the stored package where that has two digits or more and the advisory names its last
// digit alone, as OSV's records of Rocky Linux do (Q-RPM-100050); any other advisory's as it is. No epoch is 0.
func AlignEpoch(stored, advisory string) string {
	epoch, _ := cutEpoch(stored)
	last, rest := cutEpoch(advisory)
	if len(epoch) < 2 || len(last) != 1 || !strings.HasSuffix(epoch, last) {
		return advisory
	}
	return epoch + ":" + rest
}

// cutEpoch splits an <EVR> into its epoch, without leading zeros and "0" when it names none, and the rest.
func cutEpoch(evr string) (epoch, rest string) {
	epoch, rest, ok := strings.Cut(evr, ":")
	if !ok || !digits(epoch) {
		return "0", evr
	}
	if epoch = strings.TrimLeft(epoch, "0"); epoch == "" {
		epoch = "0"
	}
	return epoch, rest
}

// pointRelease reports whether s is a release of the form "15.6": two numbers of one to four digits.
func pointRelease(s string) bool {
	major, minor, ok := strings.Cut(s, ".")
	return ok && len(major) <= 4 && len(minor) <= 4 && digits(major) && digits(minor)
}

// number reports whether s is a decimal number of at most four digits that is not 0: a major release.
func number(s string) bool {
	return len(s) <= 4 && digits(s) && strings.TrimLeft(s, "0") != ""
}

// digits reports whether s is one or more decimal digits.
func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

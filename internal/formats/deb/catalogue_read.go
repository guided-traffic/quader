package deb

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a binary package's name, name=version, name/suite and name:arch as
// apt takes them, the command of apt, apt-get, aptitude or apt-cache, and the package's page on packages.debian.org or
// packages.ubuntu.com.

var _ discover.LookupReader = remoteAdapter{}

// aptValued are the flags of apt's commands that take a value.
func aptValued() []string {
	return []string{"-t", "--target-release", "--default-release", "-o", "--option", "-c", "--config-file", "-a", "--host-architecture"}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "apt install", Valued: aptValued()},
			{Words: "apt-get install", Valued: aptValued()},
			{Words: "aptitude install", Valued: aptValued()},
			{Words: "apt show", Valued: aptValued()},
			{Words: "apt-cache show", Valued: aptValued()},
			{Words: "apt-cache policy", Valued: aptValued()},
			{Words: "apt-cache madison", Valued: aptValued()},
			{Words: "apt download", Valued: aptValued()},
			{Words: "apt-get download", Valued: aptValued()},
		},
		Pages: []discover.SitePage{
			// https://packages.debian.org/bookworm/curl, …/bookworm/amd64/curl/download
			{Pattern: regexp.MustCompile(`^packages\.(?:debian\.org|ubuntu\.com)/(?:[^/]+/)+?(?P<name>[a-z0-9][a-z0-9+.-]+)/?(?:download/?)?$`)},
		},
	}
}

// debName is a binary package's name (Debian Policy 5.6.1).
var debName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)

// ReadLookup implements [discover.LookupReader]: the package a text names in lower case, the version name=version pins as the version
// asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, version := strings.ToLower(strings.TrimSpace(t.Name)), t.Version
	if n, v, ok := strings.Cut(name, "="); ok {
		name, version = n, v
	}
	name, _, _ = strings.Cut(name, "/") // name/suite
	name, _, _ = strings.Cut(name, ":") // name:arch
	if !debName.MatchString(name) {
		return discover.Typed{}, formats.NameShapeError("A Debian lookup takes a binary package's name, for example curl or " +
			"libssl3; name=version, an apt install command and the package's page on packages.debian.org or packages.ubuntu.com are read " +
			"as the package they name.")
	}
	return discover.Typed{Name: name, Version: discover.Pinned(version)}, nil
}

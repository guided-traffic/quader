package rpm

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a package's name, the command of dnf, yum, microdnf or zypper that
// installs it or tells of it, and the package's page on packages.fedoraproject.org.

var _ discover.LookupReader = remoteAdapter{}

// dnfValued are the flags of the install commands that take a value.
func dnfValued() []string {
	return []string{
		"--repo", "--repoid", "--enablerepo", "--disablerepo", "--setopt", "--releasever", "-c", "--config", "--installroot", "-x", "--exclude",
		"--forcearch", "-r", "--repo-name", "--from", "-p", "--plus-content",
	}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "dnf install", Valued: dnfValued()},
			{Words: "dnf in", Valued: dnfValued()},
			{Words: "dnf info", Valued: dnfValued()},
			{Words: "dnf download", Valued: dnfValued()},
			{Words: "yum install", Valued: dnfValued()},
			{Words: "yum info", Valued: dnfValued()},
			{Words: "microdnf install", Valued: dnfValued()},
			{Words: "zypper install", Valued: dnfValued()},
			{Words: "zypper in", Valued: dnfValued()},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^packages\.fedoraproject\.org/pkgs/[^/]+/(?P<name>[^/]+)`)},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the package a text names; an rpm name keeps its case (NetworkManager).
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name := strings.TrimSpace(t.Name)
	if !rpmver.ValidName(name) {
		return discover.Typed{}, formats.NameShapeError("A package's name as rpm writes it: letters, digits and ._+- after a letter or a " +
			"digit, for example bash or python3-libs; a dnf, yum or zypper install command is read as the package it names.")
	}
	return discover.Typed{Name: name, Version: discover.Pinned(t.Version)}, nil
}

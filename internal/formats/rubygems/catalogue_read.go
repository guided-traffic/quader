package rubygems

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286; formats/rubygems.md R-GEMS-018): a gem's name as it is written, the
// commands gem install, gem fetch and bundle add with the version their flag names, and the gem's page on rubygems.org.
//
//	"gem install rails -v 8.1.1"                    ─▶ rails, version 8.1.1
//	"https://rubygems.org/gems/rails/versions/8.0.4" ─▶ rails, version 8.0.4

var _ discover.LookupReader = remoteAdapter{}

// gemValued are the flags of gem install and gem fetch that take a value; -v names the version.
func gemValued() []string {
	return []string{"--version", "-s", "--source", "--platform", "-i", "--install-dir", "-n", "--bindir", "-P", "--trust-policy", "-g", "--file"}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "gem install", Valued: gemValued(), VersionFlag: "-v"},
			{Words: "gem fetch", Valued: gemValued(), VersionFlag: "-v"},
			{Words: "bundle add", Valued: []string{"--group", "-g", "--source", "-s", "--require", "-r", "--path", "--git", "--branch"}, VersionFlag: "--version"},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^(?:www\.)?rubygems\.org/gems/(?P<name>[^/]+)(?:/versions/(?P<version>[^/]+))?`)},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the gem a text names, as it is written, and the version it pins as the version asked; a
// version of a platform's file (8.1.1-x86_64-linux in a page's address) names its version.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name := strings.TrimSpace(t.Name)
	if !validName(name) {
		return discover.Typed{}, formats.NameShapeError("A RubyGems lookup takes a gem's name as it is written, for example rails or " +
			"Acme_Tools; gem install, gem fetch and bundle add and the gem's page on rubygems.org are read as the gem they name.")
	}
	version := discover.Pinned(t.Version)
	if v, _, ok := strings.Cut(version, "-"); ok {
		version = v
	}
	return discover.Typed{Name: name, Version: version}, nil
}

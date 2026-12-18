package ansible

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a collection's or a role's name, <namespace>.<name>, with a version as
// ansible-galaxy takes it (community.general:10.1.0, geerlingguy.docker,7.4.1), the install commands of ansible-galaxy, the page of the
// collection or the role on Galaxy, and a role's package role/<id> (R-ANS-056).

var _ discover.LookupReader = remoteAdapter{}

// galaxyValued are the flags of ansible-galaxy's install commands that take a value.
func galaxyValued() []string {
	return []string{
		"-p", "--collections-path", "--roles-path", "-r", "--requirements-file", "-s", "--server", "--api-key", "--timeout", "--keyring",
		"--signature", "--required-valid-signature-count", "--ignore-signature-status-code",
	}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "ansible-galaxy collection install", Valued: galaxyValued()},
			{Words: "ansible-galaxy collection download", Valued: galaxyValued()},
			{Words: "ansible-galaxy role install", Valued: galaxyValued()},
			{Words: "ansible-galaxy install", Valued: galaxyValued()},
			{Words: "ansible-galaxy role info", Valued: galaxyValued()},
			{Words: "ansible-galaxy info", Valued: galaxyValued()},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^galaxy\.ansible\.com/ui/repo/published/(?P<name>[^/]+)/(?P<name>[^/]+)`), Join: "."},
			{Pattern: regexp.MustCompile(`^galaxy\.ansible\.com/ui/standalone/roles/(?P<name>[^/]+)/(?P<name>[^/]+)`), Join: "."},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the name a text names in lower case, the version it pins as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, version := strings.ToLower(strings.TrimSpace(t.Name)), t.Version
	if roleIDOf(name) != "" {
		return discover.Typed{Name: name}, nil
	}
	if i := strings.IndexAny(name, ":,"); i > 0 {
		name, version = name[:i], strings.TrimLeft(name[i+1:], "=")
	}
	owner, role, isPair := strings.Cut(name, ".")
	if _, _, ok := collection.SplitName(name); !ok && (!isPair || !roleWordOK(owner) || !roleWordOK(role)) {
		return discover.Typed{}, formats.NameShapeError("An Ansible lookup takes a collection's or a role's name, <namespace>.<name>, for " +
			"example community.general or geerlingguy.docker; a version after a colon, an ansible-galaxy install command and the page on " +
			"Galaxy are read as what they name.")
	}
	return discover.Typed{Name: name, Version: discover.Pinned(version)}, nil
}

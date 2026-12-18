package terraform

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a provider's <namespace>/<type> or origin address, a module's
// <namespace>/<name>/<system>, the source and version of a required_providers entry or a module block, the page of the Terraform
// Registry or of the OpenTofu Registry's search, and a provider's type alone, which Terraform and OpenTofu read in the namespace
// hashicorp when a configuration names no source (Q-CUR-292).

var _ discover.LookupReader = remoteAdapter{}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{{Words: "terraform init"}, {Words: "tofu init"}},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^registry\.terraform\.io/providers/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^registry\.terraform\.io/modules/(?P<name>[^/]+)/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^search\.opentofu\.org/provider/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^search\.opentofu\.org/module/(?P<name>[^/]+)/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
		},
	}
}

var (
	// sourceAttr and versionAttr are the attributes of a required_providers entry or a module block.
	sourceAttr  = regexp.MustCompile(`\bsource\s*=\s*"([^"]+)"`)
	versionAttr = regexp.MustCompile(`\bversion\s*=\s*"([^"]+)"`)
	// providerType is a provider's type alone: the local name a configuration uses without a source.
	providerType = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// impliedNamespace is the namespace Terraform and OpenTofu give a provider a configuration names without a source.
const impliedNamespace = "hashicorp"

// ReadLookup implements [discover.LookupReader]: the package name the remote stores what the text names under (R-TF-019), the version it
// pins as the version asked.
func (remoteAdapter) ReadLookup(base *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, version := strings.TrimSpace(t.Name), t.Version
	if m := sourceAttr.FindStringSubmatch(name); m != nil {
		if v := versionAttr.FindStringSubmatch(name); v != nil {
			version = v[1]
		}
		name, _, _ = strings.Cut(m[1], "//") // a module's subdirectory
	}
	if providerType.MatchString(name) {
		name = impliedNamespace + "/" + name
	}
	l, err := readLookup(base, name)
	if err != nil {
		return discover.Typed{}, err
	}
	version = strings.TrimPrefix(version, "v")
	if version == "latest" {
		version = ""
	}
	return discover.Typed{Name: l.pkg(), Version: discover.Pinned(version)}, nil
}

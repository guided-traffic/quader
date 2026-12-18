package pypi

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a project's name, a requirement as pip takes it (PEP 508: extras, a
// version specifier, a marker), the install command of pip, uv, Poetry, pipx or PDM, or the project's page on pypi.org.

var _ discover.LookupReader = remoteAdapter{}

// pipValued are the flags of the install commands that take a value.
func pipValued() []string {
	return []string{
		"-i", "--index-url", "--extra-index-url", "--index", "--default-index", "-f", "--find-links", "-c", "--constraint", "-t", "--target",
		"--prefix", "--root", "--platform", "--python-version", "--implementation", "--abi", "--only-binary", "--no-binary", "--trusted-host",
		"-p", "--python", "-G", "--group", "--optional", "--source", "--with", "--extra", "--suffix", "--spec",
	}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "pip install", Valued: pipValued()},
			{Words: "pip3 install", Valued: pipValued()},
			{Words: "pip download", Valued: pipValued()},
			{Words: "pip show"},
			{Words: "python -m pip install", Valued: pipValued()},
			{Words: "python3 -m pip install", Valued: pipValued()},
			{Words: "py -m pip install", Valued: pipValued()},
			{Words: "uv add", Valued: pipValued()},
			{Words: "uv pip install", Valued: pipValued()},
			{Words: "uv tool install", Valued: pipValued()},
			{Words: "uvx", Valued: pipValued()},
			{Words: "poetry add", Valued: pipValued()},
			{Words: "pipx install", Valued: pipValued()},
			{Words: "pipx run", Valued: pipValued()},
			{Words: "pdm add", Valued: pipValued()},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^(?:www\.)?pypi\.org/project/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
		},
	}
}

// requirement is a PEP 508 requirement's name and the version its specifier pins with == or ===: "requests[socks]==2.32.3;
// python_version>'3.8'" is requests at 2.32.3, "django>=5" is django at none.
var requirement = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*(?:={2,3}\s*([^\s,;]+)\s*)?(?:[<>=!~,;@\s].*)?$`)

// ReadLookup implements [discover.LookupReader]: the project a name, a requirement, an install command or the project's page names, the
// version its specifier pins as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	m := requirement.FindStringSubmatch(strings.TrimSpace(t.Name))
	if m == nil || !names.Valid(m[1]) {
		return discover.Typed{}, formats.NameShapeError("A PyPI lookup takes a project's name, for example requests or zope.interface; " +
			"a requirement such as requests==2.32.3, an install command of pip, uv, Poetry, pipx or PDM and the project's page on pypi.org " +
			"are read as the project they name.")
	}
	version := t.Version
	if m[2] != "" {
		version = m[2]
	}
	return discover.Typed{Name: m[1], Version: discover.Pinned(version)}, nil
}

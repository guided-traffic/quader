package conda

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a package's name, a match spec as conda takes it (numpy=2.2,
// numpy==2.2.1, conda-forge::numpy, "numpy >=2"), the command of conda, mamba, micromamba or pixi that installs it, and the package's
// page on anaconda.org or prefix.dev.

var _ discover.LookupReader = remoteAdapter{}

// condaValued are the flags of the install commands that take a value.
func condaValued() []string {
	return []string{"-c", "--channel", "-n", "--name", "-p", "--prefix", "--file", "--platform", "--subdir", "-e", "--environment", "--feature", "--manifest-path"}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "conda install", Valued: condaValued()},
			{Words: "conda create", Valued: condaValued()},
			{Words: "conda search", Valued: condaValued()},
			{Words: "mamba install", Valued: condaValued()},
			{Words: "mamba create", Valued: condaValued()},
			{Words: "micromamba install", Valued: condaValued()},
			{Words: "micromamba create", Valued: condaValued()},
			{Words: "pixi add", Valued: condaValued()},
			{Words: "pixi global install", Valued: condaValued()},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^anaconda\.org/[^/]+/(?P<name>[^/]+)`)},
			{Pattern: regexp.MustCompile(`^prefix\.dev/channels/[^/]+/packages/(?P<name>[^/]+)`)},
		},
	}
}

// matchSpec is a match spec's name and the version it pins: [channel::]name, then =version, ==version, a space and a version, or
// another constraint, which pins none.
var matchSpec = regexp.MustCompile(`^(?:[^:\s]+::)?([^\s=<>!~\[]+)(?:\s*={1,2}\s*([^\s,|=*]+)(?:\s.*)?|\s+([0-9][^\s,|<>=!~*]*)|\s*[<>!~=\[].*)?$`)

// ReadLookup implements [discover.LookupReader]: the package a text names, in lower case as conda's names are, the version it pins as the
// version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	m := matchSpec.FindStringSubmatch(strings.ToLower(strings.TrimSpace(t.Name)))
	if m == nil || !condapkg.ValidName(m[1]) {
		return discover.Typed{}, formats.NameShapeError("A Conda lookup takes a package's name, for example numpy or r-base; a match " +
			"spec such as numpy=2.2 or conda-forge::numpy, a conda, mamba or pixi install command and the package's page on anaconda.org " +
			"are read as the package they name.")
	}
	version := t.Version
	if v := m[2] + m[3]; v != "" {
		version = v
	}
	return discover.Typed{Name: m[1], Version: discover.Pinned(version)}, nil
}

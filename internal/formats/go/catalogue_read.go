package gomod

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a module path or a package's import path, path@version as go get takes
// it, the command of go get, go install or go run, the page of pkg.go.dev, and the address of a repository on GitHub.

var _ discover.LookupReader = remoteAdapter{}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "go get"}, {Words: "go install"}, {Words: "go run"}, {Words: "go mod download"}, {Words: "go doc"},
		},
		Pages: []discover.SitePage{
			// https://pkg.go.dev/github.com/spf13/cobra@v1.8.1/doc names cobra's package doc at v1.8.1.
			{Pattern: regexp.MustCompile(`^pkg\.go\.dev/(?P<name>[^@]+)(?:@(?P<version>[^/]+))?(?:/(?P<name>.+))?$`)},
			{Pattern: regexp.MustCompile(`^(?P<name>github\.com/[^/]+/[^/]+?)(?:\.git)?(?:/.*)?$`)},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the path a text names and the version after its @, a release's or a pre-release's
// version only; a query (latest, upgrade, a branch) asks for no version.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	path, version := strings.TrimSuffix(strings.TrimSpace(t.Name), "/"), t.Version
	if i := strings.LastIndex(path, "@"); i > 0 {
		path, version = path[:i], path[i+1:]
	}
	if _, ok := listPath(path); !ok || modpath.Check(path) != nil {
		return discover.Typed{}, formats.NameShapeError("A Go lookup takes a module path, for example github.com/spf13/cobra or " +
			"golang.org/x/text; a package's import path, path@version, go get and go install and the page on pkg.go.dev are read as the " +
			"module they name.")
	}
	if len(version) < 2 || version[0] != 'v' || version[1] < '0' || version[1] > '9' {
		version = ""
	}
	return discover.Typed{Name: path, Version: discover.Pinned(version)}, nil
}

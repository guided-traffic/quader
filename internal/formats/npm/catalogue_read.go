package npm

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a package's name, name@version as npm takes it, the install command of
// npm, yarn, pnpm or bun, or the package's page on npmjs.com.

var _ discover.LookupReader = remoteAdapter{}

// installValued are the flags of the install commands that take a value.
func installValued() []string {
	return []string{"--registry", "--tag", "-w", "--workspace", "--prefix", "--cwd", "--filter", "-F", "--userconfig"}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "npm install", Valued: installValued()},
			{Words: "npm i", Valued: installValued()},
			{Words: "npm add", Valued: installValued()},
			{Words: "npm view"},
			{Words: "npm info"},
			{Words: "npm exec", Valued: []string{"-p", "--package"}},
			{Words: "npx", Valued: []string{"-p", "--package"}},
			{Words: "yarn add", Valued: installValued()},
			{Words: "yarn global add", Valued: installValued()},
			{Words: "yarn dlx"},
			{Words: "pnpm add", Valued: installValued()},
			{Words: "pnpm install", Valued: installValued()},
			{Words: "pnpm i", Valued: installValued()},
			{Words: "pnpm dlx"},
			{Words: "bun add", Valued: installValued()},
			{Words: "bun install", Valued: installValued()},
			{Words: "bun i", Valued: installValued()},
			{Words: "bunx"},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^(?:www\.)?npmjs\.com/package/(?P<name>(?:@[^/]+/)?[^/]+)(?:/v/(?P<version>[^/]+))?`)},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the package a name, name@version, an install command or its page names, the version
// beside it as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	pkg, version := t.Name, t.Version
	if i := strings.LastIndex(pkg, "@"); i > 0 {
		pkg, version = pkg[:i], pkg[i+1:]
	}
	n, err := name.Parse(pkg)
	if err != nil || strings.ContainsAny(pkg, " \t") {
		return discover.Typed{}, formats.NameShapeError("An npm lookup takes a package's name, for example lodash or @angular/core; " +
			"name@version, an install command of npm, yarn, pnpm or bun and the package's page on npmjs.com are read as the package they name.")
	}
	return discover.Typed{Name: n.String(), Version: discover.Pinned(version)}, nil
}

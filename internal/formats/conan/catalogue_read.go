package conan

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286; formats/conan.md R-CONAN-020, Q-CONAN-60): a package's name, a reference
// as a conanfile or the client writes it, the commands of the client that name one, and a recipe's page on ConanCenter's site.
//
//	"zlib"                                               ─▶ zlib
//	"zlib/1.3.1"                                         ─▶ zlib, version 1.3.1
//	"conan install --requires=zlib/1.3.1 -r conancenter" ─▶ zlib, version 1.3.1
//	"zlib/[>=1.2 <2]"                                    ─▶ zlib              (a range names no version)
//	"https://conan.io/center/recipes/zlib?version=1.3.1" ─▶ zlib, version 1.3.1

var _ discover.LookupReader = remoteAdapter{}

// requires is the value of --requires and --tool-requires, the way conan install and conan graph name a reference without a conanfile:
// after "=" or as the next word.
var requires = regexp.MustCompile(`(?:^|\s)--(?:tool-)?requires(?:=|\s+)["']?([^\s"']+)`)

// lookupTexts are the commands and the pages a person copies that the lookup reads: the client's commands whose first argument is a
// reference or a pattern of one, and ConanCenter's pages of a recipe.
func lookupTexts() discover.Copied {
	valued := []string{
		"-r", "--remote", "-s", "--settings", "-o", "--options", "-pr", "--profile", "-pr:h", "-pr:b", "-pr:a", "-b", "--build", "-c",
		"--conf", "-l", "--lockfile", "-of", "--output-folder", "-g", "--generator", "-f", "--format", "-d", "--deployer", "-p",
		"--package-query", "-cc", "--core-conf", "-v",
	}
	var commands []discover.Command
	for _, verb := range []string{"download", "list", "search", "graph info", "install", "inspect"} {
		commands = append(commands, discover.Command{Words: "conan " + verb, Valued: valued})
	}
	return discover.Copied{
		Commands: commands,
		Pages:    []discover.SitePage{{Pattern: regexp.MustCompile(`^(?:www\.)?conan\.io/center/(?:recipes/)?(?P<name>[^/]+)`)}},
	}
}

// ReadLookup implements [discover.LookupReader]: the package a text names, in lower case, and the version it pins; a revision, a binary's
// package id and a range name no version of their own.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	var ref, version string
	if m := requires.FindStringSubmatch(text); m != nil {
		ref = m[1]
	} else {
		t := lookupTexts().Read(text)
		ref, version = strings.TrimSpace(t.Name), pageVersion(text)
	}
	if strings.Contains(ref, "//") { // the address of another page names no package
		return discover.Typed{}, lookupShape()
	}
	ref = strings.ToLower(ref)
	ref, _, _ = strings.Cut(ref, "#") // a recipe revision
	ref, _, _ = strings.Cut(ref, ":") // a binary's package id
	name, rest, hasVersion := strings.Cut(ref, "/")
	if hasVersion {
		version = strings.TrimSpace(rest)
	}
	if !validName(name) {
		return discover.Typed{}, lookupShape()
	}
	if _, err := refs.ParseVersionText(name, version); err != nil {
		version = "" // a range, a pattern or no version: the package opens with its newest versions
	}
	return discover.Typed{Name: name, Version: version}, nil
}

// pageVersion is the version a page of ConanCenter's site names in its query (?version=1.3.1), which a page's pattern does not read.
func pageVersion(text string) string {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil || !onSite(u.String()) {
		return ""
	}
	return u.Query().Get("version")
}

// lookupShape is the refusal of a text that names no package.
func lookupShape() error {
	return formats.NameShapeError("A Conan lookup takes a package's name in lower case, for example zlib or boost; a reference such as " +
		"zlib/1.3.1, conan install --requires and a recipe's page on ConanCenter are read as the package they name.")
}

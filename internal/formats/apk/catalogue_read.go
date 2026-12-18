package apk

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a package's name, name=version as apk add takes it, the command of
// apk add, info or fetch, and the package's page on pkgs.alpinelinux.org.

var _ discover.LookupReader = remoteAdapter{}

// apkValued are the flags of apk's commands that take a value.
func apkValued() []string {
	return []string{"-X", "--repository", "-p", "--root", "-t", "--virtual", "--repositories-file", "--keys-dir", "--arch", "--cache-dir", "-o", "--output"}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "apk add", Valued: apkValued()},
			{Words: "apk info", Valued: apkValued()},
			{Words: "apk fetch", Valued: apkValued()},
			{Words: "apk search", Valued: apkValued()},
		},
		Pages: []discover.SitePage{
			// https://pkgs.alpinelinux.org/package/v3.21/main/x86_64/curl
			{Pattern: regexp.MustCompile(`^pkgs\.alpinelinux\.org/package/[^/]+/[^/]+/[^/]+/(?P<name>[^/]+)`)},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the package a text names, the version name=version pins as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, version := strings.TrimSpace(t.Name), t.Version
	if i := strings.IndexAny(name, "=<>~"); i > 0 {
		if name[i] == '=' {
			version = name[i+1:]
		}
		name = name[:i]
	}
	if !apkfile.ValidName(name) {
		return discover.Typed{}, formats.NameShapeError("An apk lookup takes a package's name, for example curl; name=version, an apk add " +
			"command and the package's page on pkgs.alpinelinux.org are read as the package they name.")
	}
	return discover.Typed{Name: name, Version: discover.Pinned(version)}, nil
}

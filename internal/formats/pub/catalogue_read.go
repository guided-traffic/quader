package pub

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286; formats/pub.md R-PUB-017): a package's name as it is written, the
// commands of dart pub and flutter pub that name a package, with the version their descriptor pins, the line pub.dev copies for a pubspec
// and the package's page on pub.dev.
//
//	"dart pub add http:1.6.0"                        ─▶ http, version 1.6.0
//	"flutter pub add 'dev:mocktail:^1.0.4'"          ─▶ mocktail            (a range names no version)
//	"http: ^1.6.0"                                   ─▶ http
//	"https://pub.dev/packages/http/versions/1.5.0"   ─▶ http, version 1.5.0

var _ discover.LookupReader = remoteAdapter{}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	// The flags that take the next word, the hidden ones of older SDKs included.
	valued := []string{"-C", "--directory", "--hosted-url", "--git-url", "--git-ref", "--git-path", "--path", "--sdk", "-u", "-x", "--executable", "-o", "--output"}
	var commands []discover.Command
	for _, client := range []string{ClientDart, ClientFlutter} {
		for _, verb := range []string{"add", "global activate", "unpack"} {
			commands = append(commands, discover.Command{Words: client + " pub " + verb, Valued: valued})
		}
		commands = append(commands, discover.Command{Words: client + " pub cache add", Valued: valued, VersionFlag: "--version"})
	}
	return discover.Copied{
		Commands: commands,
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^(?:www\.)?pub\.dev/packages/(?P<name>[^/]+)(?:/versions/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^(?:www\.)?pub\.dev/documentation/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
		},
	}
}

// descriptorVersion is the version of a descriptor in braces: {hosted: https://…, version: 1.6.0}, in YAML or JSON.
var descriptorVersion = regexp.MustCompile(`["']?version["']?\s*:\s*["']?([^"',}]+)`)

// ReadLookup implements [discover.LookupReader]: the package a text names, as it is written, and the version it pins.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, version := strings.TrimSpace(t.Name), t.Version
	// The section pub add writes to stands before the name: dev:mocktail, override:http.
	for _, section := range []string{"dev:", "override:"} {
		if rest, ok := strings.CutPrefix(name, section); ok && validName(nameOf(rest)) {
			name = rest
		}
	}
	if head := nameOf(name); head != name {
		descriptor := strings.TrimSpace(name[len(head)+1:])
		name, version = head, descriptor
		if strings.HasPrefix(descriptor, "{") {
			version = ""
			if m := descriptorVersion.FindStringSubmatch(descriptor); m != nil {
				version = m[1]
			}
		}
	}
	if !validName(name) || strings.HasPrefix(version, "//") { // the address of another page names no package
		return discover.Typed{}, lookupShape()
	}
	version = strings.TrimSpace(version)
	if _, err := pubver.Parse(version); err != nil {
		version = "" // a range, a wildcard or no version: the package opens with its newest versions
	}
	return discover.Typed{Name: name, Version: version}, nil
}

// nameOf is the part of a pub add argument or a pubspec's line before its descriptor, which follows the first ":" or, since Dart 3.14, "@".
func nameOf(s string) string {
	if i := strings.IndexAny(s, ":@"); i >= 0 {
		return s[:i]
	}
	return s
}

// lookupShape is the refusal of a text that names no package.
func lookupShape() error {
	return formats.NameShapeError("A pub lookup takes a package's name as it is written, for example http or flutter_bloc; dart pub add, " +
		"flutter pub add, a line of pubspec.yaml and the package's page on pub.dev are read as the package they name.")
}

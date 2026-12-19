package composer

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286; formats/composer.md Q-COMPOSER-38): a package's name in any case,
// name:constraint as composer require takes it, the commands composer require, create-project and show and their kin, a package's page
// on packagist.org with the version its address names after #, and a project's page on drupal.org, which names drupal/<project> (core's
// page drupal/core).
//
//	"composer require 'drupal/token:^1.15'"                ─▶ drupal/token        (a constraint names no version)
//	"monolog/monolog:3.8.1"                                ─▶ monolog/monolog,    version 3.8.1
//	"https://packagist.org/packages/monolog/monolog#3.8.1" ─▶ monolog/monolog,    version 3.8.1
//	"https://www.drupal.org/project/token/releases/8.x-1.15" ─▶ drupal/token,     version 1.15.0

var _ discover.LookupReader = remoteAdapter{}

// composerCommands are the commands that name a package first, under each name Composer runs as (composer and its phar), each with
// its flags that take the next word as their value: the global --working-dir and the command's own (show's -s takes none, create-project's
// is --stability).
func composerCommands() []discover.Command {
	global := []string{"-d", "--working-dir"}
	install := append([]string{"--prefer-install", "--audit-format", "--ignore-platform-req", "--apcu-autoloader-prefix"}, global...)
	valued := map[string][]string{
		"require": install, "r": install, "req": install, "global require": install, "global r": install, "update": install,
		"create-project": append([]string{"-s", "--stability", "--repository", "--repository-url"}, install...),
		"show":           append([]string{"-f", "--format"}, global...),
		"info":           append([]string{"-f", "--format"}, global...),
	}
	var out []discover.Command
	for _, run := range []string{"composer", "php composer.phar", "composer.phar"} {
		for _, cmd := range []string{"require", "r", "req", "global require", "global r", "create-project", "show", "info", "update"} {
			out = append(out, discover.Command{Words: run + " " + cmd, Valued: valued[cmd]})
		}
	}
	return out
}

// lookupTexts are the commands and the pages a person copies that the lookup reads. A Drupal project's page names its project alone;
// the host's drupal is the vendor every Drupal project is packaged under (both groups named name, joined by "/").
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: composerCommands(),
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^(?:www\.)?packagist\.org/packages/(?P<name>[^/]+/[^/]+?)(?:\.json)?(?:/|$)`)},
			{Pattern: regexp.MustCompile(`^(?:www\.)?(?P<name>drupal)\.org/project/(?P<name>[^/]+)(?:/releases/(?P<version>[^/]+))?`)},
		},
	}
}

// drupalRelease is the version of a Drupal.org release as its Composer repository names it: a release named for a core line
// (8.x-1.15) is that line's part after it (1.15).
var drupalRelease = regexp.MustCompile(`^[0-9]+\.x-(.+)$`)

// ReadLookup implements [discover.LookupReader]: the package a name, a command or a page names, in lower case, the only spelling
// Composer asks (R-COMPOSER-003); the version the text names exactly, in the form the lookup lists it (versionCanon). A constraint (^3.0, ~1.15,
// >=2, 3.*) names no version: the package opens with its newest versions.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, constraint := strings.TrimSpace(t.Name), t.Version
	if name == "drupal/drupal" && strings.Contains(strings.ToLower(text), "drupal.org/project/drupal") {
		name = "drupal/core" // Drupal core's project page; core's Composer package, on Packagist
	}
	// Composer's own reading of a name and its constraint (VersionParser::parseNameVersionPairs): the first =, : or space ends the name.
	if i := strings.IndexAny(name, "=: "); i > 0 {
		name, constraint = name[:i], strings.TrimSpace(name[i+1:])
	}
	if constraint == "" {
		constraint = packagistFragment(text)
	}
	name = lowerASCII(name)
	if names.Valid(name) != nil {
		return discover.Typed{}, formats.NameShapeError("A Composer lookup takes a package's name, for example monolog/monolog; " +
			"composer require and create-project, name:version and the package's page on packagist.org or a project's on drupal.org are " +
			"read as the package they name.")
	}
	return discover.Typed{Name: name, Version: exactVersion(constraint)}, nil
}

// packagistFragment is the version a packagist.org address names after its # (…/monolog/monolog#3.8.1), "" for none.
func packagistFragment(text string) string {
	u, err := url.Parse(strings.Trim(strings.TrimSpace(text), `"'`+"`"))
	if err != nil || strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != "packagist.org" {
		return ""
	}
	return u.Fragment
}

// exactVersion is the version a constraint names exactly, in the canon the lookup lists ("3.8.1" of "3.8.1", "v3.8.1" and "3.8.1@dev";
// "dev-main" of "dev-main#<ref>"), "" for a range, a wildcard or no version.
func exactVersion(constraint string) string {
	c, _, _ := strings.Cut(strings.TrimSpace(constraint), "#")
	if m := drupalRelease.FindStringSubmatch(c); m != nil {
		c = m[1]
	}
	if c == "" {
		return ""
	}
	n, ok := versionCanon{}.Canonical(c)
	if !ok {
		return ""
	}
	return n
}

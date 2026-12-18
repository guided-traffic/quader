package cargo

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a crate's name, name@version as cargo add takes it, the command of
// cargo add or cargo install, the line of Cargo.toml's [dependencies] that names it, or the crate's page on crates.io, docs.rs or
// lib.rs.

var _ discover.LookupReader = remoteAdapter{}

// cargoValued are the flags of cargo add and cargo install that take a value; --version names the version.
func cargoValued() []string {
	return []string{
		"-F", "--features", "--git", "--branch", "--tag", "--rev", "--path", "--rename", "--registry", "--index", "-p", "--package",
		"--target", "--target-dir", "--root", "--bin", "--example", "--profile", "--config", "-Z", "--manifest-path", "-j", "--jobs",
	}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "cargo add", Valued: cargoValued()},
			{Words: "cargo install", Valued: append([]string{"--vers"}, cargoValued()...), VersionFlag: "--version"},
			{Words: "cargo binstall", Valued: cargoValued(), VersionFlag: "--version"},
			{Words: "cargo info", Valued: cargoValued()},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^crates\.io/crates/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^docs\.rs/crate/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^docs\.rs/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
			{Pattern: regexp.MustCompile(`^lib\.rs/crates/(?P<name>[^/]+)`)},
		},
	}
}

// tomlDependency is a line of [dependencies]: serde = "1.0.217", serde = { version = "1", features = ["derive"] }.
var tomlDependency = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*=\s*(?:"([^"]*)"|\{.*?\bversion\s*=\s*"([^"]*)".*\}|\{.*\})\s*$`)

// ReadLookup implements [discover.LookupReader]: the crate a text names, the version it pins as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name, version := strings.TrimSpace(t.Name), t.Version
	if m := tomlDependency.FindStringSubmatch(name); m != nil {
		name, version = m[1], m[2]+m[3]
	}
	if i := strings.LastIndex(name, "@"); i > 0 {
		name, version = name[:i], name[i+1:]
	}
	if names.Valid(name) != nil {
		return discover.Typed{}, formats.NameShapeError("A Cargo lookup takes a crate's name, for example serde or tokio; name@version, " +
			"cargo add and cargo install, a line of Cargo.toml and the crate's page on crates.io or docs.rs are read as the crate they name.")
	}
	if strings.EqualFold(version, "latest") { // docs.rs's address of the newest version
		version = ""
	}
	return discover.Typed{Name: name, Version: discover.Pinned(version)}, nil
}

package crate

import (
	"fmt"

	"github.com/BurntSushi/toml"

	"github.com/guided-traffic/quader/internal/errs"
)

// Manifest is what Quader reads of Cargo.toml (R-CARGO-007, Q-CARGO-9): the four fields of [package] the publish is checked against.
// Nothing else of the manifest is read (H-4066).
type Manifest struct {
	Name, Version      string
	Links, RustVersion string
}

// ParseManifest reads the [package] of a Cargo.toml of at most [MaxManifestBytes]. The document is scanned for the bounds of
// Q-CARGO-31 before BurntSushi/toml parses it, since the parser has none of its own: a document past them, one that is not TOML or
// whose [package] is missing or names its fields with other types is 400 cargo_invalid_crate.
func ParseManifest(data []byte) (Manifest, error) {
	if len(data) > MaxManifestBytes {
		return Manifest{}, invalidCrate("its Cargo.toml is larger than %d bytes", MaxManifestBytes)
	}
	if err := checkTOML(data); err != nil {
		return Manifest{}, invalidCrate("its Cargo.toml %s", err)
	}
	var doc struct {
		Package *struct {
			Name        string `toml:"name"`
			Version     string `toml:"version"`
			Links       string `toml:"links"`
			RustVersion string `toml:"rust-version"`
		} `toml:"package"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return Manifest{}, errs.E(errs.Invalid, errs.CodeCargoInvalidCrate,
			"The .crate is not one Quader reads: its Cargo.toml does not read as TOML ("+cut(err.Error())+").", errs.WithCause(err))
	}
	if doc.Package == nil {
		return Manifest{}, invalidCrate("its Cargo.toml has no [package]")
	}
	p := doc.Package
	return Manifest{Name: p.Name, Version: p.Version, Links: p.Links, RustVersion: p.RustVersion}, nil
}

// Check compares the manifest with the publish (R-CARGO-007): package.name and package.version must be the publish's name and
// version, and package.links and package.rust-version the publish's links and rust_version where either side sets one. A difference
// is 400 cargo_manifest_mismatch naming both sides.
func (m Manifest) Check(want Want) error {
	for _, f := range [...]struct{ field, got, want string }{
		{"name", m.Name, want.Name},
		{"version", m.Version, want.Version},
		{"links", m.Links, want.Links},
		{"rust-version", m.RustVersion, want.RustVersion},
	} {
		if f.got != f.want {
			return errs.E(errs.Invalid, errs.CodeCargoManifestMismatch, fmt.Sprintf(
				"The Cargo.toml of the .crate names the package.%s %q, the publish %q.", f.field, cut(f.got), cut(f.want)))
		}
	}
	return nil
}

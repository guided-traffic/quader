// Package cargotest builds .crate files and publish bodies for the format's tests and its integration tests (formats/cargo.md R-CARGO-007,
// R-CARGO-010): a .crate of a few hundred bytes, a gzipped tar of `<name>-<version>/Cargo.toml`, `src/lib.rs` and the README as `cargo package`
// writes one, the body of `cargo publish`, framed as the Cargo Book says, and an upstream's index line of a crate. Nothing of the product imports
// it.
package cargotest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Spec is what a built crate and its publish declare.
type Spec struct {
	Name, Version string
	// Links and RustVersion are set in Cargo.toml and in the publish's JSON alike, "" for none.
	Links, RustVersion string
	// Description and Readme are the texts of the publish, of Cargo.toml and of the .crate alike, "" for none; a README is named README.md.
	Description, Readme string
	// Package are further lines of [package] in Cargo.toml, which the publish's JSON does not repeat.
	Package []string
	// ProcMacro makes the library a procedural macro.
	ProcMacro bool
	// Keywords are the publish's keywords, Features the crate's features.
	Keywords []string
	Features map[string][]string
	// Deps are the dependencies, in Cargo.toml and in the publish's JSON alike, Features too.
	Deps []Dep
	// Index is the index URL of the registry published to, which Cargo.toml names for a dependency without a Registry; "" stands for an
	// address the registry does not know itself by.
	Index string
	// Files are further files of the .crate by their paths below the package's folder.
	Files map[string]string
	// Data is the content of src/lib.rs; "" stands for a line naming the crate.
	Data string
	// Manifest replaces the generated Cargo.toml when it is not "".
	Manifest string
}

// Dep is one dependency of a publish, the fields of Cargo's NewCrateDependency that a test sets.
type Dep struct {
	Name, Req, Kind string
	// Registry is the index URL of another registry as the JSON names it, "" for the registry published to.
	Registry string
	// Rename is the dependency's key in Cargo.toml when it differs from Name.
	Rename string
	// Target is the platform the dependency is for, "" for every platform; Optional makes it a feature's.
	Target   string
	Optional bool
	// Artifact sends Cargo's unstable artifact dependency.
	Artifact []string
}

// unknownIndex is the index URL of the registry published to in a Spec without Index.
const unknownIndex = "sparse+https://crates.example.test/index/"

// mtime is the time of every entry: a crate of the same spec has the same bytes.
var mtime = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

// Manifest is the Cargo.toml of s, normalized as cargo package writes it.
func Manifest(s Spec) string {
	if s.Manifest != "" {
		return s.Manifest
	}
	var b strings.Builder
	b.WriteString("[package]\nname = \"" + s.Name + "\"\nversion = \"" + s.Version + "\"\nedition = \"2021\"\n")
	if s.Links != "" {
		b.WriteString("links = \"" + s.Links + "\"\n")
	}
	if s.RustVersion != "" {
		b.WriteString("rust-version = \"" + s.RustVersion + "\"\n")
	}
	if s.Description != "" {
		fmt.Fprintf(&b, "description = %q\n", s.Description)
	}
	if s.Readme != "" {
		b.WriteString("readme = \"README.md\"\n")
	}
	for _, line := range s.Package {
		b.WriteString(line + "\n")
	}
	if s.ProcMacro {
		b.WriteString("\n[lib]\npath = \"src/lib.rs\"\nproc-macro = true\n")
	}
	if len(s.Features) > 0 {
		b.WriteString("\n[features]\n")
	}
	for _, name := range slices.Sorted(maps.Keys(s.Features)) {
		fmt.Fprintf(&b, "%q = [", name)
		for _, v := range s.Features[name] {
			fmt.Fprintf(&b, "%q, ", v)
		}
		b.WriteString("]\n")
	}
	for _, d := range s.Deps {
		writeDep(&b, s, d)
	}
	return b.String()
}

// writeDep writes the table of one dependency.
func writeDep(b *strings.Builder, s Spec, d Dep) {
	table := map[string]string{"": "dependencies", "normal": "dependencies", "dev": "dev-dependencies", "build": "build-dependencies"}[d.Kind]
	if d.Target != "" {
		table = "target.'" + d.Target + "'." + table
	}
	key, registry := d.Name, d.Registry
	if d.Rename != "" {
		key = d.Rename
	}
	if registry == "" {
		registry = s.Index
	}
	if registry == "" {
		registry = unknownIndex
	}
	fmt.Fprintf(b, "\n[%s.%s]\nversion = %q\n", table, key, strings.TrimPrefix(d.Req, "^"))
	if registry != cratesIO {
		fmt.Fprintf(b, "registry-index = %q\n", registry)
	}
	if d.Rename != "" {
		fmt.Fprintf(b, "package = %q\n", d.Name)
	}
	if d.Optional {
		b.WriteString("optional = true\n")
	}
	if d.Artifact != nil {
		b.WriteString("artifact = \"bin\"\n")
	}
}

// cratesIO is the index URL Cargo names crates.io by in a publish; Cargo.toml names crates.io by nothing.
const cratesIO = "https://github.com/rust-lang/crates.io-index"

// Crate writes the .crate of s (300 to 500 bytes). It is deterministic: the same spec gives the same bytes.
func Crate(s Spec) []byte {
	data := s.Data
	if data == "" {
		data = "//! " + s.Name + " " + s.Version + "\n"
	}
	root := s.Name + "-" + s.Version + "/"
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	tw := tar.NewWriter(gz)
	files := []struct{ name, body string }{{root + "Cargo.toml", Manifest(s)}, {root + "src/lib.rs", data}}
	if s.Readme != "" {
		files = append(files, struct{ name, body string }{root + "README.md", s.Readme})
	}
	for _, name := range slices.Sorted(maps.Keys(s.Files)) {
		files = append(files, struct{ name, body string }{root + name, s.Files[name]})
	}
	for _, f := range files {
		_ = tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), ModTime: mtime, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR})
		_, _ = tw.Write([]byte(f.body))
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// newCrate is the publish's JSON as Cargo 0.101.0 writes it (crates/crates-io/lib.rs NewCrate).
type newCrate struct {
	Name          string              `json:"name"`
	Vers          string              `json:"vers"`
	Deps          []newDep            `json:"deps"`
	Features      map[string][]string `json:"features"`
	Authors       []string            `json:"authors"`
	Description   *string             `json:"description"`
	Documentation *string             `json:"documentation"`
	Homepage      *string             `json:"homepage"`
	Readme        *string             `json:"readme"`
	ReadmeFile    *string             `json:"readme_file"`
	Keywords      []string            `json:"keywords"`
	Categories    []string            `json:"categories"`
	License       *string             `json:"license"`
	LicenseFile   *string             `json:"license_file"`
	Repository    *string             `json:"repository"`
	Badges        map[string]any      `json:"badges"`
	Links         *string             `json:"links"`
	RustVersion   *string             `json:"rust_version"`
}

type newDep struct {
	Optional           bool     `json:"optional"`
	DefaultFeatures    bool     `json:"default_features"`
	Name               string   `json:"name"`
	Features           []string `json:"features"`
	VersionReq         string   `json:"version_req"`
	Target             *string  `json:"target"`
	Kind               string   `json:"kind"`
	Registry           *string  `json:"registry,omitempty"`
	ExplicitNameInToml *string  `json:"explicit_name_in_toml,omitempty"`
	Artifact           []string `json:"artifact,omitempty"`
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// JSON is the publish's JSON of s.
func JSON(s Spec) []byte {
	license := "MIT"
	n := newCrate{
		Name: s.Name, Vers: s.Version, Deps: []newDep{}, Features: map[string][]string{}, Authors: []string{},
		Description: opt(s.Description), Readme: opt(s.Readme), Keywords: []string{}, Categories: []string{}, License: &license,
		Badges: map[string]any{}, Links: opt(s.Links), RustVersion: opt(s.RustVersion),
	}
	if s.Readme != "" {
		n.ReadmeFile = opt("README.md")
	}
	if s.Keywords != nil {
		n.Keywords = s.Keywords
	}
	if s.Features != nil {
		n.Features = s.Features
	}
	for _, d := range s.Deps {
		kind := d.Kind
		if kind == "" {
			kind = "normal"
		}
		nd := newDep{
			DefaultFeatures: true, Name: d.Name, Features: []string{}, VersionReq: d.Req, Kind: kind, Registry: opt(d.Registry),
			Artifact: d.Artifact, Target: opt(d.Target), Optional: d.Optional,
		}
		if d.Rename != "" {
			nd.ExplicitNameInToml = opt(d.Rename)
		}
		n.Deps = append(n.Deps, nd)
	}
	b, _ := json.Marshal(n)
	return b
}

// Frame is the publish body of a JSON and a .crate: a 32-bit little-endian length, the JSON, a 32-bit little-endian length, the .crate.
func Frame(jsonDoc, crate []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(jsonDoc))) //nolint:gosec // G115: a test's JSON is a few hundred bytes
	b.Write(jsonDoc)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(crate))) //nolint:gosec // G115: a test's .crate is a few hundred bytes
	b.Write(crate)
	return b.Bytes()
}

// Publish is the body of `cargo publish` of s (600 to 900 bytes).
func Publish(s Spec) []byte { return Frame(JSON(s), Crate(s)) }

// Line is the index line an upstream registry serves for a crate it holds (R-CARGO-006): crates.io's compact form, without
// dependencies, with crate's SHA-256 as cksum and the yank given.
func Line(name, version string, crate []byte, yanked bool) []byte {
	sum := sha256.Sum256(crate)
	b, _ := json.Marshal(map[string]any{
		"name": name, "vers": version, "deps": []any{}, "cksum": hex.EncodeToString(sum[:]), "features": map[string]any{},
		"yanked": yanked,
	})
	return append(b, '\n')
}

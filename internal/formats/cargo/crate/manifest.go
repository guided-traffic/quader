package crate

import (
	"fmt"
	"maps"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/guided-traffic/quader/internal/errs"
)

// Manifest is what Quader reads of Cargo.toml (R-CARGO-007, Q-CARGO-9): the four fields of [package], the dependencies and the features
// the publish is checked against (Q-CARGO-5750), and what the page of a remote's crate shows.
type Manifest struct {
	Name, Version      string
	Links, RustVersion string
	// Tables are the tables of dependencies in the order of their kinds and targets, Features the values of each feature.
	Tables   []Table
	Features map[string][]string
	// About is what [package] says of the crate for its page.
	About About
	// Code is what of the crate runs at the build of a project that depends on it.
	Code Code
}

// Table is one table of dependencies: [dependencies], [dev-dependencies] or [build-dependencies], of the crate or of one target.
type Table struct {
	// Kind is normal, dev or build, as the index names it; Target the platform as [Platform] writes it, "" for every platform.
	Kind, Target string
	Dependencies []Dependency
}

// Dependency is one dependency of a table. Key is its key in the table and Package the package's name, equal unless it is renamed.
type Dependency struct {
	Key, Package string
	// Req is the version requirement as written, "*" for none.
	Req string
	// Registry is the index URL of its registry, "" for crates.io.
	Registry string
	// Source is the key that takes it from elsewhere than a registry's index: git, path, workspace, or registry, a name that only the
	// publisher's configuration resolves. Cargo writes none of them into a .crate.
	Source   string
	Features []string
	// Artifact is one of Cargo's unstable artifact dependencies.
	Optional, DefaultFeatures, Artifact bool
}

// ParseManifest reads a Cargo.toml of at most [MaxManifestBytes]. The document is scanned for the bounds of Q-CARGO-31 before
// BurntSushi/toml parses it, since the parser has none of its own: a document past them, one that is not TOML, one without [package],
// and one that gives a field it reads another type, or a target or a feature that Cargo does not read, is 400 cargo_invalid_crate. A
// key counts under its exact name, as Cargo reads it.
func ParseManifest(data []byte) (Manifest, error) {
	if len(data) > MaxManifestBytes {
		return Manifest{}, invalidCrate("its Cargo.toml is larger than %d bytes", MaxManifestBytes)
	}
	if err := checkTOML(data); err != nil {
		return Manifest{}, invalidCrate("its Cargo.toml %s", err)
	}
	doc := map[string]any{}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return Manifest{}, errs.E(errs.Invalid, errs.CodeCargoInvalidCrate,
			"The .crate is not one Quader reads: its Cargo.toml does not read as TOML ("+cut(err.Error())+").", errs.WithCause(err))
	}
	if _, ok := doc["package"]; !ok {
		return Manifest{}, invalidCrate("its Cargo.toml has no [package]")
	}
	var r reader
	p := r.table(doc, "package")
	m := Manifest{Name: r.text(p, "name"), Version: r.text(p, "version"), Links: r.text(p, "links"), RustVersion: r.text(p, "rust-version")}
	m.About, m.Code = about(p), codeOf(doc, p)
	m.Tables = r.tables(doc, "")
	targets := r.table(doc, "target")
	for _, target := range slices.Sorted(maps.Keys(targets)) {
		platform, err := Platform(target)
		if err != nil {
			r.fail("names the target %q, which Cargo does not read: %s", cut(target), err)
			break
		}
		m.Tables = append(m.Tables, r.tables(r.table(targets, target), platform)...)
	}
	m.Features = r.features(r.table(doc, "features"))
	return m, r.err
}

// Check compares the manifest with the publish (R-CARGO-007): package.name and package.version must be the publish's name and
// version, and package.links and package.rust-version the publish's links and rust_version where either side sets one
// and a publish asks (Want.PathOnly). A difference
// is 400 cargo_manifest_mismatch naming both sides. The dependencies and the features are compared by the format (Q-CARGO-5750).
func (m Manifest) Check(want Want) error {
	if want.PathOnly {
		want.Links, want.RustVersion = m.Links, m.RustVersion
	}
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

// reader reads the values of a parsed Cargo.toml by their exact keys and keeps the first that is of another type than Cargo's.
type reader struct{ err error }

func (r *reader) fail(format string, a ...any) {
	if r.err == nil {
		r.err = invalidCrate("its Cargo.toml "+format, a...)
	}
}

// value is the member key of t as a T, the zero value where t has none.
func value[T any](r *reader, t map[string]any, key, what string) (v T, ok bool) {
	raw, ok := t[key]
	if !ok {
		return v, false
	}
	if v, ok = raw.(T); !ok {
		r.fail("gives %q a value that is not %s", cut(key), what)
	}
	return v, ok
}

func (r *reader) table(t map[string]any, key string) map[string]any {
	v, _ := value[map[string]any](r, t, key, "a table")
	return v
}

func (r *reader) text(t map[string]any, key string) string {
	v, _ := value[string](r, t, key, "a string")
	return v
}

func (r *reader) list(t map[string]any, key string) []string {
	raw, _ := value[[]any](r, t, key, "a list")
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			r.fail("gives %q a list that does not hold strings alone", cut(key))
			return nil
		}
		out = append(out, s)
	}
	return out
}

// either is the first of the keys t has: Cargo prefers a key's spelling with - and still reads the one with _.
func either(t map[string]any, keys ...string) string {
	for _, k := range keys {
		if _, ok := t[k]; ok {
			return k
		}
	}
	return keys[0]
}

// tables reads the tables of dependencies in t, the document itself or the table of one target.
func (r *reader) tables(t map[string]any, target string) []Table {
	var out []Table
	for _, k := range [...]struct{ kind, key, old string }{
		{"normal", "dependencies", "dependencies"},
		{"dev", "dev-dependencies", "dev_dependencies"},
		{"build", "build-dependencies", "build_dependencies"},
	} {
		deps := r.table(t, either(t, k.key, k.old))
		if len(deps) == 0 {
			continue
		}
		table := Table{Kind: k.kind, Target: target, Dependencies: make([]Dependency, 0, len(deps))}
		for _, key := range slices.Sorted(maps.Keys(deps)) {
			table.Dependencies = append(table.Dependencies, r.dependency(deps, key))
		}
		out = append(out, table)
	}
	return out
}

// dependency reads one dependency: a string is its requirement.
func (r *reader) dependency(deps map[string]any, key string) Dependency {
	d := Dependency{Key: key, Package: key, Req: "*", DefaultFeatures: true}
	if req, ok := deps[key].(string); ok {
		d.Req = req
		return d
	}
	t, _ := value[map[string]any](r, deps, key, "a string or a table")
	if req, ok := value[string](r, t, "version", "a string"); ok {
		d.Req = req
	}
	if name, ok := value[string](r, t, "package", "a string"); ok {
		d.Package = name
	}
	if on, ok := value[bool](r, t, either(t, "default-features", "default_features"), "true or false"); ok {
		d.DefaultFeatures = on
	}
	d.Optional, _ = value[bool](r, t, "optional", "true or false")
	d.Registry = r.text(t, "registry-index")
	d.Features = r.list(t, "features")
	_, d.Artifact = t["artifact"]
	for _, source := range [...]string{"git", "path", "workspace", "registry"} {
		if _, ok := t[source]; ok {
			d.Source = source
			break
		}
	}
	return d
}

// features reads [features]: each is the list of what it enables, or the table of Cargo's unstable feature metadata with that list as
// enables.
func (r *reader) features(t map[string]any) map[string][]string {
	out := make(map[string][]string, len(t))
	for _, name := range slices.Sorted(maps.Keys(t)) {
		var enables []string
		if meta, ok := t[name].(map[string]any); ok {
			enables = r.list(meta, "enables")
		} else {
			enables = r.list(t, name)
		}
		if !featureName(name) {
			r.fail("names the feature %q, which Cargo does not read", cut(name))
		}
		for _, v := range enables {
			if !featureValue(v) {
				r.fail("lets the feature %q enable %q, which Cargo does not read", cut(name), cut(v))
			}
		}
		out[name] = enables
	}
	return out
}

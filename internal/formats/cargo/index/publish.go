package index

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Publish is the JSON of a publish, the fields of the Cargo Book's Web API ("Publish") and of Cargo's NewCrate (crates/crates-io/lib.rs
// of Cargo 0.101.0). A field the format does not keep (badges) is not read.
type Publish struct {
	Name          string              `json:"name"`
	Vers          string              `json:"vers"`
	Deps          []Dependency        `json:"deps"`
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
	Links         *string             `json:"links"`
	RustVersion   *string             `json:"rust_version"`
}

// Dependency is one dependency of a publish. Name is the package's name and ExplicitNameInToml the key a renamed dependency has in
// Cargo.toml. Artifact, BindepTarget and Lib are sent only for Cargo's unstable artifact dependencies.
type Dependency struct {
	Name               string    `json:"name"`
	VersionReq         string    `json:"version_req"`
	Features           []string  `json:"features"`
	Optional           bool      `json:"optional"`
	DefaultFeatures    bool      `json:"default_features"`
	Target             *string   `json:"target"`
	Kind               string    `json:"kind"`
	Registry           *string   `json:"registry"`
	ExplicitNameInToml *string   `json:"explicit_name_in_toml"`
	Artifact           *[]string `json:"artifact"`
	BindepTarget       *string   `json:"bindep_target"`
	Lib                bool      `json:"lib"`
}

// Key is the dependency's key in Cargo.toml.
func (d Dependency) Key() string {
	if d.ExplicitNameInToml != nil {
		return *d.ExplicitNameInToml
	}
	return d.Name
}

// kind reports one of the kinds of a dependency.
func kind(k string) bool { return k == "normal" || k == "dev" || k == "build" }

// ParsePublish reads and checks the JSON of a publish (R-CARGO-010): a JSON object within [MaxJSONBytes] and R-ARCH-028's depth and
// value bounds, its name (R-CARGO-004, 400 cargo_invalid_name), its version (R-CARGO-005, 400 cargo_invalid_version), its rust_version
// a partial version, and each dependency: its name and its key in Cargo.toml by the name rules, its version requirement (400
// cargo_invalid_requirement), its kind normal, dev or build, and none of artifact, bindep_target and lib (400
// cargo_unsupported_dependency). Anything else that does not read is 400 cargo_invalid_publish. The first refusal is returned.
func ParsePublish(data []byte) (Publish, error) {
	if int64(len(data)) > MaxJSONBytes {
		return Publish{}, invalidPublish("the JSON is %d bytes, more than %d", len(data), MaxJSONBytes)
	}
	if t := bytes.TrimLeft(data, " \t\r\n"); len(t) == 0 || t[0] != '{' {
		return Publish{}, invalidPublish("the JSON is not an object")
	}
	var p Publish
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{DocumentBytes: MaxJSONBytes}, &p); err != nil {
		var e *errs.Error
		detail := "the JSON does not read"
		if errors.As(err, &e) && e.Detail != "" {
			detail = e.Detail
		}
		return Publish{}, errs.E(errs.Invalid, errs.CodeCargoInvalidPublish, "The publish JSON is not one Quader reads: "+detail,
			errs.WithCause(err))
	}
	if err := names.Valid(p.Name); err != nil {
		return Publish{}, err
	}
	if _, err := semver.Parse(p.Vers); err != nil {
		return Publish{}, err
	}
	if p.RustVersion != nil {
		if err := semver.ValidRustVersion(*p.RustVersion); err != nil {
			return Publish{}, invalidPublish("rust_version %q is no partial version such as 1.70", cut(*p.RustVersion))
		}
	}
	for i := range p.Deps {
		if err := p.Deps[i].check(); err != nil {
			return Publish{}, err
		}
	}
	return p, nil
}

func (d Dependency) check() error {
	if err := names.Valid(d.Name); err != nil {
		return dependencyError(d.Name, err)
	}
	if d.ExplicitNameInToml != nil {
		if err := names.Valid(*d.ExplicitNameInToml); err != nil {
			return dependencyError(d.Name, err)
		}
	}
	if _, err := semver.ParseReq(d.VersionReq); err != nil {
		return dependencyError(d.Name, err)
	}
	if !kind(d.Kind) {
		return invalidPublish("the dependency %q has the kind %q, not normal, dev or build", cut(d.Name), cut(d.Kind))
	}
	if d.Artifact != nil || d.BindepTarget != nil || d.Lib {
		return errs.E(errs.Invalid, errs.CodeCargoUnsupportedDependency, fmt.Sprintf("The dependency %q is an artifact dependency "+
			"(artifact, bindep_target or lib), an unstable feature of Cargo that a registry's index does not list.", cut(d.Name)))
	}
	return nil
}

// dependencyError names the dependency in a refusal of the rules, keeping its code.
func dependencyError(dep string, err error) error {
	var e *errs.Error
	if !errors.As(err, &e) {
		return err
	}
	return errs.E(e.Kind, e.Code, fmt.Sprintf("The dependency %q: %s", cut(dep), e.Detail), errs.WithCause(err))
}

// cut shortens a string the caller sent to a length an error detail can repeat.
func cut(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}

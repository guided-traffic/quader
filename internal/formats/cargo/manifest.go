package cargo

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/crate"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/qname"
)

// registries reads the registry a dependency names, in the publish's words and in Cargo.toml's (Q-CARGO-5751).
type registries struct {
	links formats.LinkBuilder
	// own are the repositories that are "this registry" to the publish: the one it is stored in and the virtual one it came through.
	own []qname.Repo
}

// at reads an index URL: known when it is a Cargo repository's of this installation, on whichever endpoint, own when it is this one's.
func (r registries) at(indexURL string) (known, own bool) {
	repo, known := r.links.RepositoryAt(index.BareIndexURL(indexURL))
	return known, known && slices.Contains(r.own, repo)
}

func (r registries) isOwn(indexURL string) bool {
	_, own := r.at(indexURL)
	return own
}

// cratesIO reports an index URL of crates.io, the git index's, which Cargo names it by in a publish, or the sparse one's.
func cratesIO(indexURL string) bool {
	u := index.BareIndexURL(indexURL)
	return u == "https://github.com/rust-lang/crates.io-index" || u == "https://index.crates.io"
}

// same reports whether the two name one registry. Cargo.toml names crates.io by nothing, the publish the registry it goes to. Cargo
// leaves that one out by the address its configuration has, which may be one Quader does not know itself by (a proxy's, a tunnel's):
// such an address of Cargo.toml is taken as the publish says, one that Quader knows as another repository is not.
func (r registries) same(manifest, publish string) bool {
	known, own := r.at(manifest)
	switch {
	case publish == "":
		u, err := url.Parse(index.BareIndexURL(manifest))
		return own || !known && !cratesIO(manifest) && err == nil && u.Host != ""
	case r.isOwn(publish):
		return own
	case cratesIO(publish):
		return manifest == "" || cratesIO(manifest)
	}
	return index.BareIndexURL(manifest) == index.BareIndexURL(publish)
}

// place is where a dependency stands in Cargo.toml: the kind, the target by its number among the manifest's, and the key.
type place struct {
	kind   string
	target int
	key    string
}

// maxSpellings bounds the entries of one place, which Cargo.toml has when it writes one platform in several ways: each entry of the
// publish is compared with every one of them.
const maxSpellings = 16

// agree holds the publish's dependencies and features to those of the Cargo.toml in its .crate (R-CARGO-010, Q-CARGO-5750): each
// dependency of the one is one of the other, and each feature enables the same. The first that differs is 400 cargo_manifest_mismatch.
// It returns the features as Cargo.toml has them, which the line is written with.
func agree(m crate.Manifest, pub index.Publish, reg registries) (map[string][]string, error) {
	held, targets := map[place][]crate.Dependency{}, map[string]int{}
	keys := map[string]bool{}
	for _, t := range m.Tables {
		n, ok := targets[t.Target]
		if !ok {
			n = len(targets)
			targets[t.Target] = n
		}
		for _, d := range t.Dependencies {
			if d.Artifact {
				return nil, errs.E(errs.Invalid, errs.CodeCargoUnsupportedDependency, fmt.Sprintf("The dependency %q of the Cargo.toml is an "+
					"artifact dependency, an unstable feature of Cargo that a registry's index does not list.", shorten(d.Key)))
			}
			p := place{t.Kind, n, d.Key}
			if len(held[p]) == maxSpellings {
				return nil, errs.E(errs.Invalid, errs.CodeCargoInvalidCrate, fmt.Sprintf("The Cargo.toml names the dependency %s in more than %d "+
					"spellings of one platform.", named(d.Key, t.Kind, t.Target), maxSpellings))
			}
			held[p] = append(held[p], d)
			keys[d.Key] = true
		}
	}
	for _, d := range pub.Deps {
		target := deref(d.Target)
		if written, err := crate.Platform(target); err == nil {
			target = written
		}
		n, ok := targets[target]
		p := place{d.Kind, n, d.Key()}
		if !ok || len(held[p]) == 0 {
			return nil, mismatch("The publish names the dependency %s, which the Cargo.toml of the .crate does not.", named(d.Key(), d.Kind, target))
		}
		i, why := 0, ""
		for j, have := range held[p] {
			w := differs(have, d, reg)
			if w == "" {
				i, why = j, ""
				break
			}
			if j == 0 {
				why = w
			}
		}
		if why != "" {
			return nil, mismatch("The Cargo.toml of the .crate and the publish differ in the dependency %s: %s.", named(d.Key(), d.Kind, target), why)
		}
		held[p] = slices.Delete(held[p], i, i+1)
	}
	for _, t := range m.Tables {
		for _, d := range t.Dependencies {
			if len(held[place{t.Kind, targets[t.Target], d.Key}]) > 0 {
				return nil, mismatch("The Cargo.toml of the .crate names the dependency %s, which the publish does not.", named(d.Key, t.Kind, t.Target))
			}
		}
	}
	return agreeFeatures(m.Features, pub.Features, keys)
}

// agreeFeatures compares the features. A value that names a dependency Cargo.toml does not have is left out of both: Cargo drops a
// development dependency without a version from what it publishes, and not every version of it is known to drop the value from both.
func agreeFeatures(manifest, publish map[string][]string, keys map[string]bool) (map[string][]string, error) {
	kept := func(values []string) []string {
		out := make([]string, 0, len(values))
		for _, v := range values {
			if dep := crate.FeatureDependency(v); dep == "" || keys[dep] {
				out = append(out, v)
			}
		}
		return out
	}
	out := make(map[string][]string, len(manifest))
	for _, name := range slices.Sorted(maps.Keys(manifest)) {
		sent, ok := publish[name]
		if !ok {
			return nil, mismatch("The Cargo.toml of the .crate names the feature %q, which the publish does not.", shorten(name))
		}
		out[name] = kept(manifest[name])
		if have, sent := set(out[name]), set(kept(sent)); !slices.Equal(have, sent) {
			return nil, mismatch("The Cargo.toml of the .crate and the publish differ in the feature %q: the Cargo.toml has %q, the publish %q.",
				shorten(name), shorten(strings.Join(have, ", ")), shorten(strings.Join(sent, ", ")))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(publish)) {
		if _, ok := manifest[name]; !ok {
			return nil, mismatch("The publish names the feature %q, which the Cargo.toml of the .crate does not.", shorten(name))
		}
	}
	return out, nil
}

// differs says in what the publish's dependency differs from Cargo.toml's under the same key, "" for nothing.
func differs(have crate.Dependency, d index.Dependency, reg registries) string {
	if have.Source != "" {
		return fmt.Sprintf("the Cargo.toml names a source with the key %q, the publish a registry", have.Source)
	}
	manifest, publish := have.Registry, deref(d.Registry)
	if manifest == "" {
		manifest = "crates.io"
	}
	if publish == "" {
		publish = "this repository"
	}
	haveFeatures, features := set(have.Features), set(d.Features)
	for _, f := range [...]struct {
		what, manifest, publish string
		same                    bool
	}{
		{"the package", have.Package, d.Name, have.Package == d.Name},
		{"the requirement", have.Req, d.VersionReq, sameReq(have.Req, d.VersionReq)},
		{"the registry", manifest, publish, reg.same(have.Registry, deref(d.Registry))},
		{"optional", strconv.FormatBool(have.Optional), strconv.FormatBool(d.Optional), have.Optional == d.Optional},
		{"default-features", strconv.FormatBool(have.DefaultFeatures), strconv.FormatBool(d.DefaultFeatures), have.DefaultFeatures == d.DefaultFeatures},
		{"the features", strings.Join(haveFeatures, ", "), strings.Join(features, ", "), slices.Equal(haveFeatures, features)},
	} {
		if !f.same {
			return fmt.Sprintf("the Cargo.toml has %s %q, the publish %q", f.what, shorten(f.manifest), shorten(f.publish))
		}
	}
	return ""
}

// sameReq reports whether two requirements have the same comparators: 1.0 and ^1.0 are one.
func sameReq(a, b string) bool {
	x, err := semver.ParseReq(a)
	if err != nil {
		return false
	}
	y, err := semver.ParseReq(b)
	return err == nil && slices.Equal(x.Comparators, y.Comparators)
}

// set is a list in order, each value once.
func set(values []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(values)))
}

// named is a dependency as a refusal names it: its key, and its kind and target where it has them.
func named(key, kind, target string) string {
	var at []string
	if kind != "normal" {
		at = append(at, kind)
	}
	if target != "" {
		at = append(at, "for "+shorten(target))
	}
	if len(at) == 0 {
		return strconv.Quote(shorten(key))
	}
	return strconv.Quote(shorten(key)) + " (" + strings.Join(at, ", ") + ")"
}

func mismatch(format string, a ...any) error {
	return errs.E(errs.Invalid, errs.CodeCargoManifestMismatch, fmt.Sprintf(format, a...))
}

// shorten cuts a value of the publish to a length an error detail can repeat.
func shorten(s string) string {
	if len(s) > 120 {
		return strings.ToValidUTF8(s[:120], "") + "…"
	}
	return s
}

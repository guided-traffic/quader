package cargo

import (
	"embed"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// real is what cargo publish of Cargo 1.100.1 sent for the crate rich to a registry at http://localhost:8080/api/cargo/it/main/, the
// address of the kit's host: the publish's JSON and the Cargo.toml it wrote into the .crate. The crate has every form of a dependency
// Cargo writes otherwise in the one than in the other: requirements, targets, renamed keys, features, this and another registry.
//
//go:embed testdata/cargo-1.100.1
var real embed.FS

// publishReal sends the real publish with its Cargo.toml and its JSON changed by the pairs of toml and json, each an old text that
// must stand there and its new one.
func publishReal(t *testing.T, toml, json []string) (*formattest.Host, *formattest.Response) {
	t.Helper()
	change := func(name string, pairs []string) string {
		b, err := real.ReadFile("testdata/cargo-1.100.1/" + name)
		if err != nil {
			t.Fatal(err)
		}
		// The kit's host is an https one.
		s := strings.ReplaceAll(string(b), "http://localhost:8080", "https://localhost:8080")
		for i := 0; i+1 < len(pairs); i += 2 {
			if !strings.Contains(s, pairs[i]) {
				t.Fatalf("%q is not in %s", pairs[i], name)
			}
			s = strings.Replace(s, pairs[i], pairs[i+1], 1)
		}
		return s
	}
	crate := cargotest.Crate(cargotest.Spec{Name: "rich", Version: "5.0.0+b.1", Manifest: change("rich.toml", toml)})
	o := hostOptions()
	o.BaseURL = "https://localhost:8080"
	h := formattest.NewHost(New(), o)
	r, err := send(h, http.MethodPut, pathPublish, cargotest.Frame([]byte(change("rich.json", json)), crate))
	if err != nil {
		t.Fatal(err)
	}
	return h, r
}

// publishedLine is the version's line as the index file serves it.
func publishedLine(t *testing.T, h *formattest.Host) index.Line {
	t.Helper()
	r, err := send(h, http.MethodGet, "ri/ch/rich", nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("the index file: %v %+v", err, r)
	}
	l, err := index.ParseLine(r.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// R-CARGO-010: what Cargo publishes is taken: its JSON names the dependencies and features of the Cargo.toml it wrote, in other words.
func TestR_CARGO_010_APublishOfCargoIsTaken(t *testing.T) {
	h, r := publishReal(t, nil, nil)
	if r.Code != http.StatusOK {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	l := publishedLine(t, h)
	if len(l.Deps) != 24 || len(l.Features) != 6 || !slices.Equal(l.Features["std"], []string{"log/std", "opt?/std"}) {
		t.Errorf("%d dependencies, features %v", len(l.Deps), l.Features)
	}
	for _, d := range l.Deps {
		if want := map[string]string{"util": "", "oth": "sparse+https://localhost:8080/api/cargo/it/other/"}; d.Name == "util" || d.Name == "oth" {
			if d.Registry != want[d.Name] {
				t.Errorf("%s names the registry %q, want %q", d.Name, d.Registry, want[d.Name])
			}
		}
	}
}

// R-CARGO-010: Cargo names the registry of a publish in Cargo.toml by the address its configuration has, which may be a proxy's in front
// of Quader; the line names this registry (formats/cargo.md Q-CARGO-5751).
func TestR_CARGO_010_APublishThroughAnAddressOfItsOwnIsTaken(t *testing.T) {
	h, r := publishReal(t, []string{"https://localhost:8080/api/cargo/it/main/", "https://crates.example.test/index/"}, nil)
	if r.Code != http.StatusOK {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	for _, d := range publishedLine(t, h).Deps {
		if d.Name == "util" && d.Registry != "" {
			t.Errorf("util names the registry %q", d.Registry)
		}
	}
}

// R-CARGO-010: an artifact dependency is refused where only Cargo.toml names it one, and so is one platform written in many ways.
func TestR_CARGO_010_WhatTheManifestAloneShowsIsRefused(t *testing.T) {
	var spellings strings.Builder
	for n := range maxSpellings + 1 {
		fmt.Fprintf(&spellings, "[target.\"cfg(%swindows)\".dependencies]\nmany = \"1\"\n", strings.Repeat(" ", n))
	}
	for code, toml := range map[string]string{
		errs.CodeCargoUnsupportedDependency: "[build-dependencies.cc]\nartifact = \"bin\"\n",
		errs.CodeCargoInvalidCrate:          spellings.String() + "[build-dependencies.cc]\n",
	} {
		if _, r := publishReal(t, []string{"[build-dependencies.cc]\n", toml}, nil); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), code) {
			t.Errorf("%d %s, want %s", r.Code, r.Body, code)
		}
	}
}

// R-CARGO-010: a publish whose JSON names other dependencies or features than the Cargo.toml of its .crate is refused with the one that
// differs, and nothing is stored.
func TestR_CARGO_010_ThePublishNamesTheManifestsDependencies(t *testing.T) {
	const cratesIO = `"registry":"https://github.com/rust-lang/crates.io-index"`
	for _, c := range []struct {
		name       string
		toml, json []string
		detail     string
	}{
		{
			"a dependency of the publish alone",
			[]string{"[build-dependencies.cc]\nversion = \"1.0\"\nfeatures = [\"full\"]\n", ""},
			nil,
			`The publish names the dependency "cc" (build), which the Cargo.toml of the .crate does not.`,
		},
		{
			"a dependency of the manifest alone",
			[]string{"[build-dependencies.cc]", "[dependencies.more]\nversion = \"1\"\n\n[build-dependencies.cc]"},
			nil,
			`The Cargo.toml of the .crate names the dependency "more", which the publish does not.`,
		},
		{"another requirement", []string{`version = "~1.2"`, `version = "~1.3"`}, nil, `"tilde": the Cargo.toml has the requirement "~1.3", the publish "~1.2"`},
		{"another package", nil, []string{`"acme-util"`, `"acme-utils"`}, `"util": the Cargo.toml has the package "acme-util", the publish "acme-utils"`},
		{"another kind", []string{"[build-dependencies.cc]", "[dev-dependencies.cc]"}, nil, `"cc" (build)`},
		{"another target", []string{`[target."cfg(windows)".`, `[target."cfg(not(windows))".`}, nil, `"winapi" (for cfg(windows))`},
		{"other features of a dependency", []string{`features = ["full"]`, `features = ["full", "more"]`}, nil, `"cc" (build): the Cargo.toml has the features "full, more", the publish "full"`},
		{"no default features", []string{"default-features = false", "default-features = true"}, nil, `"serde": the Cargo.toml has default-features "true", the publish "false"`},
		{"not optional", []string{"version = \"*\"\noptional = true", "version = \"*\""}, nil, `"opt": the Cargo.toml has optional "false", the publish "true"`},
		{"another registry", []string{"registry-index = \"sparse+https://localhost:8080/api/cargo/it/other/\"\n", ""}, nil, `"oth": the Cargo.toml has the registry "crates.io"`},
		{"another repository for this registry", []string{"/api/cargo/it/main/", "/api/cargo/it/third/"}, nil, `"util": the Cargo.toml has the registry "sparse+https://localhost:8080/api/cargo/it/third/", the publish "this repository"`},
		{"this registry for crates.io", nil, []string{cratesIO, `"registry":null`}, `the Cargo.toml has the registry "crates.io", the publish "this repository"`},
		{"a feature of the publish alone", []string{"_priv = []\n", ""}, nil, `The publish names the feature "_priv", which the Cargo.toml of the .crate does not.`},
		{"a feature of the manifest alone", []string{"_priv = []\n", "_priv = []\nmore = []\n"}, nil, `The Cargo.toml of the .crate names the feature "more", which the publish does not.`},
		{"a feature that enables more", []string{`testing = ["opt"]`, `testing = ["opt", "std"]`}, nil, `the feature "testing": the Cargo.toml has "opt, std", the publish "opt"`},
	} {
		t.Run("R-CARGO-010 "+c.name, func(t *testing.T) {
			h, r := publishReal(t, c.toml, c.json)
			if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), errs.CodeCargoManifestMismatch) ||
				!strings.Contains(strings.ReplaceAll(r.Body.String(), `\"`, `"`), c.detail) {
				t.Errorf("%d %s, want the detail %s", r.Code, r.Body, c.detail)
			}
			if r, err := send(h, http.MethodGet, "ri/ch/rich", nil); err != nil || r.Code != http.StatusNotFound {
				t.Errorf("a refused publish left a line: %v %d", err, r.Code)
			}
		})
	}
}

// R-CARGO-010: a publish whose index line would be longer than what is read back of one is refused and stores nothing; a line within the
// bound is stored and takes a yank. The line writes every default of a dependency, so it can be longer than the JSON that names it.
func TestR_CARGO_010_APublishWhoseLineWouldNotReadBackIsRefused(t *testing.T) {
	defer func(n int) { maxLineBytes = n }(maxLineBytes)
	maxLineBytes = 600
	publish := func(deps int) (*formattest.Host, *formattest.Response) {
		t.Helper()
		var toml, named []string
		for i := range deps {
			name := fmt.Sprintf("dependency-%d", i)
			toml = append(toml, "[dependencies."+name+"]\nversion = \"1\"\ndefault-features = false\nregistry-index = \"sparse+https://crates.example.test/index/\"\n")
			named = append(named, `{"name":"`+name+`","version_req":"1","kind":"normal"}`)
		}
		doc := `{"name":"wide","vers":"1.0.0","deps":[` + strings.Join(named, ",") + `]}`
		if len(doc) > maxLineBytes {
			t.Fatalf("the JSON of %d dependencies has %d bytes, more than the line may have", deps, len(doc))
		}
		crate := cargotest.Crate(cargotest.Spec{
			Name: "wide", Version: "1.0.0", Manifest: "[package]\nname = \"wide\"\nversion = \"1.0.0\"\nedition = \"2021\"\n\n" + strings.Join(toml, "\n"),
		})
		h := formattest.NewHost(New(), hostOptions())
		r, err := send(h, http.MethodPut, pathPublish, cargotest.Frame([]byte(doc), crate))
		if err != nil {
			t.Fatal(err)
		}
		return h, r
	}
	h, r := publish(4)
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), errs.CodeCargoInvalidPublish) || !strings.Contains(r.Body.String(), "more than 600") {
		t.Errorf("a line past the bound: %d %s", r.Code, r.Body)
	}
	if r, err := send(h, http.MethodGet, "wi/de/wide", nil); err != nil || r.Code != http.StatusNotFound {
		t.Errorf("a refused publish left a line: %v %d", err, r.Code)
	}
	h, r = publish(1)
	if r.Code != http.StatusOK {
		t.Fatalf("a line within the bound: %d %s", r.Code, r.Body)
	}
	r, err := send(h, http.MethodGet, "wi/de/wide", nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("the index file: %v %+v", err, r)
	}
	if _, err := index.Yanked(r.Body.Bytes(), true, maxLineBytes); err != nil {
		t.Errorf("the stored line does not take a yank: %v", err)
	}
}

// TestR_CARGO_012_AYankWhoseLineWouldNotReadBackIsRefused: a line another registry wrote, which a copy out of a remote stores as it came,
// names a dependency's name and requirement alone and grows by the members Quader writes. A yank and an unyank whose line would pass the
// bound are refused with the reason and change nothing; a shorter line takes both. The bound is lowered to 600 bytes. Unit, milliseconds,
// lines under 1 KB.
func TestR_CARGO_012_AYankWhoseLineWouldNotReadBackIsRefused(t *testing.T) {
	defer func(n int) { maxLineBytes = n }(maxLineBytes)
	maxLineBytes = 600
	for _, c := range []struct {
		deps   int
		yanked bool
		want   int
	}{{12, false, http.StatusConflict}, {12, true, http.StatusConflict}, {2, false, http.StatusOK}, {2, true, http.StatusOK}} {
		var deps []string
		for i := range c.deps {
			deps = append(deps, fmt.Sprintf(`{"name":"dependency-%d","req":"^1"}`, i))
		}
		line := fmt.Sprintf(`{"name":"wide","vers":"1.0.0","deps":[%s],"cksum":"%064d","features":{},"yanked":%t}`+"\n", strings.Join(deps, ","), 0, c.yanked)
		if len(line) > maxLineBytes {
			t.Fatalf("the stored line has %d bytes", len(line))
		}
		h := formattest.NewHost(New(), hostOptions())
		tw := twinOf(t, h)
		if err := tw.PutVersion(t.Context(), nil, rows.Version{
			RepoID: h.Ref().ID, Canonical: "wide", Name: "wide", VersionCanon: "1.0.0", Version: "1.0.0", Line: []byte(line), Yanked: c.yanked,
		}); err != nil {
			t.Fatal(err)
		}
		if err := h.Seed(t.Context(), func(w formats.PackageWriter) error {
			pkg, _, err := w.EnsureLocked(t.Context(), h.Ref(), "wide", "wide")
			if err != nil {
				return err
			}
			_, err = w.InsertVersion(t.Context(), pkg, formats.NewVersion{Version: "1.0.0", DisplayVersion: "1.0.0"})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		method, path := http.MethodDelete, "api/v1/crates/wide/1.0.0/yank"
		if c.yanked {
			method, path = http.MethodPut, "api/v1/crates/wide/1.0.0/unyank"
		}
		r, err := send(h, method, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		held, _, _ := tw.Version(t.Context(), nil, h.Ref().ID, "wide", "1.0.0")
		if r.Code != c.want || (r.Code == http.StatusOK) != (held.Yanked != c.yanked) {
			t.Errorf("%s with %d dependencies: %d %s, want %d; yanked is %t", path, c.deps, r.Code, r.Body, c.want, held.Yanked)
		}
		if c.want != http.StatusOK && (!strings.Contains(r.Body.String(), "more than 600") || string(held.Line) != line) {
			t.Errorf("%s: %s, want the line's size and the bound named and the line as it was", path, r.Body)
		}
		if _, err := index.ParseLine(held.Line); err != nil || len(held.Line) > maxLineBytes {
			t.Errorf("%s leaves a line of %d bytes: %v", path, len(held.Line), err)
		}
	}
}

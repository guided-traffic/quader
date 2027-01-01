package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

// R-VULN-057, Q-VULN-396, Q-VULN-16600: the program names the Grype, the Syft, the reader of layers and the reader of an RPM database it was
// linked with, a replaced module by its replacement.
func TestR_VULN_057_TheProgramNamesTheLibrariesItWasLinkedWith(t *testing.T) {
	const path = "github.com/anchore/"
	deps := func(change ...*debug.Module) []*debug.Module {
		all := []*debug.Module{
			{Path: path + "grype", Version: "v0.124.0"},
			{Path: path + "syft", Version: "v1.58.0"},
			{Path: path + "stereoscope", Version: "v0.4.3"},
			{Path: path + "go-rpmdb", Version: "v0.2.2"},
			{Path: "example.org/other", Version: "v1.0.0"},
		}
		for _, p := range readers {
			all = append(all, &debug.Module{Path: p, Version: "v1.0.0"})
		}
		for _, c := range change {
			for i, d := range all {
				if d.Path == c.Path {
					all[i] = c
				}
			}
		}
		return all
	}
	for name, tc := range map[string]struct {
		deps []*debug.Module
		want Versions
	}{
		"all as required": {deps(), Versions{Grype: "0.124.0", Syft: "1.58.0", Stereoscope: "0.4.3", RPMDB: "0.2.2"}},
		"one replaced by another version": {
			deps(&debug.Module{Path: path + "stereoscope", Version: "v0.4.3", Replace: &debug.Module{Path: "example.org/stereoscope", Version: "v0.4.4"}}),
			Versions{Grype: "0.124.0", Syft: "1.58.0", Stereoscope: "0.4.4", RPMDB: "0.2.2"},
		},
		"one replaced by a directory": {
			deps(&debug.Module{Path: path + "syft", Version: "v1.58.0", Replace: &debug.Module{Path: "../syft"}}),
			Versions{Grype: "0.124.0", Stereoscope: "0.4.3", RPMDB: "0.2.2"},
		},
		"none linked": {[]*debug.Module{{Path: "example.org/other", Version: "v1.0.0"}}, Versions{}},
	} {
		var got Versions
		got.libraries(tc.deps)
		if got.Readers = ""; got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// R-VULN-057, Q-VULN-64180: the version changes with every library that unpacks or parses an image's files and with no other one, so that
// a release analyses every image again when its reading may have changed and only then. A listed library without a version leaves the
// fingerprint out, which keeps a scanner from starting. Unit tier, microseconds, no data.
func TestR_VULN_057_AnotherReaderOfAnImageHasAnotherVersion(t *testing.T) {
	fingerprint := func(change func(path string) string) string {
		deps := []*debug.Module{{Path: "example.org/other", Version: change("example.org/other")}}
		for _, p := range readers {
			deps = append(deps, &debug.Module{Path: p, Version: change(p)})
		}
		var v Versions
		v.libraries(deps)
		return v.Readers
	}
	// another is every library at v1.0.0 and the one of path at version.
	another := func(path, version string) func(string) string {
		return func(p string) string {
			if p == path {
				return version
			}
			return "v1.0.0"
		}
	}
	own := fingerprint(another("", ""))
	if len(own) != 8 {
		t.Fatalf("the readers' fingerprint is %q, want 8 hex digits", own)
	}
	if got := fingerprint(another("example.org/other", "v2.0.0")); got != own {
		t.Errorf("another library that reads no image changes the fingerprint from %s to %s", own, got)
	}
	for _, p := range readers {
		if got := fingerprint(another(p, "v1.0.1")); got == own || len(got) != 8 {
			t.Errorf("another %s has the fingerprint %q, and the one before is %s", p, got, own)
		}
		if got := fingerprint(another(p, "")); got != "" {
			t.Errorf("without a version of %s the fingerprint is %q, want none", p, got)
		}
	}
}

// R-VULN-057, Q-VULN-64180: every listed reader is linked into the program as the release image ships it (the Containerfile's stage
// grype-build: linux/amd64 and linux/arm64, CGO_ENABLED=0), so that the list names none that Syft left behind and none that needs cgo. The
// test's own build would not show the second: it links with cgo where a C compiler is. Unit tier, about half a second for each
// architecture: `go list` reads the modules this test was built of and compiles nothing.
func TestR_VULN_057_EveryListedReaderIsLinked(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			deps := shippedModules(t, arch)
			linked := map[string]bool{}
			for _, d := range deps {
				linked[d.Path] = true
			}
			for _, p := range readers {
				if !linked[p] {
					t.Errorf("the list of readers names %s, which the shipped program does not link: take it out, or put its successor in", p)
				}
			}
			var v Versions
			v.libraries(deps)
			if v.Grype == "" || v.Syft == "" || v.Stereoscope == "" || v.RPMDB == "" || v.Readers == "" {
				t.Errorf("the shipped program answers %+v, and a scanner refuses an answer without each library's version", v)
			}
		})
	}
	if !slices.IsSorted(readers) || len(slices.Compact(slices.Clone(readers))) != len(readers) {
		t.Errorf("the readers are not sorted, or one stands twice: %v", readers)
	}
}

// shippedModules are the modules the program links for linux/arch without cgo, as its build information names them.
func shippedModules(t *testing.T, arch string) []*debug.Module {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-json=Module", ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	var mods []*debug.Module
	seen := map[string]bool{}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var pkg struct{ Module *debug.Module }
		switch err := dec.Decode(&pkg); {
		case errors.Is(err, io.EOF):
			return mods
		case err != nil:
			t.Fatal(err)
		case pkg.Module != nil && !seen[pkg.Module.Path]: // none: a package of the standard library
			seen[pkg.Module.Path] = true
			mods = append(mods, pkg.Module)
		}
	}
}

// R-VULN-057, Q-VULN-16600: the analysis's code and settings stand under their revision. The fingerprint is that of analyse.go, the
// revision included, without its comments and its layout. Unit tier, microseconds, one source file.
func TestR_VULN_057_AnotherAnalysisHasAnotherRevision(t *testing.T) {
	const fingerprint = "7b1fb1e1dd6a6e8c8cd9232f4169cc415c9c38d2cc2c0133a02f11628644ac89"
	src, err := os.ReadFile("analyse.go")
	if err != nil {
		t.Fatal(err)
	}
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile("analyse.go", -1, len(src)), src, nil, 0)
	h := sha256.New()
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			lit = "" // written or put in by the line's end
		}
		_, _ = h.Write([]byte(tok.String() + " " + lit + "\n"))
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != fingerprint {
		t.Errorf("analyse.go changed (fingerprint %s, analysisRevision %d). Raise analysisRevision by one if an image could now yield another "+
			"package list, else keep it; then set the fingerprint of this test to the new one", got, analysisRevision)
	}
}

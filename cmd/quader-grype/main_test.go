package main

import (
	"runtime/debug"
	"testing"
)

// R-VULN-057, Q-VULN-396: the program names the Grype and the Syft it was linked with, a replaced module by its replacement.
func TestR_VULN_057_TheProgramNamesTheLinkedGrypeAndSyft(t *testing.T) {
	const grypePath, syftPath = "github.com/anchore/grype", "github.com/anchore/syft"
	for name, tc := range map[string]struct {
		deps        []*debug.Module
		grype, syft string
	}{
		"both as required": {[]*debug.Module{{Path: grypePath, Version: "v0.124.0"}, {Path: syftPath, Version: "v1.58.0"}}, "0.124.0", "1.58.0"},
		"syft replaced by another version": {
			[]*debug.Module{{Path: grypePath, Version: "v0.124.0"}, {Path: syftPath, Version: "v1.58.0", Replace: &debug.Module{Path: "example.org/syft", Version: "v1.58.1"}}},
			"0.124.0", "1.58.1",
		},
		"syft replaced by a directory": {
			[]*debug.Module{{Path: grypePath, Version: "v0.124.0"}, {Path: syftPath, Version: "v1.58.0", Replace: &debug.Module{Path: "../syft"}}},
			"0.124.0", "",
		},
		"neither linked": {[]*debug.Module{{Path: "example.org/other", Version: "v1.0.0"}}, "", ""},
	} {
		if g, s := libraryVersions(tc.deps); g != tc.grype || s != tc.syft {
			t.Errorf("%s: grype %q, syft %q, want %q, %q", name, g, s, tc.grype, tc.syft)
		}
	}
}

package oci

import "testing"

// TestVersionLineReadsOnlySemVerLikeTags: an OCI tag is in a line when it looks like a semantic version (two or three numbers), its
// variant is the line and a pre-release stays in its release's line; a tag that is no version, a single number (a date) and four
// numbers are in none (storage.md R-STOR-038, ADR-331, the owner's answer to O3 of W-82). Unit, milliseconds, no data.
func TestVersionLineReadsOnlySemVerLikeTags(t *testing.T) {
	for tag, want := range map[string][4]string{
		"1.2.3": {"1", "2", "3"}, "v1.2.3": {"1", "2", "3"}, "1.25": {"1", "25", "0"}, "0.1": {"0", "1", "0"}, "00.01": {"0", "1", "0"},
		"1.25-alpine": {"1", "25", "0", "alpine"}, "1.25.3-bookworm-slim": {"1", "25", "3", "bookworm-slim"},
		"2.0-rc.1": {"2", "0", "0"}, "v3.1.0-beta2": {"3", "1", "0"}, "2024.03.15": {"2024", "3", "15"},
		"latest": {}, "sha-5ccfd1a": {}, "20": {}, "20240315": {}, "v1": {}, "1.2.3.4": {}, "1.2.x": {}, "": {},
	} {
		major, minor, patch, line, ok := New().VersionLine(tag)
		if got := [4]string{major, minor, patch, line}; got != want || ok != (want != [4]string{}) {
			t.Errorf("VersionLine(%q) = %q, %v; want %q", tag, got, ok, want)
		}
	}
}

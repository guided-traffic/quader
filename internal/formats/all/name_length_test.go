package all

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	vsxnames "github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/repository"
)

// nameShapes write a name of n bytes in the shapes the formats' names have; each format with claims takes one of them at a short length.
var nameShapes = map[string]func(n int) string{
	"name":            func(n int) string { return strings.Repeat("a", n) },
	"scope/name":      func(n int) string { return segments(n/2, 20, "/") + "/" + strings.Repeat("a", n-n/2-1) },
	"@scope/name":     func(n int) string { return "@" + strings.Repeat("a", n/2) + "/" + strings.Repeat("a", n-n/2-2) },
	"namespace.name":  func(n int) string { return strings.Repeat("a", n/2) + "." + strings.Repeat("a", n-n/2-1) },
	"words-of-a-name": func(n int) string { return segments(n, 20, "-") },
	"a/b/provider":    func(n int) string { return "a/b/" + strings.Repeat("a", n-4) },
	"host/path":       func(n int) string { return "example.com/" + segments(n-12, 20, "/") },
	"group:artifact":  func(n int) string { return segments(n-9, 20, ".") + ":artifact" },
}

// segments is n bytes of segments of size letters with sep between them.
func segments(n, size int, sep string) string {
	return strings.Repeat(strings.Repeat("a", size)+sep, n/size+1)[:n-1] + "a"
}

// TestR_REPO_023_NoFormatsNameIsLongerThanAClaim: the longest name of every format with claims fits a claim's pattern, so the first
// publish of every name a local repository takes writes its claim and no name's length ends in the check of namespace_claims: the three
// name rules above 256 bytes by their constant, and every registered format's Normalize by refusing 1,025 and 4,000 bytes. A new
// format's name takes one of the shapes above, or adds its own. Milliseconds.
func TestR_REPO_023_NoFormatsNameIsLongerThanAClaim(t *testing.T) {
	for what, longest := range map[string]int{
		"a Go module path": modpath.MaxBytes, "a VS Code extension's ID": vsxnames.MaxIDLength, "a Maven groupId:artifactId": layout.MaxPackageBytes,
	} {
		if longest > repository.MaxClaimPatternLength {
			t.Errorf("%s has up to %d bytes, a claim at most %d", what, longest, repository.MaxClaimPatternLength)
		}
	}
	if dependents.MaxName != repository.MaxClaimPatternLength || catalogue.MaxNameBytes != repository.MaxClaimPatternLength {
		t.Errorf("a dependency's name has up to %d bytes and a lookup's %d, a claim's %d", dependents.MaxName, catalogue.MaxNameBytes,
			repository.MaxClaimPatternLength)
	}
	for _, f := range formats.List() {
		e, id := formats.CatalogEntry(f), f.Descriptor().ID
		if !e.PinsAndClaims || e.Names == nil {
			continue
		}
		short := false
		for shape, name := range nameShapes {
			if _, ok := e.Names.Normalize(name(40)); ok {
				short = true
			}
			if id == "oci" {
				continue // its name rule has no bound: the route takes no repository name over 255 bytes (ValidFullName)
			}
			for _, n := range []int{repository.MaxClaimPatternLength + 1, 4000} {
				if _, ok := e.Names.Normalize(name(n)); ok {
					t.Errorf("%s takes a name of %d bytes in the shape %s, longer than a claim", id, n, shape)
				}
			}
		}
		if !short {
			t.Errorf("no shape of nameShapes is a name of %s: add its shape", id)
		}
	}
}

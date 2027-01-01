package gomod

import (
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_GO_020_TheExtractorReadsTheRequirementsOfAGoMod reads the facts a publish keeps of a go.mod with a require block, one line of it
// marked `// indirect` (upload.go's factsOf writes them in this form): one dependency per line, the module by its path, the version as its
// range and the indirect line of the kind "indirect". Facts that do not parse and a go.mod without requirements declare nothing.
func TestR_GO_020_TheExtractorReadsTheRequirementsOfAGoMod(t *testing.T) {
	facts := []byte(`{"module":"example.com/app","version":"v1.2.0","go":"1.23",` +
		`"requires":[{"path":"example.com/lib","version":"v1.4.0"},{"path":"golang.org/x/text","version":"v0.21.0","indirect":true},` +
		`{"path":"","version":"v1.0.0"}],"zipHash":"h1:a","modHash":"h1:b"}`)
	got := Dependencies(factsOf(facts).Requires)
	want := []dependents.Dependency{
		{Name: "example.com/lib", Range: "v1.4.0"},
		{Name: "golang.org/x/text", Range: "v0.21.0", Kind: kindIndirect},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dependencies = %+v, want %+v", got, want)
	}
	for _, raw := range []string{`{"module":"example.com/app","version":"v1.0.0"}`, `not json`, ``} {
		if got := Dependencies(factsOf([]byte(raw)).Requires); len(got) != 0 {
			t.Errorf("facts %q: dependencies = %+v, want none", raw, got)
		}
	}
}

// TestR_ARCH_028_TheFactsOfAModuleVersionAreCleaned: the facts of a version's own row hold nothing jsonb refuses, a module's deprecation
// and a retraction's reason among them; its README is bytes and stays as published (Q-ARCH-1596). Unit, bytes, microseconds.
func TestR_ARCH_028_TheFactsOfAModuleVersionAreCleaned(t *testing.T) {
	const readme = "# acme \x00\xe9"
	p := versionRow(rows.Version{Facts: []byte(`{"deprecated":"a\u0000b"}`), Readme: rows.Readme{Text: []byte(readme)}})
	if want := `{"deprecated":"a\ufffdb"}`; string(p.Facts) != want || string(p.Readme) != readme {
		t.Errorf("facts %s, README %q, want %s and the README as published", p.Facts, p.Readme, want)
	}
	if p := versionRow(rows.Version{Facts: []byte(`{}`)}); p.Readme == nil {
		t.Error("a version without a README has NULL where the column takes none")
	}
}

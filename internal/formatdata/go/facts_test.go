package gomod

import (
	"reflect"
	"testing"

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

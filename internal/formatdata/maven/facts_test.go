package maven

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// TestR_MVN_023_TheExtractorsReadJavaAndTheDependenciesByScope: a version declares Java by its main JAR's line and none without one; it
// depends on each POM dependency's `groupId:artifactId` under its scope, `compile` for none, with the version as written, and a
// dependency without a group or an artifact is no row. Facts of a few fields; microseconds.
func TestR_MVN_023_TheExtractorsReadJavaAndTheDependenciesByScope(t *testing.T) {
	if got := Runtimes("21"); !slices.Equal(got, []runtimes.Need{{Product: runtimeeol.ProductJava, Declared: "21"}}) {
		t.Fatalf("Runtimes(21) = %v", got)
	}
	if got := Runtimes(""); got != nil {
		t.Fatalf("Runtimes of no JAR = %v, want none", got)
	}
	fx := factsOf([]byte(`{"dependencies":[{"groupId":"org.slf4j","artifactId":"slf4j-api","version":"[2.0,3.0)"},` +
		`{"groupId":"org.junit","artifactId":"junit-bom","scope":"test"},{"artifactId":"lost","version":"1.0"}],"java":"17"}`))
	want := []dependents.Dependency{
		{Name: "org.slf4j:slf4j-api", Kind: "compile", Range: "[2.0,3.0)"},
		{Name: "org.junit:junit-bom", Kind: "test"},
	}
	if got := Dependencies(fx.Dependencies); !slices.Equal(got, want) {
		t.Fatalf("Dependencies = %v, want %v", got, want)
	}
	if fx.Java != "17" || factsOf([]byte("not json")).Java != "" {
		t.Fatalf("the facts' java = %q", fx.Java)
	}
	if got := Dependencies([]rows.Dependency{}); got != nil {
		t.Fatalf("Dependencies of none = %v", got)
	}
}

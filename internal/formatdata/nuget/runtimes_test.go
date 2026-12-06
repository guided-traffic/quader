package nuget

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// TestR_VULN_038_ANuGetVersionDeclaresItsTargetFrameworks: the extractor of the runtimes a NuGet version declares: its folders' target
// frameworks, else its dependency groups'; .NET Standard needs no runtime. One metadata document of a few hundred bytes per case,
// microseconds.
func TestR_VULN_038_ANuGetVersionDeclaresItsTargetFrameworks(t *testing.T) {
	for name, tc := range map[string]struct {
		metadata string
		want     []runtimes.Need
	}{
		"folders": {
			`{"contents":{"frameworks":["net45","net6.0","net8.0-windows"],"build":[],"analyzers":[],"scripts":[]}}`,
			[]runtimes.Need{{Product: "dotnetfx", Declared: "net45"}, {Product: "dotnet", Declared: "net6.0"}, {Product: "dotnet", Declared: "net8.0-windows"}},
		},
		"netstandard runs everywhere": {`{"contents":{"frameworks":["net462","netstandard2.0"],"build":[],"analyzers":[],"scripts":[]}}`, nil},
		"groups when no folder":       {`{"dependencyGroups":[{"targetFramework":".NETFramework4.6.2"},{"targetFramework":"net8.0"},{}]}`, []runtimes.Need{{Product: "dotnetfx", Declared: "net462"}, {Product: "dotnet", Declared: "net8.0"}}},
		"folders win over groups":     {`{"contents":{"frameworks":["netcoreapp3.1"],"build":[],"analyzers":[],"scripts":[]},"dependencyGroups":[{"targetFramework":"net45"}]}`, []runtimes.Need{{Product: "dotnet", Declared: "netcoreapp3.1"}}},
		"an unreadable file list":     {`{"contents":{"frameworks":[],"build":[],"analyzers":[],"scripts":[],"unreadable":true},"dependencyGroups":[{"targetFramework":"net8.0"}]}`, []runtimes.Need{{Product: "dotnet", Declared: "net8.0"}}},
		"no runtime of the data":      {`{"contents":{"frameworks":["monoandroid10","uap10.0"],"build":[],"analyzers":[],"scripts":[]}}`, nil},
		"nothing":                     {`{}`, nil},
		"not json":                    {`[`, nil},
	} {
		if got := Runtimes([]byte(tc.metadata)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

package nuget

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// runsPort is the view's port over one version's stored metadata.
type runsPort struct {
	viewPort
	metadata string
}

func (p runsPort) ViewDetails(context.Context, []int64, bool) ([]rows.ViewDetail, error) {
	return []rows.ViewDetail{{VersionID: 1, Metadata: []byte(p.metadata)}}, nil
}

// runCases are what runs of a version when a project uses it or the Chocolatey CLI installs it (check 11, R-UI-221, R-NUGET-039,
// R-NUGET-049): the files of its file list by their kinds; a version whose file list was never read says nothing.
func runCases() []formattest.RunCase {
	of := func(name, metadata string, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsPort{metadata: metadata}}, Version: formats.ViewVersion{ID: 1, Package: "acme.tool", Version: "1.0.0"}, Want: want,
		}
	}
	return []formattest.RunCase{
		of("build logic, analyzers and scripts",
			`{"contents": {"build": ["build/Acme.targets"], "analyzers": ["analyzers/dotnet/cs/A.dll"], "scripts": ["tools/install.ps1"]}}`,
			[]formats.Run{
				{Kind: formats.RunBuildLogic, Names: []string{"build/Acme.targets"}},
				{Kind: formats.RunAnalyzers, Names: []string{"analyzers/dotnet/cs/A.dll"}},
				{Kind: formats.RunPowerShellScripts, Names: []string{"tools/install.ps1"}},
			}),
		of("a Chocolatey package", `{"contents": {"chocolateyScripts": ["tools/chocolateyInstall.ps1"]}}`,
			[]formats.Run{{Kind: formats.RunChocolateyScripts, Names: []string{"tools/chocolateyInstall.ps1"}}}),
		of("a library", `{"contents": {"frameworks": ["net8.0"]}}`, []formats.Run{}),
		of("a file list never read", `{"description": "x"}`, nil),
	}
}

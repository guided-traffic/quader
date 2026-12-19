package nuget

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_ANuGetLookupReadsWhatTheGalleriesPagesOfferToCopy: what the pages of nuget.org (each tab of its install box), the
// PowerShell Gallery and Chocolatey offer to copy reads as the ID it names, lower-cased as NuGet folds IDs, and the version it names
// exactly; a range or a floating version names none. Every form reads on every remote, whatever its preset. A text of no ID is the shape
// error on /name.
func TestR_CUR_029_ANuGetLookupReadsWhatTheGalleriesPagesOfferToCopy(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"Newtonsoft.Json", "newtonsoft.json", ""},
		{"NEWTONSOFT.JSON", "newtonsoft.json", ""},
		// nuget.org's install box, its tabs in order (2026-12-19).
		{"dotnet add package Newtonsoft.Json --version 13.0.3", "newtonsoft.json", "13.0.3"},
		{`NuGet\Install-Package Newtonsoft.Json -Version 13.0.3`, "newtonsoft.json", "13.0.3"},
		{`<PackageReference Include="Newtonsoft.Json" Version="13.0.3" />`, "newtonsoft.json", "13.0.3"},
		{`<PackageVersion Include="Newtonsoft.Json" Version="13.0.3" />`, "newtonsoft.json", "13.0.3"},
		{`<PackageReference Include="Newtonsoft.Json" />`, "newtonsoft.json", ""},
		{"paket add Newtonsoft.Json --version 13.0.3", "newtonsoft.json", "13.0.3"},
		{`#r "nuget: Newtonsoft.Json, 13.0.3"`, "newtonsoft.json", "13.0.3"},
		{"#:package Newtonsoft.Json@13.0.3", "newtonsoft.json", "13.0.3"},
		{"#addin nuget:?package=Newtonsoft.Json&version=13.0.3", "newtonsoft.json", "13.0.3"},
		{"#tool nuget:?package=Newtonsoft.Json&version=13.0.3", "newtonsoft.json", "13.0.3"},
		{"https://www.nuget.org/packages/Newtonsoft.Json/13.0.3", "newtonsoft.json", "13.0.3"},
		{"https://www.nuget.org/packages/Newtonsoft.Json/#readme-body-tab", "newtonsoft.json", ""},
		{"https://www.nuget.org/api/v2/package/Newtonsoft.Json/13.0.3", "newtonsoft.json", "13.0.3"},
		// Other forms of the same clients: a range or a floating version names no version, a version is in its URL form.
		{"dotnet add package Serilog", "serilog", ""},
		{"dotnet package add Serilog --version 4.2.0-Dev-02332", "serilog", "4.2.0-dev-02332"},
		{`<PackageReference Include="Serilog" Version="[4.2.0]" />`, "serilog", "4.2.0"},
		{`<PackageReference Include="Serilog" Version="[4.0,5.0)" />`, "serilog", ""},
		{`<PackageReference Include="Serilog" Version="4.*" />`, "serilog", ""},
		{"<PackageReference Include=\"Serilog\">\n  <Version>4.2.0</Version>\n</PackageReference>", "serilog", "4.2.0"},
		{`<package id="Serilog" version="2.10" targetFramework="net48" />`, "serilog", "2.10.0"},
		{"nuget install Serilog -Version 4.2.0 -OutputDirectory packages", "serilog", "4.2.0"},
		// The PowerShell Gallery's page and PowerShell's commands.
		{"Install-Module -Name Az -RequiredVersion 13.0.0", "az", "13.0.0"},
		{"Install-Module -Name PSReadLine", "psreadline", ""},
		{"Install-PSResource -Name Az -Version 13.0.0", "az", "13.0.0"},
		{"Save-Module -Name Az -Path <path> -RequiredVersion 13.0.0", "az", "13.0.0"},
		{"https://www.powershellgallery.com/packages/Az/13.0.0", "az", "13.0.0"},
		{"https://www.powershellgallery.com/packages/PSReadLine", "psreadline", ""},
		// Chocolatey's page and choco's commands.
		{"choco install git", "git", ""},
		{"choco install git --version=2.47.1 -y", "git", "2.47.1"},
		{`choco upgrade git -y --source="'INTERNAL REPO URL'" --version="'2.47.1'" [other options]`, "git", "2.47.1"},
		{"https://community.chocolatey.org/packages/git/2.47.1", "git", "2.47.1"},
		{"https://community.chocolatey.org/packages/7zip.install", "7zip.install", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"dotnet add package", "Install-Module -Name", "Newtonsoft Json", `<PackageReference Version="1.0.0" />`, "@scope/x"} {
		_, err := (remoteAdapter{}).ReadLookup(nil, in)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("ReadLookup(%q) = %v, want 422 validation_failed on /name", in, err)
		}
	}
}

package nuget

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286; formats/nuget.md Q-NUGET-251): a package's ID in any case, and what the
// pages of nuget.org, the PowerShell Gallery and Chocolatey offer to copy. Every remote reads every form, whatever its upstream: a
// Chocolatey command pasted on a remote of nuget.org names the same ID. A version is read only where the text names one exactly.
//
//	dotnet add package Newtonsoft.Json --version 13.0.3        ─▶ newtonsoft.json, 13.0.3
//	<PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
//	#r "nuget: Newtonsoft.Json, 13.0.3"   #:package Newtonsoft.Json@13.0.3   #addin nuget:?package=Newtonsoft.Json&version=13.0.3
//	Install-Module -Name Az -RequiredVersion 13.0.0             ─▶ az, 13.0.0
//	choco install git --version=2.47.1                          ─▶ git, 2.47.1
//	https://www.nuget.org/packages/Newtonsoft.Json/13.0.3       ─▶ newtonsoft.json, 13.0.3

var _ discover.LookupReader = remoteAdapter{}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	dotnet := []string{"-f", "--framework", "-s", "--source", "--package-directory", "--project", "-v"}
	paket := []string{"--project", "--group", "-g"}
	nugetExe := []string{
		"-OutputDirectory", "-Source", "-FallbackSource", "-ConfigFile", "-Framework", "-PackageSaveMode",
		"-DependencyVersion", "-SolutionDirectory", "-Verbosity",
	}
	pmc := []string{"-ProjectName", "-Source", "-DependencyVersion", "-FileConflictAction"}
	module := []string{
		"-Repository", "-Scope", "-MinimumVersion", "-MaximumVersion", "-Credential", "-Proxy", "-ProxyCredential", "-Path",
		"-LiteralPath",
	}
	psResource := []string{"-Repository", "-Scope", "-Path", "-Credential", "-TemporaryPath"}
	choco := []string{
		"-s", "--source", "--params", "--package-parameters", "--ia", "--install-arguments", "-u", "--user", "-p",
		"--password", "--cache-location", "--execution-timeout", "--log-file", "--output-directory",
	}
	cmds := []discover.Command{
		{Words: "dotnet add package", Valued: dotnet, VersionFlag: "--version"},
		{Words: "dotnet package add", Valued: dotnet, VersionFlag: "--version"},
		{Words: "paket add", Valued: paket, VersionFlag: "--version"},
		{Words: "nuget install", Valued: nugetExe, VersionFlag: "-Version"},
		{Words: "Install-Package", Valued: pmc, VersionFlag: "-Version"},
		{Words: "Update-Package", Valued: pmc, VersionFlag: "-Version"},
	}
	for _, w := range []string{"Install-Module", "Update-Module", "Save-Module", "Find-Module", "Install-Script", "Save-Script", "Find-Script"} {
		cmds = append(cmds, discover.Command{Words: w, Valued: module, VersionFlag: "-RequiredVersion"})
	}
	for _, w := range []string{"Install-PSResource", "Update-PSResource", "Save-PSResource", "Find-PSResource"} {
		cmds = append(cmds, discover.Command{Words: w, Valued: psResource, VersionFlag: "-Version"})
	}
	for _, w := range []string{"choco install", "choco upgrade", "choco info", "choco download", "cinst"} {
		cmds = append(cmds, discover.Command{Words: w, Valued: choco, VersionFlag: "--version"})
	}
	page := func(host, path string) discover.SitePage {
		return discover.SitePage{Pattern: regexp.MustCompile(`^` + host + path + `(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)}
	}
	return discover.Copied{
		Commands: cmds,
		Pages: []discover.SitePage{
			page(`(?:www\.)?nuget\.org`, `/packages/`),
			page(`(?:www\.)?nuget\.org`, `/api/v2/package/`),
			page(`api\.nuget\.org`, `/v3-flatcontainer/`),
			page(`(?:www\.)?powershellgallery\.com`, `/packages/`),
			page(`(?:www\.)?powershellgallery\.com`, `/api/v2/package/`),
			page(`(?:community\.)?chocolatey\.org`, `/packages/`),
			page(`community\.chocolatey\.org`, `/api/v2/package/`),
		},
	}
}

var (
	// projectLine is an MSBuild item or a packages.config or .nuspec element that names a package: its ID in Include, Update or id.
	projectLine = regexp.MustCompile(`(?is)^<\s*(?:PackageReference|PackageVersion|GlobalPackageReference|PackageDownload|package|dependency)\s([^>]*)>`)
	lineID      = regexp.MustCompile(`(?i)\b(?:Include|Update|id)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	lineVersion = regexp.MustCompile(`(?i)\bVersion\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	childVer    = regexp.MustCompile(`(?is)<\s*Version\s*>([^<]*)<\s*/\s*Version\s*>`)
	// scriptRef is a C# script's or F# Interactive's #r "nuget: <id>, <version>".
	scriptRef = regexp.MustCompile(`(?i)^#r\s+"nuget:\s*([^,"]+?)\s*(?:,\s*([^"]*))?"`)
	// filePackage is a file-based app's #:package <id>@<version>.
	filePackage = regexp.MustCompile(`(?i)^#:package\s+([^@\s]+)(?:@(\S+))?\s*$`)
	// cakeDirective is Cake's #addin or #tool nuget:?package=<id>&version=<version>.
	cakeDirective = regexp.MustCompile(`(?i)^#(?:addin|tool|load|module)\s+"?nuget:[^?"\s]*\?([^"\s]*)"?`)
	// pmcPrefix is the module prefix nuget.org's Package Manager tab writes before Install-Package.
	pmcPrefix = regexp.MustCompile(`(?i)^NuGet\\`)
)

// ReadLookup implements [discover.LookupReader]: the ID a text names, lower-cased as NuGet folds IDs, and the version it names exactly.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	name, ver, ok := readDeclaration(strings.TrimSpace(text))
	if !ok {
		t := lookupTexts().Read(pmcPrefix.ReplaceAllString(strings.TrimSpace(text), ""))
		name, ver = t.Name, t.Version
	}
	lower, valid := lowerID(strings.TrimSpace(name))
	if !valid {
		return discover.Typed{}, formats.NameShapeError("A NuGet lookup takes a package's ID, for example Newtonsoft.Json; the commands of " +
			"dotnet, nuget, paket, PowerShell and choco, a PackageReference line and a package's page on nuget.org, the PowerShell Gallery " +
			"or Chocolatey are read as the package they name.")
	}
	return discover.Typed{Name: lower, Version: exactVersion(ver)}, nil
}

// readDeclaration reads the lines a project, a script or a build file declares a package with: ok when text is one of them.
func readDeclaration(text string) (name, ver string, ok bool) {
	switch {
	case projectLine.MatchString(text):
		attrs := projectLine.FindStringSubmatch(text)[1]
		m := lineID.FindStringSubmatch(attrs)
		if m == nil {
			return "", "", true
		}
		name = m[1] + m[2]
		if v := lineVersion.FindStringSubmatch(attrs); v != nil {
			ver = v[1] + v[2]
		} else if v := childVer.FindStringSubmatch(text); v != nil {
			ver = v[1]
		}
		return name, ver, true
	case scriptRef.MatchString(text):
		m := scriptRef.FindStringSubmatch(text)
		return m[1], m[2], true
	case filePackage.MatchString(text):
		m := filePackage.FindStringSubmatch(text)
		return m[1], m[2], true
	case cakeDirective.MatchString(text):
		q, err := url.ParseQuery(cakeDirective.FindStringSubmatch(text)[1])
		if err != nil {
			return "", "", true
		}
		return q.Get("package"), q.Get("version"), true
	}
	return "", "", false
}

// exactVersion is the URL form of the version a text names exactly ("13.0.3", "[13.0.3]", "'2.47.1'"), "" for a range, a floating
// version or no version: they match no version's text.
func exactVersion(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"'`)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") && !strings.Contains(s, ",") {
		s = s[1 : len(s)-1]
	}
	v, err := version.Parse(s)
	if s == "" || err != nil {
		return ""
	}
	return v.URLForm()
}

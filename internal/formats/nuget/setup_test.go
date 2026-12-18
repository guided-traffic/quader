package nuget

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": id, "schemeless": id,
	}).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

func setupData(auth bool) formats.SetupData {
	return formats.SetupData{RegistryURL: "https://quader.example.com/api/nuget/nuget-all/", Repository: "nuget-all", Endpoint: "default", RequiresAuth: auth, AsksCredential: auth}
}

// refFor is the spelling of the token reference that the language of a template allows.
var refFor = map[string]string{
	"shell": formats.SetupTokenRef, "powershell": formats.SetupTokenRefPS, "cmd": formats.SetupTokenRefWin, "xml": formats.SetupTokenRefWin,
	"text": formats.SetupTokenRefWin, // paket.dependencies, the one text template with a credential
}

// TestR_NUGET_026_TheTemplatesSpellTheCredentialInTheirOwnSyntax: a template spells the token reference of
// its own language (a nuget.config and cmd %V%, a POSIX shell ${V}, PowerShell $env:V) and no other, only
// for a repository that is not anonymously readable, and a snippet without credential parts is a working
// command or file. The v3 clients name the service index and never the v2 feed, PowerShell and Chocolatey the v2 feed
// and never the service index (R-NUGET-048).
func TestR_NUGET_026_TheTemplatesSpellTheCredentialInTheirOwnSyntax(t *testing.T) {
	tpls := New().SetupTemplates()
	if len(tpls) == 0 {
		t.Fatal("no templates")
	}
	const index, v2 = "https://quader.example.com/api/nuget/nuget-all/v3/index.json", "https://quader.example.com/api/nuget/nuget-all/v2"
	for _, tpl := range tpls {
		withAuth, without := renderSetup(t, tpl, setupData(true)), renderSetup(t, tpl, setupData(false))
		want := refFor[tpl.Lang]
		for _, ref := range formats.SetupTokenRefs() {
			if strings.Contains(withAuth, ref) != (ref == want && spellsCredential(tpl)) {
				t.Errorf("R-NUGET-026 %s (%s): the reference %s in\n%s", tpl.ID, tpl.Lang, ref, withAuth)
			}
		}
		if tpl.Section == "configure" {
			for _, ref := range formats.SetupTokenRefs() {
				if strings.Contains(without, ref) {
					t.Errorf("R-NUGET-026 %s: a repository open to anonymous readers still gets a credential:\n%s", tpl.ID, without)
				}
			}
		}
		address, other := index, "v2"
		if readsV2(tpl.Client) {
			address, other = v2, "v3"
		}
		for _, out := range []string{withAuth, without} {
			if out == "" {
				continue // a snippet this repository does not get, which the API leaves out
			}
			if strings.Contains(out, "<no value>") || strings.Contains(out, "{{") || strings.Contains(out, other) {
				t.Errorf("R-NUGET-026 %s: %q", tpl.ID, out)
			}
			// PowerShell publishes to the repository it registered, by its name.
			byName := tpl.Client == ClientPowerShell && tpl.Section == "publish"
			if tpl.Section != "install" && !byName && !strings.Contains(out, address) {
				t.Errorf("R-NUGET-026 %s: not the address %s:\n%s", tpl.ID, address, out)
			}
		}
	}
}

// spellsCredential is whether a template writes the token for a repository that asks for a credential: every configure and
// publish template but PowerShellGet's, which is written only for a repository readable without one (Q-NUGET-228).
func spellsCredential(tpl formats.SetupTemplate) bool {
	return tpl.Section != "install" && !strings.HasPrefix(tpl.ID, "powershell.powershellget.")
}

// readsV2 is whether a client reads the v2 feed (R-NUGET-048).
func readsV2(client string) bool { return client == ClientPowerShell || client == ClientChocolatey }

// TestR_NUGET_026_TheNuGetConfigIsWellFormed: the nuget.config of the three clients is the one of the
// specification: <clear />, one source with protocolVersion 3, and the credentials of that source only
// for a repository that needs them, with the environment reference in ClearTextPassword.
func TestR_NUGET_026_TheNuGetConfigIsWellFormed(t *testing.T) {
	var files int
	for _, tpl := range New().SetupTemplates() {
		if tpl.File != "nuget.config" {
			continue
		}
		files++
		for _, auth := range []bool{true, false} {
			out := renderSetup(t, tpl, setupData(auth))
			if !strings.HasPrefix(out, "<?xml") {
				t.Errorf("%s: %q", tpl.ID, out)
			}
			var names []string
			dec := xml.NewDecoder(strings.NewReader(out))
			for {
				tok, err := dec.Token()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("%s auth=%v is not well-formed XML: %v\n%s", tpl.ID, auth, err, out)
				}
				if se, ok := tok.(xml.StartElement); ok {
					names = append(names, se.Name.Local)
				}
			}
			want := []string{"configuration", "packageSources", "clear", "add"}
			if auth {
				want = append(want, "packageSourceCredentials", "quader", "add", "add")
			}
			if strings.Join(names, " ") != strings.Join(want, " ") {
				t.Errorf("%s auth=%v: elements %v, want %v", tpl.ID, auth, names, want)
			}
			if strings.Contains(out, "ClearTextPassword") != auth {
				t.Errorf("%s auth=%v: ClearTextPassword present is %v", tpl.ID, auth, !auth)
			}
			if auth && !strings.Contains(out, `<add key="ClearTextPassword" value="%QUADER_TOKEN%" />`) {
				t.Errorf("%s: the password is not the environment reference:\n%s", tpl.ID, out)
			}
			if !strings.Contains(out, `protocolVersion="3"`) {
				t.Errorf("%s: no protocolVersion", tpl.ID)
			}
		}
	}
	if files != 3 {
		t.Errorf("%d nuget.config templates, want one per client", files)
	}
}

// TestR_NUGET_026_TheCommandsAreTheOnesOfTheSpecification: the dotnet and nuget.exe commands add the
// source with the credential and the clear-text switch the platform needs, and push with the token as the
// API key.
func TestR_NUGET_026_TheCommandsAreTheOnesOfTheSpecification(t *testing.T) {
	byID := map[string]formats.SetupTemplate{}
	for _, tpl := range New().SetupTemplates() {
		byID[tpl.ID] = tpl
	}
	const url = "https://quader.example.com/api/nuget/nuget-all/v3/index.json"
	for id, want := range map[string]string{
		"dotnet.shell.configure":      "dotnet nuget add source " + url + " --name quader \\\n  --username quader --password \"${QUADER_TOKEN}\" --store-password-in-clear-text\n",
		"dotnet.powershell.configure": "dotnet nuget add source " + url + " --name quader `\n  --username quader --password \"$env:QUADER_TOKEN\" --store-password-in-clear-text\n",
		"nuget.cmd.configure":         "nuget sources add -Name quader -Source " + url + " ^\n  -Username quader -Password %QUADER_TOKEN%\n",
		"nuget.powershell.configure":  "nuget sources add -Name quader -Source " + url + " `\n  -Username quader -Password \"$env:QUADER_TOKEN\"\n",
		"dotnet.paket.configure":      "source " + url + " username: \"quader\" password: \"%QUADER_TOKEN%\"\n",
		"dotnet.shell.publish":        "dotnet nuget push bin/Release/Acme.Widgets.1.2.3.nupkg --source " + url + " --api-key \"${QUADER_TOKEN}\"\n",
		"dotnet.powershell.publish":   "dotnet nuget push bin/Release/Acme.Widgets.1.2.3.nupkg --source " + url + " --api-key \"$env:QUADER_TOKEN\"\n",
		"nuget.cmd.publish":           "nuget push Acme.Widgets.1.2.3.nupkg -Source " + url + " -ApiKey %QUADER_TOKEN%\n",
		"nuget.powershell.publish":    "nuget push Acme.Widgets.1.2.3.nupkg -Source " + url + " -ApiKey \"$env:QUADER_TOKEN\"\n",
	} {
		tpl, ok := byID[id]
		if !ok {
			t.Errorf("no template %s", id)
			continue
		}
		if got := renderSetup(t, tpl, setupData(true)); got != want {
			t.Errorf("R-NUGET-026 %s:\n%s\nwant\n%s", id, got, want)
		}
	}
	// Without a credential the command is complete on one line.
	if got := renderSetup(t, byID["dotnet.shell.configure"], setupData(false)); got != "dotnet nuget add source "+url+" --name quader\n" {
		t.Errorf("anonymous: %q", got)
	}
	if got := renderSetup(t, byID["nuget.cmd.configure"], setupData(false)); got != "nuget sources add -Name quader -Source "+url+"\n" {
		t.Errorf("anonymous nuget.exe: %q", got)
	}
	if got := renderSetup(t, byID["dotnet.paket.configure"], setupData(false)); got != "source "+url+"\n" {
		t.Errorf("anonymous Paket: %q", got)
	}
}

// TestR_NUGET_037_TheInstallFormsOfEveryKind: the install forms of nuget.org by package type, each by its client in the order
// the panel offers them, written for Acme.Widgets 1.2.3 the way the API substitutes a template (a VersionSpec after the package,
// or the version a template places itself); the XML forms parse, and a kind's forms are the only forms of that kind.
func TestR_NUGET_037_TheInstallFormsOfEveryKind(t *testing.T) {
	want := map[string][]string{
		"": {
			"dotnet.install: dotnet add package Acme.Widgets --version 1.2.3",
			"dotnet.paket.install: paket add Acme.Widgets --version 1.2.3",
			`dotnet.script.install: #r "nuget: Acme.Widgets, 1.2.3"`,
			"dotnet.file-based-app.install: #:package Acme.Widgets@1.2.3",
			"dotnet.cake-addin.install: #addin nuget:?package=Acme.Widgets&version=1.2.3",
			"dotnet.cake-tool.install: #tool nuget:?package=Acme.Widgets&version=1.2.3",
			"nuget.install: nuget install Acme.Widgets -Version 1.2.3 -Source quader -OutputDirectory packages",
			`visual-studio.packagereference.install: <PackageReference Include="Acme.Widgets" Version="1.2.3" />`,
			`visual-studio.pmc.install: NuGet\Install-Package Acme.Widgets -Version 1.2.3`,
			`visual-studio.cpm.install: <PackageVersion Include="Acme.Widgets" Version="1.2.3" /> ` +
				`<!-- In the project file: <PackageReference Include="Acme.Widgets" /> -->`,
			// Set up client's forms of the v2 clients, which name no package (Q-NUGET-249).
			"powershell.psresource.install: Install-PSResource -Name Acme.Widgets -Version 1.2.3 -Repository quader",
			"powershell.powershellget.install: Install-Module -Name Acme.Widgets -RequiredVersion 1.2.3 -Repository quader",
			"chocolatey.install: choco install Acme.Widgets --version 1.2.3 --source quader -y",
		},
		// R-NUGET-048.
		KindPowerShellModule: {
			"powershell.module-psresource.install: Install-PSResource -Name Acme.Widgets -Version 1.2.3 -Repository quader",
			"powershell.module-powershellget.install: Install-Module -Name Acme.Widgets -RequiredVersion 1.2.3 -Repository quader",
		},
		KindPowerShellScript: {
			"powershell.script-psresource.install: Install-PSResource -Name Acme.Widgets -Version 1.2.3 -Repository quader",
			"powershell.script-powershellget.install: Install-Script -Name Acme.Widgets -RequiredVersion 1.2.3 -Repository quader",
		},
		KindChocolatey: {"chocolatey.package.install: choco install Acme.Widgets --version 1.2.3 --source quader -y"},
		KindTool: {
			"dotnet.tool-global.install: dotnet tool install --global Acme.Widgets --version 1.2.3",
			"dotnet.tool-local.install: dotnet tool install --local Acme.Widgets --version 1.2.3",
			"dotnet.cake-dotnet-tool.install: #tool dotnet:?package=Acme.Widgets&version=1.2.3",
			"dotnet.nuke.install: nuke :add-package Acme.Widgets --version 1.2.3",
		},
		KindTemplate: {"dotnet.template.install: dotnet new install Acme.Widgets@1.2.3"},
		KindSDK: {
			"dotnet.sdk-file-based-app.install: #:sdk Acme.Widgets@1.2.3",
			`visual-studio.sdk.install: <Sdk Name="Acme.Widgets" Version="1.2.3" />`,
		},
	}
	got := map[string][]string{}
	for _, tpl := range New().SetupTemplates() {
		if tpl.Section != "install" {
			if tpl.VersionSpec != "" || tpl.Kind != "" {
				t.Errorf("%s: a VersionSpec or a kind on a %s template", tpl.ID, tpl.Section)
			}
			continue
		}
		spec := tpl.VersionSpec
		if spec == "" && !strings.Contains(tpl.Template, formats.SetupVersionRef) {
			spec = "@" + formats.SetupVersionRef // the API's default
		}
		// A repository readable without a credential, which gets every form (Q-NUGET-228).
		out := renderSetup(t, tpl, setupData(false))
		out = strings.ReplaceAll(out, formats.SetupPackageRef, "Acme.Widgets"+strings.ReplaceAll(spec, formats.SetupVersionRef, "1.2.3"))
		out = strings.ReplaceAll(out, formats.SetupVersionRef, "1.2.3")
		if tpl.Lang == "xml" {
			if err := xml.Unmarshal([]byte("<x>"+out+"</x>"), new(struct{})); err != nil {
				t.Errorf("%s: %q is no XML: %v", tpl.ID, out, err)
			}
		}
		got[tpl.Kind] = append(got[tpl.Kind], tpl.ID+": "+strings.Join(strings.Fields(out), " "))
	}
	for kind, forms := range want {
		if strings.Join(got[kind], "\n") != strings.Join(forms, "\n") {
			t.Errorf("R-NUGET-037 kind %q:\n%s\nwant\n%s", kind, strings.Join(got[kind], "\n"), strings.Join(forms, "\n"))
		}
	}
	if len(got) != len(want) {
		t.Errorf("kinds %v", got)
	}
}

// TestR_NUGET_026_EveryClientHasConfigureAndInstall: the clients are the ones of the specification, each
// with the sections the kit requires, and every client but Visual Studio pushes.
func TestR_NUGET_026_EveryClientHasConfigureAndInstall(t *testing.T) {
	f := New()
	sections := map[string]map[string]bool{}
	for _, tpl := range f.SetupTemplates() {
		if sections[tpl.Client] == nil {
			sections[tpl.Client] = map[string]bool{}
		}
		sections[tpl.Client][tpl.Section] = true
	}
	var ids []string
	for _, c := range f.Descriptor().Clients {
		ids = append(ids, c.ID)
		s := sections[c.ID]
		if !s["configure"] || !s["install"] || s["publish"] != (c.ID != ClientVisualStudio) {
			t.Errorf("client %s has the sections %v", c.ID, s)
		}
	}
	if strings.Join(ids, " ") != "dotnet nuget visual-studio powershell chocolatey" {
		t.Errorf("clients %v", ids)
	}
}

// TestR_NUGET_048_ThePowerShellAndChocolateyForms: every snippet of PowerShell and Chocolatey, written for a repository that asks
// for a credential and for one readable without, as the API renders a template before it substitutes the package; PowerShellGet's
// forms only for the second (Q-NUGET-228), PSResourceGet's read forms with the PSCredential of its configure snippet only for the
// first (Q-NUGET-249), every address the v2 feed.
func TestR_NUGET_048_ThePowerShellAndChocolateyForms(t *testing.T) {
	const v2 = "https://quader.example.com/api/nuget/nuget-all/v2"
	const psResource = "Install-PSResource -Name <package> -Repository quader"
	private := map[string]string{
		"powershell.psresource.configure": "Register-PSResourceRepository -Name quader -Uri " + v2 + " -Trusted\n" +
			"$cred = [pscredential]::new('quader', (ConvertTo-SecureString \"$env:QUADER_TOKEN\" -AsPlainText -Force))\n",
		"powershell.powershellget.configure":      "",
		"chocolatey.configure":                    "choco source add --name quader --source " + v2 + " `\n  --user quader --password \"$env:QUADER_TOKEN\"\n",
		"powershell.psresource.install":           psResource + " -Credential $cred\n",
		"powershell.powershellget.install":        "",
		"chocolatey.install":                      "choco install <package> --source quader -y\n",
		"powershell.module-psresource.install":    psResource + " -Credential $cred\n",
		"powershell.module-powershellget.install": "",
		"powershell.script-psresource.install":    psResource + " -Credential $cred\n",
		"powershell.script-powershellget.install": "",
		"chocolatey.package.install":              "choco install <package> --source quader -y\n",
		"powershell.psresource.publish":           "Publish-PSResource -Path ./Acme.Tools -Repository quader -ApiKey \"$env:QUADER_TOKEN\"\n",
		"powershell.powershellget.publish":        "",
		"chocolatey.publish":                      "choco push acme-tool.1.2.3.nupkg --source " + v2 + " --api-key \"$env:QUADER_TOKEN\"\n",
	}
	public := map[string]string{
		"powershell.psresource.configure": "Register-PSResourceRepository -Name quader -Uri " + v2 + " -Trusted\n",
		"powershell.powershellget.configure": "Register-PSRepository -Name quader -SourceLocation " + v2 + " -PublishLocation " + v2 + "/package `\n" +
			"  -ScriptSourceLocation " + v2 + " -ScriptPublishLocation " + v2 + "/package -InstallationPolicy Trusted\n",
		"chocolatey.configure":                    "choco source add --name quader --source " + v2 + "\n",
		"powershell.psresource.install":           psResource + "\n",
		"powershell.powershellget.install":        "Install-Module -Name <package> -Repository quader\n",
		"chocolatey.install":                      "choco install <package> --source quader -y\n",
		"powershell.module-psresource.install":    psResource + "\n",
		"powershell.module-powershellget.install": "Install-Module -Name <package> -Repository quader\n",
		"powershell.script-psresource.install":    psResource + "\n",
		"powershell.script-powershellget.install": "Install-Script -Name <package> -Repository quader\n",
		"chocolatey.package.install":              "choco install <package> --source quader -y\n",
		"powershell.psresource.publish":           "Publish-PSResource -Path ./Acme.Tools -Repository quader -ApiKey \"$env:QUADER_TOKEN\"\n",
		"powershell.powershellget.publish":        "Publish-Module -Path ./Acme.Tools -Repository quader -NuGetApiKey \"$env:QUADER_TOKEN\"\n",
		"chocolatey.publish":                      "choco push acme-tool.1.2.3.nupkg --source " + v2 + " --api-key \"$env:QUADER_TOKEN\"\n",
	}
	var seen int
	for _, tpl := range New().SetupTemplates() {
		if !readsV2(tpl.Client) {
			continue
		}
		seen++
		for auth, want := range map[bool]map[string]string{true: private, false: public} {
			w, ok := want[tpl.ID]
			if !ok {
				t.Errorf("R-NUGET-048: the template %s is not in this test", tpl.ID)
				continue
			}
			if got := renderSetup(t, tpl, setupData(auth)); got != w {
				t.Errorf("R-NUGET-048 %s with a credential %v:\n%q\nwant\n%q", tpl.ID, auth, got, w)
			}
		}
	}
	if seen != len(private) {
		t.Errorf("R-NUGET-048: %d templates of the two clients, want %d", seen, len(private))
	}
}

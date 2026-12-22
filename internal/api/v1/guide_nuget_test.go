package v1

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
)

func setupOf(t *testing.T, path string) gen.ClientSetup {
	t.Helper()
	h := setupServer(t, "https://quader.example.com", true)
	w := get(h, path)
	var out gen.ClientSetup
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
	}
	return out
}

func snippetContent(s gen.ClientSetup, id string) (string, bool) {
	for _, sn := range s.Snippets {
		if sn.Id == id {
			return sn.Content, true
		}
	}
	return "", false
}

// TestR_NUGET_026_TheSetupSnippetsOfEveryClient: the API renders the NuGet templates for a repository with the
// token reference in the syntax of each snippet's language, quotes the address and the package, and attaches the
// version the way each client takes it.
func TestR_NUGET_026_TheSetupSnippetsOfEveryClient(t *testing.T) {
	const feed = "https://quader.example.com/api/nuget/it/nuget-local/v3/index.json"
	dotnet := setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?client=dotnet&credentials=env&package=Acme.Widgets&version=1.2.3-rc.1")
	for id, want := range map[string]string{
		"dotnet.configure.shell":      "dotnet nuget add source " + feed + " --name quader \\\n  --username quader --password \"${MY_TOKEN}\" --store-password-in-clear-text\n",
		"dotnet.configure.powershell": "dotnet nuget add source " + feed + " --name quader `\n  --username quader --password \"$env:MY_TOKEN\" --store-password-in-clear-text\n",
		"dotnet.install":              "dotnet add package Acme.Widgets --version 1.2.3-rc.1\n",
		"dotnet.publish.shell":        "dotnet nuget push bin/Release/Acme.Widgets.1.2.3.nupkg --source " + feed + " --api-key \"${MY_TOKEN}\"\n",
		"dotnet.publish.powershell":   "dotnet nuget push bin/Release/Acme.Widgets.1.2.3.nupkg --source " + feed + " --api-key \"$env:MY_TOKEN\"\n",
	} {
		if got, ok := snippetContent(dotnet, id); !ok || got != want {
			t.Errorf("%s:\n%q\nwant\n%q", id, got, want)
		}
	}
	cfg, _ := snippetContent(dotnet, "dotnet.configure.nugetconfig")
	for _, want := range []string{`<clear />`, `value="` + feed + `"`, `<add key="ClearTextPassword" value="%MY_TOKEN%" />`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("nuget.config lacks %s:\n%s", want, cfg)
		}
	}
	for _, sn := range dotnet.Snippets {
		if sn.Id == "dotnet.configure.nugetconfig" && (sn.FileName == nil || *sn.FileName != "nuget.config" || sn.Language != "xml") {
			t.Errorf("%+v", sn)
		}
	}

	nuget := setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?client=nuget&credentials=env&package=Acme.Widgets&version=1.2.3")
	for id, want := range map[string]string{
		"nuget.configure.cmd":        "nuget sources add -Name quader -Source " + feed + " ^\n  -Username quader -Password %MY_TOKEN%\n",
		"nuget.install":              "nuget install Acme.Widgets -Version 1.2.3 -Source quader -OutputDirectory packages\n",
		"nuget.publish.cmd":          "nuget push Acme.Widgets.1.2.3.nupkg -Source " + feed + " -ApiKey %MY_TOKEN%\n",
		"nuget.publish.powershell":   "nuget push Acme.Widgets.1.2.3.nupkg -Source " + feed + " -ApiKey \"$env:MY_TOKEN\"\n",
		"nuget.configure.powershell": "nuget sources add -Name quader -Source " + feed + " `\n  -Username quader -Password \"$env:MY_TOKEN\"\n",
	} {
		if got, ok := snippetContent(nuget, id); !ok || got != want {
			t.Errorf("%s:\n%q\nwant\n%q", id, got, want)
		}
	}

	vs := setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?client=visual-studio&credentials=env&package=Acme.Widgets&version=1.2.3")
	if got, _ := snippetContent(vs, "visual-studio.install.packagereference"); got != "<PackageReference Include=\"Acme.Widgets\" Version=\"1.2.3\" />\n" {
		t.Errorf("PackageReference: %q", got)
	}
	if _, ok := snippetContent(vs, "visual-studio.publish"); ok || slices.ContainsFunc(vs.Snippets, func(s gen.ClientSnippet) bool { return s.Tab == "publish" }) {
		t.Error("Visual Studio has a publish snippet")
	}
	// A package that is no NuGet ID is refused, so no value reaches an XML attribute or a shell unchecked.
	if w := get(setupServer(t, "https://quader.example.com", true), "/api/v1/projects/it/repositories/nuget-local/client-setup?client=visual-studio&package="+url.QueryEscape(`A"B`)); w.Code != 422 {
		t.Errorf("a package that is no ID: %d", w.Code)
	}
}

// TestR_NUGET_037_TheFormsOfAKind: a client answers every install form of the kind asked for, in its order, the version placed where
// each form takes it; a client without a form of the kind answers none; a kind no form of the format names is a library.
func TestR_NUGET_037_TheFormsOfAKind(t *testing.T) {
	installs := func(query string) []string {
		var out []string
		for _, sn := range setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?credentials=none&package=Acme.Tool&version=2.0.0&"+query).Snippets {
			if sn.Tab == "install" {
				out = append(out, sn.Id+" "+strings.TrimSpace(sn.Content))
			}
		}
		return out
	}
	for query, want := range map[string][]string{
		"client=dotnet&kind=dotnet-tool": {
			"dotnet.install.tool-global dotnet tool install --global Acme.Tool --version 2.0.0",
			"dotnet.install.tool-local dotnet tool install --local Acme.Tool --version 2.0.0",
			"dotnet.install.cake-dotnet-tool #tool dotnet:?package=Acme.Tool&version=2.0.0",
			"dotnet.install.nuke nuke :add-package Acme.Tool --version 2.0.0",
		},
		"client=visual-studio&kind=dotnet-tool": nil,
		"client=dotnet&kind=template":           {"dotnet.install.template dotnet new install Acme.Tool@2.0.0"},
		"client=dotnet&kind=image":              installs("client=dotnet"),
		// R-NUGET-048: a module's, a script's and a Chocolatey package's forms are their client's alone. The repository asks for a
		// credential, so the command without one still names PSResourceGet's `$cred` and PowerShellGet has no form (ADR-749).
		"client=powershell&kind=powershell-module": {
			"powershell.install.module-psresource Install-PSResource -Name Acme.Tool -Version 2.0.0 -Repository quader -Credential $cred",
		},
		"client=powershell&kind=powershell-script": {
			"powershell.install.script-psresource Install-PSResource -Name Acme.Tool -Version 2.0.0 -Repository quader -Credential $cred",
		},
		"client=chocolatey&kind=chocolatey":    {"chocolatey.install.package choco install Acme.Tool --version 2.0.0 --source quader -y"},
		"client=dotnet&kind=powershell-module": nil,
		"client=chocolatey&kind=dotnet-tool":   nil,
	} {
		if got := installs(query); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n%s\nwant\n%s", query, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	got := installs("client=dotnet")
	if len(got) != 6 || got[2] != `dotnet.install.script #r "nuget: Acme.Tool, 2.0.0"` {
		t.Errorf("the forms of a library: %q", got)
	}
	// A repository readable without a credential: PSResourceGet's form names no credential, and PowerShellGet's stands beside it.
	public := setupServerWith(t, "https://quader.example.com", true, authed, func(ps *PackageServices) {
		ps.Decider = packagesDecider{deploy: true, public: []string{"it/nuget-local"}}
	})
	var open gen.ClientSetup
	w := get(public, "/api/v1/projects/it/repositories/nuget-local/client-setup?credentials=none&package=Acme.Tool&version=2.0.0&client=powershell&kind=powershell-script")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &open) != nil {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var forms []string
	for _, sn := range open.Snippets {
		if sn.Tab == "install" {
			forms = append(forms, strings.TrimSpace(sn.Content))
		}
	}
	if want := []string{
		"Install-PSResource -Name Acme.Tool -Version 2.0.0 -Repository quader",
		"Install-Script -Name Acme.Tool -RequiredVersion 2.0.0 -Repository quader",
	}; !slices.Equal(forms, want) {
		t.Errorf("the forms of a public repository: %q", forms)
	}
}

// TestR_NUGET_026_TheSetupWithoutACredential: with credentials=none the snippets are complete commands and files
// without any credential part, and a placeholder request gets the browser's placeholder in every spelling.
func TestR_NUGET_026_TheSetupWithoutACredential(t *testing.T) {
	none := setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?client=dotnet&credentials=none")
	if got, _ := snippetContent(none, "dotnet.configure.shell"); got != "dotnet nuget add source https://quader.example.com/api/nuget/it/nuget-local/v3/index.json --name quader\n" {
		t.Errorf("%q", got)
	}
	if cfg, _ := snippetContent(none, "dotnet.configure.nugetconfig"); strings.Contains(cfg, "Password") || strings.Contains(cfg, "packageSourceCredentials") {
		t.Errorf("%s", cfg)
	}
	ph := setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?client=nuget&credentials=placeholder")
	for _, id := range []string{"nuget.configure.cmd", "nuget.configure.powershell", "nuget.publish.cmd"} {
		if got, _ := snippetContent(ph, id); !strings.Contains(got, "{{token}}") || strings.Contains(got, "QUADER_TOKEN") {
			t.Errorf("%s: %q", id, got)
		}
	}
}

// TestR_UI_049_TheNuGetGuideShowsTheSnippetsOfTheClientSetup: for every client, the snippets of the guide of a NuGet
// repository are the client setup's answer for the same repository with credentials=env, byte for byte,
// and the guide answers for the five clients and no other.
func TestR_UI_049_TheNuGetGuideShowsTheSnippetsOfTheClientSetup(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	for _, client := range []string{"dotnet", "nuget", "visual-studio", "powershell", "chocolatey"} {
		g := guideOf(t, get(h, "/api/v1/projects/it/repositories/nuget-local/guide?client="+client))
		setup := setupOf(t, "/api/v1/projects/it/repositories/nuget-local/client-setup?credentials=env&client="+client)
		for _, tab := range []string{"configure", "install", "publish"} {
			var want []gen.ClientSnippet
			for _, sn := range setup.Snippets {
				if string(sn.Tab) == tab {
					want = append(want, sn)
				}
			}
			var got []gen.ClientSnippet
			for _, sn := range g.Snippets {
				if string(sn.Tab) == tab {
					got = append(got, sn)
				}
			}
			if !slices.EqualFunc(got, want, snippetsEqual) {
				t.Errorf("%s %s: guide %+v, setup %+v", client, tab, got, want)
			}
			if tab != "publish" && len(want) == 0 {
				t.Errorf("%s has no %s snippet", client, tab)
			}
		}
		if g.RegistryUrl != setup.RegistryUrl || g.Format != "nuget" || g.Credentials != gen.GuideCredentialsEnv || g.Client != client {
			t.Errorf("%s: %+v", client, g)
		}
		if got := sectionIDs(g); got[0] != "nuget.local.what" || got[len(got)-1] != "nuget.troubleshooting" {
			t.Errorf("%s: sections %v", client, got)
		}
		conf := sectionOf(t, g, "nuget.configure")
		// The v3 clients' one source is <clear /> in a nuget.config, the v2 clients' their client's own (formats/nuget.md R-NUGET-048).
		oneSource := map[string]string{"powershell": "PSGallery", "chocolatey": "choco source disable"}[client]
		if oneSource == "" {
			oneSource = "&lt;clear /&gt;"
		}
		if !strings.Contains(conf.Html, oneSource) || strings.Contains(conf.Html, "QUADER_TOKEN") || strings.Contains(conf.Html, "{{") {
			t.Errorf("%s: %s", client, conf.Html)
		}
	}
	if w := get(h, "/api/v1/projects/it/repositories/nuget-local/guide?client=npm"); w.Code != 422 {
		t.Errorf("a client of another format: %d", w.Code)
	}
}

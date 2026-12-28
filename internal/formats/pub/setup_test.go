package pub

import (
	"bytes"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{"shell": id}).Funcs(formats.SetupFuncs()).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

// TestR_PUB_025_TheSnippetsOfEveryClassAndAPublicRepository renders the templates each class shows for both clients on a host with a port,
// against R-PUB-025's forms: the default host and its PowerShell form for a remote and a virtual, hosted: of one dependency, the token
// named by its variable (asked for without one), publish_to, and no token line for a public repository's reads but one before its
// publish. No snippet holds a token or its reference. Strings, under a millisecond.
func TestR_PUB_025_TheSnippetsOfEveryClassAndAPublicRepository(t *testing.T) {
	const url = "https://q-1.example.com:8443/api/pub/acme/pub-all/"
	const hosted = "dependencies:\n  acme_core:\n    hosted: " + url + "\n    version: ^1.2.0\n"
	type forms = map[string]string // the template ID without its client: the text, "" for none
	want := func(client string, class formats.Class, public bool, variable string) forms {
		token := client + " pub token add " + url + "\n"
		if variable != "" {
			token = client + " pub token add " + url + " --env-var " + variable + "\n"
		}
		f := forms{"token.configure": token}
		if class == formats.Local {
			f["hosted-local.configure"] = hosted
			f["local.install"] = client + ` pub add "<package>:{hosted: ` + url + ", version: <version>}\"\n"
		} else {
			f["env.configure"], f["env-powershell.configure"] = "export PUB_HOSTED_URL="+url+"\n", "$env:PUB_HOSTED_URL = \""+url+"\"\n"
			f["hosted.configure"], f["install"] = hosted, client+" pub add <package>\n"
		}
		if class != formats.Remote {
			f["pubspec.publish"], f["publish"] = "publish_to: "+url+"\n", client+" pub publish\n"
		}
		if public {
			f["token.configure"] = ""
			if class != formats.Remote {
				f["publish"] = token + client + " pub publish\n"
			}
		}
		return f
	}
	f := New()
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, public := range []bool{false, true} {
			for _, variable := range []string{"QUADER_TOKEN", ""} {
				d := formats.SetupData{RegistryURL: url, Repository: "acme/pub-all", Project: "acme", Key: "pub-all", RequiresAuth: !public, TokenVariable: variable}
				left := map[string]forms{ClientDart: want(ClientDart, class, public, variable), ClientFlutter: want(ClientFlutter, class, public, variable)}
				for _, tpl := range formats.SetupTemplatesOf(f, class) {
					name := strings.TrimPrefix(tpl.ID, tpl.Client+".")
					w, ok := left[tpl.Client][name]
					got := renderSetup(t, tpl, d)
					if !ok || got != w {
						t.Errorf("%s, public %v, variable %q: %s =\n%s\nwant (%v)\n%s", class, public, variable, tpl.ID, got, ok, w)
					}
					delete(left[tpl.Client], name)
				}
				for client, rest := range left {
					for name := range rest {
						t.Errorf("%s: %s.%s is not shown", class, client, name)
					}
				}
			}
		}
	}
}

// TestR_PUB_025_TheGuideGivesACIJobItsLines renders the guide's authentication: the CI lines name the variable of the CI's secret and
// store its name alone, the default host stands in them for a virtual repository and not for a local one, and a public repository says
// that reads need no token. Strings, a millisecond.
func TestR_PUB_025_TheGuideGivesACIJobItsLines(t *testing.T) {
	render := func(class formats.Class, client string, anonymous bool) string {
		for _, s := range New().Guide() {
			if s.ID != "pub.authenticate" {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{
				SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/pub/acme/pub-all/", Key: "pub-all", RequiresAuth: !anonymous, Anonymous: anonymous},
				Class:     class, Client: client, TokenEnvVar: "QUADER_TOKEN",
			})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		t.Fatal("no section pub.authenticate")
		return ""
	}
	const host = "PUB_HOSTED_URL: https://quader.example.com/api/pub/acme/pub-all/"
	out := render(formats.Virtual, ClientFlutter, false)
	for _, w := range []string{
		"  - flutter pub token add https://quader.example.com/api/pub/acme/pub-all/ --env-var QUADER_TOKEN\n", host,
		"  QUADER_TOKEN: ${{ secrets.QUADER_TOKEN }}\n", "pub-tokens.json",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("a virtual's guide for flutter lacks %q:\n%s", w, out)
		}
	}
	if out := render(formats.Local, ClientDart, false); strings.Contains(out, "PUB_HOSTED_URL") || !strings.Contains(out, "env:\n  QUADER_TOKEN:") {
		t.Errorf("a local's CI lines name the default host:\n%s", out)
	}
	if out := render(formats.Remote, ClientDart, true); strings.Contains(out, "token add") || !strings.Contains(out, "without a token") {
		t.Errorf("a public repository's guide asks for a token:\n%s", out)
	}
}

// TestR_PUB_025_TheGuideNamesTheRepositoryOfTheFlutterSDK: the configure section of flutter says that the SDK's own downloads come through
// a generic remote with the preset Flutter SDK, whose setup has the line; dart's says nothing of it. Strings, under a millisecond.
func TestR_PUB_025_TheGuideNamesTheRepositoryOfTheFlutterSDK(t *testing.T) {
	for _, client := range []string{ClientDart, ClientFlutter} {
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			out := ""
			for _, s := range New().Guide() {
				if s.Topic != formats.GuideConfigure || !s.AppliesTo(class, client) {
					continue
				}
				text, err := formats.ExecuteGuide(s, formats.GuideData{
					SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/pub/acme/pub-all/", Key: "pub-all"}, Class: class, Client: client,
				})
				if err != nil {
					t.Fatal(err)
				}
				out += text
			}
			says := strings.Contains(out, "`FLUTTER_STORAGE_BASE_URL`") && strings.Contains(out, "a generic remote repository with the upstream **Flutter SDK**")
			if says != (client == ClientFlutter) || strings.Contains(out, "does not serve") {
				t.Errorf("%s, %s:\n%s", client, class, out)
			}
		}
	}
}

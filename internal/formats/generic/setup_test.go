package generic

import (
	"bytes"
	"strings"
	"testing"
	texttemplate "text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_GENERIC_031_TheFlutterLine (Q-GENERIC-11750): the setup of a remote whose upstream is the preset flutter-sdk has
// FLUTTER_STORAGE_BASE_URL in the shell of each client, with the repository's address without its last slash and no token; not where the
// repository asks for one, not for another upstream or class. The guide of that remote names the variable in either case and says which
// level is missing. Strings, under a millisecond.
func TestR_GENERIC_031_TheFlutterLine(t *testing.T) {
	const url = "https://q-1.example.com:8443/files/platform/flutter/"
	const posix, ps = "export FLUTTER_STORAGE_BASE_URL=https://q-1.example.com:8443/files/platform/flutter\n",
		"$env:FLUTTER_STORAGE_BASE_URL = \"https://q-1.example.com:8443/files/platform/flutter\"\n"
	lines := func(facts map[string]string, asks bool) map[string]string {
		out := map[string]string{}
		for _, tp := range (Format{}).SetupTemplates() {
			if !strings.Contains(tp.Template, "FLUTTER_STORAGE_BASE_URL") {
				continue
			}
			tm, err := texttemplate.New(tp.ID).Option("missingkey=error").Funcs(texttemplate.FuncMap{"shell": func(v string) string { return v }}).
				Funcs(formats.SetupFuncs()).Parse(tp.Template)
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			if err := tm.Execute(&b, formats.SetupData{RegistryURL: url, AsksCredential: asks, Facts: facts}); err != nil {
				t.Fatal(err)
			}
			if tp.Section != "configure" {
				t.Errorf("%s stands in the section %s", tp.ID, tp.Section)
			}
			if b.Len() > 0 {
				out[tp.Client] = b.String()
			}
		}
		return out
	}
	sf := formats.CapabilitiesOf(New()).SetupFacter
	if sf == nil {
		t.Fatal("the format reads nothing of a repository for its setup")
	}
	for _, c := range []struct {
		name  string
		repo  formats.SetupRepo
		asks  bool
		lines bool
	}{
		{"the preset, open to anonymous readers", formats.SetupRepo{Class: formats.Remote, URL: FlutterStorageURL}, false, true},
		{"the preset, which asks for a token", formats.SetupRepo{Class: formats.Remote, URL: FlutterStorageURL}, true, false},
		{"another upstream", formats.SetupRepo{Class: formats.Remote, URL: "https://github.com/"}, false, false},
		{"a local repository", formats.SetupRepo{Class: formats.Local}, false, false},
		{"a virtual repository", formats.SetupRepo{Class: formats.Virtual}, false, false},
	} {
		facts := sf.SetupFacts(c.repo)
		got := lines(facts.Facts, c.asks)
		if c.lines && (len(got) != 3 || got[ClientCurl] != posix || got[ClientWget] != posix || got[ClientPowerShell] != ps) || !c.lines && len(got) != 0 {
			t.Errorf("%s: %q", c.name, got)
		}
		d := classData(c.repo.Class, "platform/flutter", false, false, "")
		d.RegistryURL, d.AsksCredential, d.Facts = url, c.asks, facts.Facts
		text := renderGuide(t, d)["generic."+string(c.repo.Class)+".what"]
		preset := c.repo.URL == FlutterStorageURL
		if strings.Contains(text, "`FLUTTER_STORAGE_BASE_URL`") != preset || strings.Contains(text, "sends no token") != (preset && c.asks) {
			t.Errorf("%s: the guide says\n%s", c.name, text)
		}
		if facts.Roots != nil || facts.Root != "" {
			t.Errorf("%s: the setup names a folder: %+v", c.name, facts)
		}
	}
}

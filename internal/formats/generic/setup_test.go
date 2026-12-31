package generic

import (
	"bytes"
	"strings"
	"testing"
	texttemplate "text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_GENERIC_031_TheFlutterLine (Q-GENERIC-11750, Q-GENERIC-41860): the setup of a remote whose upstream is the preset flutter-sdk, or
// whose delivery rules allow the SDK's folder, and of a virtual repository with such a member has FLUTTER_STORAGE_BASE_URL in the shell of
// each client, with the repository's address without its last slash and no token; not where the repository asks for one, not for another
// remote or class. The guide of such a repository names the variable in either case and says which level is missing. Strings, under a
// millisecond.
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
	preset := formats.SetupRepo{Class: formats.Remote, URL: FlutterStorageURL}
	mirror := formats.SetupRepo{Class: formats.Remote, URL: "https://files.example.com/sdk/", Allowed: []string{"fonts/**", "flutter_infra_release/flutter/**"}}
	other := formats.SetupRepo{Class: formats.Remote, URL: "https://github.com/", Allowed: []string{"flutter_infra_release_notes/**", "my/flutter_infra_release/**"}}
	virtual := func(members ...formats.SetupRepo) formats.SetupRepo {
		return formats.SetupRepo{Class: formats.Virtual, Members: members}
	}
	for _, c := range []struct {
		name   string
		repo   formats.SetupRepo
		asks   bool
		serves bool
	}{
		{"the preset, open to anonymous readers", preset, false, true},
		{"the preset, which asks for a token", preset, true, true},
		{"another upstream whose rules allow the SDK's folder", mirror, false, true},
		{"another upstream", other, false, false},
		{"a local repository", formats.SetupRepo{Class: formats.Local}, false, false},
		{"a virtual repository with a member at the preset", virtual(formats.SetupRepo{Class: formats.Local}, other, preset), false, true},
		{"a virtual repository with a member whose rules allow the SDK's folder", virtual(mirror), false, true},
		{"such a virtual repository, which asks for a token", virtual(mirror), true, true},
		{"a virtual repository without such a member", virtual(formats.SetupRepo{Class: formats.Local}, other), false, false},
	} {
		facts := sf.SetupFacts(c.repo)
		got := lines(facts.Facts, c.asks)
		if lines := c.serves && !c.asks; lines && (len(got) != 3 || got[ClientCurl] != posix || got[ClientWget] != posix || got[ClientPowerShell] != ps) || !lines && len(got) != 0 {
			t.Errorf("%s: %q", c.name, got)
		}
		d := classData(c.repo.Class, "platform/flutter", false, false, "")
		d.RegistryURL, d.AsksCredential, d.Facts = url, c.asks, facts.Facts
		text := renderGuide(t, d)["generic."+string(c.repo.Class)+".what"]
		if strings.Contains(text, "`FLUTTER_STORAGE_BASE_URL`") != c.serves || strings.Contains(text, "sends no token") != (c.serves && c.asks) {
			t.Errorf("%s: the guide says\n%s", c.name, text)
		}
		if facts.Roots != nil || facts.Root != "" {
			t.Errorf("%s: the setup names a folder: %+v", c.name, facts)
		}
	}
}

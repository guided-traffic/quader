package cargo

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": id, "schemeless": id, "hostname": id,
	}).Funcs(formats.SetupFuncs()).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

// TestR_CARGO_022_TheSnippetsOfEveryClassAndAPublicRepository renders the templates each class shows for the key cargo.all, of a private
// repository and of a public one (`auth-required` false, RequiresAuth false), against R-CARGO-022's forms: the registry named
// cargo-all, crates-io replaced by a remote and a virtual one, the token on standard input only, `publish = [...]` and the publish's
// login for a public repository alone. Strings, under a millisecond.
func TestR_CARGO_022_TheSnippetsOfEveryClassAndAPublicRepository(t *testing.T) {
	const url = "https://quader.example.com/api/cargo/web/cargo.all/"
	registry := "[registries.cargo-all]\nindex = \"sparse+" + url + "\"\ncredential-provider = \"cargo:token\"\n"
	replace := registry + "\n[source.crates-io]\nreplace-with = \"cargo-all\"\n"
	login := "printf '%s\\n' \"" + formats.SetupTokenRef + "\" | cargo login --registry cargo-all\n"
	add := "cargo add <package> --registry cargo-all\n"
	toml := "[package]\npublish = [\"cargo-all\"]\n"
	publish := "cargo publish --registry cargo-all\n"
	type forms = map[string]string // template ID: the text, "" for none
	cases := []struct {
		class  formats.Class
		public bool
		want   forms
	}{
		{formats.Local, false, forms{"cargo.config.configure": registry, "cargo.login.configure": login, "cargo.install": add, "cargo.cargotoml.publish": toml, "cargo.publish": publish}},
		{formats.Local, true, forms{"cargo.config.configure": registry, "cargo.login.configure": "", "cargo.install": add, "cargo.cargotoml.publish": toml, "cargo.publish": login + publish}},
		{formats.Remote, false, forms{"cargo.config-replace.configure": replace, "cargo.login.configure": login, "cargo.remote.install": "cargo add <package>\n"}},
		{formats.Remote, true, forms{"cargo.config-replace.configure": replace, "cargo.login.configure": "", "cargo.remote.install": "cargo add <package>\n"}},
		{formats.Virtual, false, forms{"cargo.config-replace.configure": replace, "cargo.login.configure": login, "cargo.install": add, "cargo.cargotoml.publish": toml, "cargo.publish": publish}},
		{formats.Virtual, true, forms{"cargo.config-replace.configure": replace, "cargo.login.configure": "", "cargo.install": add, "cargo.cargotoml.publish": toml, "cargo.publish": login + publish}},
	}
	f := New()
	for _, c := range cases {
		d := formats.SetupData{RegistryURL: url, Repository: "web/cargo.all", Project: "web", Key: "cargo.all", RequiresAuth: !c.public}
		var ids []string
		for _, tpl := range formats.SetupTemplatesOf(f, c.class) {
			ids = append(ids, tpl.ID)
			want, ok := c.want[tpl.ID]
			if !ok {
				t.Errorf("%s, public %v: %s is shown, want only %v", c.class, c.public, tpl.ID, c.want)
				continue
			}
			got := renderSetup(t, tpl, d)
			if got != want {
				t.Errorf("%s, public %v: %s =\n%s\nwant\n%s", c.class, c.public, tpl.ID, got, want)
			}
			// The token is a reference on standard input, never in a URL, an argument or a file a snippet writes.
			for _, line := range strings.Split(got, "\n") {
				if strings.Contains(line, formats.SetupTokenRef) && !strings.HasPrefix(line, "printf '%s\\n' \""+formats.SetupTokenRef+"\" | cargo login ") {
					t.Errorf("%s: the token stands outside the login's standard input: %q", tpl.ID, line)
				}
			}
			if tpl.File != "" && strings.Contains(got, formats.SetupTokenRef) {
				t.Errorf("%s writes the token into %s", tpl.ID, tpl.File)
			}
		}
		for id := range c.want {
			if !slices.Contains(ids, id) {
				t.Errorf("%s: %s is not shown", c.class, id)
			}
		}
	}
	// A reader who asked for snippets without a credential: the publish of a public repository logs in to nothing either.
	anon := formats.SetupData{RegistryURL: url, Key: "cargo.all", Anonymous: true}
	for _, tpl := range f.SetupTemplates() {
		if tpl.ID == "cargo.publish" {
			if got := renderSetup(t, tpl, anon); got != publish {
				t.Errorf("cargo.publish without a credential = %q, want %q", got, publish)
			}
		}
	}
}

// TestR_CARGO_022_TheGuideNamesTheRegistryAndItsVariable renders the guide's authentication of a virtual repository of the key cargo.all:
// the CI lines name the registry, its replacement and the variable, and the token stands only as the CI's secret. Strings, a millisecond.
func TestR_CARGO_022_TheGuideNamesTheRegistryAndItsVariable(t *testing.T) {
	var sec formats.GuideSection
	for _, s := range New().Guide() {
		if s.ID == "cargo.authenticate" {
			sec = s
		}
	}
	out, err := formats.ExecuteGuide(sec, formats.GuideData{
		SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/cargo/web/cargo.all/", Key: "cargo.all", RequiresAuth: true},
		Class:     formats.Virtual, Client: ClientCargo, TokenEnvVar: "QUADER_TOKEN",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"    [registries.cargo-all]\n    index = \"sparse+https://quader.example.com/api/cargo/web/cargo.all/\"\n    credential-provider = \"cargo:token\"\n" +
			"    [source.crates-io]\n    replace-with = \"cargo-all\"\n    EOF\n",
		`export CARGO_REGISTRIES_CARGO_ALL_TOKEN="$QUADER_TOKEN"`,
		"CARGO_REGISTRIES_CARGO_ALL_TOKEN: ${{ secrets.QUADER_TOKEN }}",
		"`cargo:libsecret`", "`cargo:macos-keychain`", "`cargo:wincred`",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the guide lacks %q:\n%s", want, out)
		}
	}
}

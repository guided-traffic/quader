package composer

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

// TestR_COMPOSER_024_TheSnippetsOfEveryClassAndAPublicRepository renders the templates each class shows for the key composer.all, of a
// private repository and of a public one, against R-COMPOSER-024's forms: the repository named composer-all, Packagist disabled by a
// virtual and a remote of Packagist and kept by a remote of Drupal (Q-COMPOSER-51), `composer require`, and the upload by curl. The
// token stands only in curl's configuration on standard input: never in a URL, an argument or a file a snippet writes. Strings, under a
// millisecond.
func TestR_COMPOSER_024_TheSnippetsOfEveryClassAndAPublicRepository(t *testing.T) {
	const url = "https://quader.example.com/api/composer/web/composer.all/"
	add := "composer repo add composer-all composer " + url + "\n"
	disable := "composer repo disable packagist.org\n"
	publish := "composer archive --format=zip --file=acme-billing-1.3.0\n" +
		"curl --fail-with-body --config - -T acme-billing-1.3.0.zip " + url + "acme/billing/1.3.0.zip <<EOF\n" +
		"user = \"quader:" + formats.SetupTokenRef + "\"\nEOF\n"
	require := "composer require <package>\n"
	drupal := map[string]string{keepsPackagist: "yes"}
	type forms = map[string]string // template ID: the text
	cases := []struct {
		name  string
		class formats.Class
		facts map[string]string
		want  forms
	}{
		{"local", formats.Local, nil, forms{"composer.repo.configure": add, "composer.install": require, "composer.curl.publish": publish}},
		{"remote of Packagist", formats.Remote, nil, forms{"composer.repo-remote.configure": add + disable, "composer.remote.install": require}},
		{"remote of Drupal", formats.Remote, drupal, forms{"composer.repo-remote.configure": add, "composer.remote.install": require}},
		{"virtual", formats.Virtual, nil, forms{"composer.repo-virtual.configure": add + disable, "composer.install": require, "composer.curl.publish": publish}},
	}
	f := New()
	for _, c := range cases {
		// A public repository's snippets are the same: no snippet holds a credential the configure lines would drop.
		for _, public := range []bool{false, true} {
			d := formats.SetupData{RegistryURL: url, Repository: "web/composer.all", Project: "web", Key: "composer.all", RequiresAuth: !public, Facts: c.facts}
			var ids []string
			for _, tpl := range formats.SetupTemplatesOf(f, c.class) {
				ids = append(ids, tpl.ID)
				want, ok := c.want[tpl.ID]
				if !ok {
					t.Errorf("%s, public %v: %s is shown, want only %v", c.name, public, tpl.ID, c.want)
					continue
				}
				got := renderSetup(t, tpl, d)
				if got != want {
					t.Errorf("%s, public %v: %s =\n%s\nwant\n%s", c.name, public, tpl.ID, got, want)
				}
				for _, line := range strings.Split(got, "\n") {
					if strings.Contains(line, formats.SetupTokenRef) && line != `user = "quader:`+formats.SetupTokenRef+`"` {
						t.Errorf("%s: the token stands outside curl's configuration on standard input: %q", tpl.ID, line)
					}
				}
				if tpl.File != "" {
					t.Errorf("%s writes the file %s; no snippet of the format writes one", tpl.ID, tpl.File)
				}
			}
			for id := range c.want {
				if !slices.Contains(ids, id) {
					t.Errorf("%s: %s is not shown", c.name, id)
				}
			}
		}
	}
}

// TestR_COMPOSER_024_ARemoteOfAnotherUpstreamKeepsPackagist reads the setup's facts (Q-COMPOSER-51): a remote of Packagist, by the preset's
// address or packagist.org's, disables Packagist; a remote of Drupal or any other upstream keeps it; a local and a virtual repository have
// no fact, and no folder is offered. Strings, under a millisecond.
func TestR_COMPOSER_024_ARemoteOfAnotherUpstreamKeepsPackagist(t *testing.T) {
	f := New()
	for _, c := range []struct {
		class formats.Class
		url   string
		keeps bool
	}{
		{formats.Remote, "https://repo.packagist.org/", false},
		{formats.Remote, "https://Packagist.org", false},
		{formats.Remote, "https://packages.drupal.org/8/", true},
		{formats.Remote, "https://composer.example.com/", true},
		{formats.Local, "", false},
		{formats.Virtual, "", false},
	} {
		got := f.SetupFacts(formats.SetupRepo{Class: c.class, URL: c.url})
		if (got.Facts[keepsPackagist] == "yes") != c.keeps || got.Roots != nil || got.Root != "" {
			t.Errorf("%s %q: facts %+v, want keepsPackagist %v and no folder", c.class, c.url, got, c.keeps)
		}
	}
	if !f.SetupRoot("") || !f.SetupRoot("/") || f.SetupRoot("p2") {
		t.Error("a request may name no folder of a Composer repository")
	}
}

// TestR_COMPOSER_024_TheGuideNamesTheRepositoryAndTheCISecret renders the guide's authentication and upload of a virtual repository of the
// key composer.all: the CI lines put the token into COMPOSER_AUTH under the repository's host, and into curl's configuration, only from
// the CI's secret; the configure section names the repository composer-all and disables Packagist. Strings, a millisecond.
func TestR_COMPOSER_024_TheGuideNamesTheRepositoryAndTheCISecret(t *testing.T) {
	d := formats.GuideData{
		SetupData: formats.SetupData{RegistryURL: "https://quader.example.com:8443/api/composer/web/composer.all/", Key: "composer.all", RequiresAuth: true},
		Class:     formats.Virtual, Client: ClientComposer, TokenEnvVar: "QUADER_TOKEN",
	}
	wants := map[string][]string{
		"composer.authenticate": {
			`export COMPOSER_AUTH='{"bearer": {"quader.example.com:8443": "'"$QUADER_TOKEN"'"}}'`,
			`COMPOSER_AUTH: '{"bearer": {"quader.example.com:8443": "${{ secrets.QUADER_TOKEN }}"}}'`,
		},
		"composer.publish": {
			`-T package.zip "https://quader.example.com:8443/api/composer/web/composer.all/acme/billing/$CI_COMMIT_TAG.zip" <<EOF`,
			`user = "quader:$QUADER_TOKEN"`,
			"QUADER_TOKEN: ${{ secrets.QUADER_TOKEN }}",
		},
		"composer.configure": {"`composer-all`", "`composer repo disable packagist.org`"},
	}
	for _, s := range New().Guide() {
		want, ok := wants[s.ID]
		if !ok {
			continue
		}
		delete(wants, s.ID)
		out, err := formats.ExecuteGuide(s, d)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s lacks %q:\n%s", s.ID, w, out)
			}
		}
	}
	if len(wants) > 0 {
		t.Errorf("the guide has no sections %v", wants)
	}
}

package rubygems

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API and its trimslash.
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

// TestR_GEMS_023_TheSnippetsOfEveryClassAndAPublicRepository renders the templates each class shows for the repository acme/gems-all on
// a host with "-" and a port, of a private repository and of a public one (RequiresAuth false), against R-GEMS-023's forms: the Gemfile's
// source, Bundler's mirror of rubygems.org, the credential keyed by the host without its port, gem's URL form, the push with
// allowed_push_host and an address without its trailing slash, and no credential for a public repository's reads. Strings, under a
// millisecond.
func TestR_GEMS_023_TheSnippetsOfEveryClassAndAPublicRepository(t *testing.T) {
	const url = "https://q-1.example.com:8443/api/rubygems/acme/gems-all/"
	const host = "https://q-1.example.com:8443/api/rubygems/acme/gems-all"
	source := "source \"" + url + "\"\n"
	localGemfile := "source \"https://rubygems.org\"\n\nsource \"" + url + "\" do\n  gem \"acme-billing\"\nend\n"
	mirror := "bundle config set --global mirror.https://rubygems.org " + url + "\n"
	config := "bundle config set --global q-1.example.com \"token:" + formats.SetupTokenRef + "\"\n"
	env := "export BUNDLE_Q___1__EXAMPLE__COM=\"token:" + formats.SetupTokenRef + "\"\n"
	sources := "gem sources --add \"https://token:" + formats.SetupTokenRef + "@q-1.example.com:8443/api/rubygems/acme/gems-all/\"\n"
	publicSources := "gem sources --add " + url + "\n"
	remove := "gem sources --remove https://rubygems.org/\n"
	gemspec := "spec.metadata[\"allowed_push_host\"] = \"" + host + "\"\n"
	push := "export GEM_HOST_API_KEY=\"" + formats.SetupTokenRef + "\"\ngem push acme-billing-2.4.0.gem --host " + host + "\n"
	type forms = map[string]string // template ID: the text, "" for none
	through := func(public bool) forms {
		f := forms{
			"bundler.gemfile.configure": source, "bundler.mirror.configure": mirror, "bundler.config.configure": config, "bundler.env.configure": env,
			"bundler.install": "bundle add <package>\n", "gem.sources-replace.configure": sources + remove, "gem.install": "gem install <package>\n",
		}
		if public {
			f["bundler.config.configure"], f["bundler.env.configure"], f["gem.sources-replace.configure"] = "", "", publicSources+remove
		}
		return f
	}
	local := func(public bool) forms {
		f := forms{
			"bundler.gemfile-local.configure": localGemfile, "bundler.config.configure": config, "bundler.env.configure": env,
			"bundler.local.install": "bundle add <package> --source " + url + "\n", "gem.sources.configure": sources,
			"gem.install": "gem install <package>\n", "gem.gemspec.publish": gemspec, "gem.publish": push,
		}
		if public {
			f["bundler.config.configure"], f["bundler.env.configure"], f["gem.sources.configure"] = "", "", publicSources
		}
		return f
	}
	virtual := func(public bool) forms {
		f := through(public)
		f["gem.gemspec.publish"], f["gem.publish"] = gemspec, push
		return f
	}
	cases := []struct {
		class  formats.Class
		public bool
		want   forms
	}{
		{formats.Local, false, local(false)},
		{formats.Local, true, local(true)},
		{formats.Remote, false, through(false)},
		{formats.Remote, true, through(true)},
		{formats.Virtual, false, virtual(false)},
		{formats.Virtual, true, virtual(true)},
	}
	f := New()
	for _, c := range cases {
		d := formats.SetupData{RegistryURL: url, Repository: "acme/gems-all", Project: "acme", Key: "gems-all", RequiresAuth: !c.public}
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
			// The token never stands in a file a snippet writes: Gemfile.lock records the Gemfile's source as it is.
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
}

// TestR_GEMS_023_TheMirrorOfRubygemsOrgFitsItsRemote: Bundler's mirror of rubygems.org is offered for a virtual repository and a remote of
// rubygems.org (by its own host or its index's), not for a remote of another source, whose gems are not rubygems.org's. Strings, under a
// millisecond.
func TestR_GEMS_023_TheMirrorOfRubygemsOrgFitsItsRemote(t *testing.T) {
	f := New()
	var mirror formats.SetupTemplate
	for _, tpl := range f.SetupTemplates() {
		if tpl.ID == "bundler.mirror.configure" {
			mirror = tpl
		}
	}
	for _, c := range []struct {
		repo formats.SetupRepo
		want bool
	}{
		{formats.SetupRepo{Class: formats.Remote, URL: "https://rubygems.org/"}, true},
		{formats.SetupRepo{Class: formats.Remote, URL: "https://index.rubygems.org/"}, true},
		{formats.SetupRepo{Class: formats.Remote, URL: "https://gems.example-partner.com/private/"}, false},
		{formats.SetupRepo{Class: formats.Virtual}, true},
	} {
		facts := f.SetupFacts(c.repo)
		got := renderSetup(t, mirror, formats.SetupData{RegistryURL: "https://quader.example.com/api/rubygems/acme/gems/", Facts: facts.Facts})
		if (got != "") != c.want || facts.Roots != nil {
			t.Errorf("%s %s: mirror %q, roots %v", c.repo.Class, c.repo.URL, got, facts.Roots)
		}
	}
	if f.SetupRoot("gems") {
		t.Error("a request names a folder of a RubyGems repository")
	}
}

// TestR_GEMS_023_TheGuideNamesTheHostKeyAndThePushHost renders the guide's authentication and push of a virtual repository: the CI lines
// set BUNDLE_<HOST> and GEM_HOST_API_KEY from the CI's secret, and the push names allowed_push_host and the address without its trailing
// slash. Strings, a millisecond.
func TestR_GEMS_023_TheGuideNamesTheHostKeyAndThePushHost(t *testing.T) {
	render := func(id, client string) string {
		for _, s := range New().Guide() {
			if s.ID == id {
				out, err := formats.ExecuteGuide(s, formats.GuideData{
					SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/rubygems/acme/gems-all/", Key: "gems-all", RequiresAuth: true},
					Class:     formats.Virtual, Client: client, TokenEnvVar: "QUADER_TOKEN",
				})
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
		}
		t.Fatalf("no section %s", id)
		return ""
	}
	for _, c := range []struct {
		id, client string
		want       []string
	}{
		{"rubygems.authenticate", ClientBundler, []string{
			"`bundle config set --global quader.example.com …`", `BUNDLE_QUADER__EXAMPLE__COM: "token:$QUADER_TOKEN"`,
			"BUNDLE_QUADER__EXAMPLE__COM: token:${{ secrets.QUADER_TOKEN }}", "GEM_HOST_API_KEY: ${{ secrets.QUADER_TOKEN }}",
		}},
		{"rubygems.authenticate", ClientGem, []string{"`~/.gemrc`", "prefer Bundler"}},
		{"rubygems.configure", ClientBundler, []string{"bundle config set --global mirror.https://rubygems.org https://quader.example.com/api/rubygems/acme/gems-all/"}},
		{"rubygems.publish", ClientGem, []string{
			`spec.metadata["allowed_push_host"] = "https://quader.example.com/api/rubygems/acme/gems-all"`,
			"--host https://quader.example.com/api/rubygems/acme/gems-all`", "passes the push to its deployment target",
		}},
	} {
		out := render(c.id, c.client)
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s for %s lacks %q:\n%s", c.id, c.client, w, out)
			}
		}
	}
}

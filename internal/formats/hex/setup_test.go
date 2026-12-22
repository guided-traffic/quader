package hex

import (
	"bytes"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting function of the API.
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

// TestR_HEX_022_Snippets renders the templates each class shows for the repository acme/hex-all against R-HEX-022's forms (Q-HEX-9,
// Q-HEX-31, Q-HEX-32, Q-HEX-33): the token exported as HEX_REPOS_KEY where the repository asks for one, the key fetched with it and Mix's
// hexpm set with the key file and --no-oauth-exchange, rebar3's global configuration with the repository's key in its text (or the
// example where it has none), the lines of mix.exs and rebar.config, and the publish of a local and a virtual. A public repository and
// the credential mode none get no line that exports or sends the token. No snippet holds a token's value, names --auth-key, HEX_MIRROR,
// HEX_UNSAFE_REGISTRY or HEX_NO_VERIFY_REPO_ORIGIN, or leaves --no-oauth-exchange out of `mix hex.repo set`. Strings, under a
// millisecond.
func TestR_HEX_022_Snippets(t *testing.T) {
	const url = "https://quader.example.com/api/hex/acme/hex-all/"
	const key = "-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAq\n-----END PUBLIC KEY-----\n"
	const export = "export HEX_REPOS_KEY=\"${QUADER_TOKEN}\"\n"
	want := func(class formats.Class, credential bool, pem string) map[string]string {
		line, header := "", ""
		if credential {
			line, header = export, ` -H "Authorization: $HEX_REPOS_KEY"`
		}
		f := map[string]string{
			"mix.env.configure": line,
			"mix.repo.configure": "curl -fsS" + header + " -o quader-hex-all.pem " + url + "public_key\n" +
				"mix hex.repo set hexpm --url https://quader.example.com/api/hex/acme/hex-all \\\n  --public-key quader-hex-all.pem --no-oauth-exchange\n",
			"rebar3.env.configure": line,
			"rebar3.config.configure": "{rebar_packages_cdn, \"https://quader.example.com/api/hex/acme/hex-all\"}.\n" +
				"{hex, [{repos, [#{name => <<\"hexpm\">>,\n                  repo_public_key => <<\"" + pem + "\">>,\n" +
				"                  repo_root_keys => undefined,\n                  oauth_exchange => false}]}]}.\n",
		}
		install := ".install"
		if class == formats.Remote {
			install = ".remote.install"
		}
		f["mix"+install] = "{:<package>, \"~> <version>\"}\n"
		f["rebar3"+install] = "{deps, [{<package>, \"<version>\"}]}.\n"
		if class != formats.Remote {
			f["mix.publish"] = "export HEX_API_KEY=\"${QUADER_TOKEN}\"\nHEX_API_URL=" + url + "api mix hex.publish\n"
		}
		return f
	}
	f := New()
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, mode := range []struct {
			name              string
			public, anonymous bool
			key               string
		}{
			{"private", false, false, key},
			{"public", true, false, key},
			{"credential mode none", false, true, key},
			{"without a primary key", false, false, ""},
		} {
			d := formats.SetupData{
				RegistryURL: url, Repository: "acme/hex-all", Project: "acme", Key: "hex-all",
				RequiresAuth: !mode.public && !mode.anonymous, Anonymous: mode.anonymous, PublicKey: mode.key,
			}
			pem := mode.key
			if pem == "" {
				pem = keyExample
			}
			left := want(class, !mode.public && !mode.anonymous, pem)
			for _, tpl := range formats.SetupTemplatesOf(f, class) {
				got := renderSetup(t, tpl, d)
				w, ok := left[tpl.ID]
				if !ok || got != w {
					t.Errorf("%s, %s: %s =\n%s\nwant (%v)\n%s", class, mode.name, tpl.ID, got, ok, w)
				}
				delete(left, tpl.ID)
				for _, bad := range []string{"--auth-key", "HEX_MIRROR", "HEX_UNSAFE_REGISTRY", "HEX_NO_VERIFY_REPO_ORIGIN", "Bearer"} {
					if strings.Contains(got, bad) {
						t.Errorf("%s, %s: %s names %s:\n%s", class, mode.name, tpl.ID, bad, got)
					}
				}
				if strings.Contains(got, "hex.repo set") && !strings.Contains(got, "--no-oauth-exchange") {
					t.Errorf("%s, %s: %s sets the repository without --no-oauth-exchange:\n%s", class, mode.name, tpl.ID, got)
				}
				// The token's reference stands only where a shell expands it into a variable of Hex's; never in a file.
				if tpl.File != "" && strings.Contains(got, formats.SetupTokenRef) {
					t.Errorf("%s, %s: %s writes the token into %s", class, mode.name, tpl.ID, tpl.File)
				}
			}
			for id := range left {
				t.Errorf("%s, %s: %s is not shown", class, mode.name, id)
			}
		}
	}
	// Each install places the package and the version the page names: Mix's requirement with "~>", rebar3's exact version.
	for _, tpl := range formats.SetupTemplatesOf(f, formats.Local) {
		if tpl.Section != "install" {
			continue
		}
		got := strings.NewReplacer(formats.SetupPackageRef, "acme_hello", formats.SetupVersionRef, "1.2.0").Replace(tpl.Template)
		w := map[string]string{
			"mix.install":    "{:acme_hello, \"~> 1.2.0\"}\n",
			"rebar3.install": "{deps, [{acme_hello, \"1.2.0\"}]}.\n",
		}[tpl.ID]
		if got != w {
			t.Errorf("%s with a version = %q, want %q", tpl.ID, got, w)
		}
	}
}

// TestR_HEX_022_TheGuideGivesACIJobItsLines renders the guide's authentication: the CI lines export HEX_REPOS_KEY from the CI's secret,
// fetch the key with it, set hexpm with --no-oauth-exchange and publish to the API; a remote's lines publish nothing, and a reader who
// is not signed in reads that no credential is needed. The configure section names --no-oauth-exchange and says why --auth-key is
// left out. Strings, a millisecond.
func TestR_HEX_022_TheGuideGivesACIJobItsLines(t *testing.T) {
	render := func(id string, class formats.Class, client string, anonymous bool) string {
		for _, s := range New().Guide() {
			if s.ID != id {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{
				SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/hex/acme/hex-all/", Key: "hex-all", RequiresAuth: !anonymous, Anonymous: anonymous},
				Class:     class, Client: client, TokenEnvVar: "QUADER_TOKEN",
			})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		t.Fatalf("no section %s", id)
		return ""
	}
	out := render("hex.authenticate", formats.Virtual, ClientMix, false)
	for _, w := range []string{
		`export HEX_REPOS_KEY="$QUADER_TOKEN"`,
		`curl -fsS -H "Authorization: $HEX_REPOS_KEY" -o quader.pem https://quader.example.com/api/hex/acme/hex-all/public_key`,
		"mix hex.repo set hexpm --url https://quader.example.com/api/hex/acme/hex-all --public-key quader.pem --no-oauth-exchange",
		`HEX_API_URL=https://quader.example.com/api/hex/acme/hex-all/api HEX_API_KEY="$QUADER_TOKEN" mix hex.publish --yes`,
		"QUADER_TOKEN: ${{ secrets.QUADER_TOKEN }}",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("the guide's CI lines lack %q:\n%s", w, out)
		}
	}
	if out := render("hex.authenticate", formats.Remote, ClientMix, false); strings.Contains(out, "HEX_API_URL=") {
		t.Errorf("a remote's CI lines publish:\n%s", out)
	}
	if out := render("hex.authenticate", formats.Remote, ClientMix, true); strings.Contains(out, "HEX_REPOS_KEY=") || !strings.Contains(out, "without a credential") {
		t.Errorf("an anonymous reader's guide asks for a credential:\n%s", out)
	}
	if out := render("hex.configure", formats.Virtual, ClientMix, false); !strings.Contains(out, "--no-oauth-exchange") || !strings.Contains(out, "--auth-key") {
		t.Errorf("Mix's configure section does not say why the flag stays and --auth-key is left out:\n%s", out)
	}
	if out := render("hex.configure", formats.Virtual, ClientRebar3, false); !strings.Contains(out, "oauth_exchange => false") {
		t.Errorf("rebar3's configure section does not name the OAuth setting:\n%s", out)
	}
}

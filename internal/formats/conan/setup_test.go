package conan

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

// TestR_CONAN_025_TheSnippetsOfEveryClassAndAPublicRepository renders the templates each class shows for the key conan.all, against
// R-CONAN-025's forms (Q-CONAN-35): one remote first and ConanCenter disabled for a remote and a virtual, a remote of its own for a local,
// the remote's name and its variables made of the key, the login at conan's prompt or the two variables in the credential mode env, the
// install by --requires and through a lockfile, the upload of a local and a virtual; no login for a public repository's reads but one before
// its upload. No snippet holds a token: none spells the token's reference, and the env lines name the variable. Strings, under a millisecond.
func TestR_CONAN_025_TheSnippetsOfEveryClassAndAPublicRepository(t *testing.T) {
	const url = "https://q-1.example.com:8443/api/conan/acme/conan.all/"
	const remote = "https://q-1.example.com:8443/api/conan/acme/conan.all"
	const install = "conan install --requires=<package>/<version> -r conan-all\n"
	const lockfile = "conan lock create --requires=<package>/<version> -r conan-all\n" +
		"conan install --requires=<package>/<version> -r conan-all --lockfile=conan.lock\n"
	const upload = "conan upload \"acme-hello/1.0.0\" -r conan-all -c\n"
	want := func(class formats.Class, public bool, variable string) map[string]string {
		login := "conan remote login conan-all alice\n"
		if variable != "" {
			login = "export CONAN_LOGIN_USERNAME_CONAN_ALL=alice\nexport CONAN_PASSWORD_CONAN_ALL=\"$" + variable + "\"\nconan remote auth conan-all\n"
		}
		f := map[string]string{"conan.login.configure": login, "conan.install": install, "conan.lockfile.install": lockfile}
		if class == formats.Local {
			f["conan.remote-local.configure"] = "conan remote add conan-all " + remote + "\n"
		} else {
			f["conan.remote.configure"] = "conan remote add conan-all " + remote + " --index 0\nconan remote disable conancenter\n"
		}
		if class != formats.Remote {
			f["conan.upload.publish"] = upload
		}
		if public {
			f["conan.login.configure"] = ""
			if class != formats.Remote {
				f["conan.upload.publish"] = login + upload
			}
		}
		return f
	}
	f := New()
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, public := range []bool{false, true} {
			for _, variable := range []string{"QUADER_TOKEN", ""} {
				d := formats.SetupData{RegistryURL: url, Repository: "acme/conan.all", Project: "acme", Key: "conan.all", Username: "alice", RequiresAuth: !public, TokenVariable: variable}
				left := want(class, public, variable)
				for _, tpl := range formats.SetupTemplatesOf(f, class) {
					got := renderSetup(t, tpl, d)
					w, ok := left[tpl.ID]
					if !ok || got != w {
						t.Errorf("%s, public %v, variable %q: %s =\n%s\nwant (%v)\n%s", class, public, variable, tpl.ID, got, ok, w)
					}
					for _, ref := range formats.SetupTokenRefs() {
						if strings.Contains(tpl.Template, ref) {
							t.Errorf("%s spells the token's reference %s: the token is typed at conan's prompt or read from a variable", tpl.ID, ref)
						}
					}
					delete(left, tpl.ID)
				}
				for id := range left {
					t.Errorf("%s, public %v: %s is not shown", class, public, id)
				}
			}
		}
	}
	// Without a user name, in a guide that names no repository, the remote is quader and the user is free.
	for _, tpl := range formats.SetupTemplatesOf(f, formats.Virtual) {
		if tpl.ID == "conan.login.configure" {
			if got := renderSetup(t, tpl, formats.SetupData{RegistryURL: url, RequiresAuth: true}); got != "conan remote login quader quader\n" {
				t.Errorf("a login without a key and a user = %q", got)
			}
		}
	}
}

// TestR_CONAN_025_TheGuideGivesACIJobItsLines renders the guide's login: the CI lines set the two variables of the key's remote from the
// CI's secret, stop at a missing credential, add the remote first with ConanCenter disabled for a virtual repository and alone for a local
// one, and name .conan.db; a public repository says that reads need no login. Strings, a millisecond.
func TestR_CONAN_025_TheGuideGivesACIJobItsLines(t *testing.T) {
	render := func(class formats.Class, anonymous bool) string {
		for _, s := range New().Guide() {
			if s.ID != "conan.authenticate" {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{
				SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/conan/acme/conan.all/", Key: "conan.all", RequiresAuth: !anonymous, Anonymous: anonymous},
				Class:     class, Client: ClientConan, TokenEnvVar: "QUADER_TOKEN",
			})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		t.Fatal("no section conan.authenticate")
		return ""
	}
	out := render(formats.Virtual, false)
	for _, w := range []string{
		"  CONAN_PASSWORD_CONAN_ALL: \"$QUADER_TOKEN\"\n", "  CONAN_PASSWORD_CONAN_ALL: ${{ secrets.QUADER_TOKEN }}\n",
		"`export CONAN_PASSWORD_CONAN_ALL=\"$QUADER_TOKEN\"`", "core:non_interactive=True", "  - conan remote add conan-all https://quader.example.com/api/conan/acme/conan.all --index 0\n",
		"  - conan remote disable conancenter\n", "  - conan remote auth conan-all\n", ".conan.db",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("a virtual's guide lacks %q:\n%s", w, out)
		}
	}
	if out := render(formats.Local, false); strings.Contains(out, "conancenter") || !strings.Contains(out, "conan remote add conan-all https://quader.example.com/api/conan/acme/conan.all\n") {
		t.Errorf("a local's CI lines disable ConanCenter:\n%s", out)
	}
	if out := render(formats.Remote, true); strings.Contains(out, "remote login") || !strings.Contains(out, "without a login") {
		t.Errorf("a public repository's guide asks for a login:\n%s", out)
	}
}

package v1

import (
	"bytes"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// hostileValue is a version or a package that leaves every kind of quotes it is not written for, and runs the command canary where a
// shell reads any part of it.
const hostileValue = "1 2;canary;'canary;'\";canary;\"$(canary)`canary`"

// installOf is the input that renders one install template of a format for a package and a version. A template for packages of a prefix
// writes the display name in place of the package (formats.SetupTemplate.Packages).
func installOf(t formats.SetupTemplate, pkg, version string) setupInput {
	in := setupInput{
		Templates: []formats.SetupTemplate{t}, Client: t.Client, Credentials: credNone, Kind: t.Kind, Package: pkg, Version: version,
		Data: formats.SetupData{
			RegistryURL: "https://quader.example.com/api/x/web/x/", ImagePrefix: "quader.example.com/web/x", Repository: "web/x",
			Project: "web", Key: "x", BoundHost: "registry.example.com",
		},
	}
	if t.Packages != "" {
		in.Package, in.DisplayName = t.Packages+"1", pkg
	}
	return in
}

// refusedValue is the parameter a refusal of 422 names, "" for any other error and none.
func refusedValue(err error) string {
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 {
		return ""
	}
	return e.Fields[0].Pointer
}

// placing are the install templates of every format that place the package, by the format's name.
func placing(keep func(formats.SetupTemplate) bool) map[string][]formats.SetupTemplate {
	out := map[string][]formats.SetupTemplate{}
	for _, f := range formats.List() {
		for _, t := range f.SetupTemplates() {
			placed := strings.Contains(t.Template, formats.SetupPackageRef) || strings.Contains(t.Template, formats.SetupPackageLeafRef)
			if t.Section == "install" && placed && keep(t) {
				id := string(f.Descriptor().ID)
				out[id] = append(out[id], t)
			}
		}
	}
	return out
}

// commandShell runs snippets in a POSIX shell that finds nothing but stand-ins on its PATH: each client's command is a script that
// prints its arguments, and canary one that leaves a file.
type commandShell struct {
	sh, bin, canary string
}

func newCommandShell(t *testing.T) *commandShell {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := &commandShell{sh: sh, bin: filepath.Join(dir, "bin"), canary: filepath.Join(dir, "ran")}
	if err := os.Mkdir(c.bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{filepath.Join(dir, "print"): `printf '%s\0' "$@"`, filepath.Join(c.bin, "canary"): `: >"$CANARY"`} {
		if err := os.WriteFile(name, []byte("#!"+sh+"\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// run returns the arguments the snippet's commands received, and fails the test when a part of the snippet ran canary.
func (c *commandShell) run(t *testing.T, id, snippet string) []string {
	t.Helper()
	for line := range strings.Lines(snippet) {
		link := filepath.Join(c.bin, strings.Fields(line)[0])
		if err := os.Symlink("../print", link); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(c.sh, "-c", snippet)
	cmd.Env = []string{"PATH=" + c.bin, "CANARY=" + c.canary}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		t.Errorf("%s: sh: %v %s\n%s", id, err, stderr.String(), snippet)
	}
	if err := os.Remove(c.canary); err == nil {
		t.Errorf("%s: a value of the request ran a command:\n%s", id, snippet)
	}
	return strings.Split(out.String(), "\x00")
}

// TestR_API_030_AHostileValueIsOneArgumentOfEveryInstallCommand: every install command of every format for a POSIX shell, run by one:
// a package and a version of spaces, quotes, separators and command substitutions arrive whole inside one argument each and run
// nothing, or the request is refused where the template writes them inside quotes of its own, which a plain value then passes. A
// template with quotes of its own that does not say so (formats.SetupTemplate.InString) fails here.
func TestR_API_030_AHostileValueIsOneArgumentOfEveryInstallCommand(t *testing.T) {
	sh := newCommandShell(t)
	render := func(id string, in setupInput) (string, error) {
		ss, err := renderSnippets(in)
		if err == nil && len(ss) != 1 {
			t.Fatalf("%s renders %d snippets", id, len(ss))
		}
		if err != nil {
			return "", err
		}
		return ss[0].Content, nil
	}
	for format, tpls := range placing(func(t formats.SetupTemplate) bool { return t.Lang == "shell" }) {
		for _, tpl := range tpls {
			id, pkg, version := format+" "+tpl.ID, "p"+hostileValue, hostileValue
			content, err := render(id, installOf(tpl, pkg, version))
			if err != nil {
				// Each value alone is refused by its own name, and a plain one, a range among them, is written.
				if _, err := render(id, installOf(tpl, pkg, "1.0")); refusedValue(err) != "package" {
					t.Errorf("%s: a hostile package: %v", id, err)
				}
				if _, err := render(id, installOf(tpl, "acme", version)); refusedValue(err) != "version" {
					t.Errorf("%s: a hostile version: %v", id, err)
				}
				pkg, version = "acme", "^1.2.0-rc.1+b~x"
				if content, err = render(id, installOf(tpl, pkg, version)); err != nil {
					t.Errorf("%s: a plain package and version: %v", id, err)
					continue
				}
			}
			want := []string{pkg, version}
			if strings.Contains(tpl.VersionSpec, " # ") {
				want = want[:1] // the version stands in a comment (llama.cpp)
			}
			args := sh.run(t, id, content)
			for _, v := range want {
				if !slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, v) }) {
					t.Errorf("%s: %q is not whole in one argument of %q:\n%s", id, v, args, content)
				}
			}
		}
	}
}

// TestR_API_030_AStringTakesPlainValuesOnly: an install template that writes the package and the version inside a string of a build
// file, a script or a command (every language but the shells' and XML, and a shell template that says so) refuses a value that could
// end the string or the line's syntax, by the parameter's name, and writes a plain one, letters beyond ASCII among them, as it is.
func TestR_API_030_AStringTakesPlainValuesOnly(t *testing.T) {
	const pkg, version = "Ünï.Пакет\u0301-例", "1.2.3-rc.1+b"
	for format, tpls := range placing(writesInString) {
		for _, tpl := range tpls {
			id := format + " " + tpl.ID
			for _, v := range []string{`1"'\`, "1 2", "1$x", "1#x", "1`x", "1{x}", "1\u00a02", "1<x>", "1&x", "1%x", "1!", "1\u200b"} {
				if _, err := renderSnippets(installOf(tpl, "acme", v)); refusedValue(err) != "version" {
					t.Errorf("%s: the version %q: %v", id, v, err)
				}
			}
			if tpl.Packages == "" {
				if _, err := renderSnippets(installOf(tpl, "acme,x", version)); refusedValue(err) != "package" {
					t.Errorf("%s: a pattern as the package: %v", id, err)
				}
			}
			ss, err := renderSnippets(installOf(tpl, pkg, version))
			if err != nil || len(ss) != 1 || !strings.Contains(ss[0].Content, pkg) || !strings.Contains(ss[0].Content, version) {
				t.Errorf("%s: a plain package and version: %v %+v", id, err, ss)
			}
		}
	}
	// A language no format has today is a string until the API learns its quotes.
	toml := formats.SetupTemplate{ID: "x.install", Client: "x", Section: "install", Lang: "toml", Template: `x = "` + formats.SetupPackageRef + `"` + "\n"}
	if _, err := renderSnippets(installOf(toml, "acme", `1"`)); refusedValue(err) != "version" {
		t.Errorf("a new language: %v", err)
	}
	// A template that places neither refuses nothing: the value reaches no text.
	none := formats.SetupTemplate{ID: "x.install", Client: "x", Section: "install", Lang: "text", Template: "x\n"}
	if ss, err := renderSnippets(installOf(none, "acme", `1"`)); err != nil || len(ss) != 1 || ss[0].Content != "x\n" {
		t.Errorf("a template without a placeholder: %v %+v", err, ss)
	}
}

// TestR_API_030_ADisplayNameThatIsNotPlainLeavesTheExample: a name the caller did not send (an Ansible role's, which an upstream gave)
// is no reason to refuse the request: in a string the template's example stands in its place.
func TestR_API_030_ADisplayNameThatIsNotPlainLeavesTheExample(t *testing.T) {
	tpl := formats.SetupTemplate{
		ID: "x.role.install", Client: "x", Section: "install", Lang: "yaml", Packages: "role/", PackageExample: "<owner>.<name>",
		Template: "roles:\n  - name: " + formats.SetupPackageRef + "\n", VersionSpec: "\n    version: \"" + formats.SetupVersionRef + "\"",
	}
	for name, want := range map[string]string{
		"acme.web":    "roles:\n  - name: acme.web\n    version: \"1.0\"\n",
		"a: b\n- c #": "roles:\n  - name: <owner>.<name>\n",
	} {
		ss, err := renderSnippets(installOf(tpl, name, "1.0"))
		if err != nil || len(ss) != 1 || ss[0].Content != want {
			t.Errorf("%q: %v %+v", name, err, ss)
		}
	}
}

// TestR_API_030_ACommandLeavesTheExampleForADisplayNameThatStartsWithADash: in a command the template's example stands in the place of a
// name that starts with "-" and that the caller did not send; the file beside it names the package.
func TestR_API_030_ACommandLeavesTheExampleForADisplayNameThatStartsWithADash(t *testing.T) {
	for _, c := range []struct {
		lang, name, want string
	}{
		{"shell", "-acme.web", "x get <owner>.<name>\n"},
		{"powershell", "-acme.web", "x get <owner>.<name>\n"},
		{"cmd", "-acme.web", "x get <owner>.<name>\n"},
		{"shell", "acme-.web", "x get acme-.web\n"},
		{"yaml", "-acme.web", "x get -acme.web\n"},
	} {
		tpl := formats.SetupTemplate{
			ID: "x.role.install", Client: "x", Section: "install", Lang: c.lang, Packages: "role/", PackageExample: "<owner>.<name>",
			Template: "x get " + formats.SetupPackageRef + "\n",
		}
		ss, err := renderSnippets(installOf(tpl, c.name, ""))
		if err != nil || len(ss) != 1 || ss[0].Content != c.want {
			t.Errorf("%s %q: %v %+v, want %q", c.lang, c.name, err, ss, c.want)
		}
	}
}

// TestR_API_030_ASnippetSaysWhetherItIsAPartOfItsFile: the answer hands on what the template says of its file, and a command is no part
// of one.
func TestR_API_030_ASnippetSaysWhetherItIsAPartOfItsFile(t *testing.T) {
	for _, c := range []struct {
		lang, file string
		is         formats.FileContent
		part       bool
	}{
		{"xml", "settings.xml", formats.FileWhole, false},
		{"text", "Gemfile", formats.FilePart, true},
		{"shell", "", "", false},
	} {
		tpl := formats.SetupTemplate{ID: "x.configure", Client: "x", Section: "configure", Lang: c.lang, File: c.file, FileIs: c.is, Template: "x\n"}
		ss, err := renderSnippets(installOf(tpl, "", ""))
		if err != nil || len(ss) != 1 {
			t.Fatalf("%q: %v %+v", c.file, err, ss)
		}
		if got := clientSnippet(ss[0]); got.PartOfFile != c.part || (got.FileName == nil) != (c.file == "") {
			t.Errorf("%q, %q: %+v", c.file, c.is, got)
		}
	}
}

// TestR_API_030_AWrittenValueIsNotReadAgain: the placeholders of an install template are replaced in one pass, so a package that holds
// the text of another placeholder keeps it inside its own quotes.
func TestR_API_030_AWrittenValueIsNotReadAgain(t *testing.T) {
	for _, c := range []struct {
		template, spec, pkg, want string
	}{
		{"x get <package>:<version>\n", "", "g:a,<version>", "x get 'g:a,<version>':'x y'\n"},
		{"x get <package>\n", " --version <version>", "g:a,<version>", "x get 'g:a,<version>' --version 'x y'\n"},
		{"x get <package>\n", "", "g:a,<version>", "x get 'g:a,<version>@x y'\n"},
		{"x get <package-head> <package-leaf> <version>\n", "", "<version>:<package-leaf>,", "x get '<version>' '<package-leaf>,' 'x y'\n"},
	} {
		tpl := formats.SetupTemplate{ID: "x.install", Client: "x", Section: "install", Lang: "shell", Template: c.template, VersionSpec: c.spec}
		ss, err := renderSnippets(installOf(tpl, c.pkg, "x y"))
		if err != nil || len(ss) != 1 || ss[0].Content != c.want {
			t.Errorf("%q: %v %+v, want %q", c.template, err, ss, c.want)
		}
	}
}

// TestR_API_030_TheValuesOfARequestAreChecked: a value with an invisible direction mark and one that holds the token's placeholder,
// which the browser would fill with the token, are refused by their parameter; right-to-left letters are not.
func TestR_API_030_TheValuesOfARequestAreChecked(t *testing.T) {
	params := func(name, v string) gen.GetClientSetupParams {
		p := gen.GetClientSetupParams{Client: "x"}
		*map[string]**string{"package": &p.Package, "version": &p.Version, "scope": &p.Scope, "kind": &p.Kind}[name] = &v
		return p
	}
	for _, name := range []string{"package", "version", "scope", "kind"} {
		for _, v := range []string{"1\u202e2", "1\u2066", "a{{token}}b"} {
			if _, err := setupValues(params(name, v)); refusedValue(err) != name {
				t.Errorf("%s %q: %v", name, v, err)
			}
		}
		if _, err := setupValues(params(name, "אבג")); err != nil {
			t.Errorf("%s of right-to-left letters: %v", name, err)
		}
	}
}

// TestR_API_030_TheClientSetupRefusesWhatASnippetCannotCarry: the refusals reach the caller as 422 naming the parameter, and what an
// npm scope and an APT suite may hold is taken.
func TestR_API_030_TheClientSetupRefusesWhatASnippetCannotCarry(t *testing.T) {
	h := setupServerWith(t, "https://quader.example.com", true, authed, func(s *PackageServices) {
		repos := map[string]repository.Repository{}
		for _, f := range []string{"npm", "cran", "maven", "deb"} {
			repos[f] = repository.Repository{Name: qr(f), Class: repository.Local, Format: f}
		}
		s.Reader = packagesReader{repos: repos}
	})
	for _, c := range []struct {
		repo   string
		query  url.Values
		refuse string // the parameter of the 422, "" for a 200
		holds  string
	}{
		{"cran", url.Values{"client": {"r"}, "package": {"ggplot2"}, "version": {"1 2"}}, "version", ""},
		{"cran", url.Values{"client": {"r"}, "package": {`a,"`}}, "package", ""},
		{"cran", url.Values{"client": {"r"}, "package": {"ggplot2"}, "version": {"3.5.1"}}, "", `install_version(\"ggplot2\", \"3.5.1\")`},
		{"maven", url.Values{"client": {"gradle"}, "package": {"org.acme:http-client"}, "version": {"x y"}}, "version", ""},
		{"npm", url.Values{"client": {"npm"}, "scope": {"a:b"}}, "scope", ""},
		{"npm", url.Values{"client": {"yarn"}, "scope": {"a b"}}, "scope", ""},
		{"npm", url.Values{"client": {"npm"}, "scope": {"@@a"}}, "scope", ""},
		{"npm", url.Values{"client": {"npm"}, "scope": {"@"}}, "scope", ""},
		{"npm", url.Values{"client": {"npm"}, "scope": {"ä"}}, "scope", ""},
		{"npm", url.Values{"client": {"npm"}, "scope": {"a=b"}}, "scope", ""},
		{"npm", url.Values{"client": {"npm"}, "scope": {"team-a"}}, "", "@team-a:registry="},
		{"npm", url.Values{"client": {"npm"}, "scope": {"@-xun"}}, "", "@-xun:registry="},
		{"deb", url.Values{"client": {"apt"}, "scope": {"stable+x main"}}, "scope", ""},
		{"deb", url.Values{"client": {"apt"}, "scope": {"bookworm+nmu"}}, "", "bookworm+nmu"},
	} {
		w := get(h, "/api/v1/projects/it/repositories/"+c.repo+"/client-setup?"+c.query.Encode())
		switch body := w.Body.String(); {
		case c.refuse == "" && (w.Code != 200 || !strings.Contains(body, c.holds)):
			t.Errorf("%s %v: %d %s", c.repo, c.query, w.Code, body)
		case c.refuse != "" && (w.Code != 422 || !strings.Contains(body, `"pointer":"`+c.refuse+`"`)):
			t.Errorf("%s %v is not refused for %s: %d %s", c.repo, c.query, c.refuse, w.Code, body)
		}
	}
}

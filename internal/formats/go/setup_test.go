package gomod

import (
	"bytes"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API, the real address functions, and the format's.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": id, "schemeless": id, "registryhost": id,
		"hostname":  func(u string) string { p, _ := url.Parse(u); return p.Hostname() },
		"trimslash": func(u string) string { return strings.TrimSuffix(u, "/") },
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

const (
	setupHost = "quader.example.com:8443"
	setupRepo = "https://" + setupHost + "/api/go/acme/go-local/"
)

// setupData is a repository read with a credential (private) or without one, and the prefixes of its local members' modules.
func setupData(requiresAuth, anonymous bool, prefixes ...string) formats.SetupData {
	return formats.SetupData{
		RegistryURL: setupRepo, Repository: "acme/go-local", Project: "acme", Key: "go-local", RequiresAuth: requiresAuth, Anonymous: anonymous,
		LocalPrefixes: prefixes,
	}
}

// snippets renders the templates a repository of the class shows, by their IDs.
func snippets(t *testing.T, class formats.Class, d formats.SetupData) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, tpl := range formats.SetupTemplatesOf(New(), class) {
		out[tpl.ID] = renderSetup(t, tpl, d)
	}
	return out
}

// TestR_GO_018_TheSnippetsOfEveryClass renders the snippets a repository of each class shows against the forms of R-GO-018 (Q-GO-17): the
// token in ~/.netrc under the host and port the go command looks up, GOPROXY without its slash and without `,direct`, GOSUMDB naming
// sum.golang.org at the repository's relay, so that the go command reads the database from the repository alone (Q-GO-43), GONOSUMDB with the
// prefixes of the local members' modules (two modules of one organization and one of another, as a virtual over a local holds them) or
// the example where the locals hold none, `go get` and the publish of a tag by `git archive` and curl. A remote shows no GONOSUMDB and a
// public module as its example; a repository open to anonymous readers no ~/.netrc. Strings, milliseconds.
func TestR_GO_018_TheSnippetsOfEveryClass(t *testing.T) {
	netrc := "touch ~/.netrc && chmod 600 ~/.netrc\nprintf 'machine %s login quader password %s\\n' " + setupHost + " \"" +
		formats.SetupTokenRef + "\" >>~/.netrc\n"
	proxy := "go env -w GOPROXY=https://" + setupHost + "/api/go/acme/go-local\n"
	sumdb := "go env -w GOSUMDB=sum.golang.org " + setupRepo + "sumdb/sum.golang.org\n"
	publish := "git -c core.autocrlf=input -c core.eol=lf archive --format=zip --prefix=git.example.com/acme/lib@v1.4.0/ -o lib.zip v1.4.0\n" +
		"curl --fail-with-body --config - -T lib.zip " + setupRepo + "git.example.com/acme/lib/@v/v1.4.0.zip <<EOF\n" +
		"user = \"quader:" + formats.SetupTokenRef + "\"\nEOF\n"
	for _, c := range []struct {
		name  string
		class formats.Class
		data  formats.SetupData
		want  map[string]string
	}{
		{"a local of two organizations' modules", formats.Local, setupData(true, false, "git.example.com/acme", "github.com/acme-labs"), map[string]string{
			"go.netrc.configure":   netrc,
			"go.proxy.configure":   proxy,
			"go.sumdb.configure":   sumdb,
			"go.nosumdb.configure": "go env -w GONOSUMDB=git.example.com/acme,github.com/acme-labs\n",
			"go.install":           "go get <package>\n",
			"go.zip.publish":       publish,
		}},
		{"a virtual whose locals hold no module", formats.Virtual, setupData(true, false), map[string]string{
			"go.netrc.configure":   netrc,
			"go.proxy.configure":   proxy,
			"go.sumdb.configure":   sumdb,
			"go.nosumdb.configure": "go env -w GONOSUMDB=git.example.com/acme\n",
			"go.install":           "go get <package>\n",
			"go.zip.publish":       publish,
		}},
		{"a remote", formats.Remote, setupData(true, false), map[string]string{
			"go.netrc.configure": netrc,
			"go.proxy.configure": proxy,
			"go.sumdb.configure": sumdb,
			"go.remote.install":  "go get <package>\n",
			"go.zip.publish":     publish, // the API drops it: nobody may deploy to a remote
		}},
		{"a local open to anonymous readers", formats.Local, setupData(false, false, "git.example.com/acme"), map[string]string{
			"go.netrc.configure":   "",
			"go.proxy.configure":   proxy,
			"go.sumdb.configure":   sumdb,
			"go.nosumdb.configure": "go env -w GONOSUMDB=git.example.com/acme\n",
			"go.install":           "go get <package>\n",
			"go.zip.publish":       publish,
		}},
	} {
		got := snippets(t, c.class, c.data)
		for id, w := range c.want {
			if got[id] != w {
				t.Errorf("%s: %s =\n%s\nwant\n%s", c.name, id, got[id], w)
			}
		}
		for id := range got {
			if _, ok := c.want[id]; !ok {
				t.Errorf("%s: shows %s", c.name, id)
			}
		}
	}
	for _, tpl := range New().SetupTemplates() {
		switch {
		case tpl.Section == "install" && tpl.VersionSpec != "":
			t.Errorf("%s pins a version with %q, want the default @<version>", tpl.ID, tpl.VersionSpec)
		case tpl.ID == "go.install" && tpl.PackageExample != exampleModule, tpl.ID == "go.remote.install" && tpl.PackageExample != examplePublic:
			t.Errorf("%s shows the example %q", tpl.ID, tpl.PackageExample)
		}
	}
}

// credentialLine is the only form of a line that may hold the token reference (Q-GO-17): the shell's builtin printf that appends the
// ~/.netrc line, which no process list shows, or the user of curl's configuration on standard input. Never a URL, GOPROXY or an argument.
var credentialLine = regexp.MustCompile(`^printf 'machine %s login quader password %s\\n' \S+ "\$\{QUADER_TOKEN\}" >>~/\.netrc$|^user = "quader:\$\{QUADER_TOKEN\}"$`)

// TestR_GO_018_NoSnippetHoldsTheTokenInAURLOrAnArgument: the token reference stands only in printf or in curl's configuration read from
// standard input, never in a URL, in GOPROXY or as an argument of go, git or curl. Strings, milliseconds.
func TestR_GO_018_NoSnippetHoldsTheTokenInAURLOrAnArgument(t *testing.T) {
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for id, out := range snippets(t, class, setupData(true, false, "git.example.com/acme")) {
			for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
				if strings.Contains(line, formats.SetupTokenRef) && !credentialLine.MatchString(line) {
					t.Errorf("%s holds the token in %q", id, line)
				}
				if strings.Contains(line, "GOPROXY") && (strings.Contains(line, "@") || strings.Contains(line, "direct")) {
					t.Errorf("%s: %q holds a credential or falls through to version control", id, line)
				}
			}
		}
	}
}

// TestR_GO_018_TheModulePrefixIsTheOrganizationsPath: the prefix GONOSUMDB takes of a module path is its first two elements.
func TestR_GO_018_TheModulePrefixIsTheOrganizationsPath(t *testing.T) {
	f := New()
	for in, want := range map[string]string{
		"git.example.com/acme/lib/v2":   "git.example.com/acme",
		"github.com/Azure/azure-sdk":    "github.com/Azure",
		"golang.org/x/text":             "golang.org/x",
		"gopkg.in/yaml.v3":              "gopkg.in/yaml.v3",
		"example.com":                   "example.com",
		"git.example.com/acme/repo/lib": "git.example.com/acme",
	} {
		if got := f.PackagePrefix(in); got != want {
			t.Errorf("PackagePrefix(%q) = %q, want %q", in, got, want)
		}
	}
	if f.MaxPackagePrefixes() != 5 {
		t.Errorf("MaxPackagePrefixes = %d, want 5", f.MaxPackagePrefixes())
	}
}

// guideData is the guide's data of a class, signed in or not.
func guideData(class formats.Class, anonymous bool) formats.GuideData {
	d := formats.GuideData{SetupData: setupData(!anonymous, anonymous), Class: class, Client: ClientGo, TokenEnvVar: "QUADER_TOKEN"}
	if class != formats.Remote {
		d.PublishTarget = "acme/go-local"
	}
	return d
}

// TestR_GO_018_TheGuideRendersForEveryClass: every section runs over the data of every class, with and without a sign-in, and none renders
// a missing value; the configure section names what the plain path leaves out, and GONOSUMDB only where a local member can hold modules;
// the CI lines write the ~/.netrc line with the host and port. Milliseconds.
func TestR_GO_018_TheGuideRendersForEveryClass(t *testing.T) {
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, anonymous := range []bool{false, true} {
			for _, s := range guideSections() {
				if !s.AppliesTo(class, ClientGo) {
					continue
				}
				out, err := formats.ExecuteGuide(s, guideData(class, anonymous))
				if err != nil || strings.Contains(out, "<no value>") || strings.TrimSpace(out) == "" {
					t.Errorf("%s for %s: %q, %v", s.ID, class, out, err)
				}
				switch s.ID {
				case "go.configure":
					for _, w := range []string{"GOPRIVATE", ",direct", "GOSUMDB=off", "GOFLAGS=-mod=mod", "Credentials in the `GOPROXY` URL"} {
						if !strings.Contains(out, w) {
							t.Errorf("the configure section for %s does not say why %s is left out", class, w)
						}
					}
					if strings.Contains(out, "GONOSUMDB") != (class != formats.Remote) {
						t.Errorf("the configure section for %s names GONOSUMDB %v", class, strings.Contains(out, "GONOSUMDB"))
					}
				case "go.authenticate":
					if !anonymous && !strings.Contains(out, `"`+setupHost+`" "$QUADER_TOKEN" > "$CI_PROJECT_DIR/.netrc"`) {
						t.Errorf("the authenticate section has no CI line for %s:\n%s", setupHost, out)
					}
					if !anonymous && !strings.Contains(out, "QUADER_TOKEN: ${{ secrets.QUADER_TOKEN }}") {
						t.Errorf("the authenticate section has no GitHub Actions secret:\n%s", out)
					}
				}
			}
		}
	}
}

var troubleshootingRow = regexp.MustCompile("(?m)^\\| (\\d{3}) \\| `([a-z_]+)` \\|")

// TestR_GO_018_TheTroubleshootingCodesAreQuaders: every code of the guide's table is a code of the problem catalog, under the status
// Quader answers it with (R-UI-049), and the format's own codes are among them.
func TestR_GO_018_TheTroubleshootingCodesAreQuaders(t *testing.T) {
	var text string
	for _, s := range guideSections() {
		if s.ID == "go.troubleshooting" {
			text, _ = formats.ExecuteGuide(s, guideData(formats.Local, false))
		}
	}
	codes := map[string]bool{}
	for _, row := range troubleshootingRow.FindAllStringSubmatch(text, -1) {
		codes[row[2]] = true
		status, _ := strconv.Atoi(row[1])
		info, ok := errs.Lookup(row[2])
		if !ok {
			t.Errorf("%s: no such code in internal/errs", row[2])
			continue
		}
		if got := errs.E(info.Kind, info.Code, "").Status(); got != status {
			t.Errorf("%s is listed under %d and answers %d", row[2], status, got)
		}
	}
	for _, c := range []string{errs.CodeInvalidModule, errs.CodeGoVersionExists, errs.CodeGoPathConfused, errs.CodeUpstreamDigestMissing, errs.CodeUpstreamIntegrityMismatch} {
		if !codes[c] {
			t.Errorf("the table names no %s:\n%s", c, text)
		}
	}
}

// TestR_GO_018_TheNetrcLineNamesTheHostAsTheURLWritesIt renders the ~/.netrc line for a repository on a port of its own and for one on
// https's default port: the go command looks a credential up by the URL's host and port, so `machine localhost` is not sent to
// `localhost:4800` (measured with go 1.27.5: 401), and a URL without a port gets the bare host. Strings, milliseconds.
func TestR_GO_018_TheNetrcLineNamesTheHostAsTheURLWritesIt(t *testing.T) {
	for registry, host := range map[string]string{
		"https://localhost:4800/api/go/acme/go-local/":     "localhost:4800",
		"https://quader.example.com/api/go/acme/go-local/": "quader.example.com",
	} {
		d := setupData(true, false)
		d.RegistryURL = registry
		got := snippets(t, formats.Local, d)["go.netrc.configure"]
		want := "printf 'machine %s login quader password %s\\n' " + host + " \""
		if !strings.Contains(got, want) {
			t.Errorf("%s: the netrc line is\n%s\nwant it to contain %q", registry, got, want)
		}
	}
}

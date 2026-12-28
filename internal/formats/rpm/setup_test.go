package rpm

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

var updateSetup = flag.Bool("update-setup", false, "rewrite the setup snippets' goldens in testdata/setup")

// shellSafe is the API's rule for a value placed in a shell command without quotes (api-and-ui.md R-API-030).
var shellSafe = regexp.MustCompile(`^[A-Za-z0-9@/._+:=-]+$`)

// renderSetup runs a template as the API does: values quoted for the shell where they are not safe, the address functions as they are.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	quote := func(v string) string {
		if shellSafe.MatchString(v) {
			return v
		}
		return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
	}
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": quote, "powershell": id, "cmd": id, "xml": id, "schemeless": id, "registryhost": id, "hostname": id, "trimslash": id,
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

// setupCase is a repository whose snippets a golden holds.
type setupCase struct {
	name, key  string
	class      formats.Class
	config     string
	units      []string
	unchecked  []string
	url, root  string
	anonymous  bool
	wantRoots  []string
	wantRooted bool
}

const setupBase = "https://quader.example.com/api/rpm/web/"

func setupCases() []setupCase {
	cases := []setupCase{
		{name: "local-depth-0", key: "rpm-local", class: formats.Local, config: `{"rpm":{"depth":0}}`, units: []string{""}},
		{
			name: "local-depth-2", key: "rpm-local", class: formats.Local, config: `{"rpm":{"depth":2}}`, units: []string{"el10/x86_64", "el9/x86_64"},
			wantRoots: []string{"el10/x86_64", "el9/x86_64"},
		},
		{
			name: "local-depth-2-variables", key: "rpm-local", class: formats.Local, config: `{"rpm":{"depth":2}}`, units: []string{"el10/x86_64"},
			root: "el$releasever/$basearch", wantRoots: []string{"el10/x86_64"},
		},
		{name: "local-depth-2-empty", key: "rpm-local", class: formats.Local, config: `{"rpm":{"depth":2}}`, wantRoots: []string{}, wantRooted: true},
		{name: "local-anonymous", key: "rpm-local", class: formats.Local, config: `{}`, anonymous: true},
		{
			name: "virtual", key: "rpm-all", class: formats.Virtual, config: `{"rpm":{"paths":["10/BaseOS/x86_64/os"]}}`, units: []string{"el10/x86_64"},
			wantRoots: []string{"el10/x86_64", "10/BaseOS/x86_64/os"},
		},
		{
			name: "remote-other", key: "rpm-mirror", class: formats.Remote, config: `{}`, url: "https://mirror.example.com/rocky/10/BaseOS/x86_64/os/",
			wantRoots: []string{},
		},
		{
			// Its upstream signs, and nothing checks it: the snippets say that the metadata rests on TLS (Q-RPM-27620).
			name: "remote-other-unchecked", key: "rpm-mirror", class: formats.Remote, config: `{}`, url: "https://mirror.example.com/rocky/",
			units: []string{"10/AppStream/x86_64/os", "10/BaseOS/x86_64/os"}, unchecked: []string{"10/BaseOS/x86_64/os"}, wantRoots: []string{},
		},
		{
			// What it holds is not signed: there is nothing to say.
			name: "remote-other-unsigned", key: "rpm-mirror", class: formats.Remote, config: `{}`, url: "https://mirror.example.com/rocky/",
			units: []string{"10/BaseOS/x86_64/os"}, wantRoots: []string{},
		},
		{
			// A remote of openSUSE whose upstream keys an administrator removed: zypper still checks the metadata with the key every
			// openSUSE machine trusts (Q-RPM-79).
			name: "remote-opensuse-no-keys", key: "rpm-opensuse", class: formats.Remote, config: `{}`,
			url: "https://downloadcontentcdn.opensuse.org/", wantRoots: rootsOf("opensuse"),
		},
	}
	for _, p := range upstreamPresets() {
		var keys string
		if len(p.Settings) > 0 {
			keys = `{"rpm":` + string(p.Settings) + `}`
		} else {
			keys = `{}`
		}
		cases = append(cases, setupCase{
			name: "remote-" + p.ID, key: "rpm-" + p.ID, class: formats.Remote, config: keys, url: p.URL, wantRoots: rootsOf(p.ID),
		})
	}
	return cases
}

// TestR_RPM_025_TheSnippetsOfEveryClassAndPreset renders the snippets of dnf and zypper for a local of depth 0, of depth 2 with roots,
// with a folder of the clients' variables and with none yet, one open to anonymous readers, a virtual, a remote of no preset, one of
// each preset with its keys, one of openSUSE without, and one of no keys whose upstream signs and one whose upstream does not
// (Q-RPM-27620), against goldens in testdata/setup (go test -run TestR_RPM_025 -update-setup rewrites them). It holds what SetupFacts
// offers (Q-RPM-72): the folders a reader picks from and the first of them in the address. Strings, milliseconds.
func TestR_RPM_025_TheSnippetsOfEveryClassAndPreset(t *testing.T) {
	f := New()
	for _, c := range setupCases() {
		facts := f.SetupFacts(formats.SetupRepo{Class: c.class, URL: c.url, Config: json.RawMessage(c.config), Units: c.units, Unchecked: c.unchecked, Root: c.root})
		if !slices.Equal(facts.Roots, c.wantRoots) || (facts.Roots == nil) != (c.wantRoots == nil) {
			t.Errorf("%s: roots %q, want %q", c.name, facts.Roots, c.wantRoots)
		}
		if got := facts.Facts["rooted"] == "yes" && facts.Facts["root"] == ""; got != c.wantRooted {
			t.Errorf("%s: names the example folder %v, want %v", c.name, got, c.wantRooted)
		}
		d := formats.SetupData{
			RegistryURL: setupBase + c.key + "/", Repository: "web/" + c.key, Project: "web", Key: c.key,
			RequiresAuth: !c.anonymous, Anonymous: c.anonymous, Facts: facts.Facts,
		}
		var b strings.Builder
		for _, tpl := range formats.SetupTemplatesOf(f, c.class) {
			b.WriteString("## " + tpl.ID + "\n" + renderSetup(t, tpl, d))
		}
		path := filepath.Join("testdata", "setup", c.name+".golden")
		if *updateSetup {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (go test -run TestR_RPM_025 -update-setup writes it)", c.name, err)
		}
		if b.String() != string(want) {
			t.Errorf("%s: the snippets differ from %s:\n%s", c.name, path, b.String())
		}
	}
}

// credentialLine is the only form of a line that may hold the credential reference (Q-RPM-29, Q-RPM-30): the shell's builtin printf
// that feeds curl's configuration or appends to a file only root reads. Never a URL or an argument.
var credentialLine = regexp.MustCompile(`^printf '(user = "%s:%s"\\n|username=%s\\npassword=%s\\n)' quader "\$\{QUADER_TOKEN\}" \| `)

// TestR_RPM_025_NoSnippetPutsTheTokenInAURL: in every snippet of every case the credential reference stands only in printf, and no
// address of a baseurl, a gpgkey or a curl carries a user. Strings, milliseconds.
func TestR_RPM_025_NoSnippetPutsTheTokenInAURL(t *testing.T) {
	f := New()
	for _, c := range setupCases() {
		facts := f.SetupFacts(formats.SetupRepo{Class: c.class, URL: c.url, Config: json.RawMessage(c.config), Units: c.units, Unchecked: c.unchecked})
		d := formats.SetupData{RegistryURL: setupBase + c.key + "/", Project: "web", Key: c.key, RequiresAuth: true, Facts: facts.Facts}
		for _, tpl := range formats.SetupTemplatesOf(f, c.class) {
			for _, line := range strings.Split(renderSetup(t, tpl, d), "\n") {
				if strings.Contains(line, formats.SetupTokenRef) && !credentialLine.MatchString(line) {
					t.Errorf("%s %s holds the credential in %q", c.name, tpl.ID, line)
				}
				if strings.Contains(line, "://") && strings.Contains(line, "@") {
					t.Errorf("%s %s names a user in an address: %q", c.name, tpl.ID, line)
				}
			}
		}
	}
}

// TestR_RPM_025_AFolderARequestNames: a folder of the path's characters and of the clients' variables is taken, anything else is
// refused before a snippet writes it. Strings, microseconds.
func TestR_RPM_025_AFolderARequestNames(t *testing.T) {
	f := New()
	for root, want := range map[string]bool{
		"": true, "el10/x86_64": true, "/el10/x86_64/": true, "el$releasever/$basearch": true, "${releasever}/BaseOS/$basearch/os": true,
		"$stream/AppStream/$basearch/os": true, "el10/../x": false, "el10//x": false, "el 10": false, "el10/x'86": false, "a/$": false,
		"a/${b": false, "a\nb": false, strings.Repeat("a/", 17) + "a": false, strings.Repeat("a", 256): false,
	} {
		if got := f.SetupRoot(root); got != want {
			t.Errorf("SetupRoot(%q) = %v, want %v", root, got, want)
		}
	}
}

// rootsOf is the folders a preset's remote offers.
func rootsOf(id string) []string {
	r, _ := presetRoots(id)
	return r.roots
}

// TestR_RPM_025_ThePublishExampleIsNamedForItsFolder: the file the publish snippet uploads carries the dist tag of the folder's first
// segment and the architecture of its last, as rpm names a package built for that folder (Q-RPM-80); a folder that names neither gets a
// noarch package without a dist tag. Strings, milliseconds.
func TestR_RPM_025_ThePublishExampleIsNamedForItsFolder(t *testing.T) {
	f := New()
	var publish formats.SetupTemplate
	for _, tpl := range formats.SetupTemplatesOf(f, formats.Local) {
		if tpl.ID == "dnf.curl.publish" {
			publish = tpl
		}
	}
	for root, want := range map[string]string{
		"el10/aarch64":            "./hello-1.0-1.el10.aarch64.rpm",
		"fc45/src":                "./hello-1.0-1.fc45.src.rpm",
		"el9/updates/x86_64":      "./hello-1.0-1.el9.x86_64.rpm",
		"packages/noarch":         "./hello-1.0-1.noarch.rpm",
		"el10":                    "./hello-1.0-1.el10.noarch.rpm",
		"team/tools":              "./hello-1.0-1.noarch.rpm",
		"el$releasever/$basearch": "./hello-1.0-1.noarch.rpm",
	} {
		facts := f.SetupFacts(formats.SetupRepo{Class: formats.Local, Config: json.RawMessage(`{"rpm":{"depth":2}}`), Root: root})
		got := renderSetup(t, publish, formats.SetupData{RegistryURL: setupBase + "rpm-local/", Project: "web", Key: "rpm-local", Facts: facts.Facts})
		if !strings.Contains(got, "--upload-file "+want+" ") {
			t.Errorf("folder %s: the snippet uploads %q, want %s", root, got, want)
		}
	}
}

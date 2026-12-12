package pypi

import (
	"bytes"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API plus the real hostname.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": id, "schemeless": id,
		"hostname": func(u string) string { p, _ := url.Parse(u); return p.Hostname() },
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

func setupData(auth bool) formats.SetupData {
	return formats.SetupData{
		RegistryURL: "https://quader.example.com:8443/api/pypi/web/py/", Repository: "web/py", Project: "web", Key: "py", RequiresAuth: auth,
		Anonymous: !auth,
	}
}

// TestR_PYPI_020_TheSnippetsOfEveryClientAndClass renders every template a repository of each class shows, signed in and anonymous,
// against the forms of R-PYPI-020: the index is the repository URL with simple/, the upload goes to the repository URL itself, and an
// anonymous reader's snippets carry no credential. Strings, milliseconds.
func TestR_PYPI_020_TheSnippetsOfEveryClientAndClass(t *testing.T) {
	const repo = "https://quader.example.com:8443/api/pypi/web/py/"
	const index = repo + "simple/"
	want := map[string]string{
		"pip.pipconf.configure": "[global]\nindex-url = " + index + "\n",
		"pip.netrc.configure": "touch ~/.netrc && chmod 600 ~/.netrc\n" +
			"printf 'machine %s login __token__ password %s\\n' quader.example.com \"" + formats.SetupTokenRef + "\" >>~/.netrc\n",
		"pip.install":        "pip install <package>\n",
		"pip.pypirc.publish": "[distutils]\nindex-servers =\n    quader\n\n[quader]\nrepository = " + repo + "\nusername = __token__\n",
		"pip.twine.publish":  "TWINE_PASSWORD=\"" + formats.SetupTokenRef + "\" \\\n  twine upload -r quader dist/*\n",
		"uv.pyproject.configure": "[[tool.uv.index]]\nname = \"quader\"\nurl = \"" + index + "\"\npublish-url = \"" + repo + "\"\n" +
			"default = true\n",
		"uv.pyproject-read.configure": "[[tool.uv.index]]\nname = \"quader\"\nurl = \"" + index + "\"\ndefault = true\n",
		"uv.token-env.configure": "export UV_INDEX_QUADER_USERNAME=__token__\n" +
			"export UV_INDEX_QUADER_PASSWORD=\"" + formats.SetupTokenRef + "\"\n",
		"uv.install":              "uv add <package>\n",
		"uv.publish":              "uv publish --index quader\n",
		"poetry.source.configure": "poetry source add --priority=primary quader " + index + "\npoetry config http-basic.quader __token__\n",
		"poetry.install":          "poetry add <package>\n",
		"poetry.publish":          "poetry config repositories.quader " + repo + "\npoetry publish -r quader\n",
	}
	seen := map[string]bool{}
	for _, tpl := range New().SetupTemplates() {
		seen[tpl.ID] = true
		w, ok := want[tpl.ID]
		if !ok {
			t.Errorf("no expected form for %s", tpl.ID)
			continue
		}
		if got := renderSetup(t, tpl, setupData(true)); got != w {
			t.Errorf("%s =\n%s\nwant\n%s", tpl.ID, got, w)
		}
		if tpl.Section == "install" && tpl.VersionSpec != "=="+formats.SetupVersionRef {
			t.Errorf("%s pins a version with %q, want ==<version>", tpl.ID, tpl.VersionSpec)
		}
		if tpl.Section == "configure" {
			open := renderSetup(t, tpl, setupData(false))
			if strings.Contains(open, "__token__") || strings.Contains(open, formats.SetupTokenRef) {
				t.Errorf("%s for an anonymous reader still carries a credential: %q", tpl.ID, open)
			}
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("no template %s", id)
		}
	}
	// uv publish reads the index and uploads with the index's credential (R-PYPI-019): the configure snippet sets it for a private
	// repository; for one open to anonymous readers the publish snippet sets it itself, and without a credential it sets none.
	public := setupData(false)
	public.Anonymous = false
	for _, tpl := range New().SetupTemplates() {
		if tpl.ID != "uv.publish" {
			continue
		}
		if got, w := renderSetup(t, tpl, public), want["uv.token-env.configure"]+want["uv.publish"]; got != w {
			t.Errorf("uv.publish of a public repository =\n%s\nwant\n%s", got, w)
		}
		if got := renderSetup(t, tpl, setupData(false)); got != want["uv.publish"] {
			t.Errorf("uv.publish without a credential = %q, want %q", got, want["uv.publish"])
		}
	}
	// A remote shows uv's pyproject.toml without a publish URL, a local and a virtual repository with one.
	for class, wantID := range map[formats.Class]string{formats.Local: "uv.pyproject.configure", formats.Virtual: "uv.pyproject.configure", formats.Remote: "uv.pyproject-read.configure"} {
		var ids []string
		for _, tpl := range formats.SetupTemplatesOf(New(), class) {
			if strings.HasPrefix(tpl.ID, "uv.pyproject") {
				ids = append(ids, tpl.ID)
			}
		}
		if len(ids) != 1 || ids[0] != wantID {
			t.Errorf("class %s shows %v, want %s", class, ids, wantID)
		}
	}
}

// credentialLine is the only form of a line that may hold the token reference (Q-PYPI-20): a variable assigned in the environment,
// alone or as the prefix of one command, or the shell's builtin printf that appends the netrc line, which no process list shows.
var credentialLine = regexp.MustCompile(`^(export )?[A-Z_]+="\$\{QUADER_TOKEN\}"( \\)?$|^printf 'machine %s login __token__ password %s\\n' \S+ "\$\{QUADER_TOKEN\}" >>~/\.netrc$`)

// TestR_PYPI_020_NoSnippetHoldsTheTokenOnACommandLine: the token reference stands only in a variable or the netrc builtin, never as the
// argument of pip, uv, Poetry or Twine, and never in pip.conf, pyproject.toml or ~/.pypirc. Strings, milliseconds.
func TestR_PYPI_020_NoSnippetHoldsTheTokenOnACommandLine(t *testing.T) {
	for _, tpl := range New().SetupTemplates() {
		out := renderSetup(t, tpl, setupData(true))
		for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			if !strings.Contains(line, formats.SetupTokenRef) {
				continue
			}
			if tpl.File != "" || !credentialLine.MatchString(line) {
				t.Errorf("%s holds the token in %q", tpl.ID, line)
			}
		}
	}
}

// guideData is the guide's data of a class and a client, signed in or not.
func guideData(class formats.Class, client string, anonymous bool) formats.GuideData {
	d := formats.GuideData{SetupData: setupData(!anonymous), Class: class, Client: client, TokenEnvVar: "QUADER_TOKEN"}
	if class != formats.Remote {
		d.PublishTarget = "web/py"
	}
	return d
}

// TestR_PYPI_020_TheGuideRendersForEveryClassAndClient: every section runs over the data of every class the format will have, each client,
// with and without a sign-in, and none renders a missing value. The kit runs the sections of the registered classes only. Milliseconds.
func TestR_PYPI_020_TheGuideRendersForEveryClassAndClient(t *testing.T) {
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, c := range clients() {
			for _, anonymous := range []bool{false, true} {
				for _, s := range guideSections() {
					if !s.AppliesTo(class, c.ID) {
						continue
					}
					out, err := formats.ExecuteGuide(s, guideData(class, c.ID, anonymous))
					if err != nil || strings.Contains(out, "<no value>") || strings.TrimSpace(out) == "" {
						t.Errorf("%s for %s, %s: %q, %v", s.ID, class, c.ID, out, err)
					}
				}
			}
		}
	}
}

var troubleshootingRow = regexp.MustCompile("(?m)^\\| (\\d{3}) \\| `([a-z_]+)` \\|")

// TestR_PYPI_020_TheTroubleshootingCodesAreQuaders: every code of the guide's table is a code of the problem catalog, under the status
// Quader answers it with (R-UI-049).
func TestR_PYPI_020_TheTroubleshootingCodesAreQuaders(t *testing.T) {
	var text string
	for _, s := range guideSections() {
		if s.ID == "pypi.troubleshooting" {
			text, _ = formats.ExecuteGuide(s, guideData(formats.Virtual, ClientPip, false))
		}
	}
	rows := troubleshootingRow.FindAllStringSubmatch(text, -1)
	if len(rows) < 15 {
		t.Fatalf("the table has %d rows:\n%s", len(rows), text)
	}
	for _, row := range rows {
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
}

// TestR_PYPI_030_TheGuideSaysHowToUploadWithAttestations: the publish section of a local and a virtual repository says, for each client,
// how a CI job attaches attestations, what Quader checks, that PyPA's action attaches them only against pypi.org and TestPyPI, and how
// an upload of a person's token leaves them out. Milliseconds.
func TestR_PYPI_030_TheGuideSaysHowToUploadWithAttestations(t *testing.T) {
	var publish formats.GuideSection
	for _, s := range guideSections() {
		if s.ID == "pypi.publish" {
			publish = s
		}
	}
	common := []string{
		"pypi-attestations sign dist/*", "`gh-action-pypi-publish` attaches them only when it uploads to pypi.org or TestPyPI",
		"the repository and the workflow of the CI job that uploads", "`400 attestation_invalid`", "refused unread", "signatures switched off",
	}
	want := map[string][]string{
		ClientPip:    {"`twine upload --attestations -r quader dist/*`", "which does not hold for Quader", "leave out `--attestations`"},
		ClientUV:     {"sends the attestations it finds beside the files by default", "`uv publish --no-attestations`"},
		ClientPoetry: {"Poetry sends no attestations"},
	}
	for _, class := range []formats.Class{formats.Local, formats.Virtual} {
		for client, words := range want {
			out, err := formats.ExecuteGuide(publish, guideData(class, client, false))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range append(slices.Clone(common), words...) {
				if !strings.Contains(out, w) {
					t.Errorf("%s, %s: the guide does not say %q", class, client, w)
				}
			}
		}
	}
}

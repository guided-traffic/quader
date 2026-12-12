package helm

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

const setupRepo = "https://quader.example.com:8443/api/helm/web/charts/"

// setupData is a repository that is read with a credential (private), open to anonymous readers with one (public), or read without one.
func setupData(requiresAuth, anonymous bool) formats.SetupData {
	return formats.SetupData{
		RegistryURL: setupRepo, Repository: "web/charts", Project: "web", Key: "charts", RequiresAuth: requiresAuth, Anonymous: anonymous,
	}
}

// TestR_HELM_020_TheSnippetsOfEveryClientAndClass renders every template a repository of each class shows, private, public and without a
// credential, against the forms of R-HELM-020: `helm repo add` with the token on standard input, the plain `helm repo add` where no
// credential is needed, the install of a chart, `helm package` and the upload by curl or by the push plugin (the API drops a
// publish snippet where the reader may not deploy, a remote always). Strings, milliseconds.
func TestR_HELM_020_TheSnippetsOfEveryClientAndClass(t *testing.T) {
	withToken := "printf '%s' \"" + formats.SetupTokenRef + "\" | helm repo add quader " + setupRepo + " --username quader --password-stdin\n"
	plain := "helm repo add quader " + setupRepo + "\n"
	install := "helm repo update quader\nhelm install my-release quader/<package>\n"
	want := map[string]string{
		"helm.repo.configure":  withToken,
		"helm.install":         install,
		"helm.package.publish": "helm package ./mychart\n",
		"helm.curl.publish": "curl --fail-with-body --config - --data-binary @mychart-0.1.0.tgz " + setupRepo + "api/charts <<EOF\n" +
			"user = \"quader:" + formats.SetupTokenRef + "\"\nEOF\n",
		"helm-push.plugin.configure": "helm plugin install https://github.com/chartmuseum/helm-push --version v0.11.1 --verify=false\n",
		"helm-push.repo.configure":   withToken,
		"helm-push.install":          install,
		"helm-push.publish":          "helm package ./mychart\nhelm cm-push mychart-0.1.0.tgz quader\n",
	}
	seen := map[string]bool{}
	for _, tpl := range New().SetupTemplates() {
		seen[tpl.ID] = true
		w, ok := want[tpl.ID]
		if !ok {
			t.Errorf("no expected form for %s", tpl.ID)
			continue
		}
		if got := renderSetup(t, tpl, setupData(true, false)); got != w {
			t.Errorf("%s =\n%s\nwant\n%s", tpl.ID, got, w)
		}
		if tpl.Section == "install" && tpl.VersionSpec != " --version "+formats.SetupVersionRef {
			t.Errorf("%s pins a version with %q, want --version <version>", tpl.ID, tpl.VersionSpec)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("no template %s", id)
		}
	}
	// A public repository is added without credentials for Helm, and with them for the plugin, whose push needs them; without a
	// credential neither carries one.
	for _, c := range []struct {
		id                 string
		requiresAuth, anon bool
		want               string
	}{
		{"helm.repo.configure", false, false, plain},
		{"helm.repo.configure", false, true, plain},
		{"helm-push.repo.configure", false, false, withToken},
		{"helm-push.repo.configure", false, true, plain},
	} {
		for _, tpl := range New().SetupTemplates() {
			if tpl.ID == c.id {
				if got := renderSetup(t, tpl, setupData(c.requiresAuth, c.anon)); got != c.want {
					t.Errorf("%s (auth %v, anonymous %v) = %q, want %q", c.id, c.requiresAuth, c.anon, got, c.want)
				}
			}
		}
	}
}

// credentialLine is the only form of a line that may hold the token reference (Q-HELM-24): the shell's builtin printf that feeds `helm
// repo add --password-stdin`, which no process list shows, or the user of curl's configuration on standard input.
var credentialLine = regexp.MustCompile(`^printf '%s' "\$\{QUADER_TOKEN\}" \| helm repo add quader \S+ --username quader --password-stdin$|^user = "quader:\$\{QUADER_TOKEN\}"$`)

// TestR_HELM_020_NoSnippetHoldsTheTokenOnACommandLine: the token reference stands only in printf or curl's configuration read from
// standard input, never as the argument of helm or curl. Strings, milliseconds.
func TestR_HELM_020_NoSnippetHoldsTheTokenOnACommandLine(t *testing.T) {
	for _, tpl := range New().SetupTemplates() {
		out := renderSetup(t, tpl, setupData(true, false))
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
	d := formats.GuideData{SetupData: setupData(!anonymous, anonymous), Class: class, Client: client, TokenEnvVar: "QUADER_TOKEN"}
	if class != formats.Remote {
		d.PublishTarget = "web/charts"
	}
	return d
}

// TestR_HELM_020_TheGuideRendersForEveryClassAndClient: every section runs over the data of every class, each client, with and without a
// sign-in, and none renders a missing value; the plugin's configure section names Helm 3's difference. Milliseconds.
func TestR_HELM_020_TheGuideRendersForEveryClassAndClient(t *testing.T) {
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
					if s.ID == "helm.configure" && c.ID == ClientHelmPush && !strings.Contains(out, "Helm 3 has no such flag") {
						t.Errorf("the plugin's configure section does not name Helm 3's install: %q", out)
					}
				}
			}
		}
	}
}

var troubleshootingRow = regexp.MustCompile("(?m)^\\| (\\d{3}) \\| `([a-z_]+)` \\|")

// TestR_HELM_020_TheTroubleshootingCodesAreQuaders: every code of the guide's table is a code of the problem catalog, under the status
// Quader answers it with (R-UI-049), and the format's own codes are among them.
func TestR_HELM_020_TheTroubleshootingCodesAreQuaders(t *testing.T) {
	var text string
	for _, s := range guideSections() {
		if s.ID == "helm.troubleshooting" {
			text, _ = formats.ExecuteGuide(s, guideData(formats.Virtual, ClientHelm, false))
		}
	}
	rows := troubleshootingRow.FindAllStringSubmatch(text, -1)
	codes := map[string]bool{}
	for _, row := range rows {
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
	for _, c := range []string{errs.CodeInvalidChart, errs.CodeInvalidProvenance, errs.CodeHelmVersionExists, errs.CodeHelmNameConfused, errs.CodeHelmProvenanceExists} {
		if !codes[c] {
			t.Errorf("the table names no %s:\n%s", c, text)
		}
	}
}

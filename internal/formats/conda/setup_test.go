package conda

import (
	"bytes"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/wellknown"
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

// setupData is a repository of a project, with a port in its address, read with a credential.
func setupData(project string) formats.SetupData {
	return formats.SetupData{
		RegistryURL: "https://quader.example.com:8443/api/conda/" + project + "/conda-local/", Repository: project + "/conda-local",
		Project: project, Key: "conda-local", RequiresAuth: true,
	}
}

// snippets renders the templates a repository of the class shows, by their IDs; a template that renders nothing is left out, as the
// API leaves it out.
func snippets(t *testing.T, class formats.Class, d formats.SetupData) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, tpl := range formats.SetupTemplatesOf(New(), class) {
		if s := renderSetup(t, tpl, d); strings.TrimSpace(s) != "" {
			out[tpl.ID] = s
		}
	}
	return out
}

// TestR_CONDA_021_TheSnippetsOfEveryClass renders the snippets each class shows against the forms of R-CONDA-021 (Q-CONDA-16, Q-CONDA-17,
// Q-CONDA-61): the token in ~/.netrc under the host without its port, ~/.condarc with the repository as the one channel, channel_alias
// at the project upstream and no default channels, mamba's mirror of conda-forge, pixi's manifest and its mirror, the install with the
// format's examples and the publish by curl to noarch for a local and a virtual. A remote shows no publish and a public package as its
// example. Strings, milliseconds.
func TestR_CONDA_021_TheSnippetsOfEveryClass(t *testing.T) {
	const (
		repo  = "https://quader.example.com:8443/api/conda/acme/conda-local"
		alias = "https://quader.example.com:8443/api/conda/upstream"
	)
	netrc := "touch ~/.netrc && chmod 600 ~/.netrc\nprintf 'machine %s login quader password %s\\n' quader.example.com \"" +
		formats.SetupTokenRef + "\" >>~/.netrc\n"
	condarc := "channels:\n  - " + repo + "\nchannel_alias: " + alias + "\ndefault_channels: []\n"
	mambarc := condarc + "mirrored_channels:\n  conda-forge:\n    - " + alias + "/conda-forge\n"
	manifest := "[workspace]\nchannels = [\"" + repo + "\"]\n"
	mirrors := "[mirrors]\n\"https://conda.anaconda.org/conda-forge\" = [\"" + alias + "/conda-forge\"]\n"
	publish := "curl --fail-with-body --config - -T acme-lib-1.0.0-py_0.conda " + repo + "/noarch/ <<EOF\nuser = \"quader:" +
		formats.SetupTokenRef + "\"\nEOF\n"
	configure := map[string]string{
		"conda.netrc.configure": netrc, "conda.channels.configure": condarc,
		"mamba.netrc.configure": netrc, "mamba.channels.configure": mambarc,
		"pixi.netrc.configure": netrc, "pixi.channels.configure": manifest, "pixi.mirrors.configure": mirrors,
	}
	installs := func(prefix string) map[string]string {
		return map[string]string{
			"conda." + prefix + "install": "conda install <package>\n", "mamba." + prefix + "install": "mamba install <package>\n",
			"pixi." + prefix + "install": "pixi add <package>\n",
		}
	}
	publishes := map[string]string{"conda.curl.publish": publish, "mamba.curl.publish": publish, "pixi.curl.publish": publish}
	for class, want := range map[formats.Class]map[string]string{
		formats.Local:   merged(configure, installs(""), publishes),
		formats.Virtual: merged(configure, installs(""), publishes),
		formats.Remote:  merged(configure, installs("remote.")),
	} {
		got := snippets(t, class, setupData("acme"))
		if !maps.Equal(got, want) {
			for _, id := range slices.Sorted(maps.Keys(merged(got, want))) {
				if got[id] != want[id] {
					t.Errorf("%s %s:\n%q\nwant\n%q", class, id, got[id], want[id])
				}
			}
		}
	}
	if upstreamProject != wellknown.ProjectKey {
		t.Errorf("channel_alias names the project %q, the upstream presets lie in %q", upstreamProject, wellknown.ProjectKey)
	}
	for _, tpl := range New().SetupTemplates() {
		if tpl.Section == "install" && (tpl.VersionSpec != "==<version>" || tpl.PackageExample == "") {
			t.Errorf("%s: version spec %q, example %q", tpl.ID, tpl.VersionSpec, tpl.PackageExample)
		}
	}
}

// TestR_CONDA_021_AProjectKeyedTServesNoConda: conda reads "/t/<name>" of a channel's address as an anaconda.org credential (H-4040), so
// a repository of the project "t" shows conda its reason and no other snippet, mamba and pixi theirs as any other; a Bastion's snippets
// name the repository alone, without the project upstream; a reader without a credential gets no ~/.netrc. Strings, milliseconds.
func TestR_CONDA_021_AProjectKeyedTServesNoConda(t *testing.T) {
	got := snippets(t, formats.Local, setupData("t"))
	reason := got["conda.channels.configure"]
	if !strings.Contains(reason, `"/t/<name>"`) || strings.Contains(reason, "channels:") {
		t.Errorf("conda's configuration of a project t: %q", reason)
	}
	for id := range got {
		if strings.HasPrefix(id, "conda.") && id != "conda.channels.configure" {
			t.Errorf("project t: conda's %s is shown", id)
		}
	}
	for _, id := range []string{"mamba.netrc.configure", "mamba.channels.configure", "mamba.install", "pixi.channels.configure", "pixi.curl.publish"} {
		if _, ok := got[id]; !ok {
			t.Errorf("project t: %s is missing", id)
		}
	}

	for _, client := range []string{ClientConda, ClientMamba} {
		for _, sec := range New().Guide() {
			if sec.ID != "conda.configure" {
				continue
			}
			text, err := formats.ExecuteGuide(sec, formats.GuideData{SetupData: setupData("t"), Class: formats.Local, Client: client})
			if err != nil || strings.Contains(text, "cannot use it") != (client == ClientConda) {
				t.Errorf("project t, %s's guide: %v\n%s", client, err, text)
			}
		}
	}

	bastion := setupData("acme")
	bastion.Bastion = true
	got = snippets(t, formats.Remote, bastion)
	if strings.Contains(got["mamba.channels.configure"], "upstream") || got["pixi.mirrors.configure"] != "" {
		t.Errorf("a Bastion names the project upstream: %q, %q", got["mamba.channels.configure"], got["pixi.mirrors.configure"])
	}

	anonymous := setupData("acme")
	anonymous.RequiresAuth, anonymous.Anonymous = false, true
	if s, ok := snippets(t, formats.Local, anonymous)["conda.netrc.configure"]; ok {
		t.Errorf("an anonymous reader gets a ~/.netrc: %q", s)
	}
}

// merged is the union of maps, the later one's value winning.
func merged(ms ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range ms {
		maps.Copy(out, m)
	}
	return out
}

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
	"github.com/guided-traffic/quader/internal/formats/catalog"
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

// setupData is a repository of a project, with a port in its address, read with a credential, on an installation whose presets of
// conda-forge and bioconda are on.
func setupData(project string) formats.SetupData {
	return formats.SetupData{
		RegistryURL: "https://quader.example.com:8443/api/conda/" + project + "/conda-local/", Repository: project + "/conda-local",
		Project: project, Key: "conda-local", RequiresAuth: true,
		UpstreamOn: map[string]bool{"conda-forge": true, "bioconda": true},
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
// Q-CONDA-61, Q-CONDA-73) on an installation whose presets of conda-forge and bioconda are on: the token in ~/.netrc under the host
// without its port, ~/.condarc with the repository as the one channel, custom_channels of both at the project upstream and no default
// channels, mamba's mirror of conda-forge, pixi's manifest and the mirrors of both, the install with the format's examples and the
// publish by curl to noarch for a local and a virtual. A remote shows no publish and a public package as its example. Strings,
// milliseconds.
func TestR_CONDA_021_TheSnippetsOfEveryClass(t *testing.T) {
	const (
		repo     = "https://quader.example.com:8443/api/conda/acme/conda-local"
		upstream = "https://quader.example.com:8443/api/conda/upstream"
	)
	netrc := "touch ~/.netrc && chmod 600 ~/.netrc\nprintf 'machine %s login quader password %s\\n' quader.example.com \"" +
		formats.SetupTokenRef + "\" >>~/.netrc\n"
	condarc := "channels:\n  - " + repo + "\ncustom_channels:\n  conda-forge: " + upstream + "\n  bioconda: " + upstream +
		"\ndefault_channels: []\n"
	mambarc := condarc + "mirrored_channels:\n  conda-forge:\n    - " + upstream + "/conda-forge\n"
	manifest := "[workspace]\nchannels = [\"" + repo + "\"]\n"
	mirrors := "[mirrors]\n\"https://conda.anaconda.org/conda-forge\" = [\"" + upstream + "/conda-forge\"]\n" +
		"\"https://conda.anaconda.org/bioconda\" = [\"" + upstream + "/bioconda\"]\n"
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
		t.Errorf("custom_channels names the project %q, the upstream presets lie in %q", upstreamProject, wellknown.ProjectKey)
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
	for id, s := range got {
		if strings.Contains(s, "upstream") {
			t.Errorf("a Bastion's %s names the project upstream: %q", id, s)
		}
	}

	anonymous := setupData("acme")
	anonymous.RequiresAuth, anonymous.Anonymous = false, true
	if s, ok := snippets(t, formats.Local, anonymous)["conda.netrc.configure"]; ok {
		t.Errorf("an anonymous reader gets a ~/.netrc: %q", s)
	}
}

// TestR_CONDA_021_APresetThatIsOffIsNamedNowhere renders the configuration of the three clients for each state of the presets of
// conda-forge and bioconda (Q-CONDA-73, H-4169): a preset that is off is named in no snippet, so conda, mamba and pixi read that channel
// where they would without Quader and work on a new installation, whose presets are off; one that is on is named for conda and mamba in
// custom_channels, for mamba's conda-forge also in mirrored_channels, and for pixi in [mirrors]. Both off leaves no custom_channels, no
// mirrored_channels and no pixi configuration at all, and the guide of each client says that no preset is on. Each channel the snippets
// name is a preset's key at its public address. Strings, milliseconds.
func TestR_CONDA_021_APresetThatIsOffIsNamedNowhere(t *testing.T) {
	const (
		repo     = "https://quader.example.com:8443/api/conda/acme/conda-local"
		upstream = "https://quader.example.com:8443/api/conda/upstream"
	)
	for _, ch := range nameChannels() {
		if !slices.ContainsFunc(upstreamPresets(), func(p catalog.UpstreamPreset) bool { return p.ID == ch && p.URL == publicBase+ch+"/" }) {
			t.Errorf("the channel %q has no preset of its key at %s%s/", ch, publicBase, ch)
		}
	}
	for _, tc := range []struct {
		name                   string
		on                     map[string]bool
		condarc, mambarc, pixi string
	}{
		{
			name:    "both off",
			condarc: "channels:\n  - " + repo + "\ndefault_channels: []\n",
			mambarc: "channels:\n  - " + repo + "\ndefault_channels: []\n",
		},
		{
			name:    "conda-forge on",
			on:      map[string]bool{"conda-forge": true},
			condarc: "channels:\n  - " + repo + "\ncustom_channels:\n  conda-forge: " + upstream + "\ndefault_channels: []\n",
			mambarc: "channels:\n  - " + repo + "\ncustom_channels:\n  conda-forge: " + upstream + "\ndefault_channels: []\n" +
				"mirrored_channels:\n  conda-forge:\n    - " + upstream + "/conda-forge\n",
			pixi: "[mirrors]\n\"https://conda.anaconda.org/conda-forge\" = [\"" + upstream + "/conda-forge\"]\n",
		},
		{
			name:    "bioconda on",
			on:      map[string]bool{"bioconda": true, "anaconda-main": true},
			condarc: "channels:\n  - " + repo + "\ncustom_channels:\n  bioconda: " + upstream + "\ndefault_channels: []\n",
			mambarc: "channels:\n  - " + repo + "\ncustom_channels:\n  bioconda: " + upstream + "\ndefault_channels: []\n",
			pixi:    "[mirrors]\n\"https://conda.anaconda.org/bioconda\" = [\"" + upstream + "/bioconda\"]\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := setupData("acme")
			d.UpstreamOn = tc.on
			for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
				got := snippets(t, class, d)
				for id, want := range map[string]string{
					"conda.channels.configure": tc.condarc, "mamba.channels.configure": tc.mambarc, "pixi.mirrors.configure": tc.pixi,
				} {
					if got[id] != want {
						t.Errorf("%s %s:\n%q\nwant\n%q", class, id, got[id], want)
					}
				}
				if tc.on == nil {
					for id, s := range got {
						if strings.Contains(s, "upstream") {
							t.Errorf("%s %s names the project upstream while its presets are off: %q", class, id, s)
						}
					}
				}
			}
			for _, client := range []string{ClientConda, ClientMamba, ClientPixi} {
				text := configureGuide(t, d, client)
				if names := strings.Contains(text, "upstream"); names != (tc.on != nil) {
					t.Errorf("%s's guide names the project upstream: %v, presets on: %v\n%s", client, names, tc.on, text)
				}
				if says := strings.Contains(text, "offers no preset repository"); says != (tc.on == nil) {
					t.Errorf("%s's guide says no preset is on: %v, presets on: %v\n%s", client, says, tc.on, text)
				}
			}
		})
	}
}

// configureGuide runs the guide's section conda.configure for a client of a local repository.
func configureGuide(t *testing.T, d formats.SetupData, client string) string {
	t.Helper()
	for _, sec := range New().Guide() {
		if sec.ID == "conda.configure" {
			text, err := formats.ExecuteGuide(sec, formats.GuideData{SetupData: d, Class: formats.Local, Client: client})
			if err != nil {
				t.Fatalf("%s's guide: %v", client, err)
			}
			return text
		}
	}
	t.Fatal("no section conda.configure")
	return ""
}

// merged is the union of maps, the later one's value winning.
func merged(ms ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range ms {
		maps.Copy(out, m)
	}
	return out
}

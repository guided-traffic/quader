package conda

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format (R-CONDA-020, R-CONDA-021), with the majors the e2e set runs (R-CONDA-025): conda of the Miniforge image,
// mamba of the same image (micromamba reads the same configuration), and pixi. A publish is curl's PUT of the file, a publish snippet of
// each client and not a client of its own, as none of the three uploads to a channel (Q-CONDA-4).
const (
	ClientConda = "conda"
	ClientMamba = "mamba"
	ClientPixi  = "pixi"
)

func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientConda, DisplayName: "conda", Versions: []string{"26"}},
		{ID: ClientMamba, DisplayName: "mamba and micromamba", Versions: []string{"2"}},
		{ID: ClientPixi, DisplayName: "pixi", Versions: []string{"0"}},
	}
}

// The names the templates spell although they read like a credential (kit check 8): the netrc keyword. It is no value.
func optionNames() []string { return []string{"password"} }

// loginUser is the user name of Basic: Quader reads the token as the password whatever the name (R-AUTH-001, R-CONDA-020).
const loginUser = "quader"

// tProject is the project key conda reads as the start of an anaconda.org credential in a channel's address (H-4040): conda's
// snippets of a repository in it are the reason alone, mamba's and pixi's stay.
const tProject = "t"

// The examples of the snippets, the reader's to replace (R-API-030): a package of the organization's own, and a public one a remote of
// conda-forge serves; the file a publish uploads and its subdir.
const (
	examplePackage = "acme-lib"
	examplePublic  = "numpy"
	exampleFile    = "acme-lib-1.0.0-py_0.conda"
	exampleSubdir  = "noarch"
)

// upstreamProject is the key of the built-in project of the upstream presets (repositories-and-proxy.md R-REPO-066), whose repositories a
// bare channel name reaches through channel_alias (Q-CONDA-17). A format reaches no core package, so the key is spelled here; the setup
// test holds it to the core's.
const upstreamProject = "upstream"

// forgeChannel is the channel whose public address mamba's mirrored_channels and pixi's [mirrors] point at the preset repository of the
// same key in the project upstream (Q-CONDA-17).
const (
	forgeChannel = "conda-forge"
	forgeURL     = "https://conda.anaconda.org/" + forgeChannel
)

// SetupTemplates are the client setup snippets of R-CONDA-021 (Q-CONDA-16, Q-CONDA-17, Q-CONDA-61): the token in ~/.netrc, which all
// three clients read and send as Basic before any challenge [V-run]; the repository as the one channel, with channel_alias at the
// project upstream so that a bare channel name (conda-forge, bioconda) reaches the preset repository of that key, no default
// channels, and for mamba the mirrors of conda-forge that Miniforge's own configuration names replaced by that repository; for pixi the
// manifest's channel and the same mirror in its configuration; the install; and the publish by curl's PUT of the file to its subdir
// (R-CONDA-008).
//
// A template sees [formats.SetupData] and never a token: the credential is the reference the shell expands, in a line the API drops
// for a reader who asked for snippets without one; printf is a builtin, so the token stands in no process list, and curl reads its user
// from the configuration on standard input. The ~/.netrc line names the host without its port: conda (through requests), curl under
// mamba and rattler under pixi look a line up by the host name alone. A repository open to anonymous readers, and a reader who asked for
// no credential, get no line. At a Bastion the snippets name the repository alone: the project upstream is the installation's. In a
// project keyed "t" conda's configuration is the reason it cannot read the channel, and nothing else of conda (H-4040). The API shows
// the publish only to a caller who may deploy there, and a virtual repository's goes to its deploy target (R-CONDA-019).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	notT := func(s string) string { return `{{if ne .Project "` + tProject + `"}}` + s + "{{end}}" }
	netrc := `{{if and .RequiresAuth (not .Anonymous)}}touch ~/.netrc && chmod 600 ~/.netrc
printf 'machine %s login ` + loginUser + ` password %s\n' {{shell (hostname .RegistryURL)}} "` + formats.SetupTokenRef + `" >>~/.netrc
{{end}}`
	channels := "channels:\n  - {{trimslash .RegistryURL}}\n" +
		"{{if not .Bastion}}channel_alias: {{formatbase .RegistryURL}}/" + upstreamProject + "\n{{end}}" +
		"default_channels: []\n"
	condarc := `{{if eq .Project "` + tProject + `"}}# conda reads "/` + tProject + `/<name>" in a channel's address as an anaconda.org credential
# and would read another channel: a repository of the project "` + tProject + `" serves mamba and pixi, not conda.
{{else}}` + channels + "{{end}}"
	mambarc := channels + "{{if not .Bastion}}mirrored_channels:\n  " + forgeChannel + ":\n    - {{formatbase .RegistryURL}}/" +
		upstreamProject + "/" + forgeChannel + "\n{{end}}"
	manifest := "[workspace]\nchannels = [\"{{trimslash .RegistryURL}}\"]\n"
	mirrors := "{{if not .Bastion}}[mirrors]\n\"" + forgeURL + "\" = [\"{{formatbase .RegistryURL}}/" + upstreamProject + "/" +
		forgeChannel + "\"]\n{{end}}"
	publish := `curl --fail-with-body --config - -T ` + exampleFile + ` {{shell (printf "%s` + exampleSubdir + `/" .RegistryURL)}} <<EOF
user = "` + loginUser + `:` + formats.SetupTokenRef + `"
EOF
`
	exact := "==" + formats.SetupVersionRef
	writable, remote := []formats.Class{formats.Local, formats.Virtual}, []formats.Class{formats.Remote}
	publishExamples := []string{exampleFile, exampleSubdir}
	var out []formats.SetupTemplate
	for _, c := range []struct {
		client, install, condarc, file string
		wrap                           func(string) string
	}{
		{ClientConda, "conda install " + formats.SetupPackageRef + "\n", condarc, "~/.condarc", notT},
		{ClientMamba, "mamba install " + formats.SetupPackageRef + "\n", mambarc, "~/.condarc", func(s string) string { return s }},
		{ClientPixi, "pixi add " + formats.SetupPackageRef + "\n", manifest, "pixi.toml", func(s string) string { return s }},
	} {
		lang := "yaml"
		if c.client == ClientPixi {
			lang = "ini"
		}
		out = append(out,
			formats.SetupTemplate{ID: c.client + ".netrc.configure", Client: c.client, Section: "configure", Lang: "shell", Template: c.wrap(netrc)},
			formats.SetupTemplate{ID: c.client + ".channels.configure", Client: c.client, Section: "configure", Lang: lang, File: c.file, Template: c.condarc},
		)
		if c.client == ClientPixi {
			out = append(out, formats.SetupTemplate{
				ID: "pixi.mirrors.configure", Client: c.client, Section: "configure", Lang: "ini", File: "~/.pixi/config.toml", Template: mirrors,
			})
		}
		out = append(out,
			formats.SetupTemplate{
				ID: c.client + ".install", Client: c.client, Section: "install", Lang: "shell", Template: c.wrap(c.install),
				VersionSpec: exact, PackageExample: examplePackage, Classes: writable,
			},
			formats.SetupTemplate{
				ID: c.client + ".remote.install", Client: c.client, Section: "install", Lang: "shell", Template: c.wrap(c.install),
				VersionSpec: exact, PackageExample: examplePublic, Classes: remote,
			},
			formats.SetupTemplate{
				ID: c.client + ".curl.publish", Client: c.client, Section: "publish", Lang: "shell", Template: c.wrap(publish),
				Examples: publishExamples, Classes: writable,
			},
		)
	}
	return out
}

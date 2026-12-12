package helm

import "github.com/guided-traffic/quader/internal/formats"

// The client IDs (R-HELM-019, R-HELM-020): Helm reads the repository and packages a chart; the push plugin `helm cm-push` uploads it.
// curl's upload is a publish snippet of helm, the way without a plugin, not a client of its own: it neither reads nor installs.
const (
	ClientHelm     = "helm"
	ClientHelmPush = "helm-push"
)

// PushPluginVersion is the release of the push plugin the snippets install and the guide names (R-HELM-019): 0.11.1, whose install hook
// puts its Helm 4 manifest in place under Helm 4.
const PushPluginVersion = "0.11.1"

// clients are the clients of the format, with the majors their snippets are written for: Helm 4 (Helm 3 reads the same index and takes
// the same commands but the plugin's install flag, which the guide names) and the plugin's 0.11.
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientHelm, DisplayName: "Helm", Versions: []string{"4"}},
		{ID: ClientHelmPush, DisplayName: "Helm push plugin (helm cm-push)", Versions: []string{"0.11"}},
	}
}

// The names the templates spell although they read like a credential (kit check 8): Helm's flag that reads the password from standard
// input. It is no value.
const passwordStdin = "--password-stdin"

func optionNames() []string { return []string{passwordStdin} }

// The examples of the snippets: the repository's name in the client, the release a reader names, and the chart's directory and archive
// to publish, as `helm package` writes it.
const (
	repoName     = "quader"
	release      = "my-release"
	chartExample = "mychart"
	chartDir     = "./mychart"
	chartArchive = "mychart-0.1.0.tgz"
)

// loginUser is the user name of Basic: Quader reads the token as the password whatever the name (R-AUTH-001, R-HELM-002).
const loginUser = "quader"

// SetupTemplates are the client setup snippets of R-HELM-020 (Q-HELM-24): `helm repo add` with the token on standard input, the install of
// a chart, and the publish of an archive by curl or by the push plugin. A template sees [formats.SetupData] and never a token: the
// credential is the reference the shell expands, in a line the API drops for a reader who asked for snippets without one. The token is in
// no argument list: `helm repo add --password-stdin` reads it from printf, a builtin, and curl reads its user from the configuration on
// standard input. The push plugin takes the address and the credentials `helm repo add` stored.
//
// A repository open to anonymous readers is added without credentials for Helm; the plugin's client adds it with them, because a push
// needs them whoever may read. A publish goes to `<repo>api/charts`, ChartMuseum's upload route (R-HELM-009); the API shows it only to a
// caller who may deploy there, so a remote never shows it, and a virtual repository's goes to its deploy target (R-HELM-018).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	repoAdd := func(withCredential string) string {
		return `{{if ` + withCredential + `}}printf '%s' "` + formats.SetupTokenRef + `" | helm repo add ` + repoName + ` {{shell .RegistryURL}} --username ` +
			loginUser + ` ` + passwordStdin + `
{{else}}helm repo add ` + repoName + ` {{shell .RegistryURL}}
{{end}}`
	}
	install := "helm repo update " + repoName + "\nhelm install " + release + " " + repoName + "/" + formats.SetupPackageRef + "\n"
	const version = " --version " + formats.SetupVersionRef
	curl := `curl --fail-with-body --config - --data-binary @` + chartArchive + ` {{shell (printf "%sapi/charts" .RegistryURL)}} <<EOF
user = "` + loginUser + `:` + formats.SetupTokenRef + `"
EOF
`
	plugin := "helm plugin install https://github.com/chartmuseum/helm-push --version v" + PushPluginVersion + " --verify=false\n"
	return []formats.SetupTemplate{
		{ID: "helm.repo.configure", Client: ClientHelm, Section: "configure", Lang: "shell", Template: repoAdd(".RequiresAuth")},
		{ID: "helm.install", Client: ClientHelm, Section: "install", Lang: "shell", Template: install, VersionSpec: version, PackageExample: chartExample, Examples: []string{release}},
		{ID: "helm.package.publish", Client: ClientHelm, Section: "publish", Lang: "shell", Template: "helm package " + chartDir + "\n", Examples: []string{chartDir}},
		{ID: "helm.curl.publish", Client: ClientHelm, Section: "publish", Lang: "shell", Template: curl, Examples: []string{chartArchive}},

		{ID: "helm-push.plugin.configure", Client: ClientHelmPush, Section: "configure", Lang: "shell", Template: plugin},
		{ID: "helm-push.repo.configure", Client: ClientHelmPush, Section: "configure", Lang: "shell", Template: repoAdd("not .Anonymous")},
		{ID: "helm-push.install", Client: ClientHelmPush, Section: "install", Lang: "shell", Template: install, VersionSpec: version, PackageExample: chartExample, Examples: []string{release}},
		{
			ID: "helm-push.publish", Client: ClientHelmPush, Section: "publish", Lang: "shell",
			Template: "helm package " + chartDir + "\nhelm cm-push " + chartArchive + " " + repoName + "\n", Examples: []string{chartDir, chartArchive},
		},
	}
}

package oci

import "github.com/guided-traffic/quader/internal/formats"

// The client IDs (R-OCI-030).
const (
	ClientDocker = "docker"
	ClientPodman = "podman"
	// ClientHelm pulls and installs a Helm chart the registry holds (R-OCI-042); it is offered for a chart, never for an image.
	ClientHelm = "helm"
	// The clients of models (R-OCI-050): Docker Model Runner (`docker model`, the standalone `dmr`), modctl of ModelPack, KitOps' kit
	// and ORAS. A model's commands offer the clients of its packaging (Q-OCI-303).
	ClientDockerModel = "docker-model"
	ClientModctl      = "modctl"
	ClientKit         = "kit"
	ClientORAS        = "oras"
	// ClientWkg pulls and pushes a WebAssembly component or module in the CNCF layout (R-OCI-054, Q-OCI-312).
	ClientWkg = "wkg"
)

// clients are the clients of the format: the Docker CLI with Buildx and Podman, Helm for charts, the four clients of models and wkg for
// WebAssembly.
// Kubernetes pulls with an image pull secret and has no client of its own here. Versions are the majors the e2e suite pins (R-OCI-035,
// R-OCI-052: Model Runner runs there), and for the other model clients the majors their snippets are written for, as Helm's is.
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientDocker, DisplayName: "Docker CLI (with Buildx)", Versions: []string{"28"}},
		{ID: ClientPodman, DisplayName: "Podman", Versions: []string{"5"}},
		{ID: ClientHelm, DisplayName: "Helm", Versions: []string{"3"}},
		{ID: ClientDockerModel, DisplayName: "Docker Model Runner (docker model)", Versions: []string{"1"}},
		{ID: ClientModctl, DisplayName: "modctl", Versions: []string{"0"}},
		{ID: ClientKit, DisplayName: "KitOps (kit)", Versions: []string{"1"}},
		{ID: ClientWkg, DisplayName: "wkg", Versions: []string{"0"}},
		{ID: ClientORAS, DisplayName: "ORAS", Versions: []string{"1"}},
	}
}

// ModelClients are the clients of models, in the order the screens offer them (R-OCI-050).
func ModelClients() []string { return []string{ClientDockerModel, ClientModctl, ClientKit, ClientORAS} }

// loginTarget is what a login command names: "<host>/<projectKey>/<repoKey>", the form an image reference starts with
// (SetupData.ImagePrefix). One spelling serves the login, the pull and the push: Podman and Kubernetes accept the path as the narrower
// scope of a credential; the Docker CLI is not documented to (it is expected to store the credential by the host, so a second login to
// another repository of the same host replaces the first).
const loginTarget = `{{shell .ImagePrefix}}`

// exampleImage is the image the snippets name where the reader names theirs: a name and a tag (R-API-030).
const exampleImage = "myapp:1.0"

// The examples of a build cache's commands (R-OCI-053) and of wkg's (R-OCI-054): the cache's tag, the component and its file.
const (
	exampleCache     = "myapp:buildcache"
	exampleComponent = "mycomponent:0.1.0"
	componentFile    = "component.wasm"
)

// The examples of Helm's snippets: the release a reader names, a chart to install and the chart's directory and package to push.
const (
	helmRelease      = "my-release"
	helmChartExample = "mychart"
	helmChartDir     = "./mychart"
	helmChartPackage = "mychart-0.1.0.tgz"
)

// The examples of the model clients' snippets (R-OCI-050): the model a reader names, the GGUF file Model Runner and ORAS push, the
// Kitfile's folder kit packs and the folder kit unpacks into.
const (
	exampleModel     = "mymodel:1.0"
	modelFile        = "model.gguf"
	modelUnpackDir   = "./model"
	modctlModelfile  = "Modelfile"
	registryHostWord = `{{shell (registryhost .ImagePrefix)}}`
)

// The user name of a login. The token service records it and ignores it (R-OCI-004, INV-8), so the instructions use a fixed one.
const loginUser = "quader"

// SetupTemplates are the client setup snippets of R-OCI-030 and R-UI-018: how to sign a client in (configure), how to pull an
// image through the repository (install) and how to push one (publish; the API renders it for a caller who holds deploy on the publish
// target). A template sees [formats.SetupData] and never a token, so the credential is always a reference to the environment
// variable that the shell expands itself, written in a line that the API drops when the reader asked for snippets without a credential.
//
// The login line reads the token from standard input, never from the command line, so it does not land in the process list or the
// shell history. A repository that is open to anonymous readers (SetupData.RequiresAuth false) needs no login to pull; the snippet
// then is the interactive login, which a client needs only to push, and which asks for the token itself. At a Bastion (SetupData.Bastion)
// such a repository's configure snippets render nothing, and the API drops an empty snippet: a Bastion refuses every push (R-BAS-095),
// so the login would serve nothing a visitor can do there (R-BAS-104, Q-OCI-277).
//
// The image reference is "<host>/<projectKey>/<repoKey>/<name>[:<tag>]" and not the registry URL: the URL carries the "/v2" of the
// protocol, which no image reference has (SetupData.ImagePrefix, Q-OCI-4).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	login := func(tool string) string {
		return `{{if .RequiresAuth}}printf '%s' "` + formats.SetupTokenRef + `" | ` + tool + ` login ` + loginTarget +
			` --username ` + loginUser + ` --password-stdin
{{else if not .Bastion}}` + tool + ` login ` + loginTarget + ` --username ` + loginUser + `
{{end}}`
	}
	pull := func(tool string) string { return tool + " pull " + loginTarget + "/" + formats.SetupPackageRef + "\n" }
	push := func(tool string) string {
		return tool + " tag " + exampleImage + " " + loginTarget + "/" + exampleImage + "\n" + tool + " push " + loginTarget + "/" + exampleImage + "\n"
	}
	// An image pull secret is how Kubernetes signs in; its password is a quader token (R-OCI-004). The server is the image prefix, so
	// the kubelet sends the credential for the images below it only. The token reaches kubectl through a file it reads from standard
	// input, built by the shell's printf (a builtin, so the token is in no argument list), and not through --docker-password, whose value
	// would sit on kubectl's command line. A reader who asked for no credential gets a comment: a secret without one is no secret.
	pullSecret := `{{if .RequiresAuth}}printf '{"auths":{"%s":{"username":"` + loginUser + `","password":"%s"}}}' ` + loginTarget + ` "` + formats.SetupTokenRef + `" | \
  kubectl create secret generic quader-registry --type=kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=/dev/stdin
{{else if not .Bastion}}# An image pull secret holds a credential: ask for the snippet with one.
{{end}}`
	// Helm signs in to the registry's host, not to a path (`helm registry login`), and names a chart by an oci:// reference with its
	// version as a flag of its own (R-OCI-042). The release name is the reader's.
	helmInstall := "helm pull oci://" + loginTarget + "/" + formats.SetupPackageRef + "\n" +
		"helm install " + helmRelease + " oci://" + loginTarget + "/" + formats.SetupPackageRef + "\n"
	helmPush := "helm package " + helmChartDir + "\nhelm push " + helmChartPackage + " oci://" + loginTarget + "\n"
	out := []formats.SetupTemplate{
		{ID: "helm.shell.configure", Client: ClientHelm, Section: "configure", Lang: "shell", Template: hostLogin("helm registry")},
		{ID: "helm.install", Client: ClientHelm, Section: "install", Lang: "shell", Template: helmInstall, VersionSpec: " --version " + formats.SetupVersionRef, PackageExample: helmChartExample, Examples: []string{helmRelease}},
		{ID: "helm.publish", Client: ClientHelm, Section: "publish", Lang: "shell", Template: helmPush, Examples: []string{helmChartDir, helmChartPackage}},
		{ID: "docker.shell.configure", Client: ClientDocker, Section: "configure", Lang: "shell", Template: login("docker")},
		{ID: "docker.kubernetes.configure", Client: ClientDocker, Section: "configure", Lang: "shell", Template: pullSecret},
		{ID: "podman.shell.configure", Client: ClientPodman, Section: "configure", Lang: "shell", Template: login("podman")},

		// The version of an image is its tag, written after a colon; the quoted segments of a shell word join into one reference.
		// Without a package asked for, a pull names the image the push names, so the page has one word for it (Q-UI-802).
		{ID: "docker.install", Client: ClientDocker, Section: "install", Lang: "shell", Template: pull("docker"), VersionSpec: ":" + formats.SetupVersionRef, PackageExample: exampleImage},
		{ID: "podman.install", Client: ClientPodman, Section: "install", Lang: "shell", Template: pull("podman"), VersionSpec: ":" + formats.SetupVersionRef, PackageExample: exampleImage},

		{ID: "docker.publish", Client: ClientDocker, Section: "publish", Lang: "shell", Template: push("docker"), Examples: []string{exampleImage}},
		{
			ID: "docker.buildx.publish", Client: ClientDocker, Section: "publish", Lang: "shell",
			Template: "docker buildx build --platform linux/amd64,linux/arm64 --tag " + loginTarget + "/" + exampleImage + " --push .\n",
			Examples: []string{exampleImage},
		},
		{ID: "podman.publish", Client: ClientPodman, Section: "publish", Lang: "shell", Template: push("podman"), Examples: []string{exampleImage}},
	}
	out = append(out, cacheTemplates()...)
	out = append(out, wkgTemplates()...)
	return append(out, modelTemplates()...)
}

// cacheTemplates are a build cache's commands (R-OCI-053, Q-OCI-311): the forms of the Docker CLI's install for the kind build-cache, which
// a cache's page asks for in place of `docker pull`. Buildx reads the cache, and the second form reads it and writes it back with every
// layer of the build (`mode=max`). No pull: a cache is BuildKit's input, never an image a runtime starts.
func cacheTemplates() []formats.SetupTemplate {
	ref := "type=registry,ref=" + loginTarget + "/" + formats.SetupPackageRef
	tag := ":" + formats.SetupVersionRef
	return []formats.SetupTemplate{
		{
			ID: "docker.cache-from.install", Client: ClientDocker, Section: "install", Lang: "shell", Kind: kindBuildCache,
			Template: "docker buildx build --cache-from " + ref + " .\n", VersionSpec: tag, PackageExample: exampleCache,
		},
		{
			ID: "docker.cache-to.install", Client: ClientDocker, Section: "install", Lang: "shell", Kind: kindBuildCache,
			Template:    "docker buildx build --cache-from " + ref + " --cache-to " + ref + ",mode=max .\n",
			VersionSpec: tag, PackageExample: exampleCache,
		},
	}
}

// wkgTemplates are wkg's snippets (R-OCI-054, Q-OCI-326). wkg has no login: it reads WKG_OCI_USERNAME and WKG_OCI_PASSWORD, else Docker's
// configuration and credential store (wkg v0.16.3, `wkg oci push --help`), so the token reaches it by reference through the variable, on
// no command line and in no file; without a credential the shell asks for it. It pulls a component into a file and pushes one from a file.
func wkgTemplates() []formats.SetupTemplate {
	configure := `{{if .RequiresAuth}}export WKG_OCI_USERNAME=` + loginUser + `
export WKG_OCI_PASSWORD="` + formats.SetupTokenRef + `"
{{else if not .Bastion}}export WKG_OCI_USERNAME=` + loginUser + `
read -rs WKG_OCI_PASSWORD && export WKG_OCI_PASSWORD
{{end}}`
	return []formats.SetupTemplate{
		{ID: "wkg.shell.configure", Client: ClientWkg, Section: "configure", Lang: "shell", Template: configure},
		{
			ID: "wkg.install", Client: ClientWkg, Section: "install", Lang: "shell",
			Template:    "wkg oci pull " + loginTarget + "/" + formats.SetupPackageRef + " -o " + componentFile + "\n",
			VersionSpec: ":" + formats.SetupVersionRef, PackageExample: exampleComponent, Examples: []string{componentFile},
		},
		{
			ID: "wkg.publish", Client: ClientWkg, Section: "publish", Lang: "shell",
			Template: "wkg oci push " + loginTarget + "/" + exampleComponent + " " + componentFile + "\n", Examples: []string{exampleComponent, componentFile},
		},
	}
}

// hostLogin is the login of a client that signs in to the registry's host and not to a path: Helm (`helm registry login`), Model
// Runner, which looks a credential up by the host alone, and kit and oras, whose login names a registry. The token comes on standard
// input; without a credential the login asks for it, and at a Bastion a public repository's renders nothing (as login's).
func hostLogin(tool string) string {
	return `{{if .RequiresAuth}}printf '%s' "` + formats.SetupTokenRef + `" | ` + tool + ` login ` + registryHostWord + ` --username ` + loginUser + ` --password-stdin
{{else if not .Bastion}}` + tool + ` login ` + registryHostWord + ` --username ` + loginUser + `
{{end}}`
}

// modelTemplates are the snippets of the four clients of models (R-OCI-050), each pulling and pushing "<image prefix>/<name>:<tag>":
//
//   - Model Runner signs in through the Docker CLI's login, whose credential file it reads, by the registry's host: it looks a credential
//     up by the exact host, never by a path. A pull goes through the Model Runner daemon; `docker model package --push` pushes from the
//     CLI, and its GGUF path must be absolute. A remote repository bound to a host is also Model Runner's mirror of Docker Hub's names
//     (MODEL_RUNNER_REGISTRY_MIRRORS): only a bound host serves `/v2/` at its root, which a mirror's URL is read as.
//   - modctl's login reads a password from standard input only from a terminal (`--password-stdin` is its default and reads with
//     terminal.ReadPassword), so the token reaches it as a Docker credential file on standard input (`--authfile /dev/stdin`), built by
//     the shell's printf as the Kubernetes pull secret is; without a credential the login asks for it.
//   - kit pulls a ModelKit and unpacks it into a folder; it packs the folder of a Kitfile.
//   - oras pushes a file as an artifact with the empty config.
func modelTemplates() []formats.SetupTemplate {
	ref := loginTarget + "/" + formats.SetupPackageRef
	model := loginTarget + "/" + exampleModel
	modctlLogin := `{{if .RequiresAuth}}printf '{"auths":{"%s":{"username":"` + loginUser + `","password":"%s"}}}' ` + registryHostWord + ` "` +
		formats.SetupTokenRef + `" | modctl login --authfile /dev/stdin ` + registryHostWord + `
{{else if not .Bastion}}modctl login --username ` + loginUser + ` ` + registryHostWord + `
{{end}}`
	tag := ":" + formats.SetupVersionRef
	return []formats.SetupTemplate{
		{ID: "docker-model.shell.configure", Client: ClientDockerModel, Section: "configure", Lang: "shell", Template: hostLogin("docker")},
		{
			ID: "docker-model.mirror.configure", Client: ClientDockerModel, Section: "configure", Lang: "shell", Classes: []formats.Class{formats.Remote},
			Template: "{{if .BoundHost}}export MODEL_RUNNER_REGISTRY_MIRRORS=https://{{shell .BoundHost}}\n{{end}}",
		},
		{ID: "docker-model.install", Client: ClientDockerModel, Section: "install", Lang: "shell", Template: "docker model pull " + ref + "\n", VersionSpec: tag, PackageExample: exampleModel},
		{
			ID: "docker-model.publish", Client: ClientDockerModel, Section: "publish", Lang: "shell",
			Template: `docker model package --gguf "$PWD/` + modelFile + `" --push ` + model + "\n", Examples: []string{modelFile, exampleModel},
		},

		{ID: "modctl.shell.configure", Client: ClientModctl, Section: "configure", Lang: "shell", Template: modctlLogin},
		{ID: "modctl.install", Client: ClientModctl, Section: "install", Lang: "shell", Template: "modctl pull " + ref + "\n", VersionSpec: tag, PackageExample: exampleModel},
		{
			ID: "modctl.publish", Client: ClientModctl, Section: "publish", Lang: "shell",
			Template: "modctl build -f " + modctlModelfile + " -t " + model + " .\nmodctl push " + model + "\n", Examples: []string{modctlModelfile, exampleModel},
		},

		{ID: "kit.shell.configure", Client: ClientKit, Section: "configure", Lang: "shell", Template: hostLogin("kit")},
		{
			ID: "kit.install", Client: ClientKit, Section: "install", Lang: "shell", Template: "kit pull " + ref + "\nkit unpack " + ref + " -d " + modelUnpackDir + "\n",
			VersionSpec: tag, PackageExample: exampleModel, Examples: []string{modelUnpackDir},
		},
		{ID: "kit.publish", Client: ClientKit, Section: "publish", Lang: "shell", Template: "kit pack . -t " + model + "\nkit push " + model + "\n", Examples: []string{exampleModel}},

		{ID: "oras.shell.configure", Client: ClientORAS, Section: "configure", Lang: "shell", Template: hostLogin("oras")},
		{ID: "oras.install", Client: ClientORAS, Section: "install", Lang: "shell", Template: "oras pull " + ref + "\n", VersionSpec: tag, PackageExample: exampleModel},
		{
			ID: "oras.publish", Client: ClientORAS, Section: "publish", Lang: "shell",
			Template: "oras push " + model + " ./" + modelFile + "\n", Examples: []string{exampleModel, modelFile},
		},
	}
}

// optionNames are the client options a template spells although their names contain "password" (kit check 8): the name of the option,
// never a value.
func optionNames() []string { return []string{"--password-stdin", `"password"`, "WKG_OCI_PASSWORD"} }

package ollama

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// exampleModel is the model the snippets write where the reader writes their own, and exampleTag its tag; exampleLocal is a model the
// Ollama server holds that a push copies under the repository's host, and exampleProxy a proxy's address.
const (
	exampleModel = "team/llama3.2"
	exampleTag   = "3b"
	exampleLocal = "llama3.2:3b"
	exampleProxy = "http://proxy.example.com:3128"
)

// unboundNote is what the install snippet says of a repository the endpoint of the page binds to no host (R-OLL-019): Ollama reads a
// registry only at the root of a host, the one a model's name starts with (Q-OLL-2), so there is no command to show; the note names the
// value an administrator adds, and that a remote or a virtual repository with a remote member fills its cache only on an endpoint with
// cacheFill: true, which a further endpoint is not by default (endpoints.md R-EP-019). Its lines are short: a window of the page is narrow.
const unboundNote = `{{if not .BoundHost}}# No host is bound to this repository, and Ollama reads a registry only
# at the root of a host. An administrator binds one in the installation's
# values, endpoints.<name>.hostRoots:
#   ollama.example.com: {{if .Repository}}{{.Repository}}{{else}}<project>/<repository>{{end}}
# A remote, or a virtual repository with a remote member, fetches a model
# it lacks only with cacheFill: true there (a further endpoint has false).
{{end}}`

// keyTemplate says where the Ollama server's public key lives, which the user registers once per server (R-OLL-019, R-UI-284): a private
// repository and every push need it. It is the key of the server process, not of the person who types `ollama`; a reader without a
// session has nowhere to register it.
const keyTemplate = `{{if and .BoundHost (not .Anonymous)}}# A private repository and every push need the Ollama server's key: add
# the line this prints under User settings, Ollama keys, once per server.
cat /usr/share/ollama/.ollama/id_ed25519.pub   # Linux service
cat ~/.ollama/id_ed25519.pub                   # macOS
# Windows: C:\Users\<username>\.ollama\id_ed25519.pub
{{end}}`

// proxyTemplate is shown when the bound host resolves to an address that is not public (R-OLL-019): Ollama reads a model's files from such
// a host only through a proxy of the server process.
const proxyTemplate = `{{if and .BoundHost .BoundHostPrivate}}# {{.BoundHost}} resolves to a private address: Ollama reads a model's
# files from it only through a proxy. Give the Ollama server HTTPS_PROXY,
# keep {{.BoundHost}} out of NO_PROXY, and restart it.
sudo systemctl edit ollama.service   # Linux: add under [Service]
#   Environment="HTTPS_PROXY=` + exampleProxy + `"
launchctl setenv HTTPS_PROXY ` + exampleProxy + `   # macOS, then restart Ollama
{{end}}`

// pullTemplate pulls a model by its name on the bound host (R-OLL-001): "<host>/<namespace>/<model>:<tag>".
const pullTemplate = `{{if .BoundHost}}ollama pull {{.BoundHost}}/` + formats.SetupPackageRef + "\n{{end}}" + unboundNote

// pushTemplate copies a model the Ollama server holds under the repository's host and pushes it (R-OLL-008, R-OLL-009).
const pushTemplate = `{{if .BoundHost}}ollama cp ` + exampleLocal + ` {{.BoundHost}}/` + exampleModel + ":" + exampleTag + `
ollama push {{.BoundHost}}/` + exampleModel + ":" + exampleTag + `
{{end}}`

// SetupTemplates are the snippets of the client ollama (R-OLL-019): the server's key and, for a host at a private address, its proxy;
// the pull; the push.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	return []formats.SetupTemplate{
		{ID: "ollama.key.configure", Client: ClientOllama, Section: "configure", Lang: "shell", Template: keyTemplate},
		{ID: "ollama.proxy.configure", Client: ClientOllama, Section: "configure", Lang: "shell", Template: proxyTemplate, Examples: []string{exampleProxy}},
		{
			ID: "ollama.install", Client: ClientOllama, Section: "install", Lang: "shell", Template: pullTemplate,
			VersionSpec: ":" + formats.SetupVersionRef, PackageExample: exampleModel + ":" + exampleTag,
		},
		{ID: "ollama.publish", Client: ClientOllama, Section: "publish", Lang: "shell", Template: pushTemplate, Examples: []string{exampleLocal, exampleModel}},
	}
}

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the client ollama (api-and-ui.md R-UI-049, R-OLL-019): what the repository is, the host a model's name starts
// with and its proxy, the server's key, the pull, the push and the answers Ollama may print.
func (f *Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "ollama.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "ollama.configure", Topic: formats.GuideConfigure, Title: "Name the registry's host in a model's name", Markdown: guideText("configure")},
		{ID: "ollama.authenticate", Topic: formats.GuideAuthenticate, Title: "Register the Ollama server's key", Markdown: guideText("authenticate")},
		{ID: "ollama.install", Topic: formats.GuideInstall, Title: "Pull a model", Markdown: guideText("install")},
		{ID: "ollama.publish", Topic: formats.GuidePublish, Title: "Push a model", Classes: []formats.Class{formats.Local}, Markdown: guideText("publish")},
		{ID: "ollama.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
	}
}

// guideText is the template of one section; a missing file is a defect of the build, which the kit reports as a required topic that
// says nothing.
func guideText(name string) string {
	b, err := guideFiles.ReadFile("guide/" + name + ".md")
	if err != nil {
		return ""
	}
	return string(b)
}

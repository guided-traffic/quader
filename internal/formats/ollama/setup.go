package ollama

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// exampleModel is the model the snippets write where the reader writes their own, and exampleTag its tag.
const (
	exampleModel = "team/llama3.2"
	exampleTag   = "3b"
)

// unboundNote is what a snippet says of a repository the endpoint of the page binds to no host: Ollama reads a registry only at the
// root of a host, the one a model's name starts with (Q-OLL-2). Its lines are short: a window of the page is narrow.
const unboundNote = `{{if not .BoundHost}}# No host is bound to this repository. Ollama reads a registry at the
# root of the host a model's name starts with: an operator binds one to
# this repository in endpoints.<name>.hostRoots of the installation's values.
{{end}}`

// configureTemplate says what Ollama needs: nothing but the host in the model's name. It has no registry setting and no file to write.
const configureTemplate = `{{if .BoundHost}}# Ollama has no registry setting: a model's name starts with the host
# of its registry, {{.BoundHost}}.
{{end}}` + unboundNote

// pullTemplate pulls a model by its name on the bound host (R-OLL-001): "<host>/<namespace>/<model>:<tag>".
const pullTemplate = `{{if .BoundHost}}ollama pull {{.BoundHost}}/` + formats.SetupPackageRef + "\n{{end}}" + unboundNote

// SetupTemplates are the snippets of the client ollama: the host a model's name starts with, and the pull.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	return []formats.SetupTemplate{
		{ID: "ollama.host.configure", Client: ClientOllama, Section: "configure", Lang: "shell", Template: configureTemplate},
		{
			ID: "ollama.install", Client: ClientOllama, Section: "install", Lang: "shell", Template: pullTemplate,
			VersionSpec: ":" + formats.SetupVersionRef, PackageExample: exampleModel,
		},
	}
}

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the client ollama (api-and-ui.md R-UI-049): what the repository is, the host a model's name starts with, the
// credential, the pull and the answers Ollama may print.
func (f *Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "ollama.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "ollama.configure", Topic: formats.GuideConfigure, Title: "Name the registry's host in a model's name", Markdown: guideText("configure")},
		{ID: "ollama.authenticate", Topic: formats.GuideAuthenticate, Title: "Sign in with Ollama", Markdown: guideText("authenticate")},
		{ID: "ollama.install", Topic: formats.GuideInstall, Title: "Pull a model", Markdown: guideText("install")},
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

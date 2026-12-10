package terraform

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// credentialsBlock is the configure snippet of both clients (R-TF-009): the credentials block of the CLI configuration file for the host
// of the repository's address, which a host bound to the repository answers on. A repository that answers anonymously needs none.
//
//nolint:gosec // a template that names the variable ${QUADER_TOKEN}, not a credential
const credentialsBlock = `{{if .RequiresAuth}}credentials "{{hostname .RegistryURL}}" {
  token = "${QUADER_TOKEN}"
}
{{else}}# {{hostname .RegistryURL}} answers without a credential: no credentials block is needed.
{{end}}`

// SetupTemplates are the snippets of the clients terraform and tofu (R-TF-012): the credentials block of the CLI configuration file and
// the init that installs what a configuration names.
func (Format) SetupTemplates() []formats.SetupTemplate {
	return []formats.SetupTemplate{
		{ID: "terraformrc.configure", Client: ClientTerraform, Section: "configure", Lang: "text", File: "~/.terraformrc", Template: credentialsBlock},
		{ID: "terraform.install", Client: ClientTerraform, Section: "install", Lang: "shell", Template: "terraform init\n"},
		{ID: "tofurc.configure", Client: ClientTofu, Section: "configure", Lang: "text", File: "~/.tofurc", Template: credentialsBlock},
		{ID: "tofu.install", Client: ClientTofu, Section: "install", Lang: "shell", Template: "tofu init\n"},
	}
}

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of both clients (R-TF-012, api-and-ui.md R-UI-049): what the repository is, the host a module address names, the
// token, the init, the publish and the answers a client may meet.
func (Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "terraform.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "terraform.configure", Topic: formats.GuideConfigure, Title: "Name the registry's host in a module address", Markdown: guideText("configure")},
		{ID: "terraform.authenticate", Topic: formats.GuideAuthenticate, Title: "Give Terraform a token", Markdown: guideText("authenticate")},
		{ID: "terraform.install", Topic: formats.GuideInstall, Title: "Install a module", Markdown: guideText("install")},
		{ID: "terraform.publish", Topic: formats.GuidePublish, Title: "Publish a module", Markdown: guideText("publish"), Classes: []formats.Class{formats.Local}},
		{ID: "terraform.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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

package huggingface

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// SetupTemplates are the snippets of R-HF-013 (Q-HF-13): the endpoint and the token in the environment, and one download. huggingface_hub
// reads HF_ENDPOINT and drops a trailing slash, llama.cpp reads MODEL_ENDPOINT before HF_ENDPOINT and adds one where it lacks it, so
// either form works. huggingface_hub sends HF_TOKEN as a Bearer token; llama.cpp sends it only in the Hub's own form (hf_ and letters
// and digits) and drops a Quader token (H-3068). The snippet writes the token only for a repository that is not anonymously readable.
func (Format) SetupTemplates() []formats.SetupTemplate {
	const token = `{{if .RequiresAuth}}export HF_TOKEN=` + formats.SetupTokenRef + `
{{end}}`
	return []formats.SetupTemplate{
		{
			ID: "hf.env.configure", Client: ClientHF, Section: "configure", Lang: "shell",
			Template: "export HF_ENDPOINT={{shell (trimslash .RegistryURL)}}\n" + token,
		},
		{
			ID: "hf.install", Client: ClientHF, Section: "install", Lang: "shell",
			Template: "hf download " + formats.SetupPackageRef + "\n", VersionSpec: " --revision " + formats.SetupVersionRef,
			PackageExample: exampleModel,
		},
		{
			ID: "llama.cpp.env.configure", Client: ClientLlamaCpp, Section: "configure", Lang: "shell",
			Template: "export MODEL_ENDPOINT={{shell .RegistryURL}}\n" + token,
		},
		{
			// llama.cpp loads the commit the default branch names; it has no way to name another, so a version of the request is said
			// in a comment, not passed.
			ID: "llama.cpp.install", Client: ClientLlamaCpp, Section: "install", Lang: "shell",
			Template: "llama-cli -hf " + formats.SetupPackageRef + "\n", VersionSpec: "  # llama.cpp loads what main names now, not " + formats.SetupVersionRef,
			PackageExample: exampleGGUFModel,
		},
	}
}

// The example models of the snippets: a small model of safetensors files, and one of GGUF files that llama.cpp loads.
const (
	exampleModel     = "Qwen/Qwen2.5-0.5B-Instruct"
	exampleGGUFModel = "Qwen/Qwen2.5-0.5B-Instruct-GGUF"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of a remote Hugging Face repository (R-HF-013, api-and-ui.md R-UI-049): what it holds and how it reads the Hub, the
// two variables, the token, a download with each client, and the answers a client may meet.
func (Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "huggingface.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "huggingface.configure", Topic: formats.GuideConfigure, Title: "Point the clients at Quader", Markdown: guideText("configure")},
		{ID: "huggingface.authenticate", Topic: formats.GuideAuthenticate, Title: "Sign the clients in", Markdown: guideText("authenticate")},
		{ID: "huggingface.install", Topic: formats.GuideInstall, Title: "Download a model", Markdown: guideText("install")},
		{ID: "huggingface.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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

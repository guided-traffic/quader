package huggingface

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// SetupTemplates are the snippets of R-HF-013 (Q-HF-13) and R-HF-037: the endpoint and the token in the environment, one download, and
// for a local or a virtual repository one upload of a folder. A remote's download names a model of the Hub, a local or a virtual
// repository's a model of its own, the one the upload writes (Q-HF-121). huggingface_hub reads HF_ENDPOINT and drops a trailing slash,
// llama.cpp reads MODEL_ENDPOINT before HF_ENDPOINT and adds one where it lacks it, so either form works. The configure snippet writes the token
// only for a repository that is not anonymously readable; the upload writes it where the configure snippet did not, since every upload
// needs it. hf upload sends a file by Xet when hf_xet is installed and by LFS otherwise; both need nothing set (the guide's publish).
func (Format) SetupTemplates() []formats.SetupTemplate {
	writable := []formats.Class{formats.Local, formats.Virtual}
	remote := []formats.Class{formats.Remote}
	hfInstall, hfVersion := "hf download "+formats.SetupPackageRef+"\n", " --revision "+formats.SetupVersionRef
	// llama.cpp loads the commit the default branch names; it has no way to name another, so a version of the request is said in a
	// comment, not passed.
	llamaInstall, llamaVersion := "llama-cli -hf "+formats.SetupPackageRef+"\n", "  # llama.cpp loads what main names now, not "+formats.SetupVersionRef
	return []formats.SetupTemplate{
		{
			ID: "hf.env.configure", Client: ClientHF, Section: "configure", Lang: "shell",
			Template: "export HF_ENDPOINT={{shell (trimslash .RegistryURL)}}\n" + hubToken,
		},
		{
			ID: "hf.install", Client: ClientHF, Section: "install", Lang: "shell", Classes: remote,
			Template: hfInstall, VersionSpec: hfVersion, PackageExample: exampleModel,
		},
		{
			ID: "hf.local.install", Client: ClientHF, Section: "install", Lang: "shell", Classes: writable,
			Template: hfInstall, VersionSpec: hfVersion, PackageExample: exampleUpload,
		},
		{
			ID: "hf.publish", Client: ClientHF, Section: "publish", Lang: "shell", Classes: writable,
			Template: `{{if and (not .RequiresAuth) (not .Anonymous)}}` + hubTokenLine + `{{end}}hf upload ` + exampleUpload + " " + exampleFolder + "\n",
			Examples: []string{exampleUpload, exampleFolder},
		},
		{
			ID: "llama.cpp.env.configure", Client: ClientLlamaCpp, Section: "configure", Lang: "shell",
			Template: "export MODEL_ENDPOINT={{shell .RegistryURL}}\n" + hubToken,
		},
		{
			ID: "llama.cpp.install", Client: ClientLlamaCpp, Section: "install", Lang: "shell", Classes: remote,
			Template: llamaInstall, VersionSpec: llamaVersion, PackageExample: exampleGGUFModel,
		},
		{
			ID: "llama.cpp.local.install", Client: ClientLlamaCpp, Section: "install", Lang: "shell", Classes: writable,
			Template: llamaInstall, VersionSpec: llamaVersion, PackageExample: exampleLocalGGUF,
		},
	}
}

// hubToken is the token line of the snippets: HF_TOKEN holds the token in the Hub's spelling, hf_qdr<type><rest>, the token with its two
// underscores dropped and hf_ before it (R-HF-009, ADR-368). llama.cpp sends a token only in the Hub's own form (hf_ and letters and
// digits) and drops any other; huggingface_hub sends either as a Bearer token, and every route of the format reads both. printf and tr
// make it in sh, bash and zsh alike.
const hubToken = `{{if .RequiresAuth}}` + hubTokenLine + `{{end}}`

// hubTokenLine sets HF_TOKEN from the token reference.
const hubTokenLine = `export HF_TOKEN="hf_$(printf %s "` + formats.SetupTokenRef + `" | tr -d _)"
`

// The example models of the snippets: a remote's small model of the Hub of safetensors files, and one of GGUF files that llama.cpp
// loads; the model and the folder of an upload, which the reader replaces with theirs and a local or a virtual repository's download
// names; and a model of GGUF files of such a repository.
const (
	exampleModel     = "Qwen/Qwen2.5-0.5B-Instruct"
	exampleGGUFModel = "Qwen/Qwen2.5-0.5B-Instruct-GGUF"
	exampleUpload    = "acme/my-model"
	exampleFolder    = "./my-model"
	exampleLocalGGUF = "acme/my-model-GGUF"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of a Hugging Face repository (R-HF-013, R-HF-037, api-and-ui.md R-UI-049): what it holds (a remote's cache of the
// Hub, a local repository's commits, a virtual repository's members, by the class in "what"), the two variables, the token, a download
// with each client, an upload with hf into a local or a virtual repository by either way a file travels, and the answers a client may
// meet.
func (Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "huggingface.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "huggingface.configure", Topic: formats.GuideConfigure, Title: "Point the clients at Quader", Markdown: guideText("configure")},
		{ID: "huggingface.authenticate", Topic: formats.GuideAuthenticate, Title: "Sign the clients in", Markdown: guideText("authenticate")},
		{ID: "huggingface.install", Topic: formats.GuideInstall, Title: "Download a model", Markdown: guideText("install")},
		{
			ID: "huggingface.publish", Topic: formats.GuidePublish, Title: "Upload a model", Classes: []formats.Class{formats.Local, formats.Virtual},
			Clients: []string{ClientHF}, Markdown: guideText("publish"),
		},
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

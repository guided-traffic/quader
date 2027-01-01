package huggingface

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// SetupTemplates are the snippets of R-HF-013 (Q-HF-13), R-HF-037 and R-HF-050: the endpoint and the token in the environment, one
// download, and for a local or a virtual repository one upload. A remote's download names a model or a dataset of the Hub, a local or a
// virtual repository's one of its own, the one the upload writes (Q-HF-121). huggingface_hub reads HF_ENDPOINT and drops a trailing
// slash, datasets keeps one and adds /datasets/… to it, llama.cpp reads MODEL_ENDPOINT before HF_ENDPOINT and adds a slash where it lacks
// one, so HF_ENDPOINT is written without one. The configure snippet writes the token only for a repository that is not anonymously
// readable; an upload writes it where the configure snippet did not, since every upload needs it. hf upload sends a file by Xet when
// hf_xet is installed and by LFS otherwise; both need nothing set (the guide's publish).
//
// A version's commands name a dataset by its Hub ID with the kind KindDataset (Q-HF-152): the web reads the kind from the package name
// (Q-HF-145), hf downloads it with --repo-type dataset, and datasets loads it as it loads a dataset on the setup page, where no kind is
// named; llama.cpp has no dataset's template, so it offers nothing for a dataset.
func (Format) SetupTemplates() []formats.SetupTemplate {
	writable := []formats.Class{formats.Local, formats.Virtual}
	remote := []formats.Class{formats.Remote}
	hfInstall, hfVersion := "hf download "+formats.SetupPackageRef+"\n", " --revision "+formats.SetupVersionRef
	hfDataset := "hf download --repo-type dataset " + formats.SetupPackageRef + "\n"
	// load_dataset takes the revision as a keyword after the ID: the version's text closes the ID's string and opens the revision's.
	loadInstall := "from datasets import load_dataset\ndataset = load_dataset(\"" + formats.SetupPackageRef + "\")\n"
	loadVersion := `", revision="` + formats.SetupVersionRef
	// llama.cpp loads the commit the default branch names; it has no way to name another, so a version of the request is said in a
	// comment, not passed.
	llamaInstall, llamaVersion := "llama-cli -hf "+formats.SetupPackageRef+"\n", "  # llama.cpp loads what main names now, not "+formats.SetupVersionRef
	install := func(id, client, template, version, kind string, classes []formats.Class, example string) formats.SetupTemplate {
		lang, file, fileIs := "shell", "", formats.FileContent("")
		if client == ClientDatasets {
			// Lines of Python with the ID and the revision inside its strings, which take plain values only (api-and-ui.md R-API-030; an ID
			// and a commit are): a script's file, which the web shows as a file in Python's colours, not as a command after a shell's prompt.
			lang, file, fileIs = "python", exampleLoadScript, formats.FileWhole
		}
		return formats.SetupTemplate{
			ID: id, Client: client, Section: "install", Lang: lang, File: file, FileIs: fileIs, Classes: classes, Kind: kind,
			Template: template, VersionSpec: version, PackageExample: example,
		}
	}
	return []formats.SetupTemplate{
		{
			ID: "hf.env.configure", Client: ClientHF, Section: "configure", Lang: "shell",
			Template: hubEndpoint + hubToken,
		},
		install("hf.install", ClientHF, hfInstall, hfVersion, "", remote, exampleModel),
		install("hf.local.install", ClientHF, hfInstall, hfVersion, "", writable, exampleUpload),
		install("hf.dataset.install", ClientHF, hfDataset, hfVersion, KindDataset, remote, exampleHubDataset),
		install("hf.dataset.local.install", ClientHF, hfDataset, hfVersion, KindDataset, writable, exampleDataset),
		{
			ID: "hf.publish", Client: ClientHF, Section: "publish", Lang: "shell", Classes: writable,
			Template: uploadToken + "hf upload " + exampleUpload + " " + exampleFolder + "\n",
			Examples: []string{exampleUpload, exampleFolder},
		},
		{
			ID: "datasets.env.configure", Client: ClientDatasets, Section: "configure", Lang: "shell",
			Template: hubEndpoint + hubToken,
		},
		install("datasets.install", ClientDatasets, loadInstall, loadVersion, "", remote, exampleHubDataset),
		install("datasets.local.install", ClientDatasets, loadInstall, loadVersion, "", writable, exampleDataset),
		install("datasets.dataset.install", ClientDatasets, loadInstall, loadVersion, KindDataset, remote, exampleHubDataset),
		install("datasets.dataset.local.install", ClientDatasets, loadInstall, loadVersion, KindDataset, writable, exampleDataset),
		// push_to_hub reads the token from the environment Python runs in: a line of the shell where the configure snippet wrote none,
		// nothing where it did (the API leaves an empty snippet out), then the upload in Python.
		{ID: "datasets.token.publish", Client: ClientDatasets, Section: "publish", Lang: "shell", Classes: writable, Template: uploadToken},
		{
			ID: "datasets.publish", Client: ClientDatasets, Section: "publish", Lang: "python", File: examplePushScript, FileIs: formats.FileWhole, Classes: writable,
			Template: "from datasets import load_dataset\ndataset = load_dataset(\"csv\", data_files=\"" + exampleDataFile + "\")\n" +
				"dataset.push_to_hub(\"" + exampleDataset + "\")\n",
			Examples: []string{exampleDataFile, exampleDataset},
		},
		{
			ID: "llama.cpp.env.configure", Client: ClientLlamaCpp, Section: "configure", Lang: "shell",
			Template: "export MODEL_ENDPOINT={{shell .RegistryURL}}\n" + hubToken,
		},
		install("llama.cpp.install", ClientLlamaCpp, llamaInstall, llamaVersion, "", remote, exampleGGUFModel),
		install("llama.cpp.local.install", ClientLlamaCpp, llamaInstall, llamaVersion, "", writable, exampleLocalGGUF),
	}
}

// KindDataset is the kind of package of a dataset's install templates (formats.SetupTemplate.Kind, R-HF-050, Q-HF-152).
const KindDataset = "dataset"

// hubEndpoint is the endpoint line of hf's and datasets' snippets: the address without its trailing slash, which datasets would keep.
const hubEndpoint = "export HF_ENDPOINT={{shell (trimslash .RegistryURL)}}\n"

// uploadToken is the token line of an upload where the configure snippet wrote none: a repository open to anonymous readers, read by
// a reader who has a credential.
const uploadToken = `{{if and (not .RequiresAuth) (not .Anonymous)}}` + hubTokenLine + `{{end}}`

// hubToken is the token line of the snippets: HF_TOKEN holds the token in the Hub's spelling, hf_qdr<type><rest>, the token with its two
// underscores dropped and hf_ before it (R-HF-009, ADR-368). llama.cpp sends a token only in the Hub's own form (hf_ and letters and
// digits) and drops any other; huggingface_hub sends either as a Bearer token, and every route of the format reads both. printf and tr
// make it in sh, bash and zsh alike.
const hubToken = `{{if .RequiresAuth}}` + hubTokenLine + `{{end}}`

// hubTokenLine sets HF_TOKEN from the token reference.
const hubTokenLine = `export HF_TOKEN="hf_$(printf %s "` + formats.SetupTokenRef + `" | tr -d _)"
`

// The examples of the snippets: a remote's small model of the Hub of safetensors files, one of GGUF files that llama.cpp loads, and a
// dataset of the Hub; the model and the folder of an upload, which the reader replaces with theirs and a local or a virtual repository's
// download names; a model of GGUF files of such a repository; its dataset with the file push_to_hub's example reads; and the names of
// the two Python scripts, the one that loads a dataset and the one that uploads it.
const (
	exampleModel      = "Qwen/Qwen2.5-0.5B-Instruct"
	exampleGGUFModel  = "Qwen/Qwen2.5-0.5B-Instruct-GGUF"
	exampleHubDataset = "stanfordnlp/imdb"
	exampleUpload     = "acme/my-model"
	exampleFolder     = "./my-model"
	exampleLocalGGUF  = "acme/my-model-GGUF"
	exampleDataset    = "acme/my-dataset"
	exampleDataFile   = "tickets.csv"
	exampleLoadScript = "load_data.py"
	examplePushScript = "push_data.py"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of a Hugging Face repository (R-HF-013, R-HF-037, R-HF-050, api-and-ui.md R-UI-049): what it holds (a remote's
// cache of the Hub, a local repository's commits, a virtual repository's members, by the class in "what"), models and datasets alike, the
// two variables, the token, a download with each client, an upload with hf or datasets into a local or a virtual repository by either way
// a file travels, and the answers a client may meet, the requests of datasets that do not reach Quader among them (H-4300, H-4301).
func (Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "huggingface.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "huggingface.configure", Topic: formats.GuideConfigure, Title: "Point the clients at Quader", Markdown: guideText("configure")},
		{ID: "huggingface.authenticate", Topic: formats.GuideAuthenticate, Title: "Sign the clients in", Markdown: guideText("authenticate")},
		{ID: "huggingface.install", Topic: formats.GuideInstall, Title: "Download a model or a dataset", Markdown: guideText("install")},
		{
			ID: "huggingface.publish", Topic: formats.GuidePublish, Title: "Upload a model or a dataset", Classes: []formats.Class{formats.Local, formats.Virtual},
			Clients: []string{ClientHF, ClientDatasets}, Markdown: guideText("publish"),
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

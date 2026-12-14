package huggingface

import (
	"bytes"
	"maps"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// The models the install snippets name: a remote's of the Hub, a local or a virtual repository's of its own (Q-HF-121).
var (
	hubModels = map[string]string{"hf.install": exampleModel, "llama.cpp.install": exampleGGUFModel}
	ownModels = map[string]string{"hf.local.install": "acme/my-model", "llama.cpp.local.install": "acme/my-model-GGUF"}
)

// renderSetup runs a template with the identity quoting functions of the API and the real address functions.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": id, "schemeless": id, "registryhost": id, "hostname": id,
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

// TestR_HF_037_TheUploadSnippetOfALocalAndAVirtualRepository renders the snippets of each class (R-HF-013, R-HF-037): every class
// configures HF_ENDPOINT and downloads with hf download, a remote a model of the Hub, a local and a virtual repository the model the upload
// writes, as llama.cpp does (Q-HF-121); a local and a virtual repository also show hf upload of a folder, with the
// token line where the configure snippet wrote none (a repository open to anonymous readers) and without one for a reader without a
// credential; a remote shows no upload. The guide's publish section of a local and of a virtual repository names both ways a file travels,
// HF_HUB_DISABLE_XET=1 for LFS and nothing to set for Xet, and a remote's guide has none. Strings, milliseconds.
func TestR_HF_037_TheUploadSnippetOfALocalAndAVirtualRepository(t *testing.T) {
	const repoURL = "https://quader.example.com/api/huggingface/ml/models/"
	token := `export HF_TOKEN="hf_$(printf %s "` + formats.SetupTokenRef + `" | tr -d _)"` + "\n"
	upload := "hf upload acme/my-model ./my-model\n"
	for _, c := range []struct {
		name               string
		class              formats.Class
		requires, anon     bool
		configure, publish string
		install            map[string]string
	}{
		{"a private local", formats.Local, true, false, "export HF_ENDPOINT=" + strings.TrimSuffix(repoURL, "/") + "\n" + token, upload, ownModels},
		{"a public local", formats.Local, false, false, "export HF_ENDPOINT=" + strings.TrimSuffix(repoURL, "/") + "\n", token + upload, ownModels},
		{"a public virtual, read anonymously", formats.Virtual, false, true, "export HF_ENDPOINT=" + strings.TrimSuffix(repoURL, "/") + "\n", upload, ownModels},
		{"a private remote", formats.Remote, true, false, "export HF_ENDPOINT=" + strings.TrimSuffix(repoURL, "/") + "\n" + token, "", hubModels},
	} {
		got := map[string]string{}
		examples := map[string]string{}
		for _, tpl := range formats.SetupTemplatesOf(Format{}, c.class) {
			got[tpl.ID] = renderSetup(t, tpl, formats.SetupData{RegistryURL: repoURL, RequiresAuth: c.requires, Anonymous: c.anon})
			if tpl.Section == "install" {
				examples[tpl.ID] = tpl.PackageExample
			}
		}
		if !maps.Equal(examples, c.install) {
			t.Errorf("%s: the install snippets' models %v, want %v", c.name, examples, c.install)
		}
		if got["hf.env.configure"] != c.configure {
			t.Errorf("%s: configure %q, want %q", c.name, got["hf.env.configure"], c.configure)
		}
		if got["hf.publish"] != c.publish {
			t.Errorf("%s: publish %q, want %q", c.name, got["hf.publish"], c.publish)
		}
		for id := range c.install {
			want := "hf download <package>\n"
			if strings.HasPrefix(id, "llama.cpp.") {
				want = "llama-cli -hf <package>\n"
			}
			if got[id] != want {
				t.Errorf("%s: %s %q, want %q", c.name, id, got[id], want)
			}
		}
	}
	for _, class := range []formats.Class{formats.Local, formats.Virtual, formats.Remote} {
		var publish string
		for _, s := range (Format{}).Guide() {
			if s.Topic != formats.GuidePublish || !s.AppliesTo(class, ClientHF) {
				continue
			}
			text, err := formats.ExecuteGuide(s, formats.GuideData{SetupData: formats.SetupData{RegistryURL: repoURL}, Class: class, Client: ClientHF})
			if err != nil {
				t.Fatal(err)
			}
			publish += text
		}
		switch {
		case class == formats.Remote && publish != "":
			t.Errorf("a remote's guide says how to upload: %q", publish)
		case class != formats.Remote && (!strings.Contains(publish, "HF_HUB_DISABLE_XET=1") || !strings.Contains(publish, "neither needs a setting") ||
			!strings.Contains(publish, "| Xet |") || !strings.Contains(publish, "| LFS |") || !strings.Contains(publish, "**Upload files**")):
			t.Errorf("the %s guide's publish names not both ways a file travels: %q", class, publish)
		}
	}
}

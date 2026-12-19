package huggingface

import (
	"bytes"
	"maps"
	"slices"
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
			if tpl.Section == "install" && tpl.Kind == "" && tpl.Client != ClientDatasets { // a model's; R-HF-050 has the datasets'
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

// pushTemplate is the template of push_to_hub's upload in a class, if the class has one.
func pushTemplate(class formats.Class) (formats.SetupTemplate, bool) {
	for _, tpl := range formats.SetupTemplatesOf(Format{}, class) {
		if tpl.ID == "datasets.publish" {
			return tpl, true
		}
	}
	return formats.SetupTemplate{}, false
}

// TestR_HF_050_TheSnippetsOfDatasetsInEveryClass renders the client datasets and the dataset's templates of every class (R-HF-050,
// Q-HF-146, Q-HF-152): datasets configures HF_ENDPOINT without a trailing slash and the token as hf does; on the setup page, which names no
// kind, it loads a dataset of the Hub from a remote and acme/my-dataset from a local or a virtual repository, and publishes with
// push_to_hub there, the token's line where the configure snippet wrote none; the kind dataset gives hf's download with --repo-type
// dataset and datasets' load, a version as load_dataset's revision, and nothing of llama.cpp. The guide names a dataset's download in
// every class, its upload where there is one, the dataset viewer's requests of H-4300 and H-4301, and the convert ref a remote alone has.
// The lines of Python are a script's file in the language python (load_data.py, push_data.py), which the web shows as a file in
// Python's colours, not after a shell's prompt.
// Strings, milliseconds.
func TestR_HF_050_TheSnippetsOfDatasetsInEveryClass(t *testing.T) {
	const repoURL = "https://quader.example.com/api/huggingface/ml/data/"
	endpoint := "export HF_ENDPOINT=" + strings.TrimSuffix(repoURL, "/") + "\n"
	token := `export HF_TOKEN="hf_$(printf %s "` + formats.SetupTokenRef + `" | tr -d _)"` + "\n"
	load := "from datasets import load_dataset\ndataset = load_dataset(\"<package>\")\n"
	push := "from datasets import load_dataset\ndataset = load_dataset(\"csv\", data_files=\"tickets.csv\")\ndataset.push_to_hub(\"acme/my-dataset\")\n"
	for _, c := range []struct {
		name           string
		class          formats.Class
		requires, anon bool
		example        string
		configure      string
		publish        []string // datasets.token.publish, datasets.publish
	}{
		{"a private remote", formats.Remote, true, false, "stanfordnlp/imdb", endpoint + token, nil},
		{"a private local", formats.Local, true, false, "acme/my-dataset", endpoint + token, []string{"", push}},
		{"a public local", formats.Local, false, false, "acme/my-dataset", endpoint, []string{token, push}},
		{"a public virtual, read anonymously", formats.Virtual, false, true, "acme/my-dataset", endpoint, []string{"", push}},
	} {
		got := map[string]string{}
		byKind := map[string]map[string]formats.SetupTemplate{}
		for _, tpl := range formats.SetupTemplatesOf(Format{}, c.class) {
			got[tpl.ID] = renderSetup(t, tpl, formats.SetupData{RegistryURL: repoURL, RequiresAuth: c.requires, Anonymous: c.anon})
			if tpl.Section == "install" {
				if byKind[tpl.Kind] == nil {
					byKind[tpl.Kind] = map[string]formats.SetupTemplate{}
				}
				byKind[tpl.Kind][tpl.Client] = tpl
			}
		}
		if got["datasets.env.configure"] != c.configure || got["hf.env.configure"] != c.configure {
			t.Errorf("%s: configure %q and hf's %q, want %q", c.name, got["datasets.env.configure"], got["hf.env.configure"], c.configure)
		}
		if plain := byKind[""][ClientDatasets]; got[plain.ID] != load || plain.PackageExample != c.example || plain.Lang != "python" ||
			plain.File != "load_data.py" {
			t.Errorf("%s: the setup page's load %q of %q (%s, file %q)", c.name, got[plain.ID], plain.PackageExample, plain.Lang, plain.File)
		}
		dataset := byKind[KindDataset]
		if len(dataset) != 2 || dataset[ClientLlamaCpp].ID != "" {
			t.Errorf("%s: the dataset's install templates are %v, want hf's and datasets'", c.name, dataset)
		}
		for client, want := range map[string]string{
			ClientHF:       "hf download --repo-type dataset acme/tickets --revision " + refExampleCommit + "\n",
			ClientDatasets: "from datasets import load_dataset\ndataset = load_dataset(\"acme/tickets\", revision=\"" + refExampleCommit + "\")\n",
		} {
			tpl := dataset[client]
			// What the API writes for a version of the package (substitutePackage): the ID, then the version as the template attaches it.
			spec := "acme/tickets" + strings.ReplaceAll(tpl.VersionSpec, formats.SetupVersionRef, refExampleCommit)
			if line := strings.ReplaceAll(got[tpl.ID], formats.SetupPackageRef, spec); line != want || tpl.PackageExample != c.example {
				t.Errorf("%s: %s of a dataset's version %q (example %q), want %q", c.name, tpl.ID, line, tpl.PackageExample, want)
			}
		}
		var publish []string
		if tpl, ok := pushTemplate(c.class); ok && (tpl.File != "push_data.py" || tpl.Lang != "python") {
			t.Errorf("%s: push_to_hub's script is %q in %q, want push_data.py in python", c.name, tpl.File, tpl.Lang)
		}
		if _, ok := got["datasets.publish"]; ok {
			publish = []string{got["datasets.token.publish"], got["datasets.publish"]}
		}
		if !slices.Equal(publish, c.publish) {
			t.Errorf("%s: publish %q, want %q", c.name, publish, c.publish)
		}

		guide := map[string]string{}
		for _, client := range []string{ClientHF, ClientDatasets} {
			for _, s := range (Format{}).Guide() {
				if !s.AppliesTo(c.class, client) {
					continue
				}
				text, err := formats.ExecuteGuide(s, formats.GuideData{SetupData: formats.SetupData{RegistryURL: repoURL}, Class: c.class, Client: client})
				if err != nil {
					t.Fatal(err)
				}
				guide[client+" "+s.Topic] = text
			}
		}
		for _, client := range []string{ClientHF, ClientDatasets} {
			install, trouble := guide[client+" "+formats.GuideInstall], guide[client+" "+formats.GuideTroubleshooting]
			if !strings.Contains(install, "hf download --repo-type dataset "+c.example) || !strings.Contains(install, `load_dataset("`+c.example+`")`) {
				t.Errorf("%s, %s: the guide's download names no dataset: %q", c.name, client, install)
			}
			if !strings.Contains(trouble, "`datasets-server.`") || !strings.Contains(trouble, "`hf datasets parquet`") {
				t.Errorf("%s, %s: the troubleshooting names not the requests to the dataset viewer: %q", c.name, client, trouble)
			}
			if convert := strings.Contains(trouble, "for `refs/convert/parquet`"); convert == (c.class == formats.Remote) {
				t.Errorf("%s, %s: the troubleshooting's row of the convert ref stands %v", c.name, client, convert)
			}
			if publish := guide[client+" "+formats.GuidePublish]; (publish != "") == (c.class == formats.Remote) ||
				(publish != "" && (!strings.Contains(publish, "--repo-type dataset acme/my-dataset") || !strings.Contains(publish, "push_to_hub"))) {
				t.Errorf("%s, %s: the guide's upload %q", c.name, client, publish)
			}
		}
	}
}

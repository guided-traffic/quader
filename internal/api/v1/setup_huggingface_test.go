package v1

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
)

// TestR_HF_013_TheSnippetsHFTokenIsTheTokenInTheHubsSpelling: the token line of every client's snippets, as the API renders it with the
// reference to QUADER_TOKEN (credentials=env) and as the browser fills it with the token itself (credentials=placeholder, R-UI-016), run
// in sh, sets HF_TOKEN to the token's Hub spelling (R-AUTH-022) for every type a client sends; bash and zsh, where installed, agree.
func TestR_HF_013_TheSnippetsHFTokenIsTheTokenInTheHubsSpelling(t *testing.T) {
	shells := []string{"sh"}
	for _, sh := range []string{"bash", "zsh"} {
		if _, err := exec.LookPath(sh); err == nil {
			shells = append(shells, sh)
		}
	}
	tpls := huggingface.New().SetupTemplates()
	for _, client := range []string{huggingface.ClientHF, huggingface.ClientDatasets, huggingface.ClientLlamaCpp} {
		for _, creds := range []string{credEnv, credPlaceholder} {
			ss, err := renderSnippets(setupInput{
				Templates: tpls, Client: client, Credentials: creds, TokenEnvVar: "QUADER_TOKEN",
				Data: formats.SetupData{RegistryURL: "https://quader.example.net/api/huggingface/web/hf/", Repository: "hf", RequiresAuth: true},
			})
			if err != nil {
				t.Fatal(err)
			}
			var line string
			for _, s := range ss {
				for l := range strings.Lines(s.Content) {
					if strings.Contains(l, "HF_TOKEN=") {
						line = strings.TrimSpace(l)
					}
				}
			}
			if line == "" {
				t.Fatalf("%s, %s: no line sets HF_TOKEN: %+v", client, creds, ss)
			}
			for _, typ := range []token.Type{token.TypePAT, token.TypeSAT, token.TypeCIT} {
				raw, err := token.Generate(typ)
				if err != nil {
					t.Fatal(err)
				}
				script := line
				if creds == credPlaceholder {
					script = strings.ReplaceAll(line, tokenPlaceholder, raw) // what the browser does
				}
				for _, sh := range shells {
					cmd := exec.Command(sh, "-c", script+`; printf %s "$HF_TOKEN"`) //nolint:gosec // G204: the snippet under test
					cmd.Env = []string{"QUADER_TOKEN=" + raw, "PATH=/usr/bin:/bin"}
					out, err := cmd.Output()
					if err != nil {
						t.Fatalf("%s %s, %s: %q: %v", sh, client, creds, script, err)
					}
					if got := string(out); got != token.HubSpelling(raw) {
						t.Errorf("%s %s, %s, %s: HF_TOKEN is %q, want %q", sh, client, creds, typ, got, token.HubSpelling(raw))
					} else if back, ok := token.FromHubSpelling(got); !ok || back != raw {
						t.Errorf("%s: %q does not map back to the token", sh, got)
					}
				}
			}
		}
	}
}

// TestR_HF_050_ADatasetsVersionIsInstalledByItsIDAndItsKind: a version's commands of a dataset, as its page asks them (its Hub ID, the kind
// dataset, the commit, credentials=none, Q-HF-152): hf downloads it with --repo-type dataset at the commit, datasets loads it with the
// commit as its revision, llama.cpp has no command for it; without a kind the datasets client's setup loads the Hub's example. Strings,
// milliseconds.
func TestR_HF_050_ADatasetsVersionIsInstalledByItsIDAndItsKind(t *testing.T) {
	const commit = "c6c2c8b5e4a1b3d2f9e8a7c6b5d4e3f2a1b0c9d8"
	tpls := formats.SetupTemplatesOf(huggingface.New(), formats.Remote)
	install := func(client, pkg, version, kind string) []string {
		ss, err := renderSnippets(setupInput{
			Templates: tpls, Client: client, Credentials: credNone, Package: pkg, Version: version, Kind: kind,
			Data: formats.SetupData{RegistryURL: "https://quader.example.net/api/huggingface/ml/hf/", Repository: "ml/hf"},
		})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range ss {
			if s.Tab == "install" {
				out = append(out, s.ID+": "+s.Content)
			}
		}
		return out
	}
	for _, c := range []struct {
		client, pkg, version, kind string
		want                       []string
	}{
		{huggingface.ClientHF, "acme/tickets", commit, huggingface.KindDataset, []string{"hf.install.dataset: hf download --repo-type dataset acme/tickets --revision " + commit + "\n"}},
		{huggingface.ClientDatasets, "acme/tickets", commit, huggingface.KindDataset, []string{
			"datasets.install.dataset: from datasets import load_dataset\ndataset = load_dataset(\"acme/tickets\", revision=\"" + commit + "\")\n",
		}},
		{huggingface.ClientLlamaCpp, "acme/tickets", commit, huggingface.KindDataset, nil},
		{huggingface.ClientHF, "acme/tiny", commit, "", []string{"hf.install: hf download acme/tiny --revision " + commit + "\n"}},
		{huggingface.ClientDatasets, "", "", "", []string{"datasets.install: from datasets import load_dataset\ndataset = load_dataset(\"stanfordnlp/imdb\")\n"}},
	} {
		if got := install(c.client, c.pkg, c.version, c.kind); !slices.Equal(got, c.want) {
			t.Errorf("%s, %q of the kind %q: %q, want %q", c.client, c.pkg, c.kind, got, c.want)
		}
	}
}

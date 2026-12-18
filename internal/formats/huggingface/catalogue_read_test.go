package huggingface

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AHuggingFaceLookupReadsTheModelsPageAndItsDownloadCommand: what the Hub's page and a model card show to copy reads as the
// model and the revision it names; a page of a dataset or a space, and a text of no ID, are the shape error.
func TestR_CUR_029_AHuggingFaceLookupReadsTheModelsPageAndItsDownloadCommand(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"openai-community/gpt2", "openai-community/gpt2", ""},
		{"gpt2", "gpt2", ""},
		{"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct", "Qwen/Qwen2.5-0.5B-Instruct", ""},
		{"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct/tree/main", "Qwen/Qwen2.5-0.5B-Instruct", "main"},
		{"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct/blob/v1.0/config.json", "Qwen/Qwen2.5-0.5B-Instruct", "v1.0"},
		{"https://huggingface.co/gpt2", "gpt2", ""},
		{"huggingface-cli download Qwen/Qwen2.5-0.5B-Instruct --local-dir ./m", "Qwen/Qwen2.5-0.5B-Instruct", ""},
		{"hf download openai-community/gpt2 --revision v1.0", "openai-community/gpt2", "v1.0"},
		{"git clone https://huggingface.co/openai-community/gpt2", "openai-community/gpt2", ""},
		{`model = AutoModelForCausalLM.from_pretrained("Qwen/Qwen2.5-0.5B-Instruct")`, "Qwen/Qwen2.5-0.5B-Instruct", ""},
		{`pipe = pipeline("text-generation", model="openai-community/gpt2")`, "openai-community/gpt2", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"https://huggingface.co/datasets/squad", "https://huggingface.co/spaces/a/b", "hf download", "gpt 2"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a model; want the shape error", in)
		}
	}
}

// gatedUpstream is the Hub for a gated model whose terms the remote's account has not accepted: it answers the model info, in the Hub's
// spelling of the ID, and refuses the refs as the catalogue's upstream does (401).
type gatedUpstream struct{}

func (gatedUpstream) Base() *url.URL            { b, _ := url.Parse(hubURL); return b }
func (gatedUpstream) Settings() json.RawMessage { return nil }
func (gatedUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: 404}, nil
}

func (gatedUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	switch path {
	case ModelInfoPath("acme/tiny"), ModelInfoPath("Acme/Tiny"):
		return modelInfoDoc("Acme/Tiny", keptCommit), true, nil
	case RefsPath("Acme/Tiny"):
		return nil, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 401 to the document.",
			errs.WithCause(discover.ErrDocumentRefused))
	}
	return nil, false, nil
}

func (gatedUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// TestR_CUR_007_AGatedModelIsLookedUpWithItsHeadCommit: the Hub refuses the refs of a gated model to an account that has not accepted its
// terms; the lookup answers the model, in the Hub's spelling of its ID, with the commit its info names, not an upstream error.
func TestR_CUR_007_AGatedModelIsLookedUpWithItsHeadCommit(t *testing.T) {
	p, err := (remoteAdapter{}).Package(context.Background(), gatedUpstream{}, "acme/tiny", discover.VersionsRequest{})
	if err != nil || !p.Found || p.Name != "Acme/Tiny" || p.Total != 1 || p.Versions[0].Version != keptCommit {
		t.Fatalf("Package(acme/tiny) = %q found %v %+v, %v; want Acme/Tiny at %s", p.Name, p.Found, p.Versions, err, keptCommit)
	}
}

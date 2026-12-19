package ollama

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// atBase is an upstream of which the lookup reads the address alone.
type atBase string

func (b atBase) Base() *url.URL          { u, _ := url.Parse(string(b)); return u }
func (atBase) Settings() json.RawMessage { return nil }
func (atBase) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: 404}, nil
}

func (atBase) Document(context.Context, string, string) ([]byte, bool, error) { return nil, false, nil }

func (atBase) Artifact(context.Context, string, int64) ([]byte, bool, error) { return nil, false, nil }

// TestR_CUR_029_AnOllamaLookupTakesTheNamesTheSitesShow: a library model by its name alone, a namespace's model, either with a tag, and
// the name a preset's command writes with its host in front; anything else answers 422 validation_failed on /name. Each preset names its site.
func TestR_CUR_029_AnOllamaLookupTakesTheNamesTheSitesShow(t *testing.T) {
	const ollama, hub = atBase("https://registry.ollama.ai/"), atBase("https://huggingface.co/")
	for _, c := range []struct {
		u             atBase
		in, name, tag string
	}{
		{ollama, "llama3.2", "library/llama3.2", ""},
		{ollama, "Llama3.2:3B", "library/llama3.2", "3b"},
		{ollama, "jmorgan/llama3.2", "jmorgan/llama3.2", ""},
		{ollama, "ollama.com/library/llama3.2:1b", "library/llama3.2", "1b"},
		{hub, "hf.co/bartowski/Llama-3.2-1B-Instruct-GGUF:Q4_K_M", "bartowski/llama-3.2-1b-instruct-gguf", "q4_k_m"},
	} {
		n, tag, err := lookupModel(c.u, c.in)
		if err != nil || n != c.name || tag != c.tag {
			t.Errorf("lookupModel(%s, %q) = %q %q, %v; want %q %q", c.u, c.in, n, tag, err, c.name, c.tag)
		}
	}
	for _, in := range []string{"llama 3.2", "a/b/c", "llama3.2:", "llama3.2:3b:x", ""} {
		_, _, err := lookupModel(ollama, in)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("lookupModel(%q) = %v, want 422 validation_failed on /name", in, err)
		}
	}
	for base, want := range map[atBase][]discover.SiteSearch{
		ollama:                        {{Kind: discover.SitePackages, URL: "https://ollama.com/search", Query: "q"}},
		hub:                           {{Kind: discover.SitePackages, URL: "https://huggingface.co/models?library=gguf", Query: "search"}},
		"https://ollama.example.com/": nil,
	} {
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), base)
		if err != nil || caps.Guide != discover.NameGuideOllama || !slices.Equal(caps.Sites, want) {
			t.Errorf("the caps of %s = %q %+v, %v; want ollama %+v", base, caps.Guide, caps.Sites, err, want)
		}
	}
}

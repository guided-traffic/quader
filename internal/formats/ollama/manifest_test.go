package ollama

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// The recorded manifests of testdata, read once from the registries (no weights): registry.ollama.ai's library/llama3.2:1b and the view
// huggingface.co gives Ollama of bartowski/Llama-3.2-1B-Instruct-GGUF:Q4_K_M, which writes the digest before the mediaType.
func recorded(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_OLL_004_TheReaderReadsTheRegistriesManifests: both recorded manifests read as models with their config and layers, the sizes as
// declared and the content size their sum.
func TestR_OLL_004_TheReaderReadsTheRegistriesManifests(t *testing.T) {
	for file, want := range map[string]struct {
		layers  int
		content int64
	}{
		"registry-ollama-llama3.2-1b.json":              {4, 485 + 1321082688 + 1429 + 7711 + 6016},
		"huggingface-llama-3.2-1b-instruct-q4_k_m.json": {3, 551 + 807694464 + 1481 + 65},
	} {
		m, err := Parse(recorded(t, file), TypeModel)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if len(m.Layers) != want.layers || m.ContentSize() != want.content || m.Layers[0].MediaType != "application/vnd.ollama.image.model" {
			t.Errorf("%s: %d layers, content %d, first %q", file, len(m.Layers), m.ContentSize(), m.Layers[0].MediaType)
		}
		if len(m.Blobs()) != want.layers+1 {
			t.Errorf("%s: %d blobs, want the config and each layer", file, len(m.Blobs()))
		}
	}
}

// TestR_OLL_004_AListNamesItsChildrenWithoutSizes: a list's children are read with their runner and format, and a child without a size
// is a child.
func TestR_OLL_004_AListNamesItsChildrenWithoutSizes(t *testing.T) {
	a, b := []byte(`{"a":1}`), []byte(`{"b":2}`)
	m, err := Parse(listOf(a, b), TypeList)
	if err != nil {
		t.Fatal(err)
	}
	if !m.IsList() || len(m.Children) != 2 || m.Children[0].Digest != digest(a) || m.Children[1].Runner != "llamarunner" || m.Children[1].Format != "gguf" {
		t.Fatalf("children %+v", m.Children)
	}
	if m.ContentSize() != 0 || m.Blobs() != nil {
		t.Errorf("a list has no blobs of its own: %d %v", m.ContentSize(), m.Blobs())
	}
}

// TestR_OLL_004_TheReaderRefusesWhatIsNotAManifest: each case is refused as MANIFEST_INVALID, or as SIZE_INVALID for what exceeds a bound.
func TestR_OLL_004_TheReaderRefusesWhatIsNotAManifest(t *testing.T) {
	d := digest([]byte("x"))
	cfg := `"config":{"mediaType":"application/vnd.docker.container.image.v1+json","digest":"` + d + `","size":1}`
	layer := `{"mediaType":"application/vnd.ollama.image.model","digest":"` + d + `","size":1}`
	ok := `{"schemaVersion":2,"mediaType":"` + TypeModel + `",` + cfg + `,"layers":[` + layer + `]}`
	if _, err := Parse([]byte(ok), TypeModel); err != nil {
		t.Fatalf("the base case: %v", err)
	}
	for name, tc := range map[string]struct {
		doc, mt string
		code    string
	}{
		"schema version 1":              {strings.Replace(ok, `"schemaVersion":2`, `"schemaVersion":1`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"no config":                     {`{"schemaVersion":2,"layers":[` + layer + `]}`, TypeModel, errs.CodeOllamaManifestInvalid},
		"no layers":                     {`{"schemaVersion":2,` + cfg + `}`, TypeModel, errs.CodeOllamaManifestInvalid},
		"a list read as a model":        {ok, TypeList, errs.CodeOllamaManifestInvalid},
		"an upper-case digest":          {strings.Replace(ok, d, strings.ToUpper(d), 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a size as a string":            {strings.Replace(ok, `"size":1}]`, `"size":"1"}]`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a negative size":               {strings.Replace(ok, `"size":1}]`, `"size":-1}]`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a fractional size":             {strings.Replace(ok, `"size":1}]`, `"size":1.5}]`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a duplicate key":               {strings.Replace(ok, `"schemaVersion":2`, `"schemaVersion":2,"schemaVersion":2`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a known key in another case":   {strings.Replace(ok, `"layers"`, `"Layers"`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a media type with a parameter": {strings.Replace(ok, `image.model"`, `image.model; x=1"`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a digest with two sizes":       {strings.Replace(ok, `"size":1}]`, `"size":2}]`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"a child with two sizes":        {`{"schemaVersion":2,"manifests":[` + layer + `,` + strings.Replace(layer, `"size":1`, `"size":2`, 1) + `]}`, TypeList, errs.CodeOllamaManifestInvalid},
		"trailing data":                 {ok + `{}`, TypeModel, errs.CodeOllamaManifestInvalid},
		"an unpaired surrogate":         {strings.Replace(ok, `"layers"`, `"layers","x":"\ud800"`, 1), TypeModel, errs.CodeOllamaManifestInvalid},
		"too deep":                      {strings.Repeat("[", 40) + strings.Repeat("]", 40), TypeModel, errs.CodeOllamaSizeInvalid},
		"too large":                     {`"` + strings.Repeat("a", MaxManifestBytes) + `"`, TypeModel, errs.CodeOllamaSizeInvalid},
	} {
		_, err := Parse([]byte(tc.doc), tc.mt)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != tc.code {
			t.Errorf("%s: %v, want %s", name, err, tc.code)
		}
	}
}

// FuzzR_OLL_004_Parse: the reader never panics, and what it reads names a valid digest for every blob and child.
func FuzzR_OLL_004_Parse(f *testing.F) {
	f.Add([]byte(`{"schemaVersion":2,"config":{"mediaType":"a/b","digest":"`+digest(nil)+`","size":0},"layers":[]}`), false)
	f.Add(listOf([]byte("a")), true)
	f.Add([]byte(`{"schemaVersion":2,"manifests":[{"digest":"x"}]}`), true)
	f.Fuzz(func(t *testing.T, data []byte, list bool) {
		mt := TypeModel
		if list {
			mt = TypeList
		}
		m, err := Parse(data, mt)
		if err != nil {
			return
		}
		for _, b := range m.Blobs() {
			if !ValidDigest(b.Digest) || b.Size < 0 {
				t.Fatalf("blob %+v", b)
			}
		}
		for _, c := range m.Children {
			if !ValidDigest(c.Digest) {
				t.Fatalf("child %+v", c)
			}
		}
	})
}

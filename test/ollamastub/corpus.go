package ollamastub

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// The media types of Ollama's manifests and layers (formats/ollama.md R-OLL-004).
const (
	MediaManifest = "application/vnd.docker.distribution.manifest.v2+json"
	MediaList     = "application/vnd.ollama.manifest.list.v2+json"
	MediaConfig   = "application/vnd.docker.container.image.v1+json"
	MediaModel    = "application/vnd.ollama.image.model"
	MediaSystem   = "application/vnd.ollama.image.system"
	MediaTemplate = "application/vnd.ollama.image.template"
	MediaLicense  = "application/vnd.ollama.image.license"
	MediaParams   = "application/vnd.ollama.image.params"
	MediaTensor   = "application/vnd.ollama.image.tensor"
	MediaJSON     = "application/vnd.ollama.image.json"
)

// The corpus.
const (
	// ModelSmol is a GGUF model of the registry under the tags TagSmol and latest, in the shape of registry.ollama.ai's
	// library/smollm2:135m: a GGUF of GGUFSize bytes whose layer names a file path in from, a system prompt, a template, a licence and
	// params.
	ModelSmol = "library/smollm2"
	TagSmol   = "135m"
	// ModelList is a model list of the registry under the tag latest: two children, a GGUF model for the runner llamacpp and a tensor
	// model for the runner mlx, each named without a size.
	ModelList = "library/multirunner"
	// HubModel is a GGUF repository of the Hub's Ollama view with the quantisations Q4_K_M (its latest) and Q8_0, in the shape of
	// bartowski/SmolLM2-135M-Instruct-GGUF: the GGUF, a template (the same bytes as ModelSmol's) and params, and a config the Hub
	// generates.
	HubModel        = "bartowski/SmolLM2-135M-Instruct-GGUF"
	HubDefaultQuant = "Q4_K_M"
	// HubPrivate is a private repository of the Hub: it answers as an unknown one, as the Hub answers an anonymous request.
	HubPrivate = "acme/Private-GGUF"
	// GGUFSize is the size of every GGUF of the corpus: a header that a reader of GGUF accepts, then zeros.
	GGUFSize = 128
)

// Descriptor is a manifest's config, a layer or a list's child.
type Descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size,omitempty"`
	From      string `json:"from,omitempty"`
	Name      string `json:"name,omitempty"`
	Runner    string `json:"runner,omitempty"`
	Format    string `json:"format,omitempty"`
}

// Manifest is a manifest or a list as the stub serves it: Body the bytes, Digest their SHA-256.
type Manifest struct {
	MediaType string       `json:"mediaType"`
	Digest    string       `json:"digest"`
	Body      []byte       `json:"body"`
	Config    Descriptor   `json:"config"`
	Layers    []Descriptor `json:"layers,omitempty"`
	Children  []Descriptor `json:"children,omitempty"`
}

type blob struct {
	body []byte
	// file is the GGUF's file name in a Hub repository, served through resolve; empty for a blob the Hub generates and a registry's.
	file string
}

type model struct {
	name      string // canonical
	hub       bool
	private   bool
	tags      map[string]string // folded tag → manifest digest
	def       string            // the Hub's latest
	manifests map[string]*Manifest
	blobs     map[string]*blob
	gen       int
	build     func(m *model, gen int) string
}

// tag returns the manifest digest a tag names, a digest itself, or for the Hub latest its default quantisation.
func (m *model) tag(t string) (string, bool) {
	if strings.HasPrefix(t, "sha256:") {
		_, ok := m.manifests[t]
		return t, ok
	}
	t = strings.ToLower(t)
	if m.hub && t == "latest" {
		t = strings.ToLower(m.def)
	}
	d, ok := m.tags[t]
	return d, ok
}

func digestOf(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (m *model) add(body []byte, file string) string {
	d := digestOf(body)
	m.blobs[d] = &blob{body: body, file: file}
	return d
}

func (m *model) layer(media string, body []byte) Descriptor {
	return Descriptor{MediaType: media, Digest: m.add(body, ""), Size: int64(len(body))}
}

func defaultCorpus() map[string]*model {
	out := map[string]*model{}
	for _, m := range []*model{
		{name: ModelSmol, build: buildSmol},
		{name: ModelList, build: buildList},
		{name: HubModel, hub: true, def: HubDefaultQuant, build: buildHub},
		{name: HubPrivate, hub: true, private: true, def: HubDefaultQuant, build: buildHub},
	} {
		m.tags, m.manifests, m.blobs = map[string]string{}, map[string]*Manifest{}, map[string]*blob{}
		d := m.build(m, 0)
		if !m.hub {
			m.tags["latest"] = d
		}
		out[strings.ToLower(m.name)] = m
	}
	return out
}

// Template is the chat template of ModelSmol and HubModel: one blob, as registry.ollama.ai and the Hub share theirs.
const Template = `{{- if .System }}<|im_start|>system
{{ .System }}<|im_end|>
{{ end }}{{ if .Prompt }}<|im_start|>user
{{ .Prompt }}<|im_end|>
{{ end }}<|im_start|>assistant
{{ .Response }}<|im_end|>
`

func params(gen int) []byte {
	if gen == 0 {
		return []byte(`{"stop":["<|im_start|>","<|im_end|>"]}`)
	}
	return fmt.Appendf(nil, `{"num_ctx":%d,"stop":["<|im_start|>","<|im_end|>"]}`, 2048+gen)
}

// gguf is a GGUF v3 file of GGUFSize bytes without tensors whose key-value pairs name the architecture and the model.
func gguf(name string) []byte {
	out := append([]byte("GGUF"), binary.LittleEndian.AppendUint32(nil, 3)...)
	out = binary.LittleEndian.AppendUint64(out, 0) // tensors
	kv := [][2]string{{"general.architecture", "llama"}, {"general.name", name}}
	out = binary.LittleEndian.AppendUint64(out, uint64(len(kv)))
	str := func(s string) {
		out = binary.LittleEndian.AppendUint64(out, uint64(len(s)))
		out = append(out, s...)
	}
	for _, p := range kv {
		str(p[0])
		out = binary.LittleEndian.AppendUint32(out, 8) // GGUF_TYPE_STRING
		str(p[1])
	}
	if len(out) > GGUFSize {
		panic("ollamastub: a GGUF header longer than GGUFSize")
	}
	return append(out, make([]byte, GGUFSize-len(out))...)
}

// config is the image config Ollama writes, its fields in Ollama's order.
type config struct {
	ModelFormat   string   `json:"model_format"`
	ModelFamily   string   `json:"model_family"`
	ModelFamilies []string `json:"model_families"`
	ModelType     string   `json:"model_type"`
	FileType      string   `json:"file_type"`
	Architecture  string   `json:"architecture"`
	OS            string   `json:"os"`
	RootFS        struct {
		Type    string   `json:"type"`
		DiffIDs []string `json:"diff_ids"`
	} `json:"rootfs"`
}

func (m *model) config(format, typ, fileType string, layers []Descriptor) Descriptor {
	c := config{ModelFormat: format, ModelFamily: "llama", ModelFamilies: []string{"llama"}, ModelType: typ, FileType: fileType, Architecture: "amd64", OS: "linux"}
	c.RootFS.Type = "layers"
	for _, l := range layers {
		c.RootFS.DiffIDs = append(c.RootFS.DiffIDs, l.Digest)
	}
	return m.layer(MediaConfig, mustJSON(c))
}

// registryDoc is a manifest as registry.ollama.ai writes it: mediaType, digest, size in each descriptor.
type registryDoc struct {
	SchemaVersion int          `json:"schemaVersion"`
	MediaType     string       `json:"mediaType"`
	Runner        string       `json:"runner,omitempty"`
	Format        string       `json:"format,omitempty"`
	Config        *Descriptor  `json:"config,omitempty"`
	Layers        []Descriptor `json:"layers,omitempty"`
	Manifests     []Descriptor `json:"manifests,omitempty"`
}

// hubDescriptor is a descriptor as the Hub writes it: digest first.
type hubDescriptor struct {
	Digest    string `json:"digest"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
}

type hubDoc struct {
	SchemaVersion int             `json:"schemaVersion"`
	MediaType     string          `json:"mediaType"`
	Config        hubDescriptor   `json:"config"`
	Layers        []hubDescriptor `json:"layers"`
}

func (m *model) manifest(body []byte, mf Manifest) string {
	mf.Body, mf.Digest = body, digestOf(body)
	m.manifests[mf.Digest] = &mf
	return mf.Digest
}

// buildSmol is ModelSmol's generation gen under the tag TagSmol.
func buildSmol(m *model, gen int) string {
	weights := m.layer(MediaModel, gguf("smollm2"))
	weights.From = "/Users/administrator/.ollama/models/blobs/" + strings.Replace(weights.Digest, ":", "-", 1)
	layers := []Descriptor{
		weights,
		m.layer(MediaSystem, []byte("You are a helpful AI assistant named SmolLM, trained by Hugging Face")),
		m.layer(MediaTemplate, []byte(Template)),
		m.layer(MediaLicense, []byte("Apache License\nVersion 2.0, January 2004\nhttp://www.apache.org/licenses/\n")),
		m.layer(MediaParams, params(gen)),
	}
	cfg := m.config("gguf", "134.52M", "F16", layers)
	d := m.manifest(mustJSON(registryDoc{SchemaVersion: 2, MediaType: MediaManifest, Config: &cfg, Layers: layers}),
		Manifest{MediaType: MediaManifest, Config: cfg, Layers: layers})
	m.tags[TagSmol] = d
	return d
}

// buildList is ModelList's generation gen: the list and its two children, each child a blob of the model.
func buildList(m *model, gen int) string {
	child := func(runner, format string, layers []Descriptor) Descriptor {
		cfg := m.config(format, "1B", "Q4_K_M", layers)
		doc := registryDoc{SchemaVersion: 2, MediaType: MediaManifest, Config: &cfg, Layers: layers}
		if runner == "mlx" {
			doc.Runner, doc.Format = runner, format
		}
		return Descriptor{MediaType: MediaManifest, Digest: m.add(mustJSON(doc), ""), Runner: runner, Format: format}
	}
	tensor := func(name string, seed byte) Descriptor {
		body := make([]byte, 64)
		for i := range body {
			body[i] = seed + byte(i)
		}
		l := m.layer(MediaTensor, body)
		l.Name = name
		return l
	}
	cfgJSON := m.layer(MediaJSON, []byte(`{"architectures":["LlamaForCausalLM"],"hidden_size":64}`))
	cfgJSON.Name = "config.json"
	children := []Descriptor{
		child("llamacpp", "gguf", []Descriptor{m.layer(MediaModel, gguf("multirunner")), m.layer(MediaTemplate, []byte(Template)), m.layer(MediaParams, params(gen))}),
		child("mlx", "safetensors", []Descriptor{tensor("model.embed_tokens.weight", 1), tensor("model.norm.weight", 101), cfgJSON, m.layer(MediaParams, params(gen))}),
	}
	return m.manifest(mustJSON(registryDoc{SchemaVersion: 2, MediaType: MediaList, Manifests: children}), Manifest{MediaType: MediaList, Children: children})
}

// buildHub is a Hub repository's two quantisations: each a GGUF in the repository, the shared template, params and a generated config.
func buildHub(m *model, gen int) string {
	var first string
	for _, quant := range []string{HubDefaultQuant, "Q8_0"} {
		repo := m.name[strings.IndexByte(m.name, '/')+1:]
		file := strings.TrimSuffix(repo, "-GGUF") + "-" + quant + ".gguf"
		body := gguf(strings.ToLower(repo[:min(len(repo), 16)]) + "-" + quant)
		weights := Descriptor{MediaType: MediaModel, Digest: m.add(body, file), Size: int64(len(body))}
		layers := []Descriptor{weights, m.layer(MediaTemplate, []byte(Template)), m.layer(MediaParams, params(gen))}
		cfg := m.config("gguf", "135M", "unknown", layers)
		doc := hubDoc{SchemaVersion: 2, MediaType: MediaManifest, Config: cfg.hub()}
		for _, l := range layers {
			doc.Layers = append(doc.Layers, l.hub())
		}
		d := m.manifest(mustJSON(doc), Manifest{MediaType: MediaManifest, Config: cfg, Layers: layers})
		m.tags[strings.ToLower(quant)] = d
		if first == "" {
			first = d
		}
	}
	return first
}

func (d Descriptor) hub() hubDescriptor {
	return hubDescriptor{Digest: d.Digest, MediaType: d.MediaType, Size: d.Size}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

package ollama

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// A model on the package screens (formats/ollama.md R-OLL-018, api-and-ui.md R-UI-287, Q-OLL-14): the tag's manifest, its config and its
// text layers are read from the blob store when the version's page is shown, bounded, and nothing of them is stored in a table. The
// metadata members:
//
//	kind        "model" or "list"
//	manifest    {digest, mediaType, size}: a detail of the page (R-UI-283)
//	config      {digest, size} of a model
//	layers      [{role, mediaType, digest, size}] of a model in the manifest's order, the first 100; role is the media type's last word
//	            ("model", "template")
//	moreLayers  the number of layers beyond them: a model in safetensors has one per tensor
//	children    [{digest, mediaType, runner, format}] of a list
//	modelFacts  [{key, value, plain}] of the config, the platform's block of a model's facts; the first four plain
//	texts       [{role, text, size, truncated, path}] of the template, the system prompt and the licences, each up to 256 KiB
//	params      [{key, values}] of the params layer's JSON object, by key
//	cloud       {host, model} of a cloud model, whose config names the host it runs at (cloud.go, Q-OLL-66)
//
// modelFacts, texts, params and cloud are content of the config and the text layers: the core drops them for a caller who may not read every
// one of their paths (ContentPaths), as it drops an OCI image's configuration.

// The bounds of R-OLL-018: a config read for its facts, and a text layer shown.
const (
	maxConfigBytes = 64 << 10
	maxTextBytes   = 256 << 10
	// maxViewLayers bounds the layers the page lists.
	maxViewLayers = 100
)

// layerTypePrefix is the media type of every Ollama layer before its role.
const layerTypePrefix = "application/vnd.ollama.image."

// The members of a version's metadata that are content of its blobs.
const (
	memberModelFacts = "modelFacts"
	memberTexts      = "texts"
	memberParams     = "params"
)

// textRoles are the layers the page reads, in the order of its sections: the texts, then params, which the page shows as a table.
func textRoles() []string { return []string{"template", "system", "license", "params"} }

type viewManifest struct {
	Digest    string `json:"digest"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
}

type viewBlob struct {
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

type viewLayer struct {
	Role      string `json:"role"`
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

type viewChild struct {
	Digest    string `json:"digest"`
	MediaType string `json:"mediaType"`
	Runner    string `json:"runner,omitempty"`
	Format    string `json:"format,omitempty"`
}

type viewFact struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Plain bool   `json:"plain,omitempty"`
}

type viewText struct {
	Role      string `json:"role"`
	Text      string `json:"text"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated,omitempty"`
	Path      string `json:"path"`
}

type viewParam struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

// modelConfig is what the page reads of a model's config (Ollama's types/model ConfigV2); every other member is left.
type modelConfig struct {
	ModelFormat   string   `json:"model_format"`
	ModelFamily   string   `json:"model_family"`
	ModelFamilies []string `json:"model_families"`
	ModelType     string   `json:"model_type"`
	FileType      string   `json:"file_type"`
	Capabilities  []string `json:"capabilities"`
	ContextLength int64    `json:"context_length"`
	Requires      string   `json:"requires"`
}

// Describe reads, for the version's page (ViewDetails or ViewFacts), each tag's manifest and, of a model, its config and text layers. A
// list of the screens (ViewSummary alone) reads nothing: a model has no description and no keywords.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := map[formats.VersionID]formats.ViewData{}
	if len(vs) == 0 || !want.Has(formats.ViewDetails|formats.ViewFacts) {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		d, ok, err := describeTag(ctx, st, v)
		if err != nil {
			return nil, err
		}
		if ok {
			out[v.ID] = d
		}
	}
	return out, nil
}

// describeTag reads one tag's manifest; a tag whose manifest is not stored, or is no manifest the reader takes, has no data.
func describeTag(ctx context.Context, st Store, v formats.ViewVersion) (formats.ViewData, bool, error) {
	body, size, found, err := st.StoredFile(ctx, int64(v.ID), TagPath(v.Package, v.Version), MaxManifestBytes)
	if err != nil || !found || size > MaxManifestBytes {
		return formats.ViewData{}, false, err
	}
	m, err := parseStored(ctx, body)
	if err != nil || m == nil {
		return formats.ViewData{}, false, err
	}
	md := map[string]any{"manifest": viewManifest{Digest: m.Digest, MediaType: m.MediaType, Size: m.Size}}
	// The manifest's digest names the tag's content: every copy of it names the same config and layers (ADR-805).
	d := formats.ViewData{Metadata: md, ContentKey: "manifest " + m.Digest}
	if m.IsList() {
		md["kind"] = "list"
		children := make([]viewChild, 0, len(m.Children))
		for _, c := range m.Children {
			children = append(children, viewChild{Digest: c.Digest, MediaType: c.MediaType, Runner: c.Runner, Format: c.Format})
		}
		md["children"] = children
		return d, true, nil
	}
	md["kind"] = "model"
	md["config"] = viewBlob{Digest: m.Config.Digest, Size: m.Config.Size}
	shown := m.Layers[:min(len(m.Layers), maxViewLayers)]
	layers := make([]viewLayer, 0, len(shown))
	for _, l := range shown {
		layers = append(layers, viewLayer{Role: roleOf(l.MediaType), MediaType: l.MediaType, Digest: l.Digest, Size: l.Size})
	}
	md["layers"] = layers
	if more := len(m.Layers) - len(shown); more > 0 {
		md["moreLayers"] = more
	}
	return d, true, describeContent(ctx, st, v, m, &d)
}

// parseStored reads a stored manifest as either type: the bytes are the ones a push or a fill stored, so their type is the one the
// reader takes; nil is a manifest it does not take. The error is the memory guard's alone.
func parseStored(ctx context.Context, body []byte) (*Manifest, error) {
	for _, mt := range []string{TypeModel, TypeList} {
		m, err := parseCharged(ctx, body, mt)
		if err == nil || untrusted.NoRoom(err) {
			return m, err
		}
	}
	return nil, nil
}

// describeContent adds the facts of the config and the text layers, each read as far as its bound, and names their paths as the
// content the core drops for a caller who may not read them. A copy that does not store one of those blobs (a remote whose client fetched
// the manifest alone) is incomplete: another copy of the same manifest may give its facts (ADR-805).
func describeContent(ctx context.Context, st Store, v formats.ViewVersion, m *Manifest, d *formats.ViewData) error {
	var paths []string
	if m.Config.Size <= maxConfigBytes {
		path := BlobPath(v.Package, m.Config.Digest)
		body, _, found, err := st.StoredFile(ctx, int64(v.ID), path, maxConfigBytes)
		if err != nil {
			return err
		}
		d.Incomplete = !found
		if facts := factsOf(body, m.Runner); found && len(facts) > 0 {
			d.Metadata[memberModelFacts] = facts
			paths = append(paths, path)
		}
		if c, ok := cloudOf(body); found && ok {
			d.Metadata[memberCloud] = c
			if !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
	}
	texts, params, read, missing, err := textsOf(ctx, st, v, m)
	if err != nil {
		return err
	}
	d.Incomplete = d.Incomplete || missing
	if len(texts) > 0 {
		d.Metadata[memberTexts] = texts
	}
	if len(params) > 0 {
		d.Metadata[memberParams] = params
	}
	if paths = append(paths, read...); len(paths) > 0 {
		d.ContentMetadata = []string{memberModelFacts, memberTexts, memberParams, memberCloud}
		d.ContentPaths = paths
	}
	return nil
}

// textsOf reads the template, the system prompt, the licences and the params, each layer once, in the order of the page's sections;
// missing says that one of those layers is not stored.
func textsOf(ctx context.Context, st Store, v formats.ViewVersion, m *Manifest) (texts []viewText, params []viewParam, paths []string,
	missing bool, err error,
) {
	seen := map[string]bool{}
	for _, role := range textRoles() {
		for _, l := range m.Layers {
			if roleOf(l.MediaType) != role || seen[l.Digest] {
				continue
			}
			seen[l.Digest] = true
			path := BlobPath(v.Package, l.Digest)
			body, size, found, err := st.StoredFile(ctx, int64(v.ID), path, maxTextBytes)
			if err != nil {
				return nil, nil, nil, false, err
			}
			if !found {
				missing = true
				continue
			}
			paths = append(paths, path)
			if role == "params" && size <= maxTextBytes {
				if p, ok := paramsOf(body); ok {
					params = append(params, p...)
					continue
				}
			}
			texts = append(texts, viewText{Role: role, Text: strings.ToValidUTF8(string(body), "�"), Size: size, Truncated: size > int64(len(body)), Path: path})
		}
	}
	return texts, params, paths, missing, nil
}

// roleOf is a layer's role, the last word of its media type ("model", "template"); a type that is none of Ollama's is "other".
func roleOf(mediaType string) string {
	if r, ok := strings.CutPrefix(mediaType, layerTypePrefix); ok && r != "" {
		return r
	}
	return "other"
}

// formatWord is a model's format in the word a person knows it by: MLX only for what Ollama's mlx runner runs (Q-OLL-74), any other
// value as the config writes it.
func formatWord(runner, format string) string {
	switch namedFormat(runner, format) {
	case buildGGUF:
		return "GGUF"
	case buildMLX:
		return "MLX (safetensors)"
	case buildSafetensors:
		return "Safetensors"
	}
	return format
}

// factsOf lists the facts of a config in the order of R-OLL-018: parameters, quantization, format and architecture on the plain path,
// then the capabilities, the context length, the families and the minimum Ollama version. A config that is no JSON object names none.
func factsOf(body []byte, runner string) []viewFact {
	var c modelConfig
	if len(body) == 0 || json.Unmarshal(body, &c) != nil {
		return nil
	}
	contextLength := ""
	if c.ContextLength > 0 {
		contextLength = strconv.FormatInt(c.ContextLength, 10)
	}
	all := []viewFact{
		{Key: "parameters", Value: c.ModelType, Plain: true},
		{Key: "quantization", Value: c.FileType, Plain: true},
		{Key: "format", Value: formatWord(runner, c.ModelFormat), Plain: true},
		{Key: "architecture", Value: c.ModelFamily, Plain: true},
		{Key: "capabilities", Value: strings.Join(c.Capabilities, ", ")},
		{Key: "contextSize", Value: contextLength},
		{Key: "families", Value: strings.Join(c.ModelFamilies, ", ")},
		{Key: "requires", Value: c.Requires},
	}
	out := make([]viewFact, 0, len(all))
	for _, f := range all {
		if f.Value = strings.TrimSpace(f.Value); f.Value != "" && utf8.ValidString(f.Value) {
			out = append(out, f)
		}
	}
	return out
}

// paramsOf reads the params layer, a JSON object of Ollama's options ("temperature": 0.7, "stop": ["<|eot_id|>"]), as its members by key,
// each with its values: a string as it is, an array's elements one by one, every other value as its JSON. ok is false for a layer that
// is no JSON object, which the page shows as text.
func paramsOf(body []byte) ([]viewParam, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil || obj == nil {
		return nil, false
	}
	out := make([]viewParam, 0, len(obj))
	for k, raw := range obj {
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) != nil {
			list = []json.RawMessage{raw}
		}
		values := make([]string, 0, len(list))
		for _, e := range list {
			values = append(values, paramValue(e))
		}
		out = append(out, viewParam{Key: k, Values: values})
	}
	slices.SortFunc(out, func(a, b viewParam) int { return strings.Compare(a.Key, b.Key) })
	return out, true
}

func paramValue(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

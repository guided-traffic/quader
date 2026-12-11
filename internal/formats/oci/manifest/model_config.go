package manifest

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The reader of a model's config (formats/oci.md R-OCI-048, Q-OCI-301): the facts a person picks a model by, as each packaging names them,
// read by the strict reader of an image's configuration (config.go: the same bounds of the blob, a key matched as Go's decoder matches it,
// which every packaging's tool is written in), and bounded again: a string at MaxModelString bytes, cut and marked, a list at MaxModelList
// items. Docker's maps (gguf, safetensors) and KitOps' parameters are not read; a member the reader reads that holds a value of a type the
// producer would not write makes the whole config unreadable.

// The bounds of what the reader keeps of a model's config.
const (
	MaxModelString = 256
	MaxModelList   = 16
)

// mstr reads a string member, at most MaxModelString bytes; ok false for a member that is no string.
func (r *configReader) mstr(obj map[string]node, name string) (string, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindString) {
		return "", false
	}
	if !found {
		return "", true
	}
	s, cut := clipTo(n.s, MaxModelString)
	r.omitted.Cut = r.omitted.Cut || cut
	if !r.take(s) {
		r.omitted.Other++
		return "", true
	}
	return s, true
}

type modelField struct {
	dst  *string
	name string
}

// mstrs reads string members into their destinations, in order; false at the first that is no string.
func (r *configReader) mstrs(obj map[string]node, fields ...modelField) bool {
	for _, f := range fields {
		var ok bool
		if *f.dst, ok = r.mstr(obj, f.name); !ok {
			return false
		}
	}
	return true
}

// mlist reads a list of strings, at most MaxModelList; ok false for a member that is no list of strings.
func (r *configReader) mlist(obj map[string]node, name string) ([]string, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindArray) {
		return nil, false
	}
	var out []string
	for i, it := range n.arr {
		if it.kind != kindString {
			return nil, false
		}
		s, cut := clipTo(it.s, MaxModelString)
		r.omitted.Cut = r.omitted.Cut || cut
		if i >= MaxModelList || !r.take(s) {
			r.omitted.Other += len(n.arr) - i
			break
		}
		out = append(out, s)
	}
	return out, true
}

// mobj reads an object member; nil for one that is absent or null, ok false for one that is no object.
func (r *configReader) mobj(obj map[string]node, name string) (map[string]node, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindObject) {
		return nil, false
	}
	return n.obj, true
}

// mobjs reads a list of objects; ok false for a member that is no list of objects.
func (r *configReader) mobjs(obj map[string]node, name string) ([]map[string]node, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindArray) {
		return nil, false
	}
	out := make([]map[string]node, 0, len(n.arr))
	for _, it := range n.arr {
		if it.kind != kindObject {
			return nil, false
		}
		out = append(out, it.obj)
	}
	return out, true
}

// mbool reads a boolean member; nil for one that is absent.
func (r *configReader) mbool(obj map[string]node, name string) (*bool, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindBool) {
		return nil, false
	}
	if !found {
		return nil, true
	}
	b := n.b
	return &b, true
}

// model reads the config of the packaging.
func (r *configReader) model(packaging string, root node) (*rows.ModelConfig, bool) {
	if root.kind != kindObject {
		return nil, false
	}
	m := &rows.ModelConfig{Packaging: packaging}
	var ok bool
	switch packaging {
	case PackagingDocker:
		ok = r.dockerModel(root.obj, m)
	case PackagingModelPack:
		ok = r.modelPack(root.obj, m)
	case PackagingKitOps:
		ok = r.kitModel(root.obj, m)
	}
	if !ok {
		return nil, false
	}
	return m, true
}

// dockerModel reads Model Runner's config (v0.1 and v0.2 alike): config.parameters, quantization, format, architecture and context_size,
// and descriptor.created.
func (r *configReader) dockerModel(top map[string]node, m *rows.ModelConfig) bool {
	cfg, ok := r.mobj(top, "config")
	if !ok || !r.mstrs(cfg, modelField{&m.Parameters, "parameters"}, modelField{&m.Quantization, "quantization"},
		modelField{&m.Format, "format"}, modelField{&m.Architecture, "architecture"}) {
		return false
	}
	if n, found, fine := field(cfg, "context_size"); !fine {
		return false
	} else if found {
		if m.ContextSize, fine = integerOf(n); !fine {
			return false
		}
	}
	desc, ok := r.mobj(top, "descriptor")
	return ok && r.mstrs(desc, modelField{&m.Created, "created"})
}

// modelPack reads a ModelPack config (both spellings): config's facts and capabilities, and descriptor's names, licences and links.
func (r *configReader) modelPack(top map[string]node, m *rows.ModelConfig) bool {
	cfg, ok := r.mobj(top, "config")
	if !ok || !r.mstrs(cfg, modelField{&m.Parameters, "paramSize"}, modelField{&m.Quantization, "quantization"},
		modelField{&m.Format, "format"}, modelField{&m.Architecture, "architecture"}, modelField{&m.Precision, "precision"}) {
		return false
	}
	if m.Capabilities, ok = r.capabilities(cfg); !ok {
		return false
	}
	desc, ok := r.mobj(top, "descriptor")
	if !ok || !r.mstrs(desc, modelField{&m.Name, "name"}, modelField{&m.Family, "family"}, modelField{&m.Version, "version"},
		modelField{&m.Vendor, "vendor"}, modelField{&m.Created, "createdAt"}, modelField{&m.Description, "description"},
		modelField{&m.DocURL, "docURL"}, modelField{&m.SourceURL, "sourceURL"}) {
		return false
	}
	m.Licenses, ok = r.mlist(desc, "licenses")
	return ok
}

// capabilities reads a ModelPack config's capabilities; nil where it names none.
func (r *configReader) capabilities(cfg map[string]node) (*rows.ModelCapabilities, bool) {
	obj, ok := r.mobj(cfg, "capabilities")
	if !ok || obj == nil {
		return nil, ok
	}
	c := &rows.ModelCapabilities{}
	for _, l := range []struct {
		dst  *[]string
		name string
	}{{&c.InputTypes, "inputTypes"}, {&c.OutputTypes, "outputTypes"}, {&c.Languages, "languages"}} {
		if *l.dst, ok = r.mlist(obj, l.name); !ok {
			return nil, false
		}
	}
	if c.ToolUsage, ok = r.mbool(obj, "toolUsage"); !ok {
		return nil, false
	}
	if c.Reasoning, ok = r.mbool(obj, "reasoning"); !ok {
		return nil, false
	}
	if c.InputTypes == nil && c.OutputTypes == nil && c.Languages == nil && c.ToolUsage == nil && c.Reasoning == nil {
		return nil, true
	}
	return c, true
}

// kitModel reads a KitOps config, the Kitfile as JSON: the model's name, version, format (else its framework), description and licence,
// the package's where the model names none (its description first), and the path and the digest kit pack wrote for each layer.
func (r *configReader) kitModel(top map[string]node, m *rows.ModelConfig) bool {
	pkg, ok := r.mobj(top, "package")
	var name, version, description, license string
	if !ok || !r.mstrs(pkg, modelField{&name, "name"}, modelField{&version, "version"}, modelField{&description, "description"},
		modelField{&license, "license"}) {
		return false
	}
	model, ok := r.mobj(top, "model")
	var framework, modelLicense string
	if !ok || !r.mstrs(model, modelField{&m.Name, "name"}, modelField{&m.Version, "version"}, modelField{&m.Format, "format"},
		modelField{&framework, "framework"}, modelField{&modelLicense, "license"}, modelField{&m.Description, "description"}) {
		return false
	}
	m.Name, m.Version, m.Format = firstOf(m.Name, name), firstOf(m.Version, version), firstOf(m.Format, framework)
	m.Description = firstOf(description, m.Description)
	for _, l := range []string{modelLicense, license} {
		if l != "" && !slices.Contains(m.Licenses, l) {
			m.Licenses = append(m.Licenses, l)
		}
	}
	return r.kitFiles(top, model, m)
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// kitFiles reads the path and the digest of every element of the Kitfile kit pack wrote a layer for (R-OCI-049): the model, its parts,
// the code, the datasets, the docs, the prompts and the MCP servers; an element without a digest has no layer of its own.
func (r *configReader) kitFiles(top, model map[string]node, m *rows.ModelConfig) bool {
	elements := []map[string]node{model}
	parts, ok := r.mobjs(model, "parts")
	if !ok {
		return false
	}
	elements = append(elements, parts...)
	for _, name := range []string{"code", "datasets", "docs", "prompts", "mcpServers"} {
		list, ok := r.mobjs(top, name)
		if !ok {
			return false
		}
		elements = append(elements, list...)
	}
	for _, e := range elements {
		path, digest, ok := kitElement(e)
		if !ok {
			return false
		}
		if path == "" || !ValidDigest(digest) {
			continue
		}
		p, cut := clipTo(strings.TrimPrefix(path, "./"), rows.MaxLayerPath)
		if len(m.Files) >= rows.MaxModelFiles || !r.take(digest, p) {
			r.omitted.Other++
			continue
		}
		m.Files = append(m.Files, rows.ModelFile{Digest: digest, Path: p, Cut: cut})
	}
	return true
}

// kitElement is the path and the digest of an element of the Kitfile; ok false where either is no string.
func kitElement(e map[string]node) (path, digest string, ok bool) {
	p, pfound, pok := field(e, "path")
	d, dfound, dok := field(e, "digest")
	if !pok || !dok || (pfound && p.kind != kindString) || (dfound && d.kind != kindString) {
		return "", "", false
	}
	return p.s, d.s, true
}

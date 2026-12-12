package manifest

import "github.com/guided-traffic/quader/internal/formats/oci/rows"

// WebAssembly in a registry (formats/oci.md R-OCI-054, Q-OCI-312). Two layouts are known: the CNCF TAG Runtime's, which `wkg`,
// cargo-component, containerd, Spin and wasmCloud write and read (a config of its own that names the module's target and its interface,
// the module as a layer `application/wasm`), and the older one of `wasm-to-oci`, whose config says nothing. Only the CNCF config is read,
// by the strict reader of an image's configuration (config.go) within bounds of its own: a string at MaxWasmString bytes, cut and marked,
// the exports and the imports at MaxWasmList each, counting what is left out.

// The media types of the two layouts.
const (
	// MediaTypeWasmConfig is the CNCF layout's config; MediaTypeWasmLayer its module.
	MediaTypeWasmConfig = "application/vnd.wasm.config.v0+json"
	MediaTypeWasmLayer  = "application/wasm"
	// MediaTypeWasmToOCIConfig and MediaTypeWasmToOCILayer are wasm-to-oci's.
	MediaTypeWasmToOCIConfig = "application/vnd.wasm.config.v1+json"
	MediaTypeWasmToOCILayer  = "application/vnd.wasm.content.layer.v1+wasm"
)

// The bounds of what the reader keeps of a Wasm config.
const (
	MaxWasmString = 1 << 10
	MaxWasmList   = 256
)

// IsWasm reports whether an artifact type (a manifest's own, else its config's media type) is one of a WebAssembly module's.
func IsWasm(artifactType string) bool {
	switch baseMediaType(artifactType) {
	case MediaTypeWasmConfig, MediaTypeWasmToOCIConfig:
		return true
	}
	return false
}

// wstr reads a string member of a Wasm config, at most MaxWasmString bytes; ok false for a member that is no string.
func (r *configReader) wstr(obj map[string]node, name string) (string, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindString) {
		return "", false
	}
	if !found {
		return "", true
	}
	s, cut := clipTo(n.s, MaxWasmString)
	r.omitted.Cut = r.omitted.Cut || cut
	if !r.take(s) {
		r.omitted.Other++
		return "", true
	}
	return s, true
}

// wlist reads a list of strings of a Wasm config, at most MaxWasmList, each at most MaxWasmString bytes; ok false for a member that is
// no list of strings.
func (r *configReader) wlist(obj map[string]node, name string) ([]string, bool) {
	n, found, ok := field(obj, name)
	if !ok || (found && n.kind != kindArray) {
		return nil, false
	}
	var out []string
	for i, it := range n.arr {
		if it.kind != kindString {
			return nil, false
		}
		s, cut := clipTo(it.s, MaxWasmString)
		r.omitted.Cut = r.omitted.Cut || cut
		if i >= MaxWasmList || !r.take(s) {
			r.omitted.Other += len(n.arr) - i
			break
		}
		out = append(out, s)
	}
	return out, true
}

// wasm reads the CNCF layout's config: created, author, architecture, os and, for a component, its target world, exports and imports.
// layerDigests is not read: the manifest names the layers.
func (r *configReader) wasm(root node) (*rows.WasmConfig, bool) {
	if root.kind != kindObject {
		return nil, false
	}
	w := &rows.WasmConfig{}
	for _, f := range []struct {
		dst  *string
		name string
	}{{&w.Created, "created"}, {&w.Author, "author"}, {&w.Architecture, "architecture"}, {&w.OS, "os"}} {
		var ok bool
		if *f.dst, ok = r.wstr(root.obj, f.name); !ok {
			return nil, false
		}
	}
	c, found, ok := field(root.obj, "component")
	switch {
	case !ok, found && c.kind != kindObject:
		return nil, false
	case !found:
		return w, true
	}
	if w.Target, ok = r.wstr(c.obj, "target"); !ok {
		return nil, false
	}
	if w.Exports, ok = r.wlist(c.obj, "exports"); !ok {
		return nil, false
	}
	if w.Imports, ok = r.wlist(c.obj, "imports"); !ok {
		return nil, false
	}
	// wkg v0.16.3 writes a component member and os wasip2 for a core module too, with no interface and no target [V, the recording of
	// R-OCI-054]: only a world or an interface tells a component (Q-OCI-327).
	w.Component = w.Target != "" || len(w.Exports) > 0 || len(w.Imports) > 0
	return w, true
}

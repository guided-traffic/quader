package ollama

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The reader of a model's manifest and of a model list (R-OLL-004, Q-OLL-1): the format's own, on the bounded scan of
// internal/formats/untrusted, as strict as R-OCI-013 step 3. The standard decoder keeps the last of two equal keys, matches a key
// against a field without regard to case, replaces an invalid byte and takes a number where an integer is meant; two readers that read
// one document two ways is how a registry stores what a client reads otherwise. So the reader builds the tree itself and refuses what
// could be read two ways. What it does not interpret (unknown members, a layer's from and name) stays in the bytes, which are stored as
// they came.

// The two manifest types a repository takes (R-OLL-004).
const (
	// TypeModel is a model: a config and layers.
	TypeModel = "application/vnd.docker.distribution.manifest.v2+json"
	// TypeList is a model list: children that Ollama fetches as blobs.
	TypeList = "application/vnd.ollama.manifest.list.v2+json"
)

// The bounds of R-OLL-004.
const (
	// MaxManifestBytes bounds a manifest or a list.
	MaxManifestBytes = 4 << 20
	// MaxDescriptors bounds the layers of a model and the entries of a list: what an OCI image may name (Q-OLL-71). A model in
	// safetensors has a layer per tensor, 2,220 in the largest measured. The different models of a list are bounded by maxListModels.
	MaxDescriptors = 10_000
	// maxChildText bounds a child's runner and format, as the table does.
	maxChildText = 64
	maxDepth     = 32
	maxValues    = 100_000
)

// Descriptor is a config or a layer of a model.
type Descriptor struct {
	MediaType string
	Digest    string
	Sum       [32]byte
	Size      int64
	// Embeds says that the document carries content beside the digest (embeds).
	Embeds bool
}

// Child is one entry of a list: a model the client fetches as a blob of the name (Q-OLL-8).
type Child struct {
	MediaType string
	Digest    string
	Sum       [32]byte
	Runner    string
	Format    string
	// Embeds says that the document carries content beside the digest (embeds).
	Embeds bool
}

// Manifest is what the reader read of a model or a list.
type Manifest struct {
	// MediaType is TypeModel or TypeList.
	MediaType string
	// Digest and Sum are the SHA-256 of the bytes; Size their length.
	Digest string
	Sum    [32]byte
	Size   int64
	// Config and Layers are a model's; Children a list's.
	Config   *Descriptor
	Layers   []Descriptor
	Children []Child
	// Runner and Format are what a model says of itself ("mlx" and "safetensors", "llamacpp" and "gguf"), "" where it names none or names
	// it in no text of at most 64 bytes: they decide nothing a client reads, so nothing is refused for them.
	Runner string
	Format string
}

// IsList reports whether the manifest is a model list.
func (m *Manifest) IsList() bool { return m.MediaType == TypeList }

// ContentSize is the sum of a model's config and layers, at most the largest int64: the sizes are what the document claims, and their sum
// must not wrap. It is 0 for a list, whose children name no size.
func (m *Manifest) ContentSize() int64 {
	if m.Config == nil {
		return 0
	}
	n := m.Config.Size
	for _, l := range m.Layers {
		n = addSize(n, l.Size)
	}
	return n
}

// addSize adds two sizes and stops at the largest int64.
func addSize(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// Blobs are the config and the layers of a model, the config first, each digest once.
func (m *Manifest) Blobs() []Descriptor {
	if m.Config == nil {
		return nil
	}
	out := []Descriptor{*m.Config}
	seen := map[[32]byte]bool{m.Config.Sum: true}
	for _, l := range m.Layers {
		if !seen[l.Sum] {
			seen[l.Sum] = true
			out = append(out, l)
		}
	}
	return out
}

// Embedded are the digests of what the document carries content of, the config first. Each is a blob: Ollama fetches a list's children as
// blobs too (Q-OLL-8).
func (m *Manifest) Embedded() []string {
	var out []string
	add := func(digest string, embeds bool) {
		if embeds {
			out = append(out, digest)
		}
	}
	if m.Config != nil {
		add(m.Config.Digest, m.Config.Embeds)
	}
	for i := range m.Layers {
		add(m.Layers[i].Digest, m.Layers[i].Embeds)
	}
	for i := range m.Children {
		add(m.Children[i].Digest, m.Children[i].Embeds)
	}
	return out
}

// MediaTypeOf reads the manifest type of a push's Content-Type: one of the two types, parameters dropped (R-OLL-009).
func MediaTypeOf(contentType string) (string, error) {
	mt, _, err := mime.ParseMediaType(contentType)
	if err == nil && (mt == TypeModel || mt == TypeList) {
		return mt, nil
	}
	return "", errManifestInvalid("The Content-Type names neither a model (" + TypeModel + ") nor a model list (" + TypeList + ").")
}

func invalidf(format string, args ...any) error {
	return errManifestInvalid("The manifest is not valid: " + fmt.Sprintf(format, args...) + ".")
}

func tooLarge(opts ...errs.Option) error {
	return errs.E(errs.TooLarge, errs.CodeOllamaSizeInvalid, "The manifest is larger than 4 MiB or holds more than 100,000 JSON values.", opts...)
}

// overBound is the refusal of a manifest that names n of what, more than limit: a client still reads MANIFEST_INVALID, and the error
// carries the bound, so a download from a remote names the refusal as Quader's and does not retry it (remote-curation.md R-CUR-034).
func overBound(subject, what string, key errs.BoundKey, limit, n int) error {
	return errs.E(errs.Invalid, errs.CodeOllamaManifestInvalid, fmt.Sprintf("The manifest is not valid: %s names more than %d %s.", subject, limit, what),
		errs.WithBound(key, int64(limit), int64(n)))
}

// Parse reads data as a manifest of the type mediaType names (R-OLL-004).
func Parse(data []byte, mediaType string) (*Manifest, error) {
	if len(data) > MaxManifestBytes {
		return nil, tooLarge(errs.WithBound(errs.BoundModelManifestBytes, MaxManifestBytes, int64(len(data))))
	}
	if mediaType != TypeModel && mediaType != TypeList {
		return nil, errManifestInvalid("The manifest is neither a model (" + TypeModel + ") nor a model list (" + TypeList + ").")
	}
	if err := untrusted.CheckJSON(data, untrusted.Limits{JSONDepth: maxDepth, JSONMembers: maxValues}); err != nil {
		if b, over := errs.BoundIs(err, errs.BoundUpstreamDocumentValues); over {
			return nil, tooLarge(errs.WithBound(errs.BoundModelManifestValues, b.Limit, b.Value))
		}
		return nil, tooLarge(errs.WithCause(err)) // its depth
	}
	root, err := readTree(data)
	if err != nil {
		return nil, err
	}
	obj, err := root.object("the document")
	if err != nil {
		return nil, err
	}
	if v, err := obj.integer("schemaVersion", true); err != nil {
		return nil, err
	} else if v != 2 {
		return nil, invalidf("schemaVersion is %d, not 2", v)
	}
	if mt, ok, err := obj.text("mediaType", false); err != nil {
		return nil, err
	} else if ok && mt != mediaType {
		return nil, invalidf("its mediaType %q is not the type the request names, %q", mt, mediaType)
	}
	m := &Manifest{MediaType: mediaType, Sum: sha256.Sum256(data), Size: int64(len(data))}
	m.Digest = DigestText(m.Sum)
	if mediaType == TypeList {
		err = m.readList(obj)
	} else {
		err = m.readModel(obj)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manifest) readModel(obj fields) error {
	cfg, ok := obj["config"]
	if !ok {
		return invalidf("a model names no config")
	}
	c, err := descriptorOf(cfg, "the config")
	if err != nil {
		return err
	}
	m.Config = &c
	m.Runner, m.Format = obj.word("runner"), obj.word("format")
	layers, err := obj.array("layers")
	if err != nil {
		return err
	}
	if len(layers) > MaxDescriptors {
		return overBound("a model", "layers", errs.BoundModelLayers, MaxDescriptors, len(layers))
	}
	var named references
	if err := named.add(c.Digest, c.Sum, c.Size); err != nil {
		return err
	}
	for i, l := range layers {
		d, err := descriptorOf(l, fmt.Sprintf("layer %d", i))
		if err != nil {
			return err
		}
		if err := named.add(d.Digest, d.Sum, d.Size); err != nil {
			return err
		}
		m.Layers = append(m.Layers, d)
	}
	return nil
}

func (m *Manifest) readList(obj fields) error {
	children, err := obj.array("manifests")
	if err != nil {
		return err
	}
	if len(children) > MaxDescriptors {
		return overBound("a model list", "children", errs.BoundModelListChildren, MaxDescriptors, len(children))
	}
	var named references
	for i, n := range children {
		what := fmt.Sprintf("child %d", i)
		o, err := n.object(what)
		if err != nil {
			return err
		}
		var c Child
		if c.MediaType, c.Digest, c.Sum, err = typeAndDigest(o, what); err != nil {
			return err
		}
		size, ok, err := o.optionalInteger("size")
		if err != nil {
			return err
		}
		if !ok {
			size = noSize
		}
		if err := named.add(c.Digest, c.Sum, size); err != nil {
			return err
		}
		for _, f := range []struct {
			key string
			dst *string
		}{{"runner", &c.Runner}, {"format", &c.Format}} {
			v, _, err := o.text(f.key, false)
			if err != nil {
				return err
			}
			if len(v) > maxChildText {
				return invalidf("the %s of %s is longer than %d bytes", f.key, what, maxChildText)
			}
			*f.dst = v
		}
		c.Embeds = o.embeds()
		m.Children = append(m.Children, c)
	}
	if n := len(named.list); n > maxListModels {
		return overBound("a model list", "different models", errs.BoundModelListChildren, maxListModels, n)
	}
	return nil
}

func descriptorOf(n node, what string) (Descriptor, error) {
	o, err := n.object(what)
	if err != nil {
		return Descriptor{}, err
	}
	var d Descriptor
	if d.MediaType, d.Digest, d.Sum, err = typeAndDigest(o, what); err != nil {
		return Descriptor{}, err
	}
	if d.Size, err = o.integer("size", true); err != nil {
		return Descriptor{}, err
	}
	d.Embeds = o.embeds()
	return d, nil
}

// embeds reports whether a descriptor has a data member, as the image specification names embedded content, that is not the empty object
// `{}`, whatever the case of its letters.
func (o fields) embeds() bool {
	for k, v := range o {
		if strings.EqualFold(k, "data") && (v.kind != kindString || v.s != "e30=") {
			return true
		}
	}
	return false
}

func typeAndDigest(o fields, what string) (mt, digest string, sum [32]byte, err error) {
	if mt, _, err = o.text("mediaType", true); err != nil {
		return "", "", sum, err
	}
	if !validMediaType(mt) {
		return "", "", sum, invalidf("the mediaType of %s is not type/subtype as RFC 6838 writes it", what)
	}
	if digest, _, err = o.text("digest", true); err != nil {
		return "", "", sum, err
	}
	var ok bool
	if sum, ok = ParseDigest(digest); !ok {
		return "", "", sum, invalidf("the digest of %s is not sha256: and 64 lower-case hexadecimal digits", what)
	}
	return mt, digest, sum, nil
}

// validMediaType is RFC 6838's type "/" subtype, each a restricted-name of 1 to 127 characters that starts with a letter or a digit,
// without parameters.
func validMediaType(s string) bool {
	t, sub, ok := strings.Cut(s, "/")
	return ok && restrictedName(t) && restrictedName(sub)
}

func restrictedName(s string) bool {
	if s == "" || len(s) > 127 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		alnum := c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if i == 0 && !alnum || !alnum && !strings.ContainsRune("!#$&-^_.+", rune(c)) {
			return false
		}
	}
	return true
}

// The tree of the strict reader.

type nodeKind uint8

const (
	kindNull nodeKind = iota
	kindBool
	kindNumber
	kindString
	kindArray
	kindObject
)

// node is one JSON value; s holds a string or the text of a number.
type node struct {
	kind nodeKind
	s    string
	arr  []node
	obj  fields
}

// fields are the members of an object.
type fields map[string]node

func (n node) object(what string) (fields, error) {
	if n.kind != kindObject {
		return nil, invalidf("%s is not an object", what)
	}
	return n.obj, nil
}

func (o fields) text(key string, required bool) (string, bool, error) {
	n, ok := o[key]
	switch {
	case !ok && required:
		return "", false, invalidf("the member %s is missing", key)
	case !ok:
		return "", false, nil
	case n.kind != kindString:
		return "", false, invalidf("the member %s is not a string", key)
	}
	return n.s, true, nil
}

// word is a member that is a string of at most maxChildText bytes, "" for any other.
func (o fields) word(key string) string {
	if n := o[key]; n.kind == kindString && len(n.s) <= maxChildText {
		return n.s
	}
	return ""
}

func (o fields) array(key string) ([]node, error) {
	n, ok := o[key]
	switch {
	case !ok:
		return nil, invalidf("the member %s is missing", key)
	case n.kind != kindArray:
		return nil, invalidf("the member %s is not an array", key)
	}
	return n.arr, nil
}

// integer reads a member that is a plain non-negative integer: digits without a sign, a fraction, an exponent or a leading zero.
func (o fields) integer(key string, required bool) (int64, error) {
	v, ok, err := o.optionalInteger(key)
	if err == nil && !ok && required {
		err = invalidf("the member %s is missing", key)
	}
	return v, err
}

func (o fields) optionalInteger(key string) (int64, bool, error) {
	n, ok := o[key]
	if !ok {
		return 0, false, nil
	}
	if n.kind != kindNumber || n.s == "" || n.s[0] == '-' || len(n.s) > 1 && n.s[0] == '0' {
		return 0, false, invalidf("the member %s is not a plain non-negative integer", key)
	}
	v, err := strconv.ParseInt(n.s, 10, 64)
	if err != nil {
		return 0, false, invalidf("the member %s is not a plain non-negative integer", key)
	}
	return v, true, nil
}

// knownKey is the spelling of a member Ollama's reader and this one read, found by its folded spelling: Go's decoder, which Ollama
// uses, takes "Layers" for "layers", so a document that spells one so would be read two ways.
func knownKey(folded string) (string, bool) {
	for _, k := range [...]string{"schemaVersion", "mediaType", "config", "layers", "manifests", "digest", "size", "runner", "format", "from", "name"} {
		if strings.ToLower(k) == folded {
			return k, true
		}
	}
	return "", false
}

type treeReader struct {
	dec    *json.Decoder
	values int
	depth  int
}

// readTree reads the one JSON value of data: UTF-8 without an unpaired surrogate escape, no data after the value, no key twice and no
// two keys of one object that differ only in case.
func readTree(data []byte) (node, error) {
	if !utf8.Valid(data) {
		return node{}, invalidf("it is not valid UTF-8")
	}
	if err := checkSurrogates(data); err != nil {
		return node{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	r := &treeReader{dec: dec}
	n, err := r.value()
	if err != nil {
		return node{}, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return node{}, invalidf("it holds data after its first value")
	}
	return n, nil
}

func (r *treeReader) value() (node, error) {
	tok, err := r.dec.Token()
	if err != nil {
		return node{}, invalidf("it is not valid JSON")
	}
	if r.values++; r.values > maxValues {
		return node{}, tooLarge(errs.WithBound(errs.BoundModelManifestValues, maxValues, int64(r.values)))
	}
	switch t := tok.(type) {
	case json.Delim:
		if r.depth++; r.depth > maxDepth {
			return node{}, tooLarge(errs.WithBound(errs.BoundUpstreamDocumentDepth, maxDepth, int64(r.depth)))
		}
		defer func() { r.depth-- }()
		if t == '{' {
			return r.object()
		}
		return r.array()
	case string:
		return node{kind: kindString, s: t}, nil
	case json.Number:
		return node{kind: kindNumber, s: string(t)}, nil
	case bool:
		return node{kind: kindBool}, nil
	case nil:
		return node{kind: kindNull}, nil
	}
	return node{}, invalidf("it is not valid JSON")
}

func (r *treeReader) object() (node, error) {
	obj := fields{}
	folded := map[string]string{}
	for r.dec.More() {
		kt, err := r.dec.Token()
		if err != nil {
			return node{}, invalidf("it is not valid JSON")
		}
		key, ok := kt.(string)
		if !ok {
			return node{}, invalidf("it is not valid JSON")
		}
		if _, dup := obj[key]; dup {
			return node{}, invalidf("it names the key %q twice", key)
		}
		if other, dup := folded[strings.ToLower(key)]; dup {
			return node{}, invalidf("it names the keys %q and %q, which differ only in case", other, key)
		}
		folded[strings.ToLower(key)] = key
		if k, known := knownKey(strings.ToLower(key)); known && k != key {
			return node{}, invalidf("it names the key %q, which a reader that ignores case takes for %q", key, k)
		}
		v, err := r.value()
		if err != nil {
			return node{}, err
		}
		obj[key] = v
	}
	if _, err := r.dec.Token(); err != nil {
		return node{}, invalidf("it is not valid JSON")
	}
	return node{kind: kindObject, obj: obj}, nil
}

func (r *treeReader) array() (node, error) {
	var arr []node
	for r.dec.More() {
		v, err := r.value()
		if err != nil {
			return node{}, err
		}
		arr = append(arr, v)
	}
	if _, err := r.dec.Token(); err != nil {
		return node{}, invalidf("it is not valid JSON")
	}
	return node{kind: kindArray, arr: arr}, nil
}

// checkSurrogates refuses an escape that names half of a surrogate pair without the other half: the standard decoder turns it into
// U+FFFD, so the stored string would not be the one the bytes spell.
func checkSurrogates(data []byte) error {
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if !inString {
			inString = c == '"'
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if i+1 >= len(data) || data[i+1] != 'u' {
				i++
				continue
			}
			hi, ok := hex4(data, i+2)
			if !ok {
				return nil // the decoder refuses it
			}
			i += 5
			switch {
			case hi >= 0xD800 && hi < 0xDC00:
				lo, ok := uint32(0), false
				if i+6 < len(data) && data[i+1] == '\\' && data[i+2] == 'u' {
					lo, ok = hex4(data, i+3)
				}
				if !ok || lo < 0xDC00 || lo > 0xDFFF {
					return invalidf("it holds an unpaired surrogate escape")
				}
				i += 6
			case hi >= 0xDC00 && hi <= 0xDFFF:
				return invalidf("it holds an unpaired surrogate escape")
			}
		}
	}
	return nil
}

func hex4(data []byte, at int) (uint32, bool) {
	if at+4 > len(data) {
		return 0, false
	}
	v, err := strconv.ParseUint(string(data[at:at+4]), 16, 32)
	return uint32(v), err == nil
}

package repodata

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A modules file is read by one reader, for the upload of an attached document (CheckAttached) and for the merge of a virtual repository
// (MergeModules), one YAML document at a time (Q-RPM-210):
//
//	file ─▶ lines to the next marker (≤ ModuleBytes) ─▶ yamlscan (≤ ModuleIndicators) ─▶ charge ─▶ yaml.Node ─▶ kind and identity
//
// The YAML module builds a document's whole tree, some 50 to 80 times the text for a dense one, so the text is bounded and scanned before
// and the tree is garbage before the next document is read. The identity is read from the nodes, never decoded into Go values: decoding a
// mapping compares each key with every other, which took 12 s for 50,000 keys [measured 2026-12-23].

// moduleIdentity returns the members of data that identify a document of a kind in a merge (Q-RPM-39), nil for a kind that a modules.yaml
// may not hold (Q-RPM-48).
func moduleIdentity(kind string) []string {
	switch kind {
	case "modulemd":
		return []string{"name", "stream", "version", "context", "arch"}
	case "modulemd-defaults":
		return []string{"module"}
	case "modulemd-obsoletes":
		return []string{"module", "stream", "context", "modified"}
	case "modulemd-translations":
		return []string{"module", "stream", "modified"}
	}
	return nil
}

// module is one document of a modules file.
type module struct {
	// kind is the document's member document; known says that moduleIdentity names its identity.
	kind  string
	known bool
	// key is the document's identity: its kind and the values as they are written, or its bytes for an unknown kind.
	key string
}

// eachModule calls fn with every document of a modules file in the file's order, without its markers and ended by a line feed; raw is
// valid only during the call. A line "---" (or "--- " and content) starts a document, a line "..." ends one; documents of white space and
// comments alone are passed over. It returns the number of documents. The memory guard's refusal and the context's error pass through.
func eachModule(ctx context.Context, r io.Reader, lim Limits, fn func(m module, raw []byte) error) (int, error) {
	n := 0
	var doc []byte
	flush := func() error {
		raw := doc
		doc = doc[:0]
		if !hasContent(raw) {
			return nil
		}
		if n++; n > lim.Elements {
			return invalid("modules", "more than %d documents", lim.Elements)
		}
		if raw[len(raw)-1] != '\n' {
			raw = append(raw, '\n')
		}
		m, err := readModule(ctx, raw, lim)
		if err != nil {
			return err
		}
		return fn(m, raw)
	}
	br := bufio.NewReaderSize(r, 64<<10)
	for lineStart := true; ; {
		part, err := br.ReadSlice('\n') // a line, or as much of a long one as the buffer holds
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
			return n, err
		}
		if lineStart {
			var marker bool
			if part, marker = afterMarker(part); marker {
				if err := flush(); err != nil {
					return n, err
				}
			}
		}
		if len(doc)+len(part) > lim.ModuleBytes {
			return n, invalid("modules", "a document is larger than %d bytes", lim.ModuleBytes)
		}
		doc = append(doc, part...)
		if errors.Is(err, io.EOF) {
			return n, flush()
		}
		lineStart = err == nil
	}
}

// afterMarker returns what a line holds after a document marker, and whether it starts with one.
func afterMarker(line []byte) (rest []byte, marker bool) {
	switch t := bytes.TrimRight(line, "\r\n"); {
	case bytes.Equal(t, []byte("---")), bytes.Equal(t, []byte("...")):
		return nil, true
	case bytes.HasPrefix(t, []byte("--- ")):
		return line[4:], true
	}
	return line, false
}

// hasContent reports whether doc holds a line other than white space and comments.
func hasContent(doc []byte) bool {
	for line := range bytes.Lines(doc) {
		if t := bytes.TrimSpace(line); len(t) > 0 && t[0] != '#' {
			return true
		}
	}
	return false
}

// readModule reads the kind and the identity of one document within lim, charging the YAML module's tree to the request's memory guard
// before it is built.
func readModule(ctx context.Context, raw []byte, lim Limits) (module, error) {
	if err := ctx.Err(); err != nil {
		return module{}, err
	}
	if !utf8.Valid(raw) { // the YAML module reads UTF-16 as well, which no merged file can hold beside UTF-8
		return module{}, invalid("modules", "a document is not UTF-8")
	}
	ind := yamlscan.Indicators(raw)
	if ind > lim.ModuleIndicators {
		return module{}, invalid("modules", "a document holds more than %d YAML nodes", lim.ModuleIndicators)
	}
	release, err := workmem.Charge(ctx, yamlscan.TreeCost(len(raw), ind))
	if err != nil {
		return module{}, err
	}
	defer release()
	var root, second yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&root); err != nil {
		return module{}, invalid("modules", "a document is not YAML: %.200s", err)
	}
	// A marker that eachModule does not take for one ("... " with a space, "---" and a tab) would carry a document past the check.
	if err := dec.Decode(&second); !errors.Is(err, io.EOF) || len(root.Content) != 1 {
		return module{}, invalid("modules", "a document holds a second one, behind a marker that is not a line of --- or ... alone")
	}
	return identify(root.Content[0], raw, lim)
}

// identify reads a document's kind and identity from its tree. Each value it reads is a scalar, taken as it is written: 1.10 is not 1.1.
func identify(doc *yaml.Node, raw []byte, lim Limits) (module, error) {
	top, err := members(doc, "document", "data")
	if err != nil {
		return module{}, err
	}
	kind, err := scalar(top["document"], "document", lim)
	if err != nil {
		return module{}, err
	}
	names := moduleIdentity(kind)
	if names == nil {
		return module{kind: kind, key: "\x01" + string(raw)}, nil
	}
	data := top["data"]
	if data == nil || data.Tag == "!!null" {
		data = &yaml.Node{Kind: yaml.MappingNode}
	}
	values, err := members(data, names...)
	if err != nil {
		return module{}, err
	}
	key := []string{kind}
	for _, name := range names {
		v, err := scalar(values[name], name, lim)
		if err != nil {
			return module{}, err
		}
		key = append(key, v)
	}
	return module{kind: kind, known: true, key: strings.Join(key, "\x00")}, nil
}

// members returns the values a mapping gives the names, each named once. A merge key is refused, since it may name any of them.
func members(m *yaml.Node, names ...string) (map[string]*yaml.Node, error) {
	if m.Kind != yaml.MappingNode {
		return nil, invalid("modules", "a document or its data is not a mapping")
	}
	out := make(map[string]*yaml.Node, len(names))
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Tag == "!!merge" {
			return nil, invalid("modules", "a document or its data holds a merge key")
		}
		for _, name := range names {
			if k.Kind != yaml.ScalarNode || k.Value != name {
				continue
			}
			if out[name] != nil {
				return nil, invalid("modules", "a document names its %s twice", name)
			}
			out[name] = m.Content[i+1]
		}
	}
	return out, nil
}

// scalar is the text of a value as the document writes it, "" for an absent one; a mapping, a list and an alias are refused.
func scalar(v *yaml.Node, name string, lim Limits) (string, error) {
	switch {
	case v == nil:
		return "", nil
	case v.Kind != yaml.ScalarNode:
		return "", invalid("modules", "the %s of a document is a mapping, a list or an alias, not a value", name)
	case len(v.Value) > lim.StringBytes:
		return "", invalid("modules", "the %s of a document is longer than %d bytes", name, lim.StringBytes)
	}
	return v.Value, nil
}

// MergeModules merges the members' module metadata in the members' order (R-RPM-020, Q-RPM-39): their YAML documents one after
// another, a document whose identity an earlier one carries left out. A document eachModule does not read refuses the merge.
func MergeModules(ctx context.Context, members []Document, lim Limits) ([]byte, error) {
	k := newKeyed("modules")
	for _, open := range members {
		r, err := open()
		if err != nil {
			return nil, err
		}
		if _, err := eachModule(ctx, r, lim, func(m module, raw []byte) error {
			return k.add(m.key, []byte("---\n"), raw, []byte("...\n"))
		}); err != nil {
			return nil, err
		}
	}
	return k.out.Bytes(), nil
}

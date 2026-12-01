package v1

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// served is what GET /api/v1/openapi.yaml and /api/v1/openapi.json answer (R-API-002): the document's bytes as loaded, and
// where servers[0].url stands in them, the one value a request changes (the base URL the client reached).
type served struct {
	// raw is the document as loaded, never changed.
	raw []byte
	// url is servers[0].url as the document writes it, at the byte range urlAt of raw; empty when the document has none.
	url   string
	urlAt [2]int

	// json is the document as JSON with a marker for servers[0].url at jsonAt, rendered by the first request for it and kept
	// (about 1.4 MB): rendering costs a parse of the whole document, which a public operation must not cost every request.
	jsonOnce sync.Once
	json     []byte
	jsonAt   [2]int
	jsonErr  error
}

// serverURLMarker stands for servers[0].url in the rendered JSON.
const serverURLMarker = "quader-openapi-server-url-7c1f"

// findServerURL records where servers[0].url is written, so that a served document carries the request's base URL without a
// parse. The value is a plain scalar, as the document writes it.
func (s *served) findServerURL(root *yaml.Node) error {
	url := serverURLNode(root)
	if url == nil {
		return nil
	}
	start := lineStart(s.raw, url.Line)
	for i := 1; i < url.Column && start >= 0 && start < len(s.raw); i++ { // a column counts characters
		_, size := utf8.DecodeRune(s.raw[start:])
		start += size
	}
	end := start + len(url.Value)
	if url.Kind != yaml.ScalarNode || url.Style != 0 || url.Value == "" || start < 0 || end > len(s.raw) ||
		string(s.raw[start:end]) != url.Value {
		return errors.New("servers[0].url must be a plain scalar")
	}
	s.url, s.urlAt = url.Value, [2]int{start, end}
	return nil
}

// serverURLNode is the value node of servers[0].url; nil when the document has none.
func serverURLNode(root *yaml.Node) *yaml.Node {
	n := root
	if n.Kind == yaml.DocumentNode && len(n.Content) == 1 {
		n = n.Content[0]
	}
	servers := mapValue(n, "servers")
	if servers == nil || servers.Kind != yaml.SequenceNode || len(servers.Content) == 0 {
		return nil
	}
	return mapValue(servers.Content[0], "url")
}

func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// lineStart is the byte offset of the 1-based line in b; -1 when b has fewer lines.
func lineStart(b []byte, line int) int {
	off := 0
	for range line - 1 {
		i := bytes.IndexByte(b[off:], '\n')
		if i < 0 {
			return -1
		}
		off += i + 1
	}
	return off
}

// YAML is the document as loaded with servers[0].url set to baseURL, the document's own without one (R-API-002). The value is
// written as a double-quoted scalar.
func (s *served) YAML(baseURL string) net.Buffers {
	if s.url == "" {
		return net.Buffers{s.raw}
	}
	return spliced(s.raw, s.urlAt, s.serverURL(baseURL))
}

// JSON is the document as JSON with servers[0].url set to baseURL, the document's own without one (R-API-002).
func (s *served) JSON(baseURL string) (net.Buffers, error) {
	s.jsonOnce.Do(s.renderJSON)
	if s.jsonErr != nil {
		return nil, s.jsonErr
	}
	if s.url == "" {
		return net.Buffers{s.json}, nil
	}
	return spliced(s.json, s.jsonAt, s.serverURL(baseURL)), nil
}

func (s *served) serverURL(baseURL string) string {
	if baseURL == "" {
		return s.url
	}
	return baseURL
}

func (s *served) renderJSON() {
	var root yaml.Node
	if err := yaml.Unmarshal(s.raw, &root); err != nil {
		s.jsonErr = err
		return
	}
	if url := serverURLNode(&root); url != nil {
		url.Value = serverURLMarker
	}
	var tree any
	if err := root.Decode(&tree); err != nil {
		s.jsonErr = err
		return
	}
	b, err := json.Marshal(tree)
	if err != nil {
		s.jsonErr = err
		return
	}
	if s.url != "" {
		marker := []byte(`"` + serverURLMarker + `"`)
		i := bytes.Index(b, marker)
		if i < 0 || bytes.LastIndex(b, marker) != i {
			s.jsonErr = errors.New("openapi document: servers[0].url is not once in the rendered JSON")
			return
		}
		s.jsonAt = [2]int{i, i + len(marker)}
	}
	s.json = b
}

// spliced is b with the range at replaced by value as a JSON string, which is a YAML double-quoted scalar too.
func spliced(b []byte, at [2]int, value string) net.Buffers {
	v, _ := json.Marshal(value) // a string always encodes
	return net.Buffers{b[:at[0]], v, b[at[1]:]}
}

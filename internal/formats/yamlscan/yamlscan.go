// Package yamlscan bounds the node tree go.yaml.in/yaml/v3 builds of an untrusted YAML document before the tree is built
// (formats/rubygems.md Q-GEMS-34): a linear scan counts the bytes that may begin a node, the reader refuses a count above its bound and
// charges the tree's cost to the request's memory guard. RubyGems' specification and pub's pubspec are read so.
//
//	document ─▶ Indicators ≤ the reader's bound ─▶ charge TreeCost (+ the reader's own terms) ─▶ yaml.Node
//
// It is a leaf: the standard library only.
package yamlscan

const (
	// NodesPerIndicator is the most nodes the tree holds per indicator besides its root: ["a":b], one indicator, is four nodes, a
	// sequence, a mapping, a key and a value.
	NodesPerIndicator = 3
	// NodeBytes is what the YAML module's tree costs per node [measured 2026-12-18: 205 bytes a node for a list of 1,048,576 entries].
	NodeBytes = 256
)

// Indicators counts the bytes that may begin a node: "-", "?" and ":" before white space or the end, ":" before a flow indicator, and
// every ",", "[" and "{". Strings and comments are not skipped, so the count errs high. Every node of the tree but the root begins at one
// of them, and one of them begins at most NodesPerIndicator nodes.
func Indicators(doc []byte) int {
	n := 0
	for i, c := range doc {
		switch c {
		case ',', '[', '{':
			n++
		case '-', '?', ':':
			if i+1 == len(doc) {
				n++
				continue
			}
			switch doc[i+1] {
			case ' ', '\t', '\n', '\r':
				n++
			case ',', '[', ']', '{', '}':
				if c == ':' {
					n++
				}
			}
		}
	}
	return n
}

// TreeCost is the work memory the YAML module holds for the tree of a document of n bytes with the given count of indicators: the most
// nodes the count allows at NodeBytes each, and twice the document's bytes.
func TreeCost(n, indicators int) int64 {
	return int64(NodesPerIndicator*indicators+1)*NodeBytes + 2*int64(n)
}

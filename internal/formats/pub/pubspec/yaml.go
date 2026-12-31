package pubspec

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// writer walks the tree once, aliases followed, and writes the JSON of what Dart's YAML reader loads.
type writer struct {
	src   *source
	out   []byte
	nodes int
	uses  map[*yaml.Node]int
	tags  map[*yaml.Node]tagInfo
	opens map[*yaml.Node]int      // where the "?" stands that opens a node of a flow collection, -1 for none
	colon map[*yaml.Node]struct{} // the keys flowColon took
	keys  map[*yaml.Node]struct{} // the scalars flowKey found to be keys
	open  map[string]struct{}     // the anchors of the collections the walk is in
	alias int                     // how many aliases the walk is in

	unmask *strings.Replacer // puts the characters of wideBreaks back into a scalar, nil where the document holds none
}

func newWriter(doc []byte) *writer {
	return &writer{
		src: newSource(doc), uses: map[*yaml.Node]int{}, tags: map[*yaml.Node]tagInfo{},
		opens: map[*yaml.Node]int{}, colon: map[*yaml.Node]struct{}{},
		keys: map[*yaml.Node]struct{}{}, open: map[string]struct{}{},
	}
}

// value writes the JSON of n at the nesting depth.
func (w *writer) value(n *yaml.Node, depth int) error {
	if w.nodes++; w.nodes > MaxNodes {
		return invalid("holds more than %d YAML nodes", MaxNodes)
	}
	if n.Kind == yaml.AliasNode {
		target, err := w.follow(n)
		if err != nil {
			return err
		}
		w.alias++
		defer func() { w.alias-- }()
		return w.value(target, depth)
	}
	if n.Kind != yaml.ScalarNode && n.Anchor != "" && w.alias == 0 {
		w.open[n.Anchor] = struct{}{}
		defer delete(w.open, n.Anchor)
	}
	var err error
	switch n.Kind {
	case yaml.ScalarNode:
		var v scalarValue
		if v, err = w.scalar(n); err == nil {
			err = w.write(v)
		}
	case yaml.SequenceNode:
		err = w.sequence(n, depth+1)
	case yaml.MappingNode:
		err = w.mapping(n, depth+1)
	default:
		err = invalid("line %d holds a node of an unknown kind", n.Line)
	}
	return err
}

// follow is the node the alias n stands for. An alias is refused in the collection its anchor stands on, by the anchor's name; what an
// alias stands for was read where it is written.
func (w *writer) follow(n *yaml.Node) (*yaml.Node, error) {
	if n.Alias == nil {
		return nil, invalid("line %d holds an alias without its anchor", n.Line)
	}
	if off, ok := w.src.offset(n.Line, n.Column); ok {
		if _, err := w.src.anchorName(off+1, n.Line); err != nil {
			return nil, err
		}
	}
	if _, open := w.open[n.Value]; open && w.alias == 0 {
		return nil, invalid("line %d uses the anchor %q within the collection it stands on", n.Line, cut(n.Value))
	}
	if w.uses[n.Alias]++; w.uses[n.Alias] > MaxAliasUses {
		return nil, invalid("uses the anchor %q more than %d times", cut(n.Value), MaxAliasUses)
	}
	return n.Alias, nil
}

func (w *writer) sequence(n *yaml.Node, depth int) error {
	if err := w.collection(n, depth, "seq"); err != nil {
		return err
	}
	w.out = append(w.out, '[')
	for i, c := range n.Content {
		if i > 0 {
			w.out = append(w.out, ',')
		}
		if n.Style&yaml.FlowStyle != 0 {
			if err := w.flowIndicators(c); err != nil {
				return err
			}
			if done, err := w.flowItem(c, depth); err != nil {
				return err
			} else if done {
				continue
			}
		}
		if err := w.value(c, depth); err != nil {
			return err
		}
	}
	w.out = append(w.out, ']')
	return w.sized()
}

// mapping writes a mapping: every key a string, none given twice (loadYaml refuses the second, jsonEncode a key that is no string).
func (w *writer) mapping(n *yaml.Node, depth int) error {
	if err := w.collection(n, depth, "map"); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(n.Content)/2)
	w.out = append(w.out, '{')
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, err := w.key(n.Content[i], n.Style&yaml.FlowStyle != 0)
		if err != nil {
			return err
		}
		if _, dup := seen[k]; dup {
			return invalid("line %d names the key %q twice", n.Content[i].Line, cut(k))
		}
		seen[k] = struct{}{}
		if i > 0 {
			w.out = append(w.out, ',')
		}
		w.out = appendString(w.out, k)
		w.out = append(w.out, ':')
		if n.Style&yaml.FlowStyle != 0 {
			if err := w.flowColon(n.Content[i]); err != nil {
				return err
			}
			if err := w.flowIndicators(n.Content[i+1]); err != nil {
				return err
			}
			if err := w.flowValue(n.Content[i+1]); err != nil {
				return err
			}
		}
		if err := w.value(n.Content[i+1], depth); err != nil {
			return err
		}
	}
	w.out = append(w.out, '}')
	return w.sized()
}

// key reads a mapping's key, which is a string; flow says that the mapping is a flow mapping.
func (w *writer) key(n *yaml.Node, flow bool) (string, error) {
	if w.nodes++; w.nodes > MaxNodes {
		return "", invalid("holds more than %d YAML nodes", MaxNodes)
	}
	if flow {
		if err := w.flowIndicators(n); err != nil {
			return "", err
		}
	}
	if n.Kind == yaml.AliasNode {
		target, err := w.follow(n)
		if err != nil {
			return "", err
		}
		n = target
	} else if flow {
		if _, err := w.flowKey(n); err != nil {
			return "", err
		}
	}
	if n.Kind != yaml.ScalarNode {
		return "", invalid("line %d holds a key that is not a string", n.Line)
	}
	k, err := w.scalar(n)
	if err != nil {
		return "", err
	}
	if k.kind != kindString {
		return "", invalid("line %d holds a key that is not a string", n.Line)
	}
	return k.s, nil
}

// collection checks a sequence's or a mapping's depth and tag: none, the non-specific "!" or YAML's own !!seq or !!map, as loadYaml
// takes them.
func (w *writer) collection(n *yaml.Node, depth int, own string) error {
	if depth > MaxDepth {
		return invalid("nests deeper than %d", MaxDepth)
	}
	t, err := w.tag(n)
	if err != nil {
		return err
	}
	if t.kind == tagCore && t.suffix != own {
		return invalid("line %d holds the tag !!%s on a %s", n.Line, cut(t.suffix), map[string]string{"seq": "sequence", "map": "mapping"}[own])
	}
	return nil
}

func (w *writer) sized() error {
	if len(w.out) > MaxJSONBytes {
		return invalid("is more than %d bytes as JSON", MaxJSONBytes)
	}
	return nil
}

// The kinds of value a scalar loads as.
const (
	kindNull = iota
	kindBool
	kindInt
	kindFloat
	kindString
)

type scalarValue struct {
	kind int
	b    bool
	i    int64
	f    float64
	s    string
}

// scalar is what loadYaml makes of a scalar (Loader._loadScalar): a scalar tagged "!", a quoted or a block scalar is a string; one
// tagged with YAML's own null, bool, int, float or str is read by that tag or refused; a plain scalar without a tag is resolved by the
// rules of resolvePlain.
func (w *writer) scalar(n *yaml.Node) (scalarValue, error) {
	if len(n.Value) > MaxScalarBytes {
		return scalarValue{}, invalid("line %d holds a scalar longer than %d bytes", n.Line, MaxScalarBytes)
	}
	if !utf8.ValidString(n.Value) {
		return scalarValue{}, invalid("line %d holds a scalar that is not UTF-8", n.Line)
	}
	if plain(n) && strings.ContainsRune(n.Value, '\uFEFF') {
		return scalarValue{}, invalid("line %d holds a byte-order mark (U+FEFF) outside quotes", n.Line)
	}
	t, err := w.tag(n)
	if err != nil {
		return scalarValue{}, err
	}
	s, err := w.text(n, t)
	if err != nil {
		return scalarValue{}, err
	}
	switch {
	case t.kind == tagNonSpecific:
		return scalarValue{kind: kindString, s: s}, nil
	case t.kind == tagCore:
		v, ok := resolveTagged(t.suffix, s)
		if !ok {
			return scalarValue{}, invalid("line %d holds %q, which is no !!%s", n.Line, cut(s), cut(t.suffix))
		}
		return v, nil
	case !plain(n):
		return scalarValue{kind: kindString, s: s}, nil
	}
	return resolvePlain(s), nil
}

// text is the scalar's text, put right where the YAML module's is not the reference's.
func (w *writer) text(n *yaml.Node, t tagInfo) (string, error) {
	if err := w.escapes(n, t); err != nil {
		return "", err
	}
	open, err := w.endsWithTheFile(n, t)
	if err != nil {
		return "", err
	}
	s := n.Value
	if _, key := w.keys[n]; key {
		s = strings.TrimRight(strings.TrimSuffix(s, ":"), " \t")
	} else if open {
		s += "\n"
	}
	if plain(n) {
		s = blankLines(s)
	}
	if w.unmask != nil {
		s = w.unmask.Replace(s)
	}
	return s, nil
}

// write appends the JSON of v as Dart's jsonEncode writes it; a number that is not finite has no JSON form and refuses the pubspec.
func (w *writer) write(v scalarValue) error {
	switch v.kind {
	case kindNull:
		w.out = append(w.out, "null"...)
	case kindBool:
		w.out = strconv.AppendBool(w.out, v.b)
	case kindInt:
		w.out = strconv.AppendInt(w.out, v.i, 10)
	case kindFloat:
		s, ok := formatDouble(v.f)
		if !ok {
			return invalid("holds a number that has no JSON form (%s)", s)
		}
		w.out = append(w.out, s...)
	default:
		w.out = appendString(w.out, v.s)
	}
	return w.sized()
}

package pubspec

import (
	"strconv"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// writer walks the tree once, aliases followed, and writes the JSON of what yaml 3.1.3 loads.
type writer struct {
	src   *source
	out   []byte
	nodes int
	uses  map[*yaml.Node]int
	tags  map[*yaml.Node]tagInfo
}

// value writes the JSON of n at the nesting depth.
func (w *writer) value(n *yaml.Node, depth int) error {
	if w.nodes++; w.nodes > MaxNodes {
		return invalid("holds more than %d YAML nodes", MaxNodes)
	}
	if n.Kind == yaml.AliasNode {
		if n.Alias == nil {
			return invalid("line %d holds an alias without its anchor", n.Line)
		}
		if w.uses[n.Alias]++; w.uses[n.Alias] > MaxAliasUses {
			return invalid("uses the anchor %q more than %d times", cut(n.Value), MaxAliasUses)
		}
		return w.value(n.Alias, depth)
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

func (w *writer) sequence(n *yaml.Node, depth int) error {
	if err := w.collection(n, depth, "seq"); err != nil {
		return err
	}
	w.out = append(w.out, '[')
	for i, c := range n.Content {
		if i > 0 {
			w.out = append(w.out, ',')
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
		if w.nodes++; w.nodes > MaxNodes {
			return invalid("holds more than %d YAML nodes", MaxNodes)
		}
		kn := n.Content[i]
		if kn.Kind == yaml.AliasNode {
			if kn.Alias == nil {
				return invalid("line %d holds an alias without its anchor", kn.Line)
			}
			if w.uses[kn.Alias]++; w.uses[kn.Alias] > MaxAliasUses {
				return invalid("uses the anchor %q more than %d times", cut(kn.Value), MaxAliasUses)
			}
			kn = kn.Alias
		}
		if kn.Kind != yaml.ScalarNode {
			return invalid("line %d holds a key that is not a string", kn.Line)
		}
		k, err := w.scalar(kn)
		if err != nil {
			return err
		}
		if k.kind != kindString {
			return invalid("line %d holds a key that is not a string", kn.Line)
		}
		if _, dup := seen[k.s]; dup {
			return invalid("line %d names the key %q twice", kn.Line, cut(k.s))
		}
		seen[k.s] = struct{}{}
		if i > 0 {
			w.out = append(w.out, ',')
		}
		w.out = appendString(w.out, k.s)
		w.out = append(w.out, ':')
		if err := w.value(n.Content[i+1], depth); err != nil {
			return err
		}
	}
	w.out = append(w.out, '}')
	return w.sized()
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
	t, err := w.tag(n)
	if err != nil {
		return scalarValue{}, err
	}
	str := scalarValue{kind: kindString, s: n.Value}
	switch {
	case t.kind == tagNonSpecific:
		return str, nil
	case t.kind == tagCore:
		v, ok := resolveTagged(t.suffix, n.Value)
		if !ok {
			return scalarValue{}, invalid("line %d holds %q, which is no !!%s", n.Line, cut(n.Value), cut(t.suffix))
		}
		return v, nil
	case n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return str, nil
	}
	return resolvePlain(n.Value), nil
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

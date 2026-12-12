package chart

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Helm reads `Chart.yaml` through sigs.k8s.io/yaml: YAML 1.1 into generic values, those to JSON, the JSON into its structs. What that
// means for a chart is reproduced here over the YAML module's node tree, so that a chart reads as Helm reads it:
//
//   - A plain scalar is resolved by YAML 1.1's rules; one that resolves to a number or a boolean and lands in a text field becomes its
//     text as Helm writes it: `version: 1.10` is "1.1", `appVersion: 0755` is "493", `name: yes` is "true". A quoted scalar is text.
//   - A key matches a field exactly, else without regard to case; of two keys for one field the later in byte order wins.
//   - `null` leaves a text or a flag as it was and empties a list or a map; a list or a map where text is due refuses the file.
//   - Anchors, aliases and merge keys are followed, within a budget of nodes that bounds an alias bomb.
//
// An unknown field is skipped, as Helm skips it.

// maxNodes bounds the nodes a decode visits, aliases followed: a text of 128 KiB has at most about 66,000, two bytes each.
const maxNodes = 100_000

type decoder struct {
	file  string
	nodes int
	// max is the budget of nodes: maxNodes for a file, an index's share for an index (Reader).
	max int
}

func decodeFile(file string, text []byte, limit int, m *Metadata) error {
	if len(text) > limit {
		return &Error{File: file, Detail: fmt.Sprintf("is larger than %d KiB", limit>>10)}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return &Error{File: file, Detail: "is not YAML: " + err.Error()}
	}
	if len(doc.Content) == 0 {
		return nil
	}
	d := &decoder{file: file, max: maxNodes}
	return d.metadata(doc.Content[0], m)
}

func (d *decoder) fail(field, format string, args ...any) error {
	return &Error{File: d.file, Field: field, Detail: fmt.Sprintf(format, args...)}
}

// deref follows an alias and charges the node to the budget.
func (d *decoder) deref(n *yaml.Node) (*yaml.Node, error) {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	d.nodes++
	if d.nodes > d.max {
		return nil, d.fail("", "has more than %d YAML nodes, aliases followed", d.max)
	}
	return n, nil
}

type pair struct {
	key string
	val *yaml.Node
}

// pairs is a mapping's keys and values as Helm's decode meets them: merged pairs before the mapping's own, the keys as text, sorted by
// key with the later of two equal keys last, so that the last one assigned wins.
func (d *decoder) pairs(n *yaml.Node, field string) ([]pair, error) {
	var merged, own []pair
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, err := d.deref(n.Content[i])
		if err != nil {
			return nil, err
		}
		v := n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			if merged, err = d.merge(v, merged, field); err != nil {
				return nil, err
			}
			continue
		}
		if k.Kind != yaml.ScalarNode {
			return nil, d.fail(field, "has a key that is a list or a map")
		}
		s, kd, err := resolve(k)
		if err != nil || kd == kindNull {
			return nil, d.fail(field, "has a key %q that is no text", k.Value)
		}
		own = append(own, pair{s, v})
	}
	out := append(merged, own...)
	slices.SortStableFunc(out, func(a, b pair) int { return strings.Compare(a.key, b.key) })
	return out, nil
}

// merge adds the pairs of a merge key's value, a mapping or a list of mappings, of which the first named wins.
func (d *decoder) merge(v *yaml.Node, into []pair, field string) ([]pair, error) {
	v, err := d.deref(v)
	if err != nil {
		return nil, err
	}
	switch v.Kind {
	case yaml.MappingNode:
		ps, perr := d.pairs(v, field)
		return append(into, ps...), perr
	case yaml.SequenceNode:
		for i := len(v.Content) - 1; i >= 0; i-- {
			e, eerr := d.deref(v.Content[i])
			if eerr != nil {
				return nil, eerr
			}
			if e.Kind != yaml.MappingNode {
				return nil, d.fail(field, "merges a value that is not a map")
			}
			if into, err = d.merge(e, into, field); err != nil {
				return nil, err
			}
		}
		return into, nil
	}
	return nil, d.fail(field, "merges a value that is not a map")
}

// fields assigns a mapping's pairs to the named fields: a key matches a name exactly, else without regard to case.
func (d *decoder) fields(n *yaml.Node, field string, names []string, set func(i int, v *yaml.Node) error) error {
	n, err := d.deref(n)
	if err != nil {
		return err
	}
	if isNull(n) {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return d.fail(field, "is not a map")
	}
	ps, err := d.pairs(n, field)
	if err != nil {
		return err
	}
	for _, p := range ps {
		i := slices.Index(names, p.key)
		if i < 0 {
			i = slices.IndexFunc(names, func(s string) bool { return strings.EqualFold(s, p.key) })
		}
		if i < 0 {
			continue
		}
		if err := set(i, p.val); err != nil {
			return err
		}
	}
	return nil
}

var metadataFields = [...]string{
	"apiVersion", "name", "version", "appVersion", "description", "type", "kubeVersion", "home", "icon", "condition", "tags",
	"sources", "keywords", "maintainers", "dependencies", "annotations", "deprecated",
}

func (d *decoder) metadata(n *yaml.Node, m *Metadata) error {
	return d.fields(n, "", metadataFields[:], func(i int, v *yaml.Node) error { return d.metadataField(m, i, v) })
}

// metadataField assigns the field metadataFields[i].
func (d *decoder) metadataField(m *Metadata, i int, v *yaml.Node) error {
	texts := [...]*string{
		&m.APIVersion, &m.Name, &m.Version, &m.AppVersion, &m.Description, &m.Type, &m.KubeVersion, &m.Home, &m.Icon, &m.Condition, &m.Tags,
	}
	name := metadataFields[i]
	switch {
	case i < len(texts):
		return d.text(v, name, texts[i])
	case name == "sources":
		return d.texts(v, name, &m.Sources)
	case name == "keywords":
		return d.texts(v, name, &m.Keywords)
	case name == "maintainers":
		return d.maintainers(v, &m.Maintainers)
	case name == "dependencies":
		return d.dependencies(v, &m.Dependencies)
	case name == "annotations":
		return d.textMap(v, name, &m.Annotations)
	}
	return d.flag(v, name, &m.Deprecated)
}

// list walks a list field: null empties it (reset), each element through each.
func (d *decoder) list(n *yaml.Node, field string, reset func(size int), each func(i int, e *yaml.Node) error) error {
	n, err := d.deref(n)
	if err != nil {
		return err
	}
	if isNull(n) {
		reset(-1)
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return d.fail(field, "is not a list")
	}
	reset(len(n.Content))
	for i, e := range n.Content {
		if err := each(i, e); err != nil {
			return err
		}
	}
	return nil
}

func (d *decoder) maintainers(n *yaml.Node, dst *[]Maintainer) error {
	names := []string{"name", "email", "url"}
	return d.list(n, "maintainers", func(size int) { *dst = makeList[Maintainer](size) }, func(i int, e *yaml.Node) error {
		field := fmt.Sprintf("maintainers[%d]", i)
		x := &(*dst)[i]
		texts := []*string{&x.Name, &x.Email, &x.URL}
		if err := d.notNull(e, field); err != nil {
			return err
		}
		return d.fields(e, field, names, func(j int, v *yaml.Node) error { return d.text(v, field+"."+names[j], texts[j]) })
	})
}

var dependencyFields = [...]string{"name", "version", "repository", "condition", "tags", "enabled", "import-values", "alias"}

func (d *decoder) dependencies(n *yaml.Node, dst *[]Dependency) error {
	return d.list(n, "dependencies", func(size int) { *dst = makeList[Dependency](size) }, func(i int, e *yaml.Node) error {
		field := fmt.Sprintf("dependencies[%d]", i)
		x := &(*dst)[i]
		texts := []*string{&x.Name, &x.Version, &x.Repository, &x.Condition}
		if err := d.notNull(e, field); err != nil {
			return err
		}
		return d.fields(e, field, dependencyFields[:], func(j int, v *yaml.Node) error {
			name := field + "." + dependencyFields[j]
			switch dependencyFields[j] {
			case "tags":
				return d.texts(v, name, &x.Tags)
			case "enabled":
				var enabled bool
				return d.flag(v, name, &enabled)
			case "import-values":
				return d.list(v, name, func(int) {}, func(int, *yaml.Node) error { return nil })
			case "alias":
				return d.text(v, name, &x.Alias)
			}
			return d.text(v, name, texts[j])
		})
	})
}

func makeList[T any](size int) []T {
	if size < 0 {
		return nil
	}
	return make([]T, size)
}

// notNull refuses a null element of maintainers or dependencies, as Helm's validation does.
func (d *decoder) notNull(e *yaml.Node, field string) error {
	e, err := d.deref(e)
	if err != nil {
		return err
	}
	if isNull(e) {
		return d.fail(field, "is empty or null")
	}
	return nil
}

// text assigns a text field: null leaves it, a scalar is its text as Helm reads it.
func (d *decoder) text(n *yaml.Node, field string, dst *string) error {
	n, err := d.deref(n)
	if err != nil {
		return err
	}
	if n.Kind != yaml.ScalarNode {
		return d.fail(field, "is a list or a map, not text")
	}
	s, kd, err := resolve(n)
	if err != nil {
		return d.fail(field, "%v", err)
	}
	if kd != kindNull {
		*dst = s
	}
	return nil
}

// texts assigns a list of text: a null element is empty text.
func (d *decoder) texts(n *yaml.Node, field string, dst *[]string) error {
	return d.list(n, field, func(size int) { *dst = makeList[string](size) }, func(i int, e *yaml.Node) error {
		return d.text(e, fmt.Sprintf("%s[%d]", field, i), &(*dst)[i])
	})
}

// textMap adds a map of text to dst: null empties it, a null value is empty text.
func (d *decoder) textMap(n *yaml.Node, field string, dst *map[string]string) error {
	n, err := d.deref(n)
	if err != nil {
		return err
	}
	if isNull(n) {
		*dst = nil
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return d.fail(field, "is not a map")
	}
	ps, err := d.pairs(n, field)
	if err != nil {
		return err
	}
	if *dst == nil {
		*dst = make(map[string]string, len(ps))
	}
	for _, p := range ps {
		var s string
		if err := d.text(p.val, field+"."+p.key, &s); err != nil {
			return err
		}
		(*dst)[p.key] = s
	}
	return nil
}

// flag assigns a boolean: null leaves it; only a scalar that YAML 1.1 reads as a boolean is one.
func (d *decoder) flag(n *yaml.Node, field string, dst *bool) error {
	n, err := d.deref(n)
	if err != nil {
		return err
	}
	if n.Kind != yaml.ScalarNode {
		return d.fail(field, "is a list or a map, not true or false")
	}
	s, kd, err := resolve(n)
	switch {
	case err != nil:
		return d.fail(field, "%v", err)
	case kd == kindNull:
		return nil
	case kd != kindBool:
		return d.fail(field, "%q is not true or false", n.Value)
	}
	*dst = s == "true"
	return nil
}

func isNull(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	_, kd, err := resolve(n)
	return err == nil && kd == kindNull
}

type kind int

const (
	kindText kind = iota
	kindNull
	kindBool
	kindNumber
)

// resolve is a scalar as Helm's decode reads it into a text field: its text, and whether it was null, a boolean or a number.
func resolve(n *yaml.Node) (string, kind, error) {
	if n.Style&yaml.TaggedStyle != 0 {
		switch n.Tag {
		case "!!null", "!!bool", "!!int", "!!float":
			s, k := resolvePlain(n.Value)
			if !tagAdmits(n.Tag, k) {
				return "", kindText, fmt.Errorf("%q is not a %s", n.Value, n.Tag)
			}
			return s, k, nil
		}
		return n.Value, kindText, nil
	}
	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return n.Value, kindText, nil
	}
	s, k := resolvePlain(n.Value)
	return s, k, nil
}

func tagAdmits(tag string, k kind) bool {
	switch tag {
	case "!!null":
		return k == kindNull
	case "!!bool":
		return k == kindBool
	}
	return k == kindNumber
}

// yaml11Word is a plain scalar YAML 1.1 reads as a boolean, a null or a special float, with its text.
func yaml11Word(in string) (string, kind, bool) {
	switch in {
	case "y", "Y", "yes", "Yes", "YES", "true", "True", "TRUE", "on", "On", "ON":
		return "true", kindBool, true
	case "n", "N", "no", "No", "NO", "false", "False", "FALSE", "off", "Off", "OFF":
		return "false", kindBool, true
	case "", "~", "null", "Null", "NULL":
		return "", kindNull, true
	case ".nan", ".NaN", ".NAN":
		return formatFloat(math.NaN()), kindNumber, true
	case ".inf", ".Inf", ".INF", "+.inf", "+.Inf", "+.INF":
		return formatFloat(math.Inf(1)), kindNumber, true
	case "-.inf", "-.Inf", "-.INF":
		return formatFloat(math.Inf(-1)), kindNumber, true
	}
	return "", kindText, false
}

var yaml11Float = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)

// resolvePlain is the resolution of a plain scalar of the YAML 1.1 library Helm reads with, and the text sigs.k8s.io/yaml makes of a
// number: an integer in base 10, a float as a 32-bit float's shortest form. A timestamp stays text.
func resolvePlain(in string) (string, kind) {
	if s, k, ok := yaml11Word(in); ok {
		return s, k
	}
	switch c := in[0]; {
	case c == '.':
		if f, err := strconv.ParseFloat(in, 64); err == nil {
			return formatFloat(f), kindNumber
		}
	case c >= '0' && c <= '9' || c == '+' || c == '-':
		plain := strings.ReplaceAll(in, "_", "")
		if i, err := strconv.ParseInt(plain, 0, 64); err == nil {
			return strconv.FormatInt(i, 10), kindNumber
		}
		if u, err := strconv.ParseUint(plain, 0, 64); err == nil {
			return strconv.FormatUint(u, 10), kindNumber
		}
		if yaml11Float.MatchString(plain) {
			if f, err := strconv.ParseFloat(plain, 64); err == nil {
				return formatFloat(f), kindNumber
			}
		}
	}
	return in, kindText
}

func formatFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 32) }

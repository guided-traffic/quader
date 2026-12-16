package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// chart is a chart's name and its values.yaml.
type chart struct {
	name   string
	values []byte
}

// helmValue is one value of a chart: its path, its default as YAML and its comment.
type helmValue struct {
	path, def, doc string
}

// helmExample is a commented-out example of values.yaml: of a value it sets (a key's foot comment), or of a value it leaves to the
// binary's defaults (a commented block in a key's head comment, with the text above it).
type helmExample struct {
	path, doc, yaml string
}

// helmGroup is the values under one banner of values.yaml (`# ── Title ───`), with the text that follows the banner.
type helmGroup struct {
	title, doc string
	values     []helmValue
	examples   []helmExample
}

// helmValuesPage is the page of every value of the charts.
func helmValuesPage(charts []chart) ([]byte, error) {
	d := newDoc("Helm values",
		"Every value of the charts quader, quader-bastion, quader-docs and quader-docs-search of this version, with its default and its comment in values.yaml.")
	d.para("`helm show values quader/quader` prints the same file with its layout. The value `config` is Quader's configuration file: " +
		"its keys, and the defaults the binary has for the keys the chart leaves out, are on [Configuration keys](configuration.md). " +
		"How to install with these values: [Install](../operate/installation.md).")
	for _, c := range charts {
		groups, err := helmGroups(c.values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.name, err)
		}
		d.heading("Chart " + code(c.name))
		for _, g := range groups {
			summary := g.title
			if len(g.values) > 0 {
				summary += " · " + count(len(g.values), "value", "values")
			}
			d.open(summary)
			if g.doc != "" {
				d.para(cell(g.doc))
			}
			if len(g.values) > 0 {
				rows := make([][]string, 0, len(g.values))
				for _, v := range g.values {
					rows = append(rows, []string{code(v.path), valueText(v)})
				}
				d.table([]string{"Value", "Default and description"}, rows)
			}
			for _, e := range g.examples {
				if e.doc != "" {
					d.para(cell(e.doc))
				}
				d.para("An example of " + code(e.path) + ":")
				d.code("yaml", e.yaml)
			}
			d.close()
		}
	}
	return d.done("`deploy/helm/quader/values.yaml`, `deploy/helm/quader-bastion/values.yaml`, `deploy/helm/quader-docs/values.yaml` and " +
		"`deploy/helm/quader/charts/quader-docs-search/values.yaml`"), nil
}

// helmGroups reads values.yaml: a leaf (a scalar, a list, an empty map) is a value; a map is walked, and is a value of its own only
// where it carries a comment.
func helmGroups(raw []byte) ([]helmGroup, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("values.yaml is no map")
	}
	var groups []helmGroup
	top := root.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		k, v := top.Content[i], top.Content[i+1]
		chunks := splitBanners(rawCommentLines(k.HeadComment))
		keyDoc := ""
		for _, ch := range chunks {
			doc, examples := splitExamples(ch.lines, "", listAbove(top, i, ""))
			if ch.title == "" {
				// The comment of a key under no banner of its own is the key's; text above a banner closes the group before it.
				if len(groups) == 0 {
					groups = append(groups, helmGroup{title: "General"})
				}
				g := &groups[len(groups)-1]
				g.examples = append(g.examples, examples...)
				if len(chunks) == 1 {
					keyDoc = doc
				} else if doc != "" {
					g.doc = strings.TrimSpace(g.doc + " " + doc)
				}
				continue
			}
			groups = append(groups, helmGroup{title: ch.title, doc: doc, examples: examples})
		}
		if len(groups) == 0 {
			groups = append(groups, helmGroup{title: "General"})
		}
		walkValues(&groups[len(groups)-1], k.Value, k, v, keyDoc)
	}
	for _, g := range groups {
		if len(g.values) == 0 && len(g.examples) == 0 {
			return nil, fmt.Errorf("the group %q holds no value and no example", g.title)
		}
	}
	return groups, nil
}

// bannerChunk is a part of a head comment: a banner's title and the lines after it, or (title "") the lines before any banner.
type bannerChunk struct {
	title string
	lines []string
}

func splitBanners(lines []string) []bannerChunk {
	chunks := []bannerChunk{{}}
	for _, l := range lines {
		if t, ok := strings.CutPrefix(l, "── "); ok {
			chunks = append(chunks, bannerChunk{title: clean(strings.TrimSpace(strings.TrimRight(t, "─ ")))})
			continue
		}
		chunks[len(chunks)-1].lines = append(chunks[len(chunks)-1].lines, l)
	}
	if len(chunks[0].lines) == 0 {
		chunks = chunks[1:]
	}
	return chunks
}

// rawCommentLines are the lines of a comment without their `#` and the one space after it, indentation kept.
func rawCommentLines(c string) []string {
	var out []string
	for _, l := range strings.Split(c, "\n") {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		t = strings.TrimPrefix(t, "#")
		out = append(out, strings.TrimPrefix(t, " "))
	}
	return out
}

// exampleStart is the first line of a commented-out block: a key without a value on the same line.
var exampleStart = regexp.MustCompile(`^[A-Za-z_][\w.-]*:\s*(#.*)?$`)

// elementStart is the first line of a commented-out entry of an empty list or map, indented below its value (`  - key: value`,
// `  name:`). yaml.v3 hangs the comment below such a value (`storageConnections: []  # … example:`) on the key that follows it, so
// the block is the example of that value.
var elementStart = regexp.MustCompile(`^ +(- )?[A-Za-z_][\w.-]*:`)

// listAbove is the path of the value before the i-th key of the map m when that value is a list or an empty map, else "": the value
// a commented entry in the key's head comment belongs to.
func listAbove(m *yaml.Node, i int, prefix string) string {
	if i < 2 {
		return ""
	}
	if above := m.Content[i-1]; above.Kind != yaml.SequenceNode && (above.Kind != yaml.MappingNode || len(above.Content) > 0) {
		return ""
	}
	return strings.TrimPrefix(prefix+"."+m.Content[i-2].Value, ".")
}

// splitExamples splits a comment's lines into its text and its commented-out blocks: a block starts with a key of its own, or with an
// element of a list when list names the list value above the comment, and runs over the indented lines below it; the text right above
// a block belongs to the block, the text after the last block is the comment's. A block's path is the key below prefix, an element's
// the list's path.
func splitExamples(lines []string, prefix, list string) (doc string, examples []helmExample) {
	var text []string
	for i := 0; i < len(lines); {
		l := lines[i]
		element := list != "" && elementStart.MatchString(l)
		if !element && !exampleStart.MatchString(l) {
			text = append(text, strings.TrimSpace(l))
			i++
			continue
		}
		j := i + 1
		if element {
			// The entry runs over the lines indented as far as its first one or further: its own lines and its siblings.
			indent := len(l) - len(strings.TrimLeft(l, " "))
			for j < len(lines) && len(lines[j])-len(strings.TrimLeft(lines[j], " ")) >= indent {
				j++
			}
		}
		for !element && j < len(lines) && (strings.HasPrefix(lines[j], " ") || strings.HasPrefix(lines[j], "-")) {
			j++
		}
		path := list
		if !element {
			key, _, _ := strings.Cut(l, ":")
			path = strings.TrimPrefix(prefix+"."+key, ".")
		}
		examples = append(examples, helmExample{path: path, doc: strings.Join(text, " "), yaml: dedent(lines[i:j])})
		text = nil
		i = j
	}
	return strings.Join(text, " "), examples
}

func walkValues(g *helmGroup, path string, k, v *yaml.Node, head string) {
	doc := strings.TrimSpace(strings.Join(append([]string{head}, commentText(k.LineComment), commentText(v.LineComment)), " "))
	if v.Kind == yaml.MappingNode && len(v.Content) > 0 {
		if strings.TrimSpace(reference.ReplaceAllString(doc, "")) != "" {
			// A map with a comment that says more than the page of the specification it belongs to.
			g.values = append(g.values, helmValue{path: path, doc: doc})
		}
		for i := 0; i+1 < len(v.Content); i += 2 {
			ck, cv := v.Content[i], v.Content[i+1]
			childDoc, examples := splitExamples(rawCommentLines(ck.HeadComment), path, listAbove(v, i, path))
			g.examples = append(g.examples, examples...)
			walkValues(g, path+"."+ck.Value, ck, cv, childDoc)
		}
	} else {
		g.values = append(g.values, helmValue{path: path, def: flow(v), doc: doc})
	}
	if lines := rawCommentLines(k.FootComment); len(lines) > 0 {
		g.examples = append(g.examples, helmExample{path: path, yaml: dedent(lines)})
	}
}

func commentText(c string) string {
	var parts []string
	for _, l := range rawCommentLines(c) {
		parts = append(parts, strings.TrimSpace(l))
	}
	return strings.Join(parts, " ")
}

// dedent removes the indentation every line of a block has.
func dedent(lines []string) string {
	least := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if n := len(l) - len(strings.TrimLeft(l, " ")); least < 0 || n < least {
			least = n
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if len(l) >= least && least > 0 {
			l = l[least:]
		}
		out[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(out, "\n")
}

// flow is a value as one line of YAML in flow style, scalars as they are written.
func flow(n *yaml.Node) string {
	switch n.Kind {
	case yaml.ScalarNode:
		switch {
		case strings.Contains(n.Value, "\n"):
			// A block scalar does not fit a line: its double-quoted form does.
			return strconv.Quote(n.Value)
		case n.Style&yaml.DoubleQuotedStyle != 0:
			return `"` + n.Value + `"`
		case n.Style&yaml.SingleQuotedStyle != 0:
			return "'" + n.Value + "'"
		}
		return n.Value
	case yaml.SequenceNode:
		parts := make([]string, 0, len(n.Content))
		for _, c := range n.Content {
			parts = append(parts, flow(c))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case yaml.MappingNode:
		parts := make([]string, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			parts = append(parts, n.Content[i].Value+": "+flow(n.Content[i+1]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case yaml.AliasNode:
		return "*" + n.Value
	}
	return ""
}

// valueText is the cell of a value's default and its comment: "`2`; ignored when autoscaling.enabled".
func valueText(v helmValue) string {
	parts := make([]string, 0, 2)
	if v.def != "" {
		parts = append(parts, code(v.def))
	}
	if v.doc != "" {
		parts = append(parts, cell(v.doc))
	}
	return strings.Join(parts, "; ")
}

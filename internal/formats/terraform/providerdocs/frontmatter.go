package providerdocs

import (
	"regexp"
	"strconv"
	"strings"
)

// frontKey is a top-level key of the front matter: a mapping key at the start of its line.
var frontKey = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):(?:[ \t]+(.*))?$`)

// FrontMatter splits the YAML front matter off a page (R-TF-023): the lines between a first line "---" and the next line "---", within
// the first 16 KiB. It reads the subset of YAML the registries' front matter uses (the registry's provider documentation page and
// tfplugindocs' templates): top-level keys with a plain, a single- or double-quoted or a block scalar (| and > with their chomping
// indicators) as value, comment lines. Any other value (a list, a mapping, an alias) is kept as its text; nothing is resolved, so the
// reader has no anchor, alias or tag to expand. A page without a front matter is its whole text.
func FrontMatter(text string) (map[string]string, string) {
	first, rest, ok := cutLine(text)
	if !ok || strings.TrimRight(first, " \t") != "---" {
		return nil, text
	}
	var lines []string
	body := ""
	closed := false
	for len(rest) > 0 && len(text)-len(rest) <= maxFrontMatterBytes {
		var line string
		line, rest, _ = cutLine(rest)
		if strings.TrimRight(line, " \t") == "---" {
			closed, body = true, rest
			break
		}
		lines = append(lines, line)
	}
	if !closed {
		return nil, text
	}
	return parseFront(lines), strings.TrimLeft(body, "\r\n")
}

// cutLine cuts the first line off s, its CR LF or LF dropped; ok is false for an empty s.
func cutLine(s string) (line, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	line, rest, found := strings.Cut(s, "\n")
	if !found {
		rest = ""
	}
	return strings.TrimSuffix(line, "\r"), rest, true
}

func parseFront(lines []string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(lines); {
		m := frontKey.FindStringSubmatch(lines[i])
		if m == nil {
			i++
			continue
		}
		key, value := m[1], strings.TrimSpace(m[2])
		j := i + 1
		for j < len(lines) && continuation(lines[j]) {
			j++
		}
		out[key] = scalar(value, lines[i+1:j])
		i = j
	}
	return out
}

// continuation reports whether a line belongs to the value of the key above it: an indented line or a blank one.
func continuation(line string) bool {
	return line == "" || strings.TrimSpace(line) == "" || line[0] == ' ' || line[0] == '\t'
}

// scalar reads the value of a key: the text on its line and the indented lines below it.
func scalar(head string, more []string) string {
	for len(more) > 0 && strings.TrimSpace(more[len(more)-1]) == "" {
		more = more[:len(more)-1]
	}
	switch {
	case head != "" && (head[0] == '|' || head[0] == '>'):
		return block(head[0] == '>', dedent(more))
	case strings.HasPrefix(head, `"`):
		return doubleQuoted(strings.Join(append([]string{head}, trimAll(more)...), " "))
	case strings.HasPrefix(head, `'`):
		s := strings.Join(append([]string{head}, trimAll(more)...), " ")
		s = strings.TrimSuffix(strings.TrimPrefix(s, "'"), "'")
		return strings.ReplaceAll(s, "''", "'")
	}
	parts := append([]string{plain(head)}, trimAll(more)...)
	return strings.TrimSpace(strings.Join(parts, " "))
}

// plain drops a comment from a plain scalar: " #" starts one.
func plain(s string) string {
	if strings.HasPrefix(s, "#") {
		return ""
	}
	if i := strings.Index(s, " #"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func doubleQuoted(s string) string {
	if i := strings.LastIndex(s, `"`); i > 0 {
		s = s[:i+1]
	}
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return strings.Trim(s, `"`)
}

func trimAll(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// dedent removes the indentation of a block's first line from every line.
func dedent(lines []string) []string {
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		indent = len(l) - len(strings.TrimLeft(l, " \t"))
		break
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if len(l) >= indent && indent >= 0 && strings.TrimSpace(l[:indent]) == "" {
			l = l[indent:]
		} else {
			l = strings.TrimSpace(l)
		}
		out = append(out, l)
	}
	return out
}

// block joins the lines of a block scalar: a literal one keeps its line breaks, a folded one joins its lines with a space and keeps
// the blank lines as line breaks. The value is trimmed: the front matter's values are one title or description.
func block(folded bool, lines []string) string {
	if !folded {
		return strings.TrimSpace(strings.Join(lines, "\n"))
	}
	var b strings.Builder
	for _, l := range lines {
		switch {
		case l == "":
			b.WriteString("\n")
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "\n"):
			b.WriteString(" " + l)
		default:
			b.WriteString(l)
		}
	}
	return strings.TrimSpace(b.String())
}

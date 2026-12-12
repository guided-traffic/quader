package index

import (
	"slices"
	"time"
	"unicode/utf8"
)

// The shape of an entry. The fields are those of Helm's `ChartVersion` and `chart.Metadata` in the order Helm's own writer sorts them,
// empty ones left out as Helm's `omitempty` leaves them; `urls` and `created`, which Helm always writes, are always written, as are a
// dependency's `name` and `repository`. No field Helm does not know: its strict loader refuses the whole index for one.
//
//	"<name>":
//	  - annotations:
//	      "<key>": "<value>"
//	    apiVersion: "v2"
//	    …
//	    maintainers:
//	      - email: "…"
//	        name: "…"
//	    urls:
//	      - "charts/<name>/<archive>"
//	    version: "<version>"
const (
	itemIndent   = "    - "
	fieldIndent  = "      "
	nestedItem   = "        - "
	nestedField  = "          "
	nestedList   = "            - "
	mapKeyIndent = "        "
)

// maxImplicitKey is the longest quoted key written as `"key": value`: YAML takes an implicit key of at most 1,024 characters, so a longer
// one is written as an explicit key, `? "key"` and `: value`.
const maxImplicitKey = 1000

func (w *Writer) field(name string) {
	if w.first {
		w.buf = append(w.buf, itemIndent...)
		w.first = false
	} else {
		w.buf = append(w.buf, fieldIndent...)
	}
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, ':')
}

func (w *Writer) text(name, v string) {
	if v == "" {
		return
	}
	w.field(name)
	w.buf = append(w.buf, ' ')
	w.buf = appendQuoted(w.buf, v)
	w.buf = append(w.buf, '\n')
}

func (w *Writer) list(name string, vs []string) {
	if len(vs) == 0 {
		return
	}
	w.field(name)
	w.buf = append(w.buf, '\n')
	for _, v := range vs {
		w.buf = append(w.buf, nestedItem...)
		w.buf = appendQuoted(w.buf, v)
		w.buf = append(w.buf, '\n')
	}
}

func (w *Writer) entry(e *Entry) {
	w.first = true
	w.annotations(e.Annotations)
	w.text("apiVersion", e.APIVersion)
	w.text("appVersion", e.AppVersion)
	w.text("condition", e.Condition)
	w.field("created")
	w.buf = append(w.buf, ' ')
	w.buf = appendTime(w.buf, e.Created)
	w.buf = append(w.buf, '\n')
	w.dependencies(e)
	// The chart's own deprecation and the platform's are one flag of the stored facts (R-HELM-012, Q-HELM-32).
	if e.Deprecated {
		w.field("deprecated")
		w.buf = append(w.buf, " true\n"...)
	}
	w.text("description", e.Description)
	w.text("digest", e.Digest)
	w.text("home", e.Home)
	w.text("icon", e.Icon)
	w.list("keywords", e.Keywords)
	w.text("kubeVersion", e.KubeVersion)
	w.maintainers(e)
	w.text("name", e.Name)
	w.list("sources", e.Sources)
	w.text("tags", e.Tags)
	w.text("type", e.Type)
	w.field("urls")
	w.buf = append(w.buf, '\n')
	w.buf = append(w.buf, nestedItem...)
	w.buf = appendQuoted(w.buf, e.URL)
	w.buf = append(w.buf, '\n')
	w.text("version", e.Version)
}

func (w *Writer) annotations(m map[string]string) {
	if len(m) == 0 {
		return
	}
	w.keys = w.keys[:0]
	for k := range m {
		w.keys = append(w.keys, k)
	}
	slices.Sort(w.keys)
	w.field("annotations")
	w.buf = append(w.buf, '\n')
	for _, k := range w.keys {
		w.buf = append(w.buf, mapKeyIndent...)
		start := len(w.buf)
		w.buf = appendQuoted(w.buf, k)
		if len(w.buf)-start > maxImplicitKey {
			w.buf = append(w.buf[:start], "? "...)
			w.buf = appendQuoted(w.buf, k)
			w.buf = append(w.buf, '\n')
			w.buf = append(w.buf, mapKeyIndent...)
		}
		w.buf = append(w.buf, ": "...)
		w.buf = appendQuoted(w.buf, m[k])
		w.buf = append(w.buf, '\n')
	}
}

// object writes one element of a list of objects: its present fields, or `{}` when none is.
func (w *Writer) object(fields ...string) {
	opened := false
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i+1] == "" {
			continue
		}
		w.objectField(&opened, fields[i])
		w.buf = append(w.buf, ' ')
		w.buf = appendQuoted(w.buf, fields[i+1])
		w.buf = append(w.buf, '\n')
	}
	if !opened {
		w.buf = append(w.buf, nestedItem+"{}\n"...)
	}
}

func (w *Writer) objectField(opened *bool, name string) {
	if *opened {
		w.buf = append(w.buf, nestedField...)
	} else {
		w.buf = append(w.buf, nestedItem...)
		*opened = true
	}
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, ':')
}

func (w *Writer) maintainers(e *Entry) {
	if len(e.Maintainers) == 0 {
		return
	}
	w.field("maintainers")
	w.buf = append(w.buf, '\n')
	for i := range e.Maintainers {
		m := &e.Maintainers[i]
		w.object("email", m.Email, "name", m.Name, "url", m.URL)
	}
}

// dependencies writes each dependency's alias, condition, name, repository, tags and version; name and repository always, as Helm.
func (w *Writer) dependencies(e *Entry) {
	if len(e.Dependencies) == 0 {
		return
	}
	w.field("dependencies")
	w.buf = append(w.buf, '\n')
	for i := range e.Dependencies {
		d := &e.Dependencies[i]
		opened := false
		for _, f := range [...]struct {
			name, v string
			always  bool
		}{{"alias", d.Alias, false}, {"condition", d.Condition, false}, {"name", d.Name, true}, {"repository", d.Repository, true}} {
			if f.v == "" && !f.always {
				continue
			}
			w.objectField(&opened, f.name)
			w.buf = append(w.buf, ' ')
			w.buf = appendQuoted(w.buf, f.v)
			w.buf = append(w.buf, '\n')
		}
		if len(d.Tags) > 0 {
			w.objectField(&opened, "tags")
			w.buf = append(w.buf, '\n')
			for _, t := range d.Tags {
				w.buf = append(w.buf, nestedList...)
				w.buf = appendQuoted(w.buf, t)
				w.buf = append(w.buf, '\n')
			}
		}
		if d.Version != "" {
			w.objectField(&opened, "version")
			w.buf = append(w.buf, ' ')
			w.buf = appendQuoted(w.buf, d.Version)
			w.buf = append(w.buf, '\n')
		}
	}
}

func appendTime(b []byte, t time.Time) []byte {
	b = append(b, '"')
	b = t.UTC().AppendFormat(b, time.RFC3339Nano)
	return append(b, '"')
}

const hexDigits = "0123456789abcdef"

// appendQuoted appends s as a JSON string literal that is also a YAML double-quoted scalar any YAML 1.1 or 1.2 reader takes: `"` and `\`
// escaped, every control character, DEL, the C1 controls, the line and paragraph separators, the byte order mark and the two
// non-characters YAML does not print written as `\uXXXX`, and a byte that is no UTF-8 as U+FFFD.
func appendQuoted(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x20 && c < 0x7f && c != '"' && c != '\\' {
			b = append(b, c)
			i++
			continue
		}
		if c < utf8.RuneSelf {
			b = appendASCIIEscape(b, c)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b = append(b, "\\ufffd"...)
		case r <= 0x9f || r == 0x2028 || r == 0x2029 || r == 0xfeff || r == 0xfffe || r == 0xffff:
			b = append(b, '\\', 'u', hexDigits[r>>12&0xf], hexDigits[r>>8&0xf], hexDigits[r>>4&0xf], hexDigits[r&0xf])
		default:
			b = append(b, s[i:i+size]...)
		}
		i += size
	}
	return append(b, '"')
}

func appendASCIIEscape(b []byte, c byte) []byte {
	switch c {
	case '"', '\\':
		return append(b, '\\', c)
	case '\n':
		return append(b, '\\', 'n')
	case '\r':
		return append(b, '\\', 'r')
	case '\t':
		return append(b, '\\', 't')
	}
	return append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xf])
}

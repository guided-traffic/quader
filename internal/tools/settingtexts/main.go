// Command settingtexts writes web/src/app/features/repositories/setting-texts.generated.ts from the settings schemas of the registered
// formats (R-UI-088, Q-UI-79 as amended on 2026-12-03): every text of a schema that the settings form shows (a member's title, its
// description, the label of each value of its enum or of its items' enum) as a `$localize` call with a stable unit ID, so that the
// web's extraction puts it into messages.xlf and the German build shows its German from messages.de.xlf. `go generate
// ./internal/formats/all` runs it, `make generate-check` fails when the file no longer matches the schemas, and
// TestR_UI_088_EveryTextOfAFormatsSettingsHasAGermanUnit fails for a text without a German unit. It is a developer tool, not part of
// the product:
//
//	go run ./internal/tools/settingtexts -out web/src/app/features/repositories/setting-texts.generated.ts
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers every format whose schema is served
)

func main() {
	out := flag.String("out", "", "the TypeScript file to write")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "settingtexts: -out is required")
		os.Exit(2)
	}
	text, err := generate()
	if err == nil {
		err = os.WriteFile(*out, text, 0o644) // #nosec G306 -- a source file of the repository
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "settingtexts:", err)
		os.Exit(1)
	}
}

// generate renders the table of every registered format's settings schema, the formats in the order of their IDs.
func generate() ([]byte, error) {
	var all []entry
	for _, d := range formats.Descriptors() {
		if len(d.SettingsSchema) == 0 {
			continue
		}
		entries, err := collect(string(d.ID), d.SettingsSchema)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d.ID, err)
		}
		all = append(all, entries...)
	}
	return render(all)
}

// member is the part of a settings schema whose texts the form shows (settingNodes of settings-schema.ts).
type member struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	EnumTitles  map[string]string `json:"x-quader-enum-titles"`
	Items       *member           `json:"items"`
	Properties  map[string]member `json:"properties"`
}

// text is one text of a member: the field of the table it fills, the key of a value's label, its unit ID and its English.
type text struct {
	field, value, id, english string
}

// entry is a member with texts, by its JSON Pointer in the repository document (`/npm/audit/mode`).
type entry struct {
	pointer string
	texts   []text
}

// collect answers the members of a format's schema that have a text, in the order of their pointers. The schema's own title and
// description are the developer's and are not shown; a member's are, at every depth.
func collect(format string, schema []byte) ([]entry, error) {
	var root member
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, err
	}
	var out []entry
	walk(&out, "/"+pointerSegment(format), []string{format}, root.Properties)
	sort.Slice(out, func(i, j int) bool { return out[i].pointer < out[j].pointer })
	return out, nil
}

func walk(out *[]entry, pointer string, path []string, properties map[string]member) {
	for name, m := range properties {
		p := pointer + "/" + pointerSegment(name)
		at := append(append([]string(nil), path...), name)
		base := "format-setting." + idOf(at)
		var texts []text
		if m.Title != "" {
			texts = append(texts, text{field: "title", id: base + ".title", english: keepCounts(m.Title)})
		}
		if m.Description != "" {
			texts = append(texts, text{field: "description", id: base + ".description", english: keepCounts(m.Description)})
		}
		titles := m.EnumTitles
		if len(titles) == 0 && m.Items != nil {
			titles = m.Items.EnumTitles
		}
		values := make([]string, 0, len(titles))
		for v := range titles {
			values = append(values, v)
		}
		sort.Strings(values)
		for _, v := range values {
			if titles[v] != "" {
				texts = append(texts, text{field: "values", value: v, id: base + ".value." + idSegment(v), english: keepCounts(titles[v])})
			}
		}
		if len(texts) > 0 {
			*out = append(*out, entry{pointer: p, texts: texts})
		}
		walk(out, p, at, m.Properties)
	}
}

// countWord is a number of a schema's text and the word after it: the number not part of a name, an ID, a version or a time.
var countWord = regexp.MustCompile(`(^|[^\p{L}\d.,:/_#-])(\d+(?:[.,]\d+)*) (\p{L}[\p{L}\d/%-]*)`)

// notNoun holds the words after a number that are no noun of it, as EN_NOT_NOUN of web/scripts/count-space-rule.mjs: the line may
// break before them ("1 to 300 seconds" breaks after the 1). A word this list lacks gets a no-break space it need not have, which the
// lint accepts; a word it holds that the lint's list lacks fails `npm run lint` on the generated file's unit.
var notNoun = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`beside answers lists pass clears under over of to by and or is are was were be been has have had
		in on at for with without from until than per as into after before so but if when where while that which who not no nor can
		could will would may might must shall should do does did means passes switches ignores lies a an the this these those its their
		it`) {
		notNoun[w] = true
	}
}

// keepCounts puts a no-break space between a number of a schema's text and its noun or unit ("up to 32 keys", "1 KiB to 10 MiB"),
// so the settings form never breaks a count away from its word (api-and-ui.md R-UI-045). The schema keeps its plain spaces: it is
// the API's document, and the line breaks are the screen's.
func keepCounts(s string) string {
	for {
		next := countWord.ReplaceAllStringFunc(s, func(m string) string {
			p := countWord.FindStringSubmatch(m)
			if notNoun[strings.ToLower(p[3])] {
				return m
			}
			return p[1] + p[2] + "\u00a0" + p[3]
		})
		if next == s {
			return s
		}
		s = next
	}
}

// pointerSegment escapes a member name for a JSON Pointer (RFC 6901), as settings-schema.ts does.
func pointerSegment(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "~", "~0"), "/", "~1")
}

var notInID = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// idSegment is a member name or a value as part of a unit ID: letters, digits, `_` and `-`, every other run `-`.
func idSegment(s string) string {
	return notInID.ReplaceAllString(s, "-")
}

func idOf(path []string) string {
	parts := make([]string, len(path))
	for i, s := range path {
		parts[i] = idSegment(s)
	}
	return strings.Join(parts, ".")
}

var identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// key is a property name of a TypeScript object literal: as it is when it is an identifier, else quoted.
func key(s string) string {
	if identifier.MatchString(s) {
		return s
	}
	return quote(s)
}

func quote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`).Replace(s) + "'"
}

// localize is the `$localize` call of a text: its unit ID in the metadata block, the English as a template literal's raw text.
func localize(t text) string {
	english := strings.NewReplacer("\\", "\\\\", "`", "\\`", "${", "\\${", "\u00a0", `\u00a0`).Replace(t.english)
	return "$localize`:@@" + t.id + ":" + english + "`"
}

const header = `// Generated by internal/tools/settingtexts from the settings schemas of the formats (go generate ./internal/formats/all); do not edit.

/** The texts of a member of a format's settings schema in the reader's language. */
export interface SettingTexts {
  readonly title?: string;
  readonly description?: string;
  /** The label of each value of the member's enum, or of its items' enum, keyed by the value as text. */
  readonly values?: Readonly<Record<string, string>>;
}

/**
 * The texts of every member of every format's settings schema that the settings form shows (R-UI-088), keyed by the member's JSON
 * Pointer in the repository document: one unit ` + "`format-setting.<format>.<path>.<field>`" + ` per text, whose English is the
 * schema's text word for word and whose German is in messages.de.xlf. A function, not a constant, so that a test that loads
 * translations reads them.
 */
export function settingTexts(): Readonly<Record<string, SettingTexts>> {
  return {
`

// render writes the TypeScript module of the entries; it refuses two texts under one unit ID.
func render(entries []entry) ([]byte, error) {
	seen := map[string]string{}
	var b bytes.Buffer
	b.WriteString(header)
	for _, e := range entries {
		fmt.Fprintf(&b, "    %s: {\n", quote(e.pointer))
		inValues := false
		for _, t := range e.texts {
			if other, dup := seen[t.id]; dup {
				return nil, fmt.Errorf("%s and %s share the unit ID %s", other, e.pointer, t.id)
			}
			seen[t.id] = e.pointer
			if t.field == "values" {
				if !inValues {
					b.WriteString("      values: {\n")
					inValues = true
				}
				fmt.Fprintf(&b, "        %s: %s,\n", key(t.value), localize(t))
				continue
			}
			fmt.Fprintf(&b, "      %s: %s,\n", t.field, localize(t))
		}
		if inValues {
			b.WriteString("      },\n")
		}
		b.WriteString("    },\n")
	}
	b.WriteString("  };\n}\n")
	return b.Bytes(), nil
}

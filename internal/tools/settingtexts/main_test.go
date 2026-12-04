package main

import (
	"bytes"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

const (
	generatedFile = "../../../web/src/app/features/repositories/setting-texts.generated.ts"
	germanFile    = "../../../web/src/locale/messages.de.xlf"
)

// unit is a unit of the German translation file: the English it translates and its German.
type unit struct {
	source, target string
}

// germanUnits reads the units of the application's German translation file by their id.
func germanUnits(t *testing.T) map[string]unit {
	t.Helper()
	raw, err := os.ReadFile(germanFile)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<unit id="([^"]+)">[\s\S]*?<source>([\s\S]*?)</source>\s*<target>([\s\S]*?)</target>`)
	out := map[string]unit{}
	for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
		out[m[1]] = unit{source: html.UnescapeString(m[2]), target: html.UnescapeString(m[3])}
	}
	return out
}

// untranslated answers the texts of the entries that have no German target, or whose German translates another English, each
// as its unit ID and its English.
func untranslated(entries []entry, german map[string]unit) []string {
	var out []string
	for _, e := range entries {
		for _, t := range e.texts {
			if u := german[t.id]; strings.TrimSpace(u.target) == "" || u.source != t.english {
				out = append(out, t.id+" ("+t.english+")")
			}
		}
	}
	return out
}

// TestR_UI_088_EveryTextOfAFormatsSettingsHasAGermanUnit: the settings form shows a member's title, its description and the labels
// of its values in the reader's language (api-and-ui.md R-UI-088, Q-UI-79 as amended on 2026-12-03). Every such text of every
// registered format's settings schema is a unit of setting-texts.generated.ts, which is the generator's output for the schemas as
// they are, and has a German target in messages.de.xlf that translates this English; no German unit of the table is left for a text no schema has. A text a
// schema gains or changes fails here until `go generate ./internal/formats/all` has run and the German file says it. Milliseconds,
// the schemas and the two files only.
func TestR_UI_088_EveryTextOfAFormatsSettingsHasAGermanUnit(t *testing.T) {
	want, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(generatedFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s does not match the settings schemas: run go generate ./internal/formats/all", generatedFile)
	}

	var all []entry
	ids := map[string]bool{}
	for _, d := range formats.Descriptors() {
		if len(d.SettingsSchema) == 0 {
			continue
		}
		entries, err := collect(string(d.ID), d.SettingsSchema)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			for _, x := range e.texts {
				ids[x.id] = true
			}
		}
		all = append(all, entries...)
	}
	if len(ids) == 0 {
		t.Fatal("no format registers a settings schema with texts")
	}
	german := germanUnits(t)
	for _, missing := range untranslated(all, german) {
		t.Errorf("messages.de.xlf has no German text for the unit %s", missing)
	}
	for id := range german {
		if strings.HasPrefix(id, "format-setting.") && !ids[id] {
			t.Errorf("messages.de.xlf holds the unit %s, which no format's settings schema has", id)
		}
	}
}

// TestR_UI_088_ATextWithoutAGermanUnitIsFound: the check above names a schema's new text, a description and a value's label alike,
// when the German file lacks its unit, and a changed text whose German unit still translates the old English; the IDs follow the member's path, and a value is escaped for the template literal.
func TestR_UI_088_ATextWithoutAGermanUnitIsFound(t *testing.T) {
	schema := []byte(`{"type": "object", "properties": {
		"audit": {"title": "Security audit", "properties": {
			"mode": {"title": "Mode", "description": "Uses ${x} and a ` + "`" + `tick.", "enum": ["on", "off"],
				"x-quader-enum-titles": {"on": "On", "off": "Off"}}}},
		"compression": {"title": "Compression", "type": "array", "items": {"enum": ["xz"], "x-quader-enum-titles": {"xz": "XZ"}}}
	}}`)
	entries, err := collect("npm", schema)
	if err != nil {
		t.Fatal(err)
	}
	german := map[string]unit{
		"format-setting.npm.audit.title":            {"Security audit", "Sicherheitsaudit"},
		"format-setting.npm.audit.mode.title":       {"The mode", "Modus"},
		"format-setting.npm.audit.mode.value.off":   {"Off", "Aus"},
		"format-setting.npm.compression.title":      {"Compression", "Komprimierung"},
		"format-setting.npm.compression.value.xz":   {"XZ", "XZ"},
		"format-setting.npm.audit.mode.description": {"Uses ${x} and a `tick.", ""},
	}
	got := untranslated(entries, german)
	want := []string{
		"format-setting.npm.audit.mode.title (Mode)",
		"format-setting.npm.audit.mode.description (Uses ${x} and a `tick.)",
		"format-setting.npm.audit.mode.value.on (On)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("untranslated = %q, want %q", got, want)
	}

	text, err := render(entries)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"    '/npm/audit/mode': {\n",
		"      description: $localize`:@@format-setting.npm.audit.mode.description:Uses \\${x} and a \\`tick.`,\n",
		"        on: $localize`:@@format-setting.npm.audit.mode.value.on:On`,\n",
		"    '/npm/compression': {\n      title: $localize`:@@format-setting.npm.compression.title:Compression`,\n      values: {\n",
	} {
		if !strings.Contains(string(text), line) {
			t.Errorf("the table lacks %q:\n%s", line, text)
		}
	}
}

// TestRenderRefusesTwoTextsUnderOneID: two member names that differ only in characters a unit ID cannot hold would share a unit.
func TestRenderRefusesTwoTextsUnderOneID(t *testing.T) {
	entries, err := collect("npm", []byte(`{"properties": {"a.b": {"title": "One"}, "a b": {"title": "Two"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := render(entries); err == nil {
		t.Error("render accepted two texts under the unit ID format-setting.npm.a-b.title")
	}
}

// TestR_UI_045_ACountOfASchemaTextKeepsItsWord: the generated text puts a no-break space between a number and its noun or unit, as
// the web's lint asks of every text (count-space-rule.mjs), and leaves the space before a preposition and inside a version; the
// template literal writes it as an escape. Microseconds.
func TestR_UI_045_ACountOfASchemaTextKeepsItsWord(t *testing.T) {
	const nb = "NBSP"
	for in, want := range map[string]string{
		"1 KiB to 10 MiB, written like 1MiB":    "1NBSPKiB to 10NBSPMiB, written like 1MiB",
		"Up to 64 characters, no colon.":        "Up to 64NBSPcharacters, no colon.",
		"1 to 300 seconds":                      "1 to 300NBSPseconds",
		"1 of 3 keys, version 1.27.4 of node22": "1 of 3NBSPkeys, version 1.27.4 of node22",
		"keys 2 and 3":                          "keys 2 and 3",
	} {
		if got := strings.ReplaceAll(keepCounts(in), "\u00a0", nb); got != want {
			t.Errorf("keepCounts(%q) = %q, want %q", in, got, want)
		}
	}
	if got := localize(text{id: "x", english: keepCounts("32 keys")}); got != "$localize`:@@x:32"+`\u00a0`+"keys`" {
		t.Errorf("localize wrote %s", got)
	}
}

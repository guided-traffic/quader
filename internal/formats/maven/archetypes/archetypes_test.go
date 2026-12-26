package archetypes

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var update = flag.Bool("update", false, "write the golden file")

func readAll(doc string, l Limits) ([]Entry, error) {
	var out []Entry
	err := Read(context.Background(), strings.NewReader(doc), l, func(e Entry) error { out = append(out, e); return nil })
	return out, err
}

// TestR_MVN_4900_ACatalogueIsWrittenAsCentralsIs: the writer's bytes are the golden file's, and the reader reads the same entries back:
// an entry without a description, one with characters to escape, one with a character no XML holds. Unit, three entries.
func TestR_MVN_4900_ACatalogueIsWrittenAsCentralsIs(t *testing.T) {
	entries := []Entry{
		{GroupID: "org.acme", ArtifactID: "service-archetype", Version: "1.1", Description: `A service with <REST> & "events"`},
		{GroupID: "org.acme", ArtifactID: "service-archetype", Version: "1.0"},
		{GroupID: "org.acme.web", ArtifactID: "site-archetype", Version: "2.0-SNAPSHOT", Description: "Eine Seite für Märkte \uFFFE"},
	}
	var b bytes.Buffer
	w := NewWriter(&b)
	for _, e := range entries {
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil || w.Entries != 3 {
		t.Fatalf("close: %v after %d entries", err, w.Entries)
	}
	const file = "testdata/archetype-catalog.xml"
	if *update {
		if err := os.WriteFile(file, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.Bytes(), want) {
		t.Errorf("the writer wrote\n%s\nwant\n%s", b.Bytes(), want)
	}
	entries[2].Description = "Eine Seite für Märkte \uFFFD"
	if got, err := readAll(b.String(), Limits{}); err != nil || !slices.Equal(got, entries) {
		t.Errorf("read back %+v, %v", got, err)
	}
}

// TestR_MVN_4900_AnUpstreamsCatalogueIsReadForItsFourElements: a root with the catalogue's namespace, a prefix, space around the values,
// a CDATA section and elements that are not read, in an entry and beside the entries. Unit, bytes.
func TestR_MVN_4900_AnUpstreamsCatalogueIsReadForItsFourElements(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<!-- a comment --><archetype-catalog xmlns="http://maven.apache.org/plugins/maven-archetype-plugin/archetype-catalog/1.0.0" xmlns:x="urn:x"
  xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="a b"><note><archetypes><archetype/></archetypes></note><archetypes>
  <archetype><groupId> org.acme
  </groupId><artifactId>a</artifactId><version>1</version><other>https://other.test/</other><goals><goal>g</goal></goals>
    <description><![CDATA[A & B]]><b>bold</b></description></archetype>
  <x:archetype><groupId>org.acme</groupId><artifactId>b</artifactId></x:archetype>
</archetypes></archetype-catalog>`
	want := []Entry{{GroupID: "org.acme", ArtifactID: "a", Version: "1", Description: "A & B"}, {GroupID: "org.acme", ArtifactID: "b"}}
	if got, err := readAll(doc, Limits{}); err != nil || !slices.Equal(got, want) {
		t.Errorf("read %+v, %v; want %+v", got, err, want)
	}
	for _, empty := range []string{`<archetype-catalog/>`, `<?xml version="1.0" encoding="US-ASCII"?><archetype-catalog><archetypes/></archetype-catalog>`} {
		if got, err := readAll(empty, Limits{}); err != nil || len(got) != 0 {
			t.Errorf("%s: %v, %v; want no entry", empty, got, err)
		}
	}
	stop := errors.New("stop")
	if err := Read(context.Background(), strings.NewReader(doc), Limits{}, func(Entry) error { return stop }); err != stop { //nolint:errorlint // the very error
		t.Errorf("an error of the reader's caller is %v", err)
	}
}

// TestR_MVN_4900_WhatIsNoCatalogueIsRefused: another document, one that is not well-formed or is cut, a declaration, a nesting past the
// bound, another encoding, and the bounds, the entry's at its real value and the others lowered. Unit, at most 17 KiB.
func TestR_MVN_4900_WhatIsNoCatalogueIsRefused(t *testing.T) {
	entry := func(extra string) string {
		return `<archetype><groupId>g</groupId><artifactId>a</artifactId><version>1</version>` + extra + `</archetype>`
	}
	doc := func(inner string) string {
		return `<archetype-catalog><archetypes>` + inner + `</archetypes></archetype-catalog>`
	}
	for name, c := range map[string]struct {
		doc   string
		l     Limits
		large bool
		kind  error
	}{
		"a web page":               {doc: `<html><body>Not here</body></html>`, kind: ErrNotCatalogue},
		"an artifact's document":   {doc: `<metadata><groupId>g</groupId></metadata>`, kind: ErrNotCatalogue},
		"a second document":        {doc: doc("") + doc(""), kind: ErrNotCatalogue},
		"nothing":                  {doc: " \n"},
		"JSON":                     {doc: `{"archetypes":[]}`},
		"a cut document":           {doc: `<archetype-catalog><archetypes>` + entry("")},
		"elements that cross":      {doc: `<archetype-catalog><archetypes></archetype-catalog></archetypes>`},
		"a declaration":            {doc: `<!DOCTYPE archetype-catalog><archetype-catalog/>`},
		"an entity of no document": {doc: doc(entry(`<description>&other;</description>`))},
		"another encoding":         {doc: `<?xml version="1.0" encoding="ISO-8859-1"?>` + doc("")},
		"US-ASCII that is not":     {doc: `<?xml version="1.0" encoding="US-ASCII"?>` + doc(entry(`<description>für</description>`))},
		"no UTF-8":                 {doc: doc(entry("<description>\xff</description>"))},
		"a deep nesting":           {doc: doc(strings.Repeat("<d>", 63) + strings.Repeat("</d>", 63)), large: true},
		"an entry past 16 KiB":     {doc: doc(entry(`<description>` + strings.Repeat("d", MaxEntryBytes) + `</description>`)), large: true},
		"a comment past 16 KiB":    {doc: `<!--` + strings.Repeat("c", MaxEntryBytes) + `-->` + doc(""), large: true},
		"one entry too many":       {doc: doc(entry("") + entry("") + entry("")), l: Limits{Entries: 2}, large: true},
		"more bytes than the most": {doc: doc(entry("")), l: Limits{Bytes: 64}, large: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readAll(c.doc, c.l)
			switch {
			case err == nil:
				t.Fatal("read")
			case c.kind != nil && !errors.Is(err, c.kind):
				t.Errorf("%v, want %v", err, c.kind)
			case c.kind == nil && untrusted.IsTooLarge(err) != c.large:
				t.Errorf("%v: too large %v, want %v", err, !c.large, c.large)
			case c.kind == nil && !c.large && !untrusted.IsRefused(err):
				t.Errorf("%v is no refusal", err)
			}
		})
	}
	if got, err := readAll(doc(entry("")+entry("")), Limits{Entries: 2}); err != nil || len(got) != 2 {
		t.Errorf("as many entries as the bound: %d, %v", len(got), err)
	}
}

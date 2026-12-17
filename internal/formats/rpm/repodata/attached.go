package repodata

import (
	"bytes"
	"encoding/xml"
	"io"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The attached documents of a root (R-RPM-011, Q-RPM-16): their names below the root, their types in repomd.xml and how they are
// served.
const (
	NameComps      = "comps.xml"
	NameModules    = "modules.yaml"
	NameUpdateinfo = "updateinfo.xml"
)

// AttachedKind is one of the three attached documents: its file name below the root, and the data elements repomd.xml names it with.
type AttachedKind struct {
	Name string
	// Plain is the type of the document as uploaded ("group"), "" when it is served compressed only; Zst is the type of its zstd frame.
	Plain, Zst string
}

// AttachedKinds are the documents a root may hold, in the order of repomd.xml: the group file both plain and compressed, as
// createrepo_c -g writes it (dnf 4 reads either), the module metadata and the advisories compressed.
func AttachedKinds() []AttachedKind {
	return []AttachedKind{
		{Name: NameComps, Plain: "group", Zst: "group_zst"},
		{Name: NameModules, Zst: "modules"},
		{Name: NameUpdateinfo, Zst: "updateinfo"},
	}
}

// AttachedKindOf returns the kind of an attached document's file name.
func AttachedKindOf(name string) (AttachedKind, bool) {
	for _, k := range AttachedKinds() {
		if k.Name == name {
			return k, true
		}
	}
	return AttachedKind{}, false
}

// moduleKind reports whether a document of a modules.yaml is one it may hold: a module stream, its defaults, its obsoletes and its
// translations, the kinds the merge of a virtual repository keys (Q-RPM-39).
func moduleKind(document string) bool {
	switch document {
	case "modulemd", "modulemd-defaults", "modulemd-obsoletes", "modulemd-translations":
		return true
	}
	return false
}

// CheckAttached holds an attached document to its kind (R-RPM-011) with the readers the merge of a virtual repository runs over it
// (R-RPM-020), so every document a local root serves merges: a group file is well-formed XML whose root element is comps, an advisory
// file one whose root element is updates, a module file YAML documents each of a module kind. data is bounded by the caller.
func CheckAttached(name string, data []byte, lim Limits) error {
	switch name {
	case NameComps:
		_, err := stream(bytes.NewReader(data), rootSpec{file: "comps", local: "comps", child: func(xml.StartElement) element { return nil }}, lim)
		return err
	case NameUpdateinfo:
		_, err := stream(bytes.NewReader(data), rootSpec{file: "updateinfo", local: "updates", child: func(xml.StartElement) element { return nil }}, lim)
		return err
	case NameModules:
		docs := splitYAML(data)
		if len(docs) == 0 {
			return invalid("modules", "no YAML document")
		}
		if len(docs) > lim.Elements {
			return invalid("modules", "more than %d documents", lim.Elements)
		}
		for _, raw := range docs {
			var d moduleDoc
			if err := yaml.Unmarshal(raw, &d); err != nil {
				return invalid("modules", "a document is not YAML of module metadata: %v", err)
			}
			if !moduleKind(d.Document) {
				return invalid("modules", "a document of the kind %q, not modulemd, modulemd-defaults, modulemd-obsoletes or modulemd-translations", d.Document)
			}
		}
		return nil
	}
	return invalid(name, "not an attached document of a root")
}

// locationStart opens the location element of a primary entry as Render writes it.
const locationStart = `<location href="`

// RelocatePrimary returns a package's primary frame with its location href replaced, compressed into one frame again: what a change
// of the folder depth makes of a stored entry whose root moved (R-RPM-002, Q-RPM-45). The entry is one Render wrote, whose text and
// attributes are escaped, so its one location element is the only place the bytes `<location href="` stand.
func RelocatePrimary(frame []byte, href string) ([]byte, error) {
	zr, err := untrusted.NewZstdReaderMax(bytes.NewReader(frame), 64<<20)
	if err != nil {
		return nil, err
	}
	entry, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	start := bytes.Index(entry, []byte(locationStart))
	if start < 0 || bytes.Contains(entry[start+1:], []byte(locationStart)) {
		return nil, invalid("primary", "the entry holds no single location element")
	}
	end := bytes.Index(entry[start:], []byte("/>\n"))
	if end < 0 {
		return nil, invalid("primary", "the location element is not closed")
	}
	w := &xmlw{}
	w.raw(string(entry[:start]))
	w.raw(`<location href="`)
	w.esc(utf8ish(href), true)
	w.raw(`"/>` + "\n")
	w.raw(string(entry[start+end+3:]))
	return Frame(w.Bytes()), nil
}

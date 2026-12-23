package repodata

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxMergedBytes bounds one merged document of a virtual repository (R-RPM-020).
const MaxMergedBytes = 256 << 20

// Candidate is a package a member of a virtual offers for a root.
type Candidate struct {
	Name, Arch string
	EVR        rpmver.EVR
	PkgID      string
}

type nevra struct{ name, epoch, version, release, arch string }

// Merge chooses the packages of one root of a virtual repository (R-RPM-019, Q-RPM-25). Its Take is called with every member's
// packages in the members' order.
type Merge struct {
	claimedBy func(name string) (member int, claimed bool)
	nevras    map[nevra]bool
	ids       map[string]int
}

// NewMerge starts a merge. claimedBy names the member that claims a package name (R-REPO-023); nil claims nothing.
func NewMerge(claimedBy func(name string) (int, bool)) *Merge {
	if claimedBy == nil {
		claimedBy = func(string) (int, bool) { return 0, false }
	}
	return &Merge{claimedBy: claimedBy, nevras: map[nevra]bool{}, ids: map[string]int{}}
}

// Take reports whether member's package c is in the merged root: a name a member claims comes from that member alone, a <NEVRA>
// from the first member that has it, and a file (its pkgid) once.
func (m *Merge) Take(member int, c Candidate) bool {
	if owner, claimed := m.claimedBy(c.Name); claimed && owner != member {
		return false
	}
	k := nevra{c.Name, strings.TrimLeft(c.EVR.Epoch, "0"), c.EVR.Version, c.EVR.Release, c.Arch}
	if m.nevras[k] {
		return false
	}
	if _, dup := m.ids[c.PkgID]; dup {
		return false
	}
	m.nevras[k] = true
	m.ids[c.PkgID] = member
	return true
}

// Chosen reports whether the package pkgid of member is in the merged root, so that its entries of filelists and other follow
// primary's choice (Q-RPM-25).
func (m *Merge) Chosen(member int, pkgid string) bool {
	owner, ok := m.ids[pkgid]
	return ok && owner == member
}

// Count is the number of packages chosen.
func (m *Merge) Count() int { return len(m.ids) }

// keyed collects the children of a document by their key and keeps each key's first.
type keyed struct {
	keys  map[string]bool
	out   bytes.Buffer
	limit int64
	file  string
}

func (k *keyed) add(key string, raw []byte) error {
	if k.keys[key] {
		return nil
	}
	k.keys[key] = true
	if int64(k.out.Len()+len(raw)+1) > k.limit {
		return invalid(k.file, "the merged document is larger than %d bytes", k.limit)
	}
	k.out.Write(raw)
	k.out.WriteByte('\n')
	return nil
}

// idChild reads the text of a child element <id> of one element, its key.
type idChild struct {
	name string
	id   strings.Builder
	in   bool
	lim  Limits
	add  func(key string, raw []byte) error
}

func (c *idChild) token(depth int, tok xml.Token) error {
	switch t := tok.(type) {
	case xml.StartElement:
		c.in = depth == 2 && t.Name.Local == "id"
	case xml.CharData:
		if c.in {
			if c.id.Len()+len(t) > c.lim.StringBytes {
				return invalid(c.name, "an id is longer than %d bytes", c.lim.StringBytes)
			}
			c.id.Write(t)
		}
	case xml.EndElement:
		if depth == 2 {
			c.in = false
		}
	}
	return nil
}

func (c *idChild) done(raw []byte) error {
	return c.add(c.name+"\x00"+strings.TrimSpace(c.id.String()), raw)
}

// MergeUpdateinfo merges the members' updateinfo documents in the members' order (R-RPM-020): the union of their update elements, an
// id two members carry from the first.
func MergeUpdateinfo(members []io.Reader, lim Limits) ([]byte, error) {
	k := &keyed{keys: map[string]bool{}, limit: MaxMergedBytes, file: "updateinfo"}
	k.out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<updates>\n")
	for _, r := range members {
		_, err := stream(r, rootSpec{file: "updateinfo", local: "updates", child: func(t xml.StartElement) element {
			if t.Name.Local != "update" {
				return nil
			}
			return &idChild{name: "update", lim: lim, add: k.add}
		}}, lim)
		if err != nil {
			return nil, err
		}
	}
	k.out.WriteString("</updates>\n")
	return k.out.Bytes(), nil
}

// MergeComps merges the members' group files in the members' order (R-RPM-020, Q-RPM-40): the union of their groups, environments
// and categories, an id two members carry from the first, whole; of any other element (langpacks) the first member's.
func MergeComps(members []io.Reader, lim Limits) ([]byte, error) {
	k := &keyed{keys: map[string]bool{}, limit: MaxMergedBytes, file: "comps"}
	k.out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<!DOCTYPE comps PUBLIC \"-//Red Hat, Inc.//DTD Comps info//EN\" \"comps.dtd\">\n<comps>\n")
	for _, r := range members {
		_, err := stream(r, rootSpec{file: "comps", local: "comps", child: func(t xml.StartElement) element {
			switch t.Name.Local {
			case "group", "environment", "category":
				return &idChild{name: t.Name.Local, lim: lim, add: k.add}
			}
			return &whole{key: t.Name.Local, add: k.add}
		}}, lim)
		if err != nil {
			return nil, err
		}
	}
	k.out.WriteString("</comps>\n")
	return k.out.Bytes(), nil
}

// whole keys an element by its name alone.
type whole struct {
	key string
	add func(string, []byte) error
}

func (w *whole) token(int, xml.Token) error { return nil }
func (w *whole) done(raw []byte) error      { return w.add("\x01"+w.key, raw) }

// moduleDoc is what the merge reads of one YAML document of a modules file.
type moduleDoc struct {
	Document string `yaml:"document"`
	Data     struct {
		Name     any `yaml:"name"`
		Stream   any `yaml:"stream"`
		Version  any `yaml:"version"`
		Context  any `yaml:"context"`
		Arch     any `yaml:"arch"`
		Module   any `yaml:"module"`
		Modified any `yaml:"modified"`
	} `yaml:"data"`
}

// key is the identity of a document by its kind (Q-RPM-39): a module stream's name, stream, version, context and arch; a default's
// module; an obsolete's module, stream, context and time; a translation's module, stream and time; any other document its bytes.
func (d moduleDoc) key(raw []byte) string {
	s := func(v any) string {
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
	switch d.Document {
	case "modulemd":
		return strings.Join([]string{d.Document, s(d.Data.Name), s(d.Data.Stream), s(d.Data.Version), s(d.Data.Context), s(d.Data.Arch)}, "\x00")
	case "modulemd-defaults":
		return d.Document + "\x00" + s(d.Data.Module)
	case "modulemd-obsoletes":
		return strings.Join([]string{d.Document, s(d.Data.Module), s(d.Data.Stream), s(d.Data.Context), s(d.Data.Modified)}, "\x00")
	case "modulemd-translations":
		return strings.Join([]string{d.Document, s(d.Data.Module), s(d.Data.Stream), s(d.Data.Modified)}, "\x00")
	}
	return "\x01" + string(raw)
}

// MergeModules merges the members' module metadata in the members' order (R-RPM-020, Q-RPM-39): their YAML documents one after
// another, a document whose identity an earlier member's carries left out. Each member's file is read whole, at most
// MaxMergedBytes, and is split at
// its document markers; a document that is not a YAML mapping refuses the merge.
func MergeModules(members []io.Reader, lim Limits) ([]byte, error) {
	k := &keyed{keys: map[string]bool{}, limit: MaxMergedBytes, file: "modules"}
	for _, r := range members {
		data, err := untrusted.ReadAll(r, min(lim.Bytes, MaxMergedBytes))
		if err != nil {
			return nil, err
		}
		docs := splitYAML(data)
		if len(docs) > lim.Elements {
			return nil, invalid("modules", "more than %d documents", lim.Elements)
		}
		for _, raw := range docs {
			var d moduleDoc
			if err := yaml.Unmarshal(raw, &d); err != nil {
				return nil, invalid("modules", "a document is not YAML of module metadata: %v", err)
			}
			if err := k.add(d.key(raw), append(append([]byte("---\n"), raw...), "..."...)); err != nil {
				return nil, err
			}
		}
	}
	return k.out.Bytes(), nil
}

// splitYAML cuts a stream of YAML documents at its markers: a line "---" (or "--- " and content) starts a document, a line "..." ends
// one. Documents of white space and comments alone are dropped.
func splitYAML(data []byte) [][]byte {
	var docs [][]byte
	var cur []byte
	flush := func() {
		if len(bytes.TrimSpace(stripComments(cur))) > 0 {
			docs = append(docs, cur)
		}
		cur = nil
	}
	for len(data) > 0 {
		line := data
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i+1], data[i+1:]
		} else {
			data = nil
		}
		trimmed := bytes.TrimRight(line, "\r\n")
		switch {
		case bytes.Equal(trimmed, []byte("---")):
			flush()
		case bytes.HasPrefix(trimmed, []byte("--- ")):
			flush()
			cur = append(cur, trimmed[4:]...)
			cur = append(cur, '\n')
		case bytes.Equal(trimmed, []byte("...")):
			flush()
		default:
			cur = append(cur, line...)
			if !bytes.HasSuffix(line, []byte("\n")) {
				cur = append(cur, '\n')
			}
		}
	}
	flush()
	return docs
}

func stripComments(b []byte) []byte {
	var out []byte
	for line := range bytes.SplitAfterSeq(b, []byte("\n")) {
		if t := bytes.TrimSpace(line); len(t) > 0 && t[0] != '#' {
			out = append(out, line...)
		}
	}
	return out
}

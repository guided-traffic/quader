package repodata

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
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

// Offers reports whether c would be taken: no member offered its <NEVRA> or its file (its pkgid) before.
func (m *Merge) Offers(c Candidate) bool {
	_, dup := m.ids[c.PkgID]
	return !dup && !m.nevras[nevraOf(c)]
}

func nevraOf(c Candidate) nevra {
	return nevra{c.Name, strings.TrimLeft(c.EVR.Epoch, "0"), c.EVR.Version, c.EVR.Release, c.Arch}
}

// Take reports whether member's package c is in the merged root: a name a member claims comes from that member alone, a <NEVRA>
// from the first member that has it, and a file (its pkgid) once.
func (m *Merge) Take(member int, c Candidate) bool {
	if owner, claimed := m.claimedBy(c.Name); claimed && owner != member || !m.Offers(c) {
		return false
	}
	m.nevras[nevraOf(c)] = true
	m.ids[c.PkgID] = member
	return true
}

// Chosen reports whether the package pkgid of member is in the merged root, so that its entries of filelists and other follow
// primary's choice (Q-RPM-25).
func (m *Merge) Chosen(member int, pkgid string) bool {
	owner, ok := m.ids[pkgid]
	return ok && owner == member
}

// Missing are the packages chosen of member that has does not name, by pkgid.
func (m *Merge) Missing(member int, has map[string]bool) []string {
	var out []string
	for id, owner := range m.ids {
		if owner == member && !has[id] {
			out = append(out, id)
		}
	}
	return out
}

// Count is the number of packages chosen.
func (m *Merge) Count() int { return len(m.ids) }

// Document opens a member's document of one kind, decompressed, when the merge comes to it, so that a merge holds one member's file at
// a time. Its error ends the merge and is returned as it is.
type Document func() (io.Reader, error)

// keyed collects the children of a document by their key and keeps each key's first. A key may be as long as what it names, so its
// SHA-256 is kept.
type keyed struct {
	keys map[[sha256.Size]byte]struct{}
	out  bytes.Buffer
	file string
}

func newKeyed(file string) *keyed { return &keyed{keys: map[[sha256.Size]byte]struct{}{}, file: file} }

// add writes the parts of a child unless its key was added before.
func (k *keyed) add(key string, parts ...[]byte) error {
	sum := sha256.Sum256([]byte(key))
	if _, dup := k.keys[sum]; dup {
		return nil
	}
	k.keys[sum] = struct{}{}
	for _, p := range parts {
		if k.out.Len()+len(p) > MaxMergedBytes {
			e := invalid(k.file, "the merged document is larger than %d bytes", MaxMergedBytes)
			e.Together = true
			return e
		}
		k.out.Write(p)
	}
	return nil
}

// addLine adds an element of an XML document on a line of its own.
func (k *keyed) addLine(key string, raw []byte) error { return k.add(key, raw, []byte("\n")) }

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
		c.in = depth == 2 && t.Name.Space == "" && t.Name.Local == "id"
	case xml.CharData:
		if c.in {
			if c.id.Len()+len(t) > c.lim.StringBytes {
				return notRead(c.name, "an id is longer than %d bytes", c.lim.StringBytes)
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
// id two members carry from the first. An update that does not read is left out, and left is told of it (Q-RPM-9710).
func MergeUpdateinfo(members []Document, lim Limits, left func(why error)) ([]byte, error) {
	k := newKeyed("updateinfo")
	k.out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<updates>\n")
	for _, open := range members {
		r, err := open()
		if err != nil {
			return nil, err
		}
		_, err = stream(r, rootSpec{file: "updateinfo", local: "updates", child: func(t xml.StartElement) element {
			if t.Name.Local != "update" {
				return nil
			}
			return &idChild{name: "update", lim: lim, add: k.addLine}
		}, left: func(_ element, why error) { left(why) }}, lim)
		if err != nil {
			return nil, err
		}
	}
	k.out.WriteString("</updates>\n")
	return k.out.Bytes(), nil
}

// MergeComps merges the members' group files in the members' order (R-RPM-020, Q-RPM-40): the union of their groups, environments
// and categories, an id two members carry from the first, whole; of any other element (langpacks) the first member's. An element that does
// not read is left out, and left is told of it (Q-RPM-9710).
func MergeComps(members []Document, lim Limits, left func(why error)) ([]byte, error) {
	k := newKeyed("comps")
	k.out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<!DOCTYPE comps PUBLIC \"-//Red Hat, Inc.//DTD Comps info//EN\" \"comps.dtd\">\n<comps>\n")
	for _, open := range members {
		r, err := open()
		if err != nil {
			return nil, err
		}
		_, err = stream(r, rootSpec{file: "comps", local: "comps", child: func(t xml.StartElement) element {
			switch t.Name.Local {
			case "group", "environment", "category":
				return &idChild{name: t.Name.Local, lim: lim, add: k.addLine}
			}
			return &whole{key: t.Name.Local, add: k.addLine}
		}, left: func(_ element, why error) { left(why) }}, lim)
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

package repodata

import (
	"bytes"
	"encoding/xml"
	"slices"
)

// An upstream may name a namespace by any prefix, declare it on any element and declare others. A merged file declares its own on its root
// alone, rpm for the RPM namespace, so an entry that depends on another declaration is written anew for the merge (Q-RPM-9710):
//
//	<r:entry name="a"/>          ─▶ <rpm:entry name="a"/>     the namespace decides, not the prefix
//	<c:name>, <name xmlns="…">   ─▶ <name>                    the list's own namespace has no prefix
//	<v:rating v:by="x">5</…>     ─▶                           what belongs to neither is left out, with what it holds
//
// Every other byte stays: texts, values, comments and the white space between.

// xmlSpace is the namespace of the prefix xml, which nothing declares.
const xmlSpace = "http://www.w3.org/XML/1998/namespace"

// declared is the prefix an attribute declares a namespace for, "" for the default one.
func declared(a xml.Attr) (prefix string, ok bool) {
	switch {
	case a.Name.Space == "xmlns":
		return a.Name.Local, true
	case a.Name.Space == "" && a.Name.Local == "xmlns":
		return "", true
	}
	return "", false
}

func isDeclaration(a xml.Attr) bool { _, ok := declared(a); return ok }

// name is n as a merged file writes it; ok is false for a name of a namespace it does not know. A prefix nothing declares is its own
// namespace to the decoder, and rpm is read as what it stands for.
func (s rootSpec) name(n xml.Name, attr bool) (name string, ok bool) {
	switch {
	case attr && n.Space == "", !attr && n.Space == s.childSpace:
		return n.Local, true
	case attr && n.Space == xmlSpace:
		return "xml:" + n.Local, true
	}
	for prefix, space := range s.prefixes {
		if n.Space == space || n.Space == prefix {
			return prefix + ":" + n.Local, true
		}
	}
	return "", false
}

// renames reports whether a start tag has a declaration or a name that a merged file does not: from it on, the entry is written anew.
func (s rootSpec) renames(t xml.StartElement) bool {
	_, known := s.name(t.Name, false)
	return !known || slices.ContainsFunc(t.Attr, func(a xml.Attr) bool {
		_, known := s.name(a.Name, true)
		return !known || isDeclaration(a)
	})
}

// renamer writes the tokens of one entry with the names a merged file of its kind gives them.
type renamer struct {
	spec rootSpec
	out  []byte
	// run is the length of the token being written, as guard counts it when the merged file is read.
	run int
	// foreign counts the open elements of another namespace, the outermost and those inside it.
	foreign int
}

// newRenamer starts a renamer after written, the bytes of the entry before the first tag that needs other names.
func newRenamer(spec rootSpec, written []byte) *renamer {
	return &renamer{spec: spec, out: bytes.Clone(written)}
}

// add writes a token whose bytes in the file are raw, none for the end of an empty element. An entry that would pass a bound of its reader
// under its new names is not read.
func (r *renamer) add(tok xml.Token, raw []byte, lim Limits) error {
	from := len(r.out)
	switch t := tok.(type) {
	case xml.StartElement:
		if err := r.redeclares(t); err != nil {
			return err
		}
		name, known := r.spec.name(t.Name, false)
		if !known || r.foreign > 0 {
			r.foreign++
			return nil
		}
		if err := r.start(name, t.Attr, raw); err != nil {
			return err
		}
	case xml.EndElement:
		if r.foreign > 0 {
			r.foreign--
			return nil
		}
		if name, _ := r.spec.name(t.Name, false); len(raw) > 0 {
			r.out = append(append(append(r.out, "</"...), name...), '>')
		}
	default:
		if r.foreign > 0 {
			return nil
		}
		r.out = append(r.out, raw...)
	}
	if len(r.out) > from && r.out[from] == '<' {
		r.run = 0
	}
	if r.run += len(r.out) - from; r.run > lim.TokenBytes {
		return notRead(r.spec.file, "a token is larger than %d bytes under the prefixes of a merged list", lim.TokenBytes)
	}
	if len(r.out) > lim.ElementBytes {
		return notRead(r.spec.file, "an element is larger than %d bytes under the prefixes of a merged list", lim.ElementBytes)
	}
	return nil
}

// redeclares refuses an entry that gives a prefix of the merged file another meaning: a reader that goes by the prefix and one that goes by
// the namespace would read two entries.
func (r *renamer) redeclares(t xml.StartElement) error {
	for _, a := range t.Attr {
		if prefix, ok := declared(a); ok && r.spec.prefixes[prefix] != "" && r.spec.prefixes[prefix] != a.Value {
			return notRead(r.spec.file, "an entry declares the prefix %q for another namespace", prefix)
		}
	}
	return nil
}

// start writes the start tag raw under name, with the attributes a merged file knows. attrs are the tag's, in its order.
func (r *renamer) start(name string, attrs []xml.Attr, raw []byte) error {
	r.out = append(append(r.out, '<'), name...)
	rest := raw[1+nameEnd(raw[1:]):]
	var names []string
	for _, a := range attrs {
		n := bytes.IndexByte(rest, '=')
		q := n + bytes.IndexAny(rest[n:], `"'`)
		end := q + 1 + bytes.IndexByte(rest[q+1:], rest[q]) + 1
		if name, known := r.spec.name(a.Name, true); known && !isDeclaration(a) {
			gap := len(rest) - len(bytes.TrimLeft(rest, " \t\r\n"))
			r.out = append(append(append(r.out, rest[:gap]...), name...), rest[n:end]...)
			names = append(names, name)
		}
		rest = rest[end:]
	}
	r.out = append(r.out, rest...)
	slices.Sort(names)
	if len(slices.Compact(names)) < len(names) {
		return notRead(r.spec.file, "an element names an attribute twice")
	}
	return nil
}

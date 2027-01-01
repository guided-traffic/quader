// Package odata reads and writes the NuGet v2 protocol, OData over Atom (nuget.md R-NUGET-040 to R-NUGET-045). It imports only
// the standard library: a leaf, so that the format's handlers and its remote read and write one syntax.
package odata

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The namespaces the reader of an upstream's documents knows (R-NUGET-045): Atom, the Atom Publishing Protocol of the service
// document, and OData's data services and metadata.
const (
	readNSAtom = "http://www.w3.org/2005/Atom"
	readNSApp  = "http://www.w3.org/2007/app"
	readNSData = "http://schemas.microsoft.com/ado/2007/08/dataservices"
	readNSMeta = "http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"
	readNSXML  = "http://www.w3.org/XML/1998/namespace"
)

// The bounds of an upstream's document beyond its size, which the caller names (R-NUGET-045, R-ARCH-028).
const (
	// MaxReadDepth is the deepest element nesting the reader accepts: an entry's property sits at depth 4, and nothing a gallery
	// writes is deeper than 5.
	MaxReadDepth = 32
	// MaxEntryProperties is the most properties of one entry: the PowerShell Gallery writes about 45, Chocolatey about 60.
	MaxEntryProperties = 256
)

// UpstreamFeed is an Atom feed of an upstream's v2 protocol as the remote reads it: the entries, and the address of the next page.
type UpstreamFeed struct {
	// Base is the feed's xml:base as written, "" for none: the base of a relative address in the feed.
	Base string
	// Entries are the feed's entries in document order.
	Entries []UpstreamEntry
	// Next is the href of the feed's link rel="next" as written, "" when the feed names no next page.
	Next string
	// Count is the feed's m:count, the number of entries the query matched over every page, when HasCount; a search's answer
	// carries it when it was asked with $inlinecount=allpages.
	Count    int64
	HasCount bool
}

// UpstreamEntry is one entry of an upstream's feed: one version of a package.
type UpstreamEntry struct {
	// Title is the text of the Atom title, which is the package's ID (Chocolatey writes no d:Id).
	Title string
	// ContentType and ContentSrc are the attributes of the Atom content, the package's address.
	ContentType, ContentSrc string
	// Properties are the entry's m:properties by the local name of each d: element.
	Properties map[string]UpstreamProperty
}

// UpstreamProperty is the value of one d: property: its text, and whether it is written m:null="true".
type UpstreamProperty struct {
	Value string
	Null  bool
}

// Value returns a property's text, "" for one that is absent or null.
func (e UpstreamEntry) Value(name string) string {
	p, ok := e.Properties[name]
	if !ok || p.Null {
		return ""
	}
	return p.Value
}

// ErrNotAFeed is the error of a document that is no Atom feed.
var ErrNotAFeed = errors.New("the document is no Atom feed")

// Properties names the properties of an entry its reader keeps, by the local name of the d: element; nil keeps every one.
type Properties map[string]bool

// ReadFeed reads an upstream's Atom feed of at most maxBytes bytes and maxEntries entries, and of an entry's properties those keep names.
// Its elements nest at most MaxReadDepth deep and an entry holds at most MaxEntryProperties properties; a document beyond a bound is
// refused, never cut. The decoder expands no entity but XML's five (encoding/xml), so the size of the input bounds what it holds.
func ReadFeed(doc []byte, maxBytes int64, maxEntries int, keep Properties) (*UpstreamFeed, error) {
	if int64(len(doc)) > maxBytes {
		return nil, fmt.Errorf("the feed is larger than %d bytes", maxBytes)
	}
	r := feedReader{feed: &UpstreamFeed{}, maxEntries: maxEntries, keep: keep}
	if err := walk(doc, r.element, r.chars); err != nil {
		return nil, err
	}
	if !r.root {
		return nil, ErrNotAFeed
	}
	return r.feed, nil
}

// ReadFeedStart reads the entries of a feed whose end was cut off, within the bounds of ReadFeed: those whose end tag stands before the cut.
// A document that is broken before its end is an error, as it is to ReadFeed.
func ReadFeedStart(doc []byte, maxEntries int, keep Properties) (*UpstreamFeed, error) {
	r := feedReader{feed: &UpstreamFeed{}, maxEntries: maxEntries, keep: keep}
	if err := walk(doc, r.element, r.chars); err != nil && !errors.As(err, new(endedEarly)) {
		return nil, err
	}
	r.feed.Entries = r.feed.Entries[:r.ended]
	return r.feed, nil
}

// ErrNotAnEntry is the error of a document that is no Atom entry.
var ErrNotAnEntry = errors.New("the document is no Atom entry")

// ReadEntry reads an upstream's answer of one entry (Packages(Id='…',Version='…'), formats/nuget.md Q-NUGET-254) of at most maxBytes
// bytes, within the bounds of ReadFeed; base is its xml:base as written.
func ReadEntry(doc []byte, maxBytes int64, keep Properties) (e *UpstreamEntry, base string, err error) {
	if int64(len(doc)) > maxBytes {
		return nil, "", fmt.Errorf("the entry is larger than %d bytes", maxBytes)
	}
	r := feedReader{feed: &UpstreamFeed{}, maxEntries: 1, keep: keep, single: true}
	if err := walk(doc, r.element, r.chars); err != nil {
		return nil, "", err
	}
	if !r.root {
		return nil, "", ErrNotAnEntry
	}
	return &r.feed.Entries[0], r.feed.Base, nil
}

// feedReader is the state of ReadFeed and ReadEntry: the entry being read and the property whose text is collected. A reader of one
// entry (single) reads its root as a feed's entry, every element one level deeper than it stands.
type feedReader struct {
	feed       *UpstreamFeed
	maxEntries int
	keep       Properties
	root       bool
	single     bool
	shift      int
	entry      *UpstreamEntry
	// props is the number of properties the entry being read has so far, those its reader does not keep included.
	props int
	// ended is the number of entries whose end tag was read.
	ended int
	// prop is the local name of the property being read, "" outside one; title is set inside the entry's Atom title, count
	// inside the feed's m:count.
	prop         string
	title, count bool
	buf          strings.Builder
}

// element handles a start (end false) or an end tag at depth (the root is 1).
func (r *feedReader) element(name xml.Name, attrs []xml.Attr, depth int, end bool) error {
	if end {
		return r.close(depth + r.shift)
	}
	if depth == 1 && r.single {
		if name.Space != readNSAtom || name.Local != "entry" {
			return ErrNotAnEntry
		}
		r.root, r.shift = true, 1
		r.feed.Base = attr(attrs, readNSXML, "base")
		r.feed.Entries = append(r.feed.Entries, UpstreamEntry{Properties: map[string]UpstreamProperty{}})
		r.entry = &r.feed.Entries[0]
		return nil
	}
	depth += r.shift
	switch {
	case depth == 1:
		if name.Space != readNSAtom || name.Local != "feed" {
			return ErrNotAFeed
		}
		r.root = true
		r.feed.Base = attr(attrs, readNSXML, "base")
	case depth == 2 && name.Space == readNSAtom && name.Local == "link" && attr(attrs, "", "rel") == "next":
		r.feed.Next = attr(attrs, "", "href")
	case depth == 2 && name.Space == readNSMeta && name.Local == "count":
		r.count = true
		r.buf.Reset()
	case depth == 2 && name.Space == readNSAtom && name.Local == "entry":
		if len(r.feed.Entries) >= r.maxEntries {
			return fmt.Errorf("the feed holds more than %d entries", r.maxEntries)
		}
		r.feed.Entries = append(r.feed.Entries, UpstreamEntry{Properties: map[string]UpstreamProperty{}})
		r.entry, r.props = &r.feed.Entries[len(r.feed.Entries)-1], 0
	case depth == 3 && r.entry != nil && name.Space == readNSAtom && name.Local == "title":
		r.title = true
		r.buf.Reset()
	case depth == 3 && r.entry != nil && name.Space == readNSAtom && name.Local == "content":
		r.entry.ContentType, r.entry.ContentSrc = attr(attrs, "", "type"), attr(attrs, "", "src")
	case depth == 4 && r.entry != nil && name.Space == readNSData:
		return r.property(name.Local, attrs)
	}
	return nil
}

// property begins the property name of the entry; one the reader does not keep is counted and passed over.
func (r *feedReader) property(name string, attrs []xml.Attr) error {
	if r.props++; r.props > MaxEntryProperties {
		return fmt.Errorf("an entry holds more than %d properties", MaxEntryProperties)
	}
	if r.keep != nil && !r.keep[name] {
		return nil
	}
	r.prop = name
	r.buf.Reset()
	r.entry.Properties[name] = UpstreamProperty{Null: attr(attrs, readNSMeta, "null") == "true"}
	return nil
}

// close ends the element at depth.
func (r *feedReader) close(depth int) error {
	switch {
	case depth == 2 && r.count:
		// A count that is no number is no count: the answer is read without one.
		n, err := strconv.ParseInt(strings.TrimSpace(r.buf.String()), 10, 64)
		r.feed.Count, r.feed.HasCount, r.count = max(n, 0), err == nil, false
	case depth == 2:
		if r.entry != nil {
			r.ended++
		}
		r.entry = nil
	case depth == 3 && r.title:
		r.entry.Title, r.title = strings.TrimSpace(r.buf.String()), false
	case depth == 4 && r.prop != "":
		p := r.entry.Properties[r.prop]
		if !p.Null {
			p.Value = r.buf.String()
		}
		r.entry.Properties[r.prop], r.prop = p, ""
	}
	return nil
}

// chars collects the character data of the title or the property being read; a nested element's text counts as its parent's.
func (r *feedReader) chars(b []byte) {
	if r.title || r.count || r.prop != "" {
		r.buf.Write(b)
	}
}

// ErrNotAService is the error of a document that is no v2 service document listing the collection Packages.
var ErrNotAService = errors.New("the document is no OData service document listing the collection Packages")

// ReadService reads an upstream's service document of at most maxBytes bytes: an Atom Publishing Protocol service whose
// workspace lists the collection Packages, which is what a v2 feed's root answers (R-NUGET-045). It returns the xml:base as
// written, "" for none.
func ReadService(doc []byte, maxBytes int64) (base string, err error) {
	if int64(len(doc)) > maxBytes {
		return "", fmt.Errorf("the service document is larger than %d bytes", maxBytes)
	}
	found := false
	err = walk(doc, func(name xml.Name, attrs []xml.Attr, depth int, end bool) error {
		switch {
		case end:
		case depth == 1:
			if name.Space != readNSApp || name.Local != "service" {
				return ErrNotAService
			}
			base = attr(attrs, readNSXML, "base")
		case depth == 3 && name.Space == readNSApp && name.Local == "collection" && strings.TrimSpace(attr(attrs, "", "href")) == "Packages":
			found = true
		}
		return nil
	}, func([]byte) {})
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNotAService
	}
	return base, nil
}

// endedEarly is the error of a document that ends inside an element, a text or a tag.
type endedEarly struct{ error }

// walk reads a document token by token, refusing a nesting deeper than MaxReadDepth, a DTD and any processing instruction but the
// XML declaration. element is called for a start tag and an end tag with the element's depth, text with character data.
func walk(doc []byte, element func(name xml.Name, attrs []xml.Attr, depth int, end bool) error, text func([]byte)) error {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	dec.Strict = true
	depth := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			if depth != 0 {
				return endedEarly{errors.New("the document ends inside an element")}
			}
			return nil
		}
		if err != nil {
			err = fmt.Errorf("the document is no XML: %w", shortened(err))
			if dec.InputOffset() == int64(len(doc)) {
				return endedEarly{err}
			}
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > MaxReadDepth {
				return fmt.Errorf("the document nests deeper than %d elements", MaxReadDepth)
			}
			if err := element(t.Name, t.Attr, depth, false); err != nil {
				return err
			}
		case xml.EndElement:
			if err := element(t.Name, nil, depth, true); err != nil {
				return err
			}
			depth--
		case xml.CharData:
			text(t)
		case xml.Directive:
			return errors.New("the document holds a document type declaration")
		case xml.ProcInst:
			if t.Target != "xml" {
				return errors.New("the document holds a processing instruction")
			}
		}
	}
}

// attr returns the value of the attribute space:local, "" when absent. The prefix xml of xml:base is the namespace of XML, which
// the decoder names either way.
func attr(attrs []xml.Attr, space, local string) string {
	for _, a := range attrs {
		if a.Name.Local != local {
			continue
		}
		if a.Name.Space == space || (space == readNSXML && a.Name.Space == "xml") {
			return a.Value
		}
	}
	return ""
}

// shortened bounds the text of a decoder's error, which may quote the input.
func shortened(err error) error {
	if s := err.Error(); len(s) > 200 {
		return errors.New(s[:200] + "...")
	}
	return err
}

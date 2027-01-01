package repodata

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Description is what the version screens show of a package (formats/rpm.md R-RPM-026), read from its stored primary and other entries.
type Description struct {
	Summary, Description, URL, License, Vendor, Packager, Group, SourceRPM string
	// BuildTime is the header's build time in seconds; InstalledSize the installed size in bytes.
	BuildTime     int64
	InstalledSize int64
	// Requires and Provides are the two lists, a long one by its kinds.
	Requires, Provides Listed
	// Changelog are the newest entries first.
	Changelog []Change
}

// Dependency is one rpm:entry: a name and, with Flags, the comparison and the <EVR> it compares with.
type Dependency struct{ Name, Flags, Epoch, Ver, Rel string }

// Change is one changelog entry: who, when in seconds, and the text.
type Change struct {
	Author string
	Date   int64
	Text   string
}

// Summary reads the summary of a package's stored primary frame, what a list of versions shows, and nothing of the entry after it.
func Summary(ctx context.Context, primary []byte) (string, error) {
	d, err := describePrimary(ctx, primary, true)
	return d.Summary, err
}

// Describe reads a package's stored primary and other frames (Q-RPM-6) into what the version's page shows, with at most changes of the
// newest changelog entries. Both are read as streams, primary up to its files, and what is kept of them is held by constants (Q-RPM-60600).
// other may be nil: the description then has no changelog.
func Describe(ctx context.Context, primary, other []byte, changes int) (Description, error) {
	d, err := describePrimary(ctx, primary, false)
	if err != nil || other == nil || changes <= 0 {
		return d, err
	}
	if d.Changelog, err = newestChanges(ctx, other, changes); err != nil {
		return Description{}, unreadable("other", err)
	}
	return d, nil
}

// errRead ends the walk of an entry whose rest nobody needs.
var errRead = errors.New("read")

func describePrimary(ctx context.Context, frame []byte, summary bool) (Description, error) {
	var d Description
	dec, done, err := openFrame(ctx, frame)
	if err == nil {
		err = d.readPrimary(dec, summary)
		done()
	}
	if err != nil && !errors.Is(err, errRead) {
		return Description{}, unreadable("primary", err)
	}
	return d, nil
}

// unreadable is the fault of a stored entry of the kind that ended with err; the memory guard's refusal is none and stays as it is.
func unreadable(kind string, err error) error {
	if untrusted.NoRoom(err) {
		return err
	}
	return invalid(kind, "the stored entry does not read: %v", err)
}

// openFrame opens a stored entry, which is within the readers' bound of an element (Limits.EntryBytes), at its package element. done
// gives back what its decoder is charged: an entry is rarely read to its end, and a list reads many.
func openFrame(ctx context.Context, frame []byte) (_ *xml.Decoder, done func(), _ error) {
	zr, err := untrusted.NewZstdReaderMax(ctx, bytes.NewReader(frame), int64(DefaultLimits().ElementBytes))
	if err != nil {
		return nil, nil, err
	}
	dec := xml.NewDecoder(zr)
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		if _, ok := tok.(xml.StartElement); ok {
			return dec, func() { untrusted.CloseDecoder(zr) }, nil
		}
	}
}

// children hands every child of the element dec stands in to fn, which reads it to its end, and returns behind the element's end.
func children(dec *xml.Decoder, fn func(xml.StartElement) error) error {
	for {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return nil
		case xml.StartElement:
			if err := fn(t); err != nil {
				return err
			}
		}
	}
}

// textOf reads the element dec stands in to its end: its own text, without that of a child.
func textOf(dec *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			if err := dec.Skip(); err != nil {
				return "", err
			}
		case xml.EndElement:
			return b.String(), nil
		}
	}
}

// attrOf is an attribute without a prefix, "" for one the element does not have.
func attrOf(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// numberOf is an attribute's number, 0 for one that is none.
func numberOf(e xml.StartElement, name string) int64 {
	n, err := strconv.ParseInt(attrOf(e, name), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// readPrimary reads the entry in the order Render writes it: the package's name first, its summary, and in format the two lists before the
// files. It ends with errRead behind the summary for a list, and else at the first file or behind format.
func (d *Description) readPrimary(dec *xml.Decoder, summary bool) error {
	var name string
	texts := map[string]*string{
		"name": &name, "summary": &d.Summary, "description": &d.Description, "packager": &d.Packager, "url": &d.URL,
	}
	return children(dec, func(e xml.StartElement) (err error) {
		if to := texts[e.Name.Local]; to != nil {
			if *to, err = textOf(dec); err == nil && summary && to == &d.Summary {
				return errRead
			}
			return err
		}
		switch e.Name.Local {
		case "time":
			d.BuildTime = numberOf(e, "build")
		case "size":
			d.InstalledSize = numberOf(e, "installed")
		case "format":
			if summary {
				return errRead
			}
			if err := d.readFormat(dec, name); err != nil {
				return err
			}
			return errRead
		}
		return dec.Skip()
	})
}

// readFormat reads the rpm: elements of format, whose prefix no stored entry declares, so that the decoder keeps it as their space.
func (d *Description) readFormat(dec *xml.Decoder, name string) error {
	texts := map[string]*string{"license": &d.License, "vendor": &d.Vendor, "group": &d.Group, "sourcerpm": &d.SourceRPM}
	lists := map[string]*Listed{"requires": &d.Requires, "provides": &d.Provides}
	return children(dec, func(e xml.StartElement) (err error) {
		if e.Name.Local == "file" {
			return errRead
		}
		if e.Name.Space != "rpm" {
			return dec.Skip()
		}
		if to := texts[e.Name.Local]; to != nil {
			*to, err = textOf(dec)
			return err
		}
		to := lists[e.Name.Local]
		if to == nil {
			return dec.Skip()
		}
		l := listing{name: name}
		err = children(dec, func(e xml.StartElement) error {
			if e.Name.Local == "entry" {
				l.add(Dependency{
					Name: attrOf(e, "name"), Flags: attrOf(e, "flags"), Epoch: attrOf(e, "epoch"), Ver: attrOf(e, "ver"), Rel: attrOf(e, "rel"),
				})
			}
			return dec.Skip()
		})
		*to = l.listed()
		return err
	})
}

// newestChanges reads the changelog of an other entry, whose entries Render writes oldest first: at most n of the newest, the newest first.
func newestChanges(ctx context.Context, frame []byte, n int) ([]Change, error) {
	dec, done, err := openFrame(ctx, frame)
	if err != nil {
		return nil, err
	}
	defer done()
	var last []Change
	err = children(dec, func(e xml.StartElement) error {
		if e.Name.Local != "changelog" {
			return dec.Skip()
		}
		text, err := textOf(dec)
		if len(last) == n {
			last = slices.Delete(last, 0, 1)
		}
		last = append(last, Change{Author: attrOf(e, "author"), Date: numberOf(e, "date"), Text: text})
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(last)
	return last, nil
}

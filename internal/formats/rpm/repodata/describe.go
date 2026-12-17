package repodata

import (
	"bytes"
	"encoding/xml"
	"io"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// maxEntryBytes bounds a stored entry as Describe reads it: an entry Render wrote, whose files of primary are bounded by the package's.
const maxEntryBytes = 64 << 20

// Description is what the version screens show of a package (formats/rpm.md R-RPM-026), read from its stored primary and other entries.
type Description struct {
	Summary, Description, URL, License, Vendor, Packager, Group, SourceRPM string
	// BuildTime is the header's build time in seconds; InstalledSize the installed size in bytes.
	BuildTime     int64
	InstalledSize int64
	// Requires and Provides are the entries of the two lists as primary writes them.
	Requires, Provides []Dependency
	// Changelog are the newest entries first.
	Changelog []Change
}

// Dependency is one rpm:entry: a name and, with Flags, the comparison and the <EVR> it compares with.
type Dependency struct {
	Name  string `xml:"name,attr"`
	Flags string `xml:"flags,attr"`
	Epoch string `xml:"epoch,attr"`
	Ver   string `xml:"ver,attr"`
	Rel   string `xml:"rel,attr"`
}

// Change is one changelog entry: who, when in seconds, and the text.
type Change struct {
	Author string `xml:"author,attr"`
	Date   int64  `xml:"date,attr"`
	Text   string `xml:",chardata"`
}

// primaryEntry and otherEntry are the parts of the entries Render writes that Describe reads. The rpm: prefix is not declared in a
// stored entry, so the decoder keeps it as the element's space.
type primaryEntry struct {
	Summary     string `xml:"summary"`
	Description string `xml:"description"`
	Packager    string `xml:"packager"`
	URL         string `xml:"url"`
	Time        struct {
		Build int64 `xml:"build,attr"`
	} `xml:"time"`
	Size struct {
		Installed int64 `xml:"installed,attr"`
	} `xml:"size"`
	Format struct {
		License   string       `xml:"rpm license"`
		Vendor    string       `xml:"rpm vendor"`
		Group     string       `xml:"rpm group"`
		SourceRPM string       `xml:"rpm sourcerpm"`
		Requires  []Dependency `xml:"rpm requires>entry"`
		Provides  []Dependency `xml:"rpm provides>entry"`
	} `xml:"format"`
}

type otherEntry struct {
	Changelog []Change `xml:"changelog"`
}

// Describe reads a package's stored primary and other frames (Q-RPM-6) into what the version screens show, with at most changes of the
// newest changelog entries. other may be nil: the description then has no changelog.
func Describe(primary, other []byte, changes int) (Description, error) {
	var p primaryEntry
	if err := decodeFrame(primary, &p); err != nil {
		return Description{}, invalid("primary", "the stored entry does not read: %v", err)
	}
	d := Description{
		Summary: p.Summary, Description: p.Description, URL: p.URL, License: p.Format.License, Vendor: p.Format.Vendor,
		Packager: p.Packager, Group: p.Format.Group, SourceRPM: p.Format.SourceRPM, BuildTime: p.Time.Build,
		InstalledSize: p.Size.Installed, Requires: p.Format.Requires, Provides: p.Format.Provides,
	}
	if other == nil || changes <= 0 {
		return d, nil
	}
	var o otherEntry
	if err := decodeFrame(other, &o); err != nil {
		return Description{}, invalid("other", "the stored entry does not read: %v", err)
	}
	// Render writes the entries oldest first.
	slices.Reverse(o.Changelog)
	d.Changelog = o.Changelog[:min(len(o.Changelog), changes)]
	return d, nil
}

func decodeFrame(frame []byte, v any) error {
	zr, err := untrusted.NewZstdReaderMax(bytes.NewReader(frame), maxEntryBytes)
	if err != nil {
		return err
	}
	entry, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	return xml.Unmarshal(entry, v)
}

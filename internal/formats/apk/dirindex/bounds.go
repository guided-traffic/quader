package dirindex

import (
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What one directory of a local repository may list (formats/alpine.md R-APK-009, Q-APK-1590): what every reader of Quader takes of one
// directory's index. The readers' bounds stand here, and the writer's are derived from them, so that no upload makes an index that a
// virtual repository's merge or an endpoint's cut refuses.

// MaxIndexBytes bounds an index file, as it is stored and as it decompresses: the text of a v2 index's member, the ADB block of a v3 one.
const MaxIndexBytes = 64 << 20

// ReadLimits bound the reading of an index file, an upstream's and Quader's own, by its sizes alone (R-APK-015, Q-APK-16630). What its entries decode to has a bound of its own, apkfile.MaxDecodedBytes.
var ReadLimits = untrusted.Limits{UncompressedBytes: MaxIndexBytes}

// MaxEntryBytes bounds the entry of one package in either index.
const MaxEntryBytes = 1 << 20

// frameBytes is the room left of a bound for what an index holds beside its entries: tar headers, signatures, the description, the root
// object, what an incompressible text grows by.
const frameBytes = 64 << 10

// Bounds are the most the entries of one directory take together.
type Bounds struct {
	// Index bounds the entries' bytes in either index, Decoded what reading either builds.
	Index, Decoded int64
}

// DefaultBounds are the readers' bounds less what an index holds beside its entries.
func DefaultBounds() Bounds {
	return Bounds{Index: MaxIndexBytes - frameBytes, Decoded: apkfile.MaxDecodedBytes - frameBytes}
}

// The lists of a directory an [errs.CodeAPKDirectoryFull] names.
const (
	ListV2      = "v2"
	ListV3      = "v3"
	ListDecoded = "decoded"
)

// Excess is the bound a directory would pass: which list, what it would take and the bound.
type Excess struct {
	List       string
	Has, Limit int64
}

// Excess names the first bound the entries has of a directory pass; ok is false when Quader's readers take them. A v2 index is decoded
// through a buffer that grows by doubling, to less than four times its largest entry in all; a v3 index is copied once whole.
func (b Bounds) Excess(has rows.Entries) (e Excess, ok bool) {
	for _, x := range []Excess{
		{ListV2, has.V2Bytes, b.Index},
		{ListV3, has.V3Bytes, b.Index},
		{ListDecoded, has.V2Decoded + 4*min(has.V2Bytes, MaxEntryBytes), b.Decoded},
		{ListDecoded, has.V3Bytes + has.V3Decoded, b.Decoded},
	} {
		if x.Has > x.Limit {
			return x, true
		}
	}
	return Excess{}, false
}

// Entry is what a package of size bytes takes of the indexes of the directory arch: of both for a v2 package, of the v3 index alone for a
// v3 one, as Render lists it.
func Entry(format, arch string, size int64, i apkfile.Info) (rows.Entries, error) {
	i.FileSize = size
	i.Recommends, i.Tags, i.Layer = nil, nil, 0 // no row holds them, so no index lists them (Info)
	out := rows.Entries{Packages: 1}
	var err error
	if out.V3Bytes, out.V3Decoded, err = adb.EntrySize(i); err != nil {
		return rows.Entries{}, err
	}
	if format == rows.FormatV2 {
		out.V2Bytes, out.V2Decoded = apkindex.EntrySize(arch, i)
	}
	return out, nil
}

// Full is the 409 of an upload or a restore that would take the directory dir past what Quader's readers take of one directory, nil when
// they take what it has.
func (b Bounds) Full(dir string, has rows.Entries) error {
	e, past := b.Excess(has)
	if !past {
		return nil
	}
	what := "the list of its packages"
	switch e.List {
	case ListV2:
		what = "its index " + FileV2
	case ListV3:
		what = "its index " + FileV3
	}
	return errs.E(errs.Conflict, errs.CodeAPKDirectoryFull, fmt.Sprintf(
		"The directory %s of this repository is full: %s would take %d bytes, more than the %d Quader reads of one directory. The limit is "+
			"Quader's own; no setting raises it. Nothing was changed. Delete packages the directory no longer needs, or publish into another directory.",
		dir, what, e.Has, e.Limit),
		errs.WithExtension("directory", dir), errs.WithExtension("list", e.List), errs.WithExtension("limit", e.Limit))
}

// fieldName is a letter of a v2 index entry whose line can be long, as a refusal names it; a name and a version stand in the path.
func fieldName(letter byte) string {
	switch letter {
	case 'T':
		return "description"
	case 'U':
		return "URL"
	case 'L':
		return "license"
	case 'o':
		return "origin"
	case 'm':
		return "maintainer"
	case 'c':
		return "commit"
	case 'D':
		return "longest dependency"
	case 'p':
		return "longest provided name"
	case 'i':
		return "longest install-if dependency"
	}
	return "field " + string(rune(letter)) + ":"
}

// LinesFit refuses a package of whose entry in APKINDEX.tar.gz a line would be longer than Quader writes (413), naming the field. A v3
// package has no such entry.
func LinesFit(format string, i apkfile.Info) error {
	if format != rows.FormatV2 {
		return nil
	}
	k, size, long := apkindex.LongLine(i)
	if !long {
		return nil
	}
	return untrusted.TooLarge(fmt.Sprintf("the package's %s would be a line of %d bytes in the directory's index %s, more than the %d Quader writes, "+
		"the longest line apk was seen to read", fieldName(k), size, FileV2, apkindex.MaxLineBytes))
}

// EntryFits refuses a package whose entry in an index is above max bytes, MaxEntryBytes for an upload, naming the index (413).
func EntryFits(e rows.Entries, max int64) error {
	for _, x := range []struct {
		file string
		size int64
	}{{FileV2, e.V2Bytes}, {FileV3, e.V3Bytes}} {
		if x.size > max {
			return untrusted.TooLarge(fmt.Sprintf("the package's entry in the directory's index %s would take %d bytes, more than the %d Quader "+
				"reads of one package; its description and its lists of dependencies are what an entry holds most of", x.file, x.size, max))
		}
	}
	return nil
}

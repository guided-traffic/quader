package untrusted

import (
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
)

// The refusals of an archive at a bound (R-ARCH-028), one function per key of the closed list errs.BoundKeys: each marks its error, so that
// a failed download names the bound in Quader's own name whatever code the format's answer has (remote-curation.md R-CUR-034). No setting
// raises them; a format whose limit is one says so at a mark of its own.

func entriesCrossed(limit int, entries int64) *errs.Error {
	return TooLarge(fmt.Sprintf("the archive holds more than %d entries", limit), errs.WithBound(errs.BoundArchiveEntries, int64(limit), entries))
}

// unpackedCrossed is the refusal of what the headers declare or what a pass inflated. detail has the limit as its one number.
func unpackedCrossed(detail string, limit, size int64) *errs.Error {
	if size < limit { // a sum of declared sizes that overflowed
		size = limit + 1
	}
	return TooLarge(fmt.Sprintf(detail, limit), errs.WithBound(errs.BoundArchiveUnpackedBytes, limit, size))
}

// readCrossed is the refusal of the bytes a reader would hold in memory, of all the entries it reads together.
func readCrossed(limit, size int64, entry string) *errs.Error {
	return TooLarge(fmt.Sprintf("more than %d bytes would be read into memory", limit),
		errs.WithBound(errs.BoundArchiveReadBytes, limit, size, errs.AtEntry(shorten(entry))))
}

func entryCrossed(limit, size int64, entry string) *errs.Error {
	return TooLarge(fmt.Sprintf("entry %q is larger than %d bytes", shorten(entry), limit),
		errs.WithBound(errs.BoundArchiveEntryBytes, limit, size, errs.AtEntry(shorten(entry))))
}

// namesCrossed is the refusal of what a reader keeps of the headers: names, link targets, or extra fields and comments.
func namesCrossed(what string, limit, size int64) *errs.Error {
	return TooLarge(fmt.Sprintf("%s are larger than %d bytes", what, limit), errs.WithBound(errs.BoundArchiveNameBytes, limit, size))
}

func linksCrossed(size int64) *errs.Error {
	return TooLarge("the links of the archive take more work to follow than Quader does for one archive",
		errs.WithBound(errs.BoundArchiveLinkBytes, maxLinkWork, size))
}

// ratioCrossed is the refusal of size bytes that packed bytes of the archive hold.
func ratioCrossed(detail string, limit int, size, packed int64, entry string) *errs.Error {
	return TooLarge(detail, PastRatio(limit, size, packed, errs.AtEntry(shorten(entry))))
}

// PastRatio marks the refusal of size bytes that packed bytes hold, past the compression ratio limit. The mark's value is the ratio
// reached, at least one above the limit: a reader stops where the limit is crossed.
func PastRatio(limit int, size, packed int64, opts ...errs.BoundOption) errs.Option {
	ratio := int64(limit) + 1
	if packed > 0 {
		ratio = max(ratio, size/packed)
	}
	return errs.WithBound(errs.BoundArchiveRatio, int64(limit), ratio, opts...)
}

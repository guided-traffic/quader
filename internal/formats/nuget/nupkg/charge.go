package nupkg

import (
	"context"

	"github.com/guided-traffic/quader/internal/workmem"
)

// charges are the meters of what the reader builds of an archive's entries: scan's is garbage once the archive is open, kept's lives as
// long as the [Archive].
type charges struct{ scan, kept *workmem.Meter }

// newCharges returns the meters of the work memory of ctx.
func newCharges(ctx context.Context) charges {
	return charges{scan: workmem.NewMeter(ctx, workStep), kept: workmem.NewMeter(ctx, workStep)}
}

const (
	// workStep is the step in which the reader charges what it keeps to the work memory of its context (Q-ARCH-1080).
	workStep = 64 << 10
	// What an entry is charged beside its names, its extra field and its comment: scanEntryBytes while the archive opens, for its record
	// and its place among the spans, and keptEntryBytes afterwards, for the standard library's entry, the Entry and its place in the map
	// of the names. Both are rounded up from what the heap held after many short names.
	scanEntryBytes = 96
	keptEntryBytes = 352
)

func (c charges) add(scan, kept int64) error {
	if err := c.scan.Add(scan); err != nil {
		return err // the other meter does not wait for room as well
	}
	return c.kept.Add(kept)
}

// entries charges the fixed part of n entries.
func (c charges) entries(n int64) error {
	return c.add(n*scanEntryBytes, n*keptEntryBytes)
}

// record charges what the scan and the standard library read of one record of the central directory: each holds the name, the standard
// library the record's bytes and a copy of its comment beside it.
func (c charges) record(name, extra, comment int) error {
	return c.add(int64(2*name+extra+2*comment), int64(name))
}

// spellings charges the forms of an entry's name that are kept beside raw, each where it is a string of its own: the key always is.
func (c charges) spellings(raw, name, path, key string) error {
	n := len(key)
	if name != raw {
		n += len(name)
	}
	if path != name {
		n += len(path)
	}
	return c.kept.Add(int64(n))
}

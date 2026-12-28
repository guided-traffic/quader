package repodata

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MergeWithin is [Merge] within lowered bounds of names and records.
func MergeWithin(ctx context.Context, w *Writer, members []Member, names, records int) ([]MergeStats, error) {
	m := &merge{
		w: w, members: members, first: map[string]int{}, written: map[[16]byte]bool{}, l: untrusted.DefaultLimits(),
		stats:    make([]MergeStats, len(members)),
		maxNames: names, maxRecords: records,
	}
	return m.run(ctx)
}

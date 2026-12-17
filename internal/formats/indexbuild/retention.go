package indexbuild

import (
	"slices"
	"time"
)

// KeptSuperseded is the number of superseded generations that stay whatever their age, besides the current one (R-REPO-081,
// Q-DEB-51): a client that read an index just before a build still finds the files it names.
const KeptSuperseded = 3

// Generation is a published generation of an index unit (a Debian suite, an RPM root) as the retention rule sees it.
type Generation struct {
	Number int64
	// Files maps the path of each index file, relative to the unit, to its SHA-256 (hex): what the format serves of the generation.
	Files map[string]string
	// SupersededAt is nil for the current generation.
	SupersededAt *time.Time
}

// Retain splits the generations of a unit into those whose files stay and those whose files are given up: the current one, the
// superseded ones for keep after they were superseded, and the newest KeptSuperseded of the rest whatever their age (R-REPO-081). The
// generations are in any order; the result is in generation order. The format decides which paths a dropped generation gives up,
// since a path a kept generation names too stays.
func Retain(gens []Generation, now time.Time, keep time.Duration) (kept, dropped []Generation) {
	sorted := slices.Clone(gens)
	slices.SortFunc(sorted, func(a, b Generation) int { return int(a.Number - b.Number) })
	superseded := 0
	for i := len(sorted) - 1; i >= 0; i-- {
		g := sorted[i]
		switch {
		case g.SupersededAt == nil:
			kept = append(kept, g)
		case superseded < KeptSuperseded || now.Sub(*g.SupersededAt) < keep:
			superseded++
			kept = append(kept, g)
		default:
			dropped = append(dropped, g)
		}
	}
	slices.Reverse(kept)
	slices.Reverse(dropped)
	return kept, dropped
}

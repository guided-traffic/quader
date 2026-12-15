package replay

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/journal"
)

// An act whose entry would pass the audit writer's bound is cut into several entries, each naming its place in the group
// (journal.Part, backup-and-restore.md Q-BAK-138). The replayer holds a group's parts until it holds every place and then applies the
// group once, in one transaction, so that the handler withholds or skips the act whole: a part replayed alone would hand a format's
// storage hook part of a version, which a hook that takes a version's files together refuses. The parts of one act are written in one
// transaction, so the entries between them are of that transaction; a group the journal does not hold whole is reported skipped,
// each part on its line, and changes nothing.

// groups holds the parts of the groups not yet whole, by key; seq counts the groups begun.
type groups struct {
	by  map[string]*group
	seq int
}

// group is the parts of one act the replayer holds.
type group struct {
	n     int
	parts []journal.Object
	have  map[int]bool
	first int // the order of the group's first part, which orders the report of an incomplete group
}

// add takes an entry: an entry that stands alone is ready as it is; a part is held, and the part that completes its group is ready as
// the group's first place with the group's objects in Parts.
func (g *groups) add(o journal.Object) (journal.Object, bool) {
	h, ok := journal.HandlerFor(o.Event)
	if !ok || h.PartOf == nil {
		return o, true
	}
	p, ok := h.PartOf(o)
	if !ok || !p.Valid() {
		return o, true
	}
	key := fmt.Sprintf("%s/%d", p.Of, p.N)
	if g.by == nil {
		g.by = map[string]*group{}
	}
	grp := g.by[key]
	if grp == nil {
		grp = &group{n: p.N, have: map[int]bool{}, first: g.seq}
		g.seq++
		g.by[key] = grp
	}
	grp.parts = append(grp.parts, o)
	grp.have[p.I] = true
	if len(grp.have) < grp.n {
		return journal.Object{}, false
	}
	delete(g.by, key)
	lead := grp.parts[0]
	for _, q := range grp.parts {
		if qp, _ := h.PartOf(q); qp.I == 1 {
			lead = q // the first place leads, whichever part completed the group: a resumed replay applies the same object
			break
		}
	}
	lead.Parts = grp.parts
	return lead, true
}

// incomplete reports every part of the groups the journal does not hold whole as skipped, the groups in the order their first parts
// came.
func (g *groups) incomplete() []journal.Result {
	left := make([]*group, 0, len(g.by))
	for _, grp := range g.by {
		left = append(left, grp)
	}
	slices.SortFunc(left, func(a, b *group) int { return a.first - b.first })
	var out []journal.Result
	for _, grp := range left {
		for _, o := range grp.parts {
			res := o.Result(journal.Skipped, "")
			res.Detail, _ = json.Marshal(map[string]any{ //nolint:errcheck // a map of strings and ints marshals
				"reason": "the journal holds not every part of the entry", "parts": grp.n, "held": len(grp.have),
			})
			out = append(out, res)
		}
	}
	return out
}

// withParts gives each part of a group the handler applied, beyond the one it was handed, a line of its own with the group's outcome:
// the handler answers for the group; a part it reported itself keeps its line.
func withParts(o journal.Object, res journal.Result) journal.Result {
	if len(o.Parts) == 0 {
		return res
	}
	seen := map[string]bool{}
	for _, r := range res.Flat() {
		seen[r.ID] = true
	}
	for _, p := range o.Parts {
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		part := p.Result(res.Outcome, res.Subject)
		part.Detail, _ = json.Marshal(map[string]string{"partOf": o.ID}) //nolint:errcheck // a map of strings marshals
		res.Also = append(res.Also, part)
	}
	return res
}

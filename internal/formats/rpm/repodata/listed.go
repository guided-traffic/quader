package repodata

import (
	"cmp"
	"slices"
	"strings"
)

// The bounds of a list of requirements or provides on a version's page (Q-RPM-60600): one of more than listShown entries is cut to so many,
// of each kind the first listPerKind. At most kindsCounted kinds with names of at most kindNameBytes are counted by their name, every other
// one with the rest, so that a list of any length is described in bounded memory.
const (
	listShown     = 200
	listPerKind   = 10
	kindsCounted  = 256
	kindNameBytes = 128
)

// Listed is a list of requirements or provides as the version's page shows it: whole up to listShown entries. Of a longer one Shown are the
// entries that name the package itself, then the others in the entry's order, and Kinds the kinds it holds more of than listPerKind.
type Listed struct {
	Shown []Dependency
	// Total is the number of entries of the whole list.
	Total int
	Kinds []Kinds
}

// Kinds are the entries of one kind: those named "<Name>(…)", such as kernel(…) for the symbols a kernel provides; Name is "" for the
// kinds counted together.
type Kinds struct {
	Name string
	// Count is how many the whole list has, Shown how many of them are shown.
	Count, Shown int
}

// listing collects a list while its entries are read.
type listing struct {
	name  string // the package's
	total int
	// whole are the first entries, for a list that turns out to be short; own those that name the package and rest the others, each within
	// its kind's share.
	whole, own, rest []Dependency
	kinds            []Kinds
	at               map[string]int // the place in kinds
}

// kindOf is the text before the first parenthesis of a name; ok is false for a name without one and for a rich dependency, "(a or b)".
func kindOf(name string) (kind string, ok bool) {
	kind, _, ok = strings.Cut(name, "(")
	return kind, ok && kind != ""
}

// kind is the counter of a name's kind, nil for a name without one.
func (l *listing) kind(name string) *Kinds {
	kind, ok := kindOf(name)
	if !ok {
		return nil
	}
	i, known := l.at[kind]
	if !known {
		if len(kind) > kindNameBytes || len(l.at) >= kindsCounted {
			kind = ""
		}
		if i, known = l.at[kind]; !known {
			if l.at == nil {
				l.at = map[string]int{}
			}
			i = len(l.kinds)
			l.at[strings.Clone(kind)] = i
			l.kinds = append(l.kinds, Kinds{Name: strings.Clone(kind)})
		}
	}
	return &l.kinds[i]
}

func (l *listing) add(d Dependency) {
	l.total++
	if l.total <= listShown {
		l.whole = append(l.whole, d)
	} else {
		l.whole = nil
	}
	if k := l.kind(d.Name); k != nil {
		if k.Count++; k.Count > listPerKind {
			return
		}
	}
	to := &l.rest
	if after, ok := strings.CutPrefix(d.Name, l.name); ok && l.name != "" && (after == "" || after[0] == '(') {
		to = &l.own
	}
	if len(*to) < listShown {
		*to = append(*to, d)
	}
}

func (l *listing) listed() Listed {
	if l.total <= listShown {
		return Listed{Shown: l.whole, Total: l.total}
	}
	shown := append(l.own, l.rest...)
	out := Listed{Shown: shown[:min(len(shown), listShown)], Total: l.total}
	for _, d := range out.Shown {
		if k := l.kind(d.Name); k != nil {
			k.Shown++
		}
	}
	for _, k := range l.kinds {
		if k.Count > listPerKind {
			out.Kinds = append(out.Kinds, k)
		}
	}
	slices.SortStableFunc(out.Kinds, func(a, b Kinds) int { return cmp.Compare(b.Count, a.Count) })
	return out
}

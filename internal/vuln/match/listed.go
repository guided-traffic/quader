package match

import (
	"slices"
	"sync"
	"sync/atomic"
)

// listed answers whether a list of versions holds one equal to a stored version in the format's order (R-VULN-009, Q-VULN-2530), for
// the lists of the entries prepared together. A place is a version of the order: two spellings the order finds equal have one place.
//
// The places are found at the first version that an entry with a list holds neither by its text nor in a range.
type listed struct {
	a     Adapter
	lists [][]string

	once    sync.Once
	ordered []string       // one spelling of each place, in the format's order
	place   map[string]int // the place of each listed version the order reads
	places  [][]int        // of each list, sorted
	last    atomic.Pointer[lookup]
}

// lookup is the last version looked up: the entries of a name are asked for one version after the other.
type lookup struct {
	version string
	place   int
	found   bool
}

// holds reports whether list i holds a version equal in the format's order to version, which parses. A listed version the order does
// not read equals none.
func (l *listed) holds(i int, version string) bool {
	l.once.Do(l.sort)
	at := l.last.Load()
	if at == nil || at.version != version {
		at = &lookup{version: version}
		if at.place, at.found = l.place[version]; !at.found {
			at.place, at.found = slices.BinarySearchFunc(l.ordered, version, l.compare)
		}
		l.last.Store(at)
	}
	if !at.found {
		return false
	}
	_, ok := slices.BinarySearch(l.places[i], at.place)
	return ok
}

// sort puts the versions of every list in the format's order and notes the places of each list.
func (l *listed) sort() {
	l.place = map[string]int{}
	var read []string
	for _, list := range l.lists {
		for _, v := range list {
			if _, seen := l.place[v]; seen {
				continue
			}
			if _, err := l.a.CompareVersions(v, v); err != nil {
				continue
			}
			l.place[v] = 0
			read = append(read, v)
		}
	}
	slices.SortFunc(read, l.compare)
	for _, v := range read {
		if n := len(l.ordered); n == 0 || l.compare(l.ordered[n-1], v) != 0 {
			l.ordered = append(l.ordered, v)
		}
		l.place[v] = len(l.ordered) - 1
	}
	l.places = make([][]int, len(l.lists))
	for i, list := range l.lists {
		for _, v := range list {
			if at, ok := l.place[v]; ok {
				l.places[i] = append(l.places[i], at)
			}
		}
		slices.Sort(l.places[i])
	}
}

// compare orders two versions that parse.
func (l *listed) compare(x, y string) int {
	c, _ := l.a.CompareVersions(x, y)
	return c
}

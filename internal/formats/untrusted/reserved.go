package untrusted

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Reserved are the names of the members a format finds by name and takes facts from. Each has one spelling in an archive (R-ARCH-028,
// Q-ARCH-1586): an entry a client could write to the same place under another spelling would replace, on the client's disk, the member
// Quader read. The other names of an archive may differ in letter case alone: real packages hold Makefile beside makefile.
type Reserved struct{ patterns [][]reservedSegment }

// reservedSegment is one segment of a reserved name, as written and folded: a pattern, or with literal the segment itself.
type reservedSegment struct {
	exact, folded string
	literal       bool
}

// Reserve builds the guard of the names given, each a whole name in which * stands for any part of one segment, as path.Match reads
// it: extension/package.json, */PKG-INFO. A pattern path.Match cannot read is a mistake of the program and panics.
//
// A folder above a reserved name has one spelling only where the name spells it out. A * takes every folder as it is written, so of two
// folders that differ only in letter case the guard refuses the second PKG-INFO alone: a format that reserves a name so refuses a second
// folder by a rule of its own.
func Reserve(names ...string) Reserved {
	var r Reserved
	for _, name := range names {
		if _, err := path.Match(name, ""); err != nil {
			panic(fmt.Sprintf("untrusted: the reserved name %q: %v", name, err))
		}
		r.patterns = append(r.patterns, segmentsOf(name, false))
	}
	return r
}

// ReserveName builds the guard of names that are no patterns: those an archive or a request spells, whose folder may be named a[b].
func ReserveName(names ...string) Reserved {
	var r Reserved
	for _, name := range names {
		r.patterns = append(r.patterns, segmentsOf(name, true))
	}
	return r
}

func segmentsOf(name string, literal bool) []reservedSegment {
	var p []reservedSegment
	for _, s := range strings.Split(name, "/") {
		p = append(p, reservedSegment{exact: s, folded: foldSegment(s), literal: literal})
	}
	return p
}

// is reports whether a segment is the reserved one as written, takes whether it is after folding.
func (r reservedSegment) is(segment string) bool { return r.match(r.exact, segment) }

func (r reservedSegment) takes(segment string) bool { return r.match(r.folded, foldSegment(segment)) }

func (r reservedSegment) match(want, segment string) bool {
	if r.literal {
		return want == segment
	}
	ok, _ := path.Match(want, segment) // Reserve has read the pattern
	return ok
}

// reservedSeen is the guard over one archive: the reserved names it has met, each by its folded form.
type reservedSeen struct {
	Reserved
	spelled map[string]string
}

func (r Reserved) seen() *reservedSeen {
	return &reservedSeen{Reserved: r, spelled: map[string]string{}}
}

// check is shown an entry: the name Quader finds it by, cleaned (path.Clean), and those a client may take for it. It refuses an entry
// one of whose names is a reserved name, or stands in or below a folder of one, only after folding; one that is a reserved name under
// some of its names alone; and the second spelling of a name a pattern reserves.
func (s *reservedSeen) check(own string, others ...string) error {
	for _, name := range append([]string{own}, others...) {
		segments := strings.Split(strings.TrimLeft(name, "/"), "/")
		for _, p := range s.patterns {
			hit, other := match(p, segments)
			if other || hit && !same(own, others) {
				return Refused(fmt.Sprintf("entry %q is another spelling of %s", shorten(own), spell(p)))
			}
			if !hit {
				continue
			}
			key := foldName(segments)
			first, ok := s.spelled[key]
			if ok && first != name {
				return Refused(fmt.Sprintf("entry %q is another spelling of %q", shorten(name), shorten(first)))
			}
			if !ok {
				s.spelled[key] = name // own, the cleaned name its reader keeps: the others are equal to it
			}
		}
	}
	return nil
}

// has is whether a cleaned name is a reserved one as written.
func (s *reservedSeen) has(name string) bool {
	segments := strings.Split(name, "/")
	return slices.ContainsFunc(s.patterns, func(p []reservedSegment) bool {
		hit, other := match(p, segments)
		return hit && !other
	})
}

// match compares a name with a reserved one segment by segment: hit for the reserved name itself, other for a name whose segments are
// the reserved ones, or those of a folder above it, only after folding.
func match(p []reservedSegment, segments []string) (hit, other bool) {
	for i, want := range p {
		if i == len(segments) {
			return false, other
		}
		if want.is(segments[i]) {
			continue
		}
		if !want.takes(segments[i]) {
			return false, other
		}
		other = true
	}
	return len(segments) == len(p), other
}

// same reports whether an entry has one name, without a slash in front.
func same(own string, others []string) bool {
	return !strings.HasPrefix(own, "/") && !slices.ContainsFunc(others, func(n string) bool { return n != own })
}

// spell is a reserved name as the format wrote it.
func spell(p []reservedSegment) string {
	parts := make([]string, len(p))
	for i, s := range p {
		parts[i] = s.exact
	}
	return strings.Join(parts, "/")
}

func foldName(segments []string) string {
	folded := make([]string, len(segments))
	for i, s := range segments {
		folded[i] = foldSegment(s)
	}
	return strings.Join(folded, "/")
}

// SameFile reports whether two segments of a name are one file on some disk a client unpacks to.
func SameFile(a, b string) bool { return foldSegment(a) == foldSegment(b) }

// foldSegment is what names one file system takes for the same have in common. A Mac's compares by the composed form and by full case
// folding, so package.jſon (a long s) is package.json there; others compare upper case. Windows drops the dots and spaces a name ends
// in, and reads what follows a colon as a stream of the file.
func foldSegment(s string) string {
	s, _, _ = strings.Cut(s, ":")
	s = strings.TrimRight(s, ". ")
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return norm.NFC.String(cases.Fold().String(strings.ToUpper(norm.NFC.String(s))))
		}
	}
	return strings.ToLower(s)
}

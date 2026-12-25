package repodata

import (
	"iter"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

// dep is one rpm:entry of a dependency list.
type dep struct {
	name, flags, epoch, ver, rel string
	pre                          bool
}

// depList is one dependency element of primary with its entries, made one at a time from the header's as they are ranged over.
type depList struct {
	element  string
	requires bool
	entries  iter.Seq[dep]
}

// dependencies applies createrepo_c's rules to p's dependency lists and returns them in primary's order.
func dependencies(p *rpmfile.Package) []depList {
	return []depList{
		{element: "rpm:provides", entries: convert(p.Provides)},
		{element: "rpm:requires", requires: true, entries: requires(p)},
		{element: "rpm:conflicts", entries: convert(p.Conflicts)},
		{element: "rpm:obsoletes", entries: convert(p.Obsoletes)},
		{element: "rpm:suggests", entries: convert(p.Suggests)},
		{element: "rpm:enhances", entries: convert(p.Enhances)},
		{element: "rpm:recommends", entries: convert(p.Recommends)},
		{element: "rpm:supplements", entries: convert(p.Supplements)},
	}
}

// convert turns header entries into rpm:entry values, leaving out an entry whose epoch is no number as createrepo_c does.
func convert(ds []rpmfile.Dependency) iter.Seq[dep] {
	return func(yield func(dep) bool) {
		for _, d := range ds {
			if e, ok := entryOf(d); ok && !yield(e) {
				return
			}
		}
	}
}

// requires applies the rules of requirements: no rpmlib(), no file the package holds in primary, nothing the package provides with
// the same flags and version, no repetition of the requirement before it with the same flags, version and pre bit, and of libc.so.6
// only the highest, last.
func requires(p *rpmfile.Package) iter.Seq[dep] {
	type seenReq struct {
		flags, version string
		pre            bool
	}
	files, provided := map[string]bool{}, map[string]bool{}
	if len(p.Requires) > 0 {
		for _, f := range p.Files {
			if primaryFile(f.Path) {
				files[f.Path] = true
			}
		}
		for _, d := range p.Provides {
			if _, ok := entryOf(d); ok {
				provided[d.Name+flagString(d.Flags)+d.Version] = true
			}
		}
	}
	return func(yield func(dep) bool) {
		seen := map[string]seenReq{}
		var libc *dep
		for _, d := range p.Requires {
			flags := flagString(d.Flags)
			if strings.HasPrefix(d.Name, "rpmlib(") || strings.HasPrefix(d.Name, "/") && files[d.Name] || provided[d.Name+flags+d.Version] {
				continue
			}
			pre := d.Flags&(rpmfile.SensePreReq|rpmfile.SenseScriptPre|rpmfile.SensePostTrans|rpmfile.SensePreTrans|rpmfile.SenseScriptPost) != 0
			if s, ok := seen[d.Name]; ok && s.flags == flags && s.version == d.Version && s.pre == pre {
				continue
			}
			e, ok := entryOf(d)
			if !ok {
				continue
			}
			e.pre = pre
			if strings.HasPrefix(e.name, "libc.so.6") {
				if libc == nil || compareLibc(libc.name, e.name) == 2 {
					libc = &e
				}
				continue
			}
			if !yield(e) {
				return
			}
			seen[d.Name] = seenReq{flags: flags, version: d.Version, pre: pre}
		}
		if libc != nil {
			yield(*libc)
		}
	}
}

// entryOf splits a dependency's version as createrepo_c's cr_str_to_evr: the epoch before the first colon when strtol reads all of
// it, else 0; the version up to the first hyphen after it; the release after that hyphen. An epoch strtol does not read fully leaves
// the entry out.
func entryOf(d rpmfile.Dependency) (dep, bool) {
	e := dep{name: d.Name, flags: flagString(d.Flags)}
	s := d.Version
	if s == "" {
		return e, true
	}
	rest := s
	e.epoch = "0"
	if i := strings.IndexByte(s, ':'); i >= 0 {
		if strtolEnd(s) != i {
			return dep{}, false
		}
		if i > 0 {
			e.epoch = s[:i]
		}
		rest = s[i+1:]
	}
	if j := strings.IndexByte(rest, '-'); j >= 0 {
		e.ver, e.rel = rest[:j], rest[j+1:]
	} else {
		e.ver = rest
	}
	return e, true
}

// strtolEnd is where C's strtol(s, &end, 10) stops: after leading white space, a sign and digits, or 0 when it reads no digits.
func strtolEnd(s string) int {
	i := 0
	for i < len(s) && strings.IndexByte(" \t\n\v\f\r", s[i]) >= 0 {
		i++
	}
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return 0
	}
	return i
}

// flagString is createrepo_c's name of a comparison: the low four bits, LT, GT, EQ, LE or GE, and none for anything else.
func flagString(flags uint32) string {
	switch flags & 0xf {
	case rpmfile.SenseLess:
		return "LT"
	case rpmfile.SenseGreater:
		return "GT"
	case rpmfile.SenseEqual:
		return "EQ"
	case rpmfile.SenseLess | rpmfile.SenseEqual:
		return "LE"
	case rpmfile.SenseGreater | rpmfile.SenseEqual:
		return "GE"
	}
	return ""
}

// compareLibc is createrepo_c's comparison of two libc.so.6 requirements by the version in their first parentheses: 0 equal, 1 the
// first higher, 2 the second higher.
func compareLibc(a, b string) int {
	va, okA := libcVersion(a)
	vb, okB := libcVersion(b)
	switch {
	case !okA.paren && !okB.paren:
		return 0
	case !okA.paren:
		return 2
	case !okB.paren:
		return 1
	case !okA.closed && !okB.closed:
		return -1
	case !okA.closed:
		return 2
	case !okB.closed:
		return 1
	case !okA.content && !okB.content:
		return 0
	case !okA.content:
		return 2
	case !okB.content:
		return 1
	case !okA.number && !okB.number:
		return 0
	case !okA.number:
		return 2
	case !okB.number:
		return 1
	}
	if c := rpmver.Compare(va, vb); c < 0 {
		return 2
	} else if c > 0 {
		return 1
	}
	return 0
}

type libcShape struct{ paren, closed, content, number bool }

// libcVersion finds the version of "libc.so.6(GLIBC_2.34)(64bit)": the text of the first parentheses from its first digit.
func libcVersion(s string) (string, libcShape) {
	var sh libcShape
	open := strings.IndexByte(s, '(')
	if open < 0 {
		return "", sh
	}
	sh.paren = true
	closeAt := strings.IndexByte(s[open:], ')')
	if closeAt < 0 {
		return "", sh
	}
	sh.closed = true
	inner := s[open+1 : open+closeAt]
	if inner == "" {
		return "", sh
	}
	sh.content = true
	i := strings.IndexAny(inner, "0123456789")
	if i < 0 {
		return "", sh
	}
	sh.number = true
	return inner[i:], sh
}

// writeDeps writes a dependency element: none for a list without entries, an empty one when no entry has a name.
func writeDeps(w *xmlw, list depList) {
	some, opened := false, false
	for e := range list.entries {
		some = true
		if e.name == "" {
			continue
		}
		if !opened {
			w.line(2, "<"+list.element+">")
			opened = true
		}
		w.indent(3)
		w.raw("<rpm:entry")
		w.attr("name", e.name)
		if e.flags != "" {
			w.attr("flags", e.flags)
			for _, kv := range [...][2]string{{"epoch", e.epoch}, {"ver", e.ver}, {"rel", e.rel}} {
				if kv[1] != "" {
					w.attr(kv[0], kv[1])
				}
			}
		}
		if list.requires && e.pre {
			w.attr("pre", "1")
		}
		w.raw("/>\n")
	}
	switch {
	case opened:
		w.line(2, "</"+list.element+">")
	case some:
		w.line(2, "<"+list.element+"/>")
	}
}

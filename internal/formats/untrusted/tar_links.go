package untrusted

import (
	"fmt"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

const (
	// linkStepBytes is what a step on the way to a link or to its target counts against the bound of the names beyond its own name: its
	// place in the maps of archiveLinks. A link counts as much beside its target, and a step of the way of links as much of their work.
	linkStepBytes = 64
	// linkTargetStepBytes is what a step of a link's target counts beside its bytes, linkPassedBytes what a link costs at a place its way
	// passes.
	linkTargetStepBytes = 16
	linkPassedBytes     = 8

	// maxLinkWork bounds the steps taken to follow the links of one archive, each linkStepBytes and its name: four million short steps, a
	// few tenths of a second. No package of the census of Q-ARCH-56650 takes a thousandth of it.
	maxLinkWork = 256 << 20
)

// archiveLinks are the links a walk has met, in a tree of the folded segments (foldSegment) of their names and of the names their targets
// lead through. It answers whether a client would write an entry through one of them (R-ARCH-028, Q-ARCH-1597) in one pass over the
// entry's name, however deep the name is, and whether the way of a link leads out of the archive (Q-ARCH-56650).
type archiveLinks struct {
	steps map[linkStep]int32 // a segment below a folder, the place it leads to; the archive's root is 0
	above []int32            // the folder of a place, by the place; the root's is itself
	names map[int32]string   // the place of a link, the name of the first link there
	at    []int32            // walk's own: the folders above the place it has reached

	links  map[int32][]*archiveLink // the links at a place: more than one where their names differ in spelling, or a backslash has two readings
	passed map[int32][]*archiveLink // a place, the links whose way passes it: they are judged again when a link is made there
	work   int64                    // what is left of maxLinkWork
	round  int                      // counts the links admitted
	now    string                   // the name of the one admitted now, as the archive spells it
	kept   int64                    // the bytes kept of the links so far
	room   int64                    // kept may grow to it: beyond, the names are too large and nothing is followed any further

	charge  func(int64) error // charges what is kept to the reader's work memory
	charged int64             // of kept, so far
}

type linkStep struct {
	folder  int32
	segment string
}

// archiveLink is a link in one reading of its name and its target.
type archiveLink struct {
	name, target string   // as the archive spells them
	folder       int32    // the place of the folder it lies in
	steps        []string // of the target, folded; ".." is a step up
	round        int      // the round it was judged in last
}

// offTree is a place no link lies at or below.
const offTree = -1

// admit is shown an entry in the order of the archive: name as the archive spells it, key as cleaned, target the target of a symbolic
// link as spelled and "" for any other entry. It refuses an entry that lies below an earlier link, and a file or a folder at the place of
// one. A second link there is admitted: it replaces the first and writes through nothing. It refuses a link with which a link of the
// archive, itself or an earlier one, leads out of it. It returns the bytes it keeps of a link; past room it may stop before it has judged
// every link, and the caller refuses the archive for its names.
func (a *archiveLinks) admit(name, key, target string, room int64) (kept int64, err error) {
	link := target != ""
	if !link && len(a.names) == 0 {
		return 0, nil
	}
	for _, n := range readings(name) {
		first, below := a.walk(n)
		switch {
		case below:
			return 0, throughLink(fmt.Sprintf("entry %q lies below the link %q", shorten(name), shorten(first)))
		case first != "" && !link:
			return 0, throughLink(fmt.Sprintf("entry %q is another spelling of the link %q", shorten(name), shorten(first)))
		}
	}
	if !link {
		return 0, nil
	}
	before := a.kept
	a.room = before + room
	judge, ok := a.record(name, key, target)
	if !ok {
		return 0, throughLink(fmt.Sprintf("entry %q is a link in the place of the archive's root", shorten(name)))
	}
	if err := a.charge(tarLinkedBytes); err != nil {
		return 0, err
	}
	a.round, a.now = a.round+1, name
	for _, l := range judge {
		if l.round == a.round {
			continue
		}
		l.round = a.round
		if err := a.follow(l, wayPlace{at: l.folder, steps: l.steps}); err != nil {
			return 0, err
		}
	}
	return a.kept - before, a.pay()
}

// pay charges what was kept since the last call. It is asked at each step of a way, so what is kept before it is charged is a step of a
// name, or one link with its target.
func (a *archiveLinks) pay() error {
	n := a.kept - a.charged
	a.charged = a.kept
	return a.charge(n)
}

func throughLink(detail string) error { return Refused(detail, errs.WithCause(ErrThroughLink)) }

// readings are the paths clients take a name for: as written, and with a backslash as a slash.
func readings(name string) []string {
	if !strings.Contains(name, `\`) {
		return []string{name}
	}
	return []string{name, strings.ReplaceAll(name, `\`, "/")}
}

// walk follows a name through the tree step by step, as a file system opens it: a step from the place of a link leads through the link,
// ".." too. It answers the link it leads through (below), or the one whose place it ends at; "" for neither. ".." at the root stays there.
func (a *archiveLinks) walk(name string) (link string, below bool) {
	at := int32(0)
	a.at = a.at[:0]
	for segment := range strings.SplitSeq(name, "/") {
		if segment == "" || segment == "." {
			continue
		}
		if link, ok := a.names[at]; ok {
			return link, true
		}
		if segment == ".." {
			if n := len(a.at); n > 0 {
				at, a.at = a.at[n-1], a.at[:n-1]
			}
			continue
		}
		a.at = append(a.at, at)
		if at == offTree {
			continue
		}
		next, ok := a.steps[linkStep{at, foldSegment(segment)}]
		if !ok {
			next = offTree
		}
		at = next
	}
	return a.names[at], false
}

// record makes a link in every reading of its cleaned name and its target, and returns the links to judge: those, and every earlier one
// whose way passes a place where the archive now has a link. ok is false for a name that is the root itself.
func (a *archiveLinks) record(name, key, target string) (judge []*archiveLink, ok bool) {
	if a.names == nil {
		a.steps, a.above, a.names = map[linkStep]int32{}, []int32{0}, map[int32]string{}
		a.links, a.passed = map[int32][]*archiveLink{}, map[int32][]*archiveLink{}
	}
	if name != key {
		a.kept += int64(len(name)) // each link holds the name beside the cleaned one
	}
	for _, n := range readings(key) {
		at := a.add(n, key)
		if at == 0 {
			return nil, false
		}
		for _, to := range readings(target) {
			l := &archiveLink{name: name, target: target, folder: a.above[at], steps: targetSteps(to)}
			a.links[at] = append(a.links[at], l)
			a.kept += linkStepBytes + 2*int64(len(target)) + linkTargetStepBytes*int64(len(l.steps))
			judge = append(judge, l)
		}
		judge = append(judge, a.passed[at]...)
		delete(a.passed, at) // each is judged below and says anew what it passes
	}
	return judge, true
}

// add makes the steps to a cleaned name in the tree and returns its place, 0 for a name that is the root itself.
func (a *archiveLinks) add(name, spelled string) int32 {
	at := int32(0)
	for segment := range strings.SplitSeq(path.Clean(name), "/") {
		if segment == "" || segment == "." || segment == ".." { // a cleaned name holds ".." in front alone, where walk stays at the root
			continue
		}
		at = a.place(at, foldSegment(segment))
	}
	if _, known := a.names[at]; !known && at != 0 {
		a.names[at] = spelled
	}
	return at
}

// place is the place of a folded segment below a folder, made when the tree does not have it.
func (a *archiveLinks) place(folder int32, segment string) int32 {
	step := linkStep{folder, segment}
	at, known := a.steps[step]
	if !known {
		step.segment = strings.Clone(segment)
		at = int32(len(a.above)) //nolint:gosec // the bound of the names ends the tree at some hundred thousand steps
		a.steps[step], a.above = at, append(a.above, folder)
		a.kept += int64(len(segment)) + linkStepBytes
	}
	return at
}

func targetSteps(target string) []string {
	var steps []string
	for segment := range strings.SplitSeq(target, "/") {
		switch segment {
		case "", ".":
		case "..":
			steps = append(steps, segment)
		default:
			steps = append(steps, foldSegment(segment)) // never "..": a name loses the dots it ends in
		}
	}
	return steps
}

// wayPlace is how far the way of a link has come: the place reached and the steps still to take.
type wayPlace struct {
	at      int32
	steps   []string
	then    *wayPlace    // the steps after these, where they are those of a link on the way; its at has no meaning
	through int          // the links the way has led through
	first   *archiveLink // the first of them
}

// follow takes the way of l step by step, as a file system does, and refuses l when the way leaves the archive or cannot be followed. Its
// own last step is not followed: the link that step may name is judged as every link is. A step at the place of a link, before that,
// leads through the link, whose every step counts. It is also taken as a folder, which a file system may have there: one that tells the
// spellings of a name apart, or one where the archive held the folder before the link.
func (a *archiveLinks) follow(l *archiveLink, w wayPlace) error {
	for {
		for len(w.steps) == 0 {
			if w.then == nil {
				return nil
			}
			w.steps, w.then = w.then.steps, w.then.then
		}
		step := w.steps[0]
		w.steps = w.steps[1:]
		if a.work -= int64(len(step)) + linkStepBytes; a.work < 0 {
			return linksCrossed(maxLinkWork - a.work)
		}
		if a.kept > a.room {
			return nil
		}
		if err := a.pay(); err != nil {
			return err
		}
		if step == ".." {
			if w.at == 0 {
				return a.refused(l, w.first, "leaves the archive", " through")
			}
			w.at = a.above[w.at]
			continue
		}
		if len(w.steps) == 0 && w.then == nil {
			return nil
		}
		w.at = a.place(w.at, step)
		a.pass(l, w.at)
		if err := a.through(l, w); err != nil {
			return err
		}
	}
}

// through follows the way of l through each link at the place it has reached.
func (a *archiveLinks) through(l *archiveLink, w wayPlace) error {
	for _, k := range a.links[w.at] {
		if w.through == maxLinkHops {
			return a.refused(l, w.first, fmt.Sprintf("leads through more than %d links of the archive", maxLinkHops), ", first through")
		}
		next := wayPlace{at: k.folder, steps: k.steps, then: w.then, through: w.through + 1, first: w.first}
		if len(w.steps) > 0 {
			next.then = &wayPlace{steps: w.steps, then: w.then}
		}
		if next.first == nil {
			next.first = k
		}
		if err := a.follow(l, next); err != nil {
			return err
		}
	}
	return nil
}

// pass notes that the way of l passes a place, once for the ways it takes there in a row.
func (a *archiveLinks) pass(l *archiveLink, at int32) {
	if p := a.passed[at]; len(p) == 0 || p[len(p)-1] != l {
		a.passed[at] = append(p, l)
		a.kept += linkPassedBytes
	}
}

// refused is the refusal of the link l for what its way does. The sentence begins with the entry admitted now, as every refusal of an
// entry does: l itself, which names the first link on its way after through, or the link that made the way of the earlier l so.
func (a *archiveLinks) refused(l, first *archiveLink, does, through string) error {
	name, target := shorten(l.name), shorten(l.target)
	switch {
	case l.name != a.now:
		return Refused(fmt.Sprintf("entry %q is a link through which the link %q to %q %s", shorten(a.now), name, target, does))
	case first != nil:
		does += fmt.Sprintf("%s the link %q", through, shorten(first.name))
	}
	return Refused(fmt.Sprintf("entry %q is a link to %q, which %s", name, target, does))
}

package untrusted

import (
	"fmt"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// linkStepBytes is what a step on the way to a link counts against the bound of the names beyond its own name: its place in the maps of
// archiveLinks.
const linkStepBytes = 64

// archiveLinks are the links a walk has met, as a tree of the folded segments (foldSegment) of their names. It answers whether a client
// would write an entry through one of them (R-ARCH-028, Q-ARCH-1597) in one pass over the entry's name, however deep the name is.
type archiveLinks struct {
	steps map[linkStep]int32 // a segment below a folder, the place it leads to; the archive's root is 0
	names map[int32]string   // the place of a link, the name of the first link there
	at    []int32            // walk's own: the folders above the place it has reached
}

type linkStep struct {
	folder  int32
	segment string
}

// offTree is a place no link lies at or below.
const offTree = -1

// admit is shown an entry in the order of the archive: name as the archive spells it, key as cleaned. It refuses an entry that lies below
// an earlier link, and a file or a folder at the place of one. A second link there is admitted: it replaces the first and writes through
// nothing. It returns the bytes it keeps of a link's name.
func (a *archiveLinks) admit(name, key string, link bool) (kept int64, err error) {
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
	for _, n := range readings(key) {
		more, ok := a.add(n, key)
		if !ok {
			return 0, throughLink(fmt.Sprintf("entry %q is a link in the place of the archive's root", shorten(name)))
		}
		kept += more
	}
	return kept, nil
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

// add records a link by its cleaned name: the steps it adds to the tree, of which it returns the bytes kept; ok is false for a name that
// is the root itself.
func (a *archiveLinks) add(name, spelled string) (kept int64, ok bool) {
	if a.names == nil {
		a.steps, a.names = map[linkStep]int32{}, map[int32]string{}
	}
	at := int32(0)
	for segment := range strings.SplitSeq(path.Clean(name), "/") {
		if segment == "" || segment == "." || segment == ".." { // a cleaned name holds ".." in front alone, where walk stays at the root
			continue
		}
		step := linkStep{at, foldSegment(segment)}
		next, known := a.steps[step]
		if !known {
			next = int32(len(a.steps) + 1) //nolint:gosec // the bound of the names ends the tree at some hundred thousand steps
			a.steps[step] = next
			kept += int64(len(step.segment)) + linkStepBytes
		}
		at = next
	}
	if at == 0 {
		return 0, false
	}
	if _, known := a.names[at]; !known {
		a.names[at] = spelled
	}
	return kept, true
}

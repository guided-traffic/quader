package rows

import (
	"slices"
	"strings"
)

// FileScope is what the path of a binary package file of a remote says about the indexes that list it (formats/debian.md R-DEB-022,
// Q-DEB-160): a pool path names the component, the file name the architecture, and no path names a suite, so every release directory of
// the remote is asked.
type FileScope struct {
	RepoID int64
	// Component is the component of a file below pool/ ("main"; "main/debian-installer" for a .udeb), "" for a file of a flat
	// repository, which the indexes at the top of its release directory list.
	Component string
	// AnyComponent says that the path names no component: the indexes of every component and of a flat repository are asked, and Component
	// is "" (a file whose name does not say its package, Q-DEB-17210).
	AnyComponent bool
	// Architecture is the architecture of the file's name: "amd64", or "all" for an architecture-independent package. "" is a name that says
	// none: the indexes of every architecture are asked.
	Architecture string
}

// ParseState is where the parse of an index of a FileScope stands, and, for the scope, where its indexes' parses stand together (R-DEB-022,
// Q-DEB-160, Q-DEB-163).
type ParseState uint8

const (
	// ParseEnded: none waits or runs; each ran to its end, with rows or without, or failed with no attempt left, or none was queued. The
	// gate queues the parse of such an index; for the scope it asks the rows again and remembers the scope for the not-found period.
	ParseEnded ParseState = iota
	// ParseRuns: one runs, waits for its first attempt, or is due for a retry. The gate waits for it and queues nothing for it.
	ParseRuns
	// ParseRetries: none runs, and one failed and waits for its retry's later run time. The gate leaves it to its backoff: it neither
	// queues it, which would move the retry to now, nor waits for it, nor remembers the scope.
	ParseRetries
)

// IndexParse is an index that could list a package file of a FileScope and has no rows of the hash its directory's current release
// names, with where its parse stands.
type IndexParse struct {
	Dir, Path string
	State     ParseState
}

// ScopeState is where the parses of a scope's indexes stand together: one that runs outweighs one that waits for its retry, and a scope
// with neither has ended.
func ScopeState(list []IndexParse) ParseState {
	st := ParseEnded
	for _, p := range list {
		switch p.State {
		case ParseRuns:
			return ParseRuns
		case ParseRetries:
			st = ParseRetries
		}
	}
	return st
}

// IndexesForFile lists the Packages indexes of a release that list a binary package file of the scope, each as the variant the parse
// prefers: the component's index of the architecture; for an architecture-independent file the component's binary-all index when the
// release lists one, else the index of the first architecture by name, since every architecture's index lists the
// architecture-independent packages; for a flat repository (component "") the indexes at the top of the directory.
func IndexesForFile(files []ReleaseFile, sc FileScope) []IndexRef {
	var out []IndexRef
	first := map[string]IndexRef{} // the first index of a component without a binary-all one, for an architecture-independent file
	ofAll := map[string]bool{}
	for _, ref := range PreferredIndexes(files, false) {
		component, arch := "", ""
		if parts := strings.Split(ref.Path, "/"); len(parts) >= 3 {
			a, ok := strings.CutPrefix(parts[len(parts)-2], "binary-")
			if !ok {
				continue
			}
			component, arch = strings.Join(parts[:len(parts)-2], "/"), a
		}
		if !sc.AnyComponent && component != sc.Component {
			continue
		}
		switch _, seen := first[component]; {
		case component == "" || sc.Architecture == "" || arch == sc.Architecture:
			out, ofAll[component] = append(out, ref), true
		case sc.Architecture == "all" && !seen:
			first[component] = ref // the refs are sorted by path, so the first is the first architecture by name
		}
	}
	for component, ref := range first {
		if !ofAll[component] {
			out = append(out, ref)
		}
	}
	slices.SortFunc(out, func(a, b IndexRef) int { return strings.Compare(a.Path, b.Path) })
	return out
}

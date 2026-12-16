package rows

import "strings"

// FileScope is what the path of a binary package file of a remote says about the indexes that list it (formats/debian.md R-DEB-022,
// Q-DEB-160): a pool path names the component, the file name the architecture, and no path names a suite, so every release directory of
// the remote is asked.
type FileScope struct {
	RepoID int64
	// Component is the component of a file below pool/ ("main"; "main/debian-installer" for a .udeb), "" for a file of a flat
	// repository, which the indexes at the top of its release directory list.
	Component string
	// Architecture is the architecture of the file's name: "amd64", or "all" for an architecture-independent package.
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

// IndexesForFile lists the Packages indexes of a release that list a binary package file of the component and the architecture, each as
// the variant the parse prefers: the component's index of the architecture; for an architecture-independent file the component's
// binary-all index when the release lists one, else the index of the first architecture by name, since every architecture's index
// lists the architecture-independent packages; for a flat repository (component "") the indexes at the top of the directory.
func IndexesForFile(files []ReleaseFile, component, arch string) []IndexRef {
	var out, first []IndexRef
	for _, ref := range PreferredIndexes(files, false) {
		parts := strings.Split(ref.Path, "/")
		if len(parts) < 3 {
			if component == "" {
				out = append(out, ref)
			}
			continue
		}
		a, ok := strings.CutPrefix(parts[len(parts)-2], "binary-")
		if component == "" || !ok || strings.Join(parts[:len(parts)-2], "/") != component {
			continue
		}
		switch {
		case a == arch:
			out = append(out, ref)
		case arch == "all" && first == nil:
			first = []IndexRef{ref} // the refs are sorted by path, so the first is the first architecture by name
		}
	}
	if arch == "all" && len(out) == 0 {
		return first
	}
	return out
}

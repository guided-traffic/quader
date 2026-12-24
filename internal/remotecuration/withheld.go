package remotecuration

import (
	"context"
	"slices"
	"strings"
)

// Withheld is what a request's examination keeps, in one remote repository, from a caller who may not decide the repository's requests
// (R-CUR-015, Q-CUR-283): of a name whose examination waits, runs or stored, every version the rules do not deliver, and the package
// itself (its documents and folders) while none of its stored versions is delivered and the rules do not deliver the package. What a
// reader may learn of the upstream stays what the catalogue's search and lookup tell them (R-CUR-009), so the examination cannot answer
// whether the upstream has a name the reader guessed. The zero value withholds nothing.
type Withheld struct {
	names   map[string]*withheldName
	deliver func(name, version string) bool
}

type withheldName struct {
	// versions are the stored versions the rules do not deliver, as stored, sorted; folded holds them in lower case.
	versions []string
	folded   map[string]bool
	// shown reports that a stored version of the name is delivered, so the package is shown anyway.
	shown bool
	// ids are the ids of the stored versions in versions, for a statement that leaves versions out by id.
	ids []int64
	// paths are the files an examination stored of a withheld version (remote_examinations.files).
	paths []string
}

// NewWithheld builds what is withheld of the pending names: stored are the versions the repository stores of them (as the package rows
// hold them), deliver the repository's rules (a version "" asks for the package).
func NewWithheld(pending []string, stored map[string][]string, deliver func(name, version string) bool) Withheld {
	w := Withheld{names: make(map[string]*withheldName, len(pending)), deliver: deliver}
	for _, name := range pending {
		if _, seen := w.names[name]; seen {
			continue
		}
		n := &withheldName{folded: map[string]bool{}}
		for _, v := range stored[name] {
			if deliver(name, v) {
				n.shown = true
				continue
			}
			if !slices.Contains(n.versions, v) {
				n.versions = append(n.versions, v)
			}
			n.folded[strings.ToLower(v)] = true
		}
		slices.Sort(n.versions)
		w.names[name] = n
	}
	return w
}

// AddPaths records the files an examination stored of a version of a pending name, where the version is withheld: a folder that holds
// one of them is one [Withheld.Above] names.
func (w Withheld) AddPaths(name, version string, paths []string) {
	if n, ok := w.names[name]; ok && w.Version(name, version) {
		n.paths = append(n.paths, paths...)
	}
}

// AddID records the id of a stored version of a pending name, where the version is withheld ([Withheld.IDs]): the id
// package_version_listing gives it, for a remote tag the negative id of its cache entry.
func (w Withheld) AddID(name, version string, id int64) {
	if n, ok := w.names[name]; ok && n.folded[strings.ToLower(version)] {
		n.ids = append(n.ids, id)
	}
}

// IDs are the ids of the stored versions withheld, sorted: what a statement over package_version_listing leaves out.
func (w Withheld) IDs() []int64 {
	var out []int64
	for _, n := range w.names {
		out = append(out, n.ids...)
	}
	slices.Sort(out)
	return out
}

// Above reports whether a folder holds a file an examination stored of a withheld version, at any depth: whether it holds anything
// else decides whether it is shown. The repository's root ("") is always shown and is above nothing.
func (w Withheld) Above(folder string) bool {
	folder = strings.Trim(folder, "/")
	if folder == "" {
		return false
	}
	for _, n := range w.names {
		for _, p := range n.paths {
			if strings.HasPrefix(strings.TrimPrefix(p, "/"), folder+"/") {
				return true
			}
		}
	}
	return false
}

// Empty reports whether nothing is withheld.
func (w Withheld) Empty() bool { return len(w.names) == 0 }

// Names are the pending names, sorted.
func (w Withheld) Names() []string {
	out := make([]string, 0, len(w.names))
	for n := range w.names {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// Versions are the stored versions of a pending name the rules do not deliver, each spelling as stored, sorted: a statement that
// compares them exactly meets every stored spelling.
func (w Withheld) Versions(name string) []string {
	if n, ok := w.names[name]; ok {
		return n.versions
	}
	return nil
}

// Version reports whether a version of a name is withheld: the name is pending and the rules do not deliver the version, also one not
// stored yet (a file its examination is writing now). Versions compare without case, so a spelling of the version a format stores in
// another case is withheld as well; "" asks for the package ([Withheld.Package]).
func (w Withheld) Version(name, version string) bool {
	if version == "" {
		return w.Package(name)
	}
	n, ok := w.names[name]
	if !ok {
		return false
	}
	return n.folded[strings.ToLower(version)] || !w.deliver(name, version)
}

// Package reports whether a package is withheld whole: its name is pending, none of its stored versions is delivered and the rules do
// not deliver the package. Its documents and its folders are then not shown either.
func (w Withheld) Package(name string) bool {
	n, ok := w.names[name]
	return ok && !n.shown && !w.deliver(name, "")
}

// WithheldReader reads what the requests' examinations withhold in the remote repositories given, by repository ID, for a caller who
// decides none of them; a repository without a pending name is absent.
type WithheldReader func(ctx context.Context, repoIDs []int64) (map[int64]Withheld, error)

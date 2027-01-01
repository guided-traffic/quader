package remotecuration

import (
	"context"
	"slices"
	"strings"
	"sync"
)

// Withheld is what a request's examination keeps, in one remote repository, from a caller who may not decide the repository's requests
// (R-CUR-015, Q-CUR-283): of a name whose examination waits, runs or stored, every version the rules do not deliver, and the package
// itself (its documents and folders) while none of its stored versions is delivered and the rules do not deliver the package. What a
// reader may learn of the upstream stays what the catalogue's search and lookup tell them (R-CUR-009), so the examination cannot answer
// whether the upstream has a name the reader guessed. The zero value withholds nothing.
type Withheld struct {
	names   map[string]*withheldName
	deliver func(name, version string) bool
	// content are the files of the pending names that name no version and that no delivered version holds ([Withheld.SetContent]); nil:
	// there are none.
	content *withheldContent
}

// withheldContent is read at the first question about it and then kept, its error too: what could not be read is never answered as shown.
type withheldContent struct {
	read  func(ctx context.Context) (map[string][]string, error)
	once  sync.Once
	err   error
	paths map[string]bool
	// of are the paths by the name they belong to, sorted.
	of map[string][]string
}

// load reads the content once.
func (c *withheldContent) load(ctx context.Context) error {
	c.once.Do(func() {
		held, err := c.read(ctx)
		if c.err = err; err != nil {
			return
		}
		c.paths, c.of = map[string]bool{}, map[string][]string{}
		for name, paths := range held {
			for _, p := range paths {
				p = strings.Trim(p, "/")
				c.paths[p] = true
				c.of[name] = append(c.of[name], p)
			}
			slices.Sort(c.of[name])
			c.of[name] = slices.Compact(c.of[name])
		}
	})
	return c.err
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

// SetContent returns the set with the reader of the files of its names that name no version and that no delivered version holds: an image's
// manifests and layers, which are stored by their digest (Q-CUR-108150). The reader runs at the first question about such a file and at
// most once.
func (w Withheld) SetContent(read func(ctx context.Context) (map[string][]string, error)) Withheld {
	w.content = &withheldContent{read: read}
	return w
}

// Content reports whether the file at the path names no version and no delivered version of its name holds it. An error says that it
// could not be read, never that the file is shown.
func (w Withheld) Content(ctx context.Context, path string) (bool, error) {
	if w.content == nil {
		return false, nil
	}
	if err := w.content.load(ctx); err != nil {
		return false, err
	}
	return w.content.paths[strings.Trim(path, "/")], nil
}

// ContentOf are the files of a pending name that name no version and that no delivered version holds, sorted.
func (w Withheld) ContentOf(ctx context.Context, name string) ([]string, error) {
	if w.content == nil {
		return nil, nil
	}
	if err := w.content.load(ctx); err != nil {
		return nil, err
	}
	return w.content.of[name], nil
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

// Above reports whether a folder holds a file an examination stored of a withheld version, or one that no delivered version holds, at any
// depth: whether it holds anything else decides whether it is shown. The repository's root ("") is always shown and is above nothing.
func (w Withheld) Above(ctx context.Context, folder string) (bool, error) {
	folder = strings.Trim(folder, "/")
	if folder == "" {
		return false, nil
	}
	in := func(path string) bool { return strings.HasPrefix(strings.TrimPrefix(path, "/"), folder+"/") }
	for _, n := range w.names {
		if slices.ContainsFunc(n.paths, in) {
			return true, nil
		}
	}
	if w.content == nil {
		return false, nil
	}
	if err := w.content.load(ctx); err != nil {
		return false, err
	}
	for p := range w.content.paths {
		if in(p) {
			return true, nil
		}
	}
	return false, nil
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

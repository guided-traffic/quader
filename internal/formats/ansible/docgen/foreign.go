package docgen

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The documentation fragments an entry takes over from other collections (R-ANS-063, Q-ANS-9940). Nothing of another collection is stored
// with an entry: the rows keep the names, and each read merges what the reader may read at that moment ([Foreign]). So a fragment's
// collection that is uploaded, replaced or deleted later shows at the next read, and no reader gets a text of a repository closed to them.
// The merge is the one of the collection's own fragments ([merging]).

// The bounds of one read ([Foreign]). A name past a bound stays in extends_documentation_fragment.
const (
	// maxForeignCollections is how many other collections are looked up, each a few statements; maxForeignFragments is how many fragments
	// are read, each one statement; maxForeignRead is the most bytes of them kept.
	maxForeignCollections = 16
	maxForeignFragments   = 64
	maxForeignRead        = 4 << 20
	// MaxHeldTries is how many of the held versions a reader is asked about before a collection counts as not held.
	MaxHeldTries = 16
)

// Holding is the version of another collection a read takes fragments from. Fragments reads the ones with the given names, every attribute
// of them.
type Holding struct {
	Version    string
	Repository string
	Fragments  func(names []string) ([]rows.DocFragment, error)
}

// Taken is a fragment that was merged, with where it came from.
type Taken struct{ Fragment, Collection, Version, Repository string }

// Foreign merges the fragments of other collections into entries as they are read. It serves one read of one version for one reader and is
// not safe for concurrent use.
type Foreign struct {
	own       string
	hold      func(collection string) (*Holding, error)
	held      map[string]*Holding
	fragments map[string]*foreignFragment
	// read is the bytes of the fragments kept, merged those merged into the entries so far.
	read, merged int64
	lim          Limits
	room         *room
}

type foreignFragment struct {
	doc  map[string]any
	size int64
	// from is the place it was read from; key names the fragment whatever the spelling of its name.
	from Taken
	key  string
}

// NewForeign returns the merger for a read of the collection own. hold finds the version of another collection the reader is given, nil for
// none; it is asked once per collection. What the merger decodes is charged to the request ctx carries: a fragment until
// [Foreign.Release], an entry while it is merged.
func NewForeign(ctx context.Context, own string, hold func(collection string) (*Holding, error)) *Foreign {
	return &Foreign{own: own, hold: hold, held: map[string]*Holding{}, fragments: map[string]*foreignFragment{}, lim: DefaultLimits(), room: newRoom(ctx)}
}

// Release gives back what the merger is charged, at the end of the read. A nil merger has nothing.
func (f *Foreign) Release() {
	if f != nil {
		f.room.close()
	}
}

// Merge merges the fragments of other collections an entry's doc_strings name, in the order named, and leaves the others in
// extends_documentation_fragment. It returns doc itself when nothing was merged. What the entry holds already, the fragments of its own
// collection included, wins. A replica without room for what is decoded is an error, never an entry without a fragment.
func (f *Foreign) Merge(doc json.RawMessage) (json.RawMessage, []Taken, error) {
	if f == nil || !bytes.Contains(doc, []byte(`"extends_documentation_fragment"`)) {
		return doc, nil, nil
	}
	defer f.room.drop(f.room.mark())
	if err := f.room.charge(workmem.JSONCost(doc)); err != nil {
		return nil, nil, err
	}
	all, err := decodeObject(doc)
	if err != nil {
		return doc, nil, nil //nolint:nilerr // a text that is no object is served as it is
	}
	d := asMap(all["doc"])
	names := texts(d["extends_documentation_fragment"])
	var (
		taken []Taken
		rest  []string
		size  int64
	)
	m, done := merging{doc: d}, map[string]bool{}
	for _, slug := range names {
		frag, err := f.fragment(slug)
		if err != nil {
			return nil, nil, err
		}
		if frag != nil && done[frag.key] {
			continue
		}
		if frag == nil || size+frag.size > f.lim.Entry || f.merged+frag.size > f.lim.BytesPerVersion {
			rest = append(rest, slug)
			continue
		}
		if taken == nil {
			plainLists(d)
		}
		size, f.merged = size+frag.size, f.merged+frag.size
		done[frag.key] = true
		m.add(frag.doc)
		taken = append(taken, frag.from)
	}
	if taken == nil {
		return doc, nil, nil
	}
	m.finish()
	if rest == nil {
		delete(d, "extends_documentation_fragment")
	} else {
		d["extends_documentation_fragment"] = rest
	}
	out, err := json.Marshal(all)
	return out, taken, err
}

// fragment finds the fragment a name of extends_documentation_fragment means; nil for one that is not merged.
func (f *Foreign) fragment(slug string) (*foreignFragment, error) {
	if frag, asked := f.fragments[slug]; asked {
		return frag, nil
	}
	coll, name, ok := foreignName(slug, f.own)
	if !ok || len(f.fragments) >= maxForeignFragments || f.read >= maxForeignRead {
		return nil, nil
	}
	h, asked := f.held[coll]
	if !asked {
		if len(f.held) >= maxForeignCollections {
			return nil, nil
		}
		var err error
		if h, err = f.hold(coll); err != nil {
			return nil, err
		}
		f.held[coll] = h
	}
	f.fragments[slug] = nil
	if h == nil {
		return nil, nil
	}
	mark := f.room.mark()
	frag, err := h.find(f.room, coll, name)
	if err != nil || frag == nil {
		f.room.drop(mark)
		return nil, err
	}
	f.room.keep(mark)
	frag.from.Fragment = slug
	f.read += frag.size
	f.fragments[slug] = frag
	return frag, nil
}

// find reads the fragment name of the collection: the attribute DOCUMENTATION of the file of that name or, without one, the attribute the
// last part names of the file before it, as the collection's own are found (Generator.fragmentOf).
func (h *Holding) find(r *room, coll, name string) (*foreignFragment, error) {
	want := []rows.DocFragment{{Name: name, Attribute: fragmentDefault}}
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		want = append(want, rows.DocFragment{Name: name[:i], Attribute: strings.ToUpper(name[i+1:])})
	}
	names := make([]string, len(want))
	for i, w := range want {
		names[i] = w.Name
	}
	got, err := h.Fragments(names)
	if err != nil {
		return nil, err
	}
	for _, w := range want {
		i := slices.IndexFunc(got, func(g rows.DocFragment) bool { return g.Name == w.Name && g.Attribute == w.Attribute })
		if i < 0 {
			continue
		}
		// A stored fragment has at most two values for each node of the text it was shaped from, below the end of JSONCost's count.
		if err := r.charge(workmem.JSONCost(got[i].Doc)); err != nil {
			return nil, err
		}
		d, err := decodeObject(got[i].Doc)
		if err != nil {
			return nil, nil //nolint:nilerr // a row this package wrote; an unreadable one is no fragment
		}
		plainLists(d)
		countIn(d, coll)
		return &foreignFragment{
			doc: d, size: int64(len(got[i].Doc)), key: coll + "\x00" + w.Name + "\x00" + w.Attribute,
			from: Taken{Collection: coll, Version: h.Version, Repository: h.Repository},
		}, nil
	}
	return nil, nil
}

// foreignName splits a name of extends_documentation_fragment into the collection and the fragment; ok is false for a fragment of the
// collection own, which the generator merged or could not read, and for one of ansible-core. ansible.builtin and ansible.legacy are never
// looked up: a repository can hold a collection of that name, and Ansible does not take its own fragments from there.
func foreignName(slug, own string) (coll, name string, ok bool) {
	parts := strings.SplitN(slug, ".", 3)
	if len(parts) < 3 || !validName(parts[0]) || !validName(parts[1]) || len(slug) > rows.MaxDocNameLength {
		return "", "", false
	}
	for _, p := range strings.Split(parts[2], ".") {
		if !validName(p) {
			return "", "", false
		}
	}
	coll = parts[0] + "." + parts[1]
	return coll, parts[2], coll != own && coll != "ansible.builtin" && coll != "ansible.legacy"
}

// countIn writes the collection a version_added counts in beside each one of a fragment that names none, as ansible-doc does: the reader
// takes it for the collection documented otherwise (R-ANS-049).
func countIn(frag map[string]any, coll string) {
	mark := func(o map[string]any) {
		if _, has := o["version_added"]; has {
			if _, named := o["version_added_collection"]; !named {
				o["version_added_collection"] = coll
			}
		}
	}
	var options func(list []any)
	options = func(list []any) {
		for _, x := range list {
			o := asMap(x)
			mark(o)
			options(asList(o["suboptions"]))
		}
	}
	options(asList(frag["options"]))
	for _, a := range asMap(frag["attributes"]) {
		mark(asMap(a))
	}
}

// PickHeld orders the held versions of a collection a read may take fragments from: the repositories of the first tier before those of the
// second and so on, in a tier the highest version first, a release before a pre-release (version.CompareHighest), and of one version the
// repository named first. requirement is what the collection that takes the fragment over declares for the other as ansible-galaxy reads it,
// "" for none; a version it does not admit is left out, and one ansible-galaxy cannot read admits all.
func PickHeld(tiers [][]int64, held []rows.DocVersionKey, requirement string) []rows.DocVersionKey {
	type candidate struct {
		rows.DocVersionKey
		at version.Semver
	}
	byRepo := map[int64][]candidate{}
	for _, h := range held {
		at, err := version.Parse(h.Version)
		if err != nil {
			continue
		}
		if holds, readable := version.RequirementHolds(requirement, h.Version); requirement != "" && readable && !holds {
			continue
		}
		byRepo[h.RepoID] = append(byRepo[h.RepoID], candidate{h, at})
	}
	var out []rows.DocVersionKey
	for _, tier := range tiers {
		var list []candidate
		for _, repo := range tier {
			list = append(list, byRepo[repo]...)
			delete(byRepo, repo) // a repository counts in the first tier that names it
		}
		slices.SortStableFunc(list, func(a, b candidate) int { return version.CompareHighest(b.at, a.at) })
		for _, c := range list {
			out = append(out, c.DocVersionKey)
		}
	}
	return out
}

// decodeObject decodes a JSON object and keeps its numbers as written.
func decodeObject(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out map[string]any
	err := dec.Decode(&out)
	return out, err
}

// plainLists turns the lists of texts merging works on into []string, as the generator holds them.
func plainLists(doc map[string]any) {
	for _, k := range []string{"notes", "requirements"} {
		if v, has := doc[k]; has {
			doc[k] = texts(v)
		}
	}
}

// texts is a text or the texts of a list.
func texts(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

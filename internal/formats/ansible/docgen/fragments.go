package docgen

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The documentation fragments of the collection (R-ANS-051, Q-ANS-96): an entry's extends_documentation_fragment names fragments, and a
// fragment of the collection being published is merged into the entry as ansible-doc merges it (ansible/utils/plugin_docs.py,
// add_fragments and merge_fragment of ansible-core): the entry's own option wins key by key over the fragment's option of the same name and
// keeps its place, an option only the fragment has is appended, notes and see-also are appended, requirements become the sorted union,
// attributes merge like options. A fragment is the attribute DOCUMENTATION of the class ModuleDocFragment of plugins/doc_fragments/<name>.py,
// or the attribute an entry names after a last dot, upper-cased ("ns.coll.files.validate" reads VALIDATE of ns.coll.files); the attribute
// is read as the literal it is, never evaluated. A fragment of ansible.builtin, of another collection or one that cannot be read stays in
// extends_documentation_fragment, the list of fragments the generator did not merge; those of other collections are merged when the entry is
// read ([Foreign]), for which every readable fragment of a collection is kept beside its documentation ([Generator.Fragments]).
//
// Unlike ansible-doc, a fragment is merged once per entry however often the entry names it, and a merge is refused before it is made when the
// fragments of the entry together pass Limits.Entry, or those of the version Limits.BytesPerVersion (Q-ANS-173). The merge itself takes time
// in proportion to the fragments merged (merging).

// CodeFragmentNotRead is the warning for a fragment of the collection that an entry names and that could not be merged: its attribute is
// missing or is no literal, its YAML is refused, it holds neither options nor attributes, which ansible-doc refuses too, or it passes a
// bound.
const CodeFragmentNotRead = "docs_fragment_not_read"

// fragmentDefault is the attribute a fragment's name without a further part reads.
const fragmentDefault = "DOCUMENTATION"

// fragmentKey is what a name of extends_documentation_fragment resolves to: "ns.coll.name" and "ns.coll.name.documentation" have one key.
type fragmentKey struct {
	it   *item
	attr string
}

// fragment is a shaped fragment: the members merge reads, the words it adds to an entry's search text, and the length of its JSON.
type fragment struct {
	doc   map[string]any
	words []string
	size  int64
	ok    bool
}

// fragmentOf resolves an entry of extends_documentation_fragment against the collection's fragments; ok is false for a fragment that is
// not the collection's.
func (g *Generator) fragmentOf(slug string) (key fragmentKey, ok bool) {
	rest, own := strings.CutPrefix(slug, g.collection+".")
	if g.collection == "" || !own {
		return fragmentKey{}, false
	}
	if it, found := g.items["doc_fragments\x00"+rest]; found {
		return fragmentKey{it, fragmentDefault}, true
	}
	if i := strings.LastIndexByte(rest, '.'); i > 0 {
		if it, found := g.items["doc_fragments\x00"+rest[:i]]; found {
			return fragmentKey{it, strings.ToUpper(rest[i+1:])}, true
		}
	}
	return fragmentKey{}, false
}

// fragment reads the fragment of a key once; ok is false in one that cannot be read (a warning says why, once per fragment).
func (g *Generator) fragment(key fragmentKey) fragment {
	f, done := g.fragments[key]
	if !done {
		mark := g.room.mark()
		if f = g.readFragment(key.it, key.attr); f.ok {
			g.room.keep(mark)
		}
		g.room.drop(mark)
		g.fragments[key] = f
	}
	return f
}

func (g *Generator) readFragment(it *item, attr string) fragment {
	if it.cut {
		return fragment{}
	}
	f, code, why := g.shapeFragment(it, attr)
	if !f.ok {
		g.warns.add(it.path+".py", code, why)
	}
	return f
}

// shapeFragment reads the attribute of a fragment; code and why are the warning of one that cannot be read.
func (g *Generator) shapeFragment(it *item, attr string) (f fragment, code, why string) {
	lit, have := it.lits[attr]
	switch {
	case !have:
		return f, CodeFragmentNotRead, "the fragment has no attribute " + attr + " whose value is a string literal, so it is not merged"
	case lit.status == litNotLiteral:
		return f, CodeFragmentNotRead, notReadMessage(attr, lit.line) + "; the fragment is not merged"
	case lit.status == litTooLarge:
		return f, CodeLiteralTooLarge, attr + " is larger than the bound of a literal"
	case lit.status == litUnterminated:
		return f, CodeLiteralUnterminate, attr + " does not close"
	}
	n, err := g.room.parseYAML(lit.text)
	if err != nil {
		return f, CodeYAMLRefused, attr + ": " + err.Error()
	}
	var w searchWords
	doc := map[string]any{}
	if o := optionList(member(n, "options"), &w, 0, "suboptions"); o != nil {
		doc["options"] = o
	}
	if a := member(n, "attributes"); a != nil && a.Kind == mappingKind {
		doc["attributes"] = generic(a, 0)
	}
	// ansible-doc asks for the keys, not for content: a fragment of notes alone writes "options: {}".
	if member(n, "options") == nil && member(n, "attributes") == nil {
		return f, CodeFragmentNotRead, attr + " holds neither options nor attributes, so it is not merged"
	}
	for _, f := range []string{"notes", "requirements"} {
		if v := textList(member(n, f)); v != nil {
			doc[f] = v
		}
	}
	if s := seeAlso(member(n, "seealso")); s != nil {
		doc["seealso"] = s
	}
	blob, err := json.Marshal(doc)
	if err != nil {
		return f, CodeFragmentNotRead, attr + " cannot be written as JSON, so it is not merged"
	}
	return fragment{doc: doc, words: w.parts, size: int64(len(blob)), ok: true}, "", ""
}

// Fragments are the collection's fragments as the entries of other collections take them over (R-ANS-063), in the order of their names, at
// most rows.MaxDocFragments of them and up to the first that passes rows.MaxDocFragmentBytes together. One that cannot be read is left out
// without a warning of its own: whoever takes it over sees its name, and the collection's own entries have warned of it.
func (g *Generator) Fragments() []rows.DocFragment {
	var out []rows.DocFragment
	var total int64
	for _, k := range slices.Sorted(maps.Keys(g.items)) {
		it := g.items[k]
		if it.typ != "doc_fragments" {
			continue
		}
		for _, attr := range slices.Sorted(maps.Keys(it.lits)) {
			doc, size := g.fragmentDoc(it, attr)
			if g.room.err != nil {
				return nil
			}
			if doc == nil || len(attr) > rows.MaxDocNameLength {
				continue
			}
			if total+size > rows.MaxDocFragmentBytes {
				return out
			}
			total += size
			out = append(out, rows.DocFragment{Name: it.name, Attribute: attr, Doc: doc})
			if len(out) >= rows.MaxDocFragments {
				return out
			}
		}
	}
	return out
}

// fragmentDoc is the JSON of a fragment and its length before what the database refuses is replaced, nil for one that cannot be read or is
// larger than an entry. A fragment no entry named is shaped here and dropped.
func (g *Generator) fragmentDoc(it *item, attr string) ([]byte, int64) {
	f, read := g.fragments[fragmentKey{it, attr}]
	if !read {
		defer g.room.drop(g.room.mark())
		f, _, _ = g.shapeFragment(it, attr)
	}
	if !f.ok || f.size > g.lim.Entry {
		return nil, 0
	}
	doc, err := json.Marshal(f.doc)
	if err != nil {
		return nil, 0
	}
	return storedtext.JSON(doc), f.size
}

// mergeFragments merges the collection's fragments an entry names into its shaped documentation, in the order named, each once, and leaves
// the names that were not merged in extends_documentation_fragment. It stops at the first fragment that passes a bound: p is the entry's
// source, which the warning names.
func (g *Generator) mergeFragments(doc map[string]any, p string, w *searchWords) {
	names, _ := doc["extends_documentation_fragment"].([]string)
	var rest []string
	m, done, size, full := merging{doc: doc}, map[fragmentKey]bool{}, int64(0), false
	for _, slug := range names {
		key, own := g.fragmentOf(slug)
		if done[key] {
			continue
		}
		if !own || full || g.mergesFull {
			rest = append(rest, slug)
			continue
		}
		f := g.fragment(key)
		size += f.size
		full = f.ok && !g.mergeFits(slug, p, f.size, size)
		if !f.ok || full {
			rest = append(rest, slug)
			continue
		}
		done[key] = true
		m.add(f.doc)
		w.parts = append(w.parts, f.words...)
	}
	m.finish()
	if rest == nil {
		delete(doc, "extends_documentation_fragment")
	} else {
		doc["extends_documentation_fragment"] = rest
	}
}

// mergeFits charges a fragment of n bytes, with which an entry's fragments come to entry bytes, to the version and says whether it is
// merged. A fragment refused is charged too: it was read and is kept for the next entry that names it.
func (g *Generator) mergeFits(slug, p string, n, entry int64) bool {
	g.merged += n
	switch {
	case g.merged > g.lim.BytesPerVersion:
		g.mergesFull = true
		g.warns.add(p, CodeFragmentNotRead, fmt.Sprintf("the fragments the entries of this version merge are together larger than the bound of a version "+
			"(%d bytes), so %s and every fragment after it is not merged", g.lim.BytesPerVersion, quote(slug)))
		return false
	case entry > g.lim.Entry:
		g.warns.add(p, CodeFragmentNotRead, fmt.Sprintf("the fragments this entry names are together larger than the bound of an entry (%d bytes), so %s "+
			"and those named after it are not merged", g.lim.Entry, quote(slug)))
		return false
	}
	return true
}

// merging merges fragments into the documentation of one entry. It writes into doc, which the entry owns, and changes nothing of a fragment,
// since one fragment serves many entries. What it needs of doc it looks up once, not once per fragment: a merge costs what the fragment
// holds, whatever was merged before it.
type merging struct {
	doc map[string]any
	// at is the place of each option of doc by name; requirements is the set of doc's, nil until two lists were merged.
	at           map[string]int
	requirements map[string]bool
}

// add merges one shaped fragment.
func (m *merging) add(frag map[string]any) {
	m.options(asList(frag["options"]))
	if a := asMap(frag["attributes"]); a != nil {
		m.attributes(a)
	}
	if v, ok := frag["notes"].([]string); ok {
		own, _ := m.doc["notes"].([]string)
		m.doc["notes"] = append(own, v...)
	}
	if v := asList(frag["seealso"]); v != nil {
		m.doc["seealso"] = append(asList(m.doc["seealso"]), v...)
	}
	if v, ok := frag["requirements"].([]string); ok {
		m.require(v)
	}
}

// options merges a fragment's options: an option of both keeps the entry's place and its members, with the fragment's members it lacks; an
// option of the fragment alone is appended.
func (m *merging) options(frag []any) {
	if len(frag) == 0 {
		return
	}
	own := asList(m.doc["options"])
	if m.at == nil {
		m.at = make(map[string]int, len(own))
		for i, x := range own {
			n, _ := asMap(x)["name"].(string)
			m.at[n] = i
		}
	}
	for _, x := range frag {
		f := asMap(x)
		n, _ := f["name"].(string)
		if i, both := m.at[n]; both {
			fill(asMap(own[i]), f)
			continue
		}
		m.at[n] = len(own)
		own = append(own, maps.Clone(f))
	}
	m.doc["options"] = own
}

// attributes merges a fragment's attributes: an attribute of both keeps the entry's members, with the fragment's members it lacks.
func (m *merging) attributes(frag map[string]any) {
	own := asMap(m.doc["attributes"])
	if own == nil {
		own = make(map[string]any, len(frag))
		m.doc["attributes"] = own
	}
	for k, v := range frag {
		f, isMap := v.(map[string]any)
		o, both := own[k]
		switch {
		case !both && isMap:
			own[k] = maps.Clone(f)
		case !both:
			own[k] = v
		case isMap && asMap(o) != nil:
			fill(asMap(o), f)
		}
	}
}

// require merges a fragment's requirements: the first list stands as written, two or more become their sorted union (finish).
func (m *merging) require(frag []string) {
	own, had := m.doc["requirements"].([]string)
	if !had {
		m.doc["requirements"] = append([]string{}, frag...)
		return
	}
	if m.requirements == nil {
		m.requirements = make(map[string]bool, len(own)+len(frag))
		for _, s := range own {
			m.requirements[s] = true
		}
	}
	for _, s := range frag {
		m.requirements[s] = true
	}
}

// finish writes what add only collected.
func (m *merging) finish() {
	if m.requirements != nil {
		m.doc["requirements"] = slices.Sorted(maps.Keys(m.requirements))
	}
}

// fill writes the members of from that to lacks into to.
func fill(to, from map[string]any) {
	for k, v := range from {
		if _, has := to[k]; !has {
			to[k] = v
		}
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

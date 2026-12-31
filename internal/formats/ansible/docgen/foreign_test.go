package docgen_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// fragmentFile is a doc_fragments file with one string literal per attribute.
func fragmentFile(attrs ...string) string {
	b := strings.Builder{}
	b.WriteString("class ModuleDocFragment(object):\n")
	for i := 0; i < len(attrs); i += 2 {
		fmt.Fprintf(&b, "    %s = r'''\n%s\n'''\n", attrs[i], attrs[i+1])
	}
	return b.String()
}

// holder is an installation for a test: the fragments of a collection, generated from its files, and what was asked of it.
type holder struct {
	t     testing.TB
	held  map[string]map[string]string
	asked []string
	reads int
}

func (h *holder) hold(coll string) (*docgen.Holding, error) {
	h.asked = append(h.asked, coll)
	files, ok := h.held[coll]
	if !ok {
		return nil, nil
	}
	all := buildAs(h.t, docgen.DefaultLimits(), "", coll, files).Fragments
	return &docgen.Holding{Version: "1.4.0", Repository: "it/base", Fragments: func(names []string) ([]rows.DocFragment, error) {
		h.reads++
		return slices.DeleteFunc(slices.Clone(all), func(f rows.DocFragment) bool { return !slices.Contains(names, f.Name) }), nil
	}}, nil
}

// extending is the stored doc of a module of acme.tools that names the fragments.
func extending(t *testing.T, names, more string) json.RawMessage {
	t.Helper()
	set := build(t, docgen.DefaultLimits(), "", map[string]string{
		"plugins/modules/m.py":           "DOCUMENTATION = r'''\nmodule: m\nextends_documentation_fragment: [" + names + "]\n" + more + "\n'''\n",
		"plugins/doc_fragments/local.py": fragmentFile("DOCUMENTATION", "options:\n  own: {type: str}"),
	})
	return entry(t, set, "module", "m").Doc
}

func decoded(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	return docOf(t, rows.DocEntry{Doc: raw})
}

// TestR_ANS_063_AFragmentOfAnotherCollectionIsMergedAsTheCollectionsOwn: the options, notes and requirements follow the entry's own, an
// option of both keeps the entry's members, a name with a further part reads the attribute, a version_added counts in the fragment's
// collection, and what was merged is named with its version and repository. ansible.builtin, ansible.legacy, a short name and the
// collection itself are never looked up; a collection nobody holds and a fragment it lacks stay listed. Unit, bytes, about a millisecond.
func TestR_ANS_063_AFragmentOfAnotherCollectionIsMergedAsTheCollectionsOwn(t *testing.T) {
	h := &holder{t: t, held: map[string]map[string]string{"acme.base": {"plugins/doc_fragments/conn.py": fragmentFile(
		"DOCUMENTATION", "options:\n  url: {type: str, version_added: 1.1.0, description: Base's.}\n  port: {type: int, version_added: 2.0.0, version_added_collection: a.b,\n"+
			"    suboptions: {deep: {version_added: 1.2.0}}}\nnotes: [From base.]\nrequirements: [b]\nattributes: {check_mode: {support: full, version_added: 1.3.0}}",
		"TLS", "options:\n  cert: {type: path}",
	)}}}
	doc := extending(t, "acme.base.conn, ansible.builtin.files, acme.base.conn.tls, files, ansible.legacy.x, nobody.holds.it, acme.base.absent, acme.tools.absent, "+
		"acme.tools.local, acme.base.conn.documentation, acme.base",
		"options:\n  url: {description: Mine.}\nnotes: [Mine.]\nrequirements: [a]")
	m := docgen.NewForeign(t.Context(), "acme.tools", h.hold)
	out, taken, err := m.Merge(doc)
	if err != nil {
		t.Fatal(err)
	}
	d := decoded(t, out)
	var names []string
	for _, x := range d["options"].([]any) {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	opts := named(d["options"])
	if !slices.Equal(names, []string{"url", "own", "port", "cert"}) {
		t.Errorf("options = %v", names)
	}
	if fmt.Sprint(opts["url"]["description"]) != "[Mine.]" && fmt.Sprint(opts["url"]["description"]) != "Mine." || opts["url"]["type"] != "str" ||
		opts["url"]["version_added_collection"] != "acme.base" {
		t.Errorf("the option of both = %v", opts["url"])
	}
	deep := named(opts["port"]["suboptions"])["deep"]
	if opts["port"]["version_added_collection"] != "a.b" || deep["version_added_collection"] != "acme.base" {
		t.Errorf("the versions count in %v and %v", opts["port"], deep)
	}
	if a := d["attributes"].(map[string]any)["check_mode"].(map[string]any); a["version_added_collection"] != "acme.base" {
		t.Errorf("the attribute = %v", a)
	}
	if !reflect.DeepEqual(strs(d["notes"]), []string{"Mine.", "From base."}) || !reflect.DeepEqual(strs(d["requirements"]), []string{"a", "b"}) {
		t.Errorf("notes %v, requirements %v", d["notes"], d["requirements"])
	}
	if got := strs(d["extends_documentation_fragment"]); !slices.Equal(got, []string{
		"ansible.builtin.files", "files", "ansible.legacy.x", "nobody.holds.it", "acme.base.absent", "acme.tools.absent", "acme.base",
	}) {
		t.Errorf("not merged = %v", got)
	}
	if want := []docgen.Taken{{"acme.base.conn", "acme.base", "1.4.0", "it/base"}, {"acme.base.conn.tls", "acme.base", "1.4.0", "it/base"}}; !slices.Equal(taken, want) {
		t.Errorf("taken = %v", taken)
	}
	if !slices.Equal(h.asked, []string{"acme.base", "nobody.holds"}) {
		t.Errorf("looked up %v", h.asked)
	}

	// The next entry of the same read asks nothing again and gets the fragment unchanged.
	reads := h.reads
	again, _, err := m.Merge(doc)
	if err != nil || string(again) != string(out) || h.reads != reads || len(h.asked) != 2 {
		t.Errorf("the second merge: %v, %d reads after %d, asked %v\n%s", err, h.reads, reads, h.asked, again)
	}
}

// TestR_ANS_063_AnEntryWithNothingToTakeOverIsServedAsStored: without a fragment that is held the stored bytes come back, also from no
// merger (a Bastion's catalogue, an upstream's documentation); a failed lookup fails the read. Unit, bytes, microseconds.
func TestR_ANS_063_AnEntryWithNothingToTakeOverIsServedAsStored(t *testing.T) {
	h := &holder{t: t}
	doc := extending(t, "acme.base.conn, ansible.builtin.files", "")
	var none *docgen.Foreign
	for name, m := range map[string]*docgen.Foreign{"nobody holds it": docgen.NewForeign(t.Context(), "acme.tools", h.hold), "no merger": none} {
		if out, taken, err := m.Merge(doc); err != nil || taken != nil || string(out) != string(doc) {
			t.Errorf("%s: %s, %v, %v", name, out, taken, err)
		}
	}
	for _, raw := range []string{"", "null", `["extends_documentation_fragment"]`, `{"doc":null,"extends_documentation_fragment":1}`} {
		if out, taken, err := docgen.NewForeign(t.Context(), "acme.tools", h.hold).Merge(json.RawMessage(raw)); err != nil || taken != nil || string(out) != raw {
			t.Errorf("%q: %s, %v, %v", raw, out, taken, err)
		}
	}
	broken := errors.New("the database is away")
	if _, _, err := docgen.NewForeign(t.Context(), "acme.tools", func(string) (*docgen.Holding, error) { return nil, broken }).Merge(doc); !errors.Is(err, broken) {
		t.Errorf("a failed lookup = %v", err)
	}
}

// TestR_ANS_063_TheBoundsOfARead: a read looks 16 other collections up and reads 64 fragments, an entry takes over at most
// Limits.Entry bytes; what is past a bound stays listed and later fragments that fit are merged. Unit, about 1.5 MiB in memory, milliseconds.
func TestR_ANS_063_TheBoundsOfARead(t *testing.T) {
	small := json.RawMessage(`{"options":[{"name":"a"}]}`)
	count := func(names []string, doc func(name string) json.RawMessage) (taken int, asked int, listed []string) {
		m := docgen.NewForeign(t.Context(), "acme.tools", func(string) (*docgen.Holding, error) {
			asked++
			return &docgen.Holding{Fragments: func(n []string) ([]rows.DocFragment, error) {
				return []rows.DocFragment{{Name: n[0], Attribute: "DOCUMENTATION", Doc: doc(n[0])}}, nil
			}}, nil
		})
		list, _ := json.Marshal(names)
		out, got, err := m.Merge(json.RawMessage(`{"doc":{"extends_documentation_fragment":` + string(list) + `}}`))
		if err != nil {
			t.Fatal(err)
		}
		return len(got), asked, strs(decoded(t, out)["extends_documentation_fragment"])
	}
	var colls, frags []string
	for i := range 80 {
		colls, frags = append(colls, fmt.Sprintf("acme.c%d.f", i)), append(frags, fmt.Sprintf("acme.base.f%d", i))
	}
	same := func(string) json.RawMessage { return small }
	if taken, asked, listed := count(colls, same); taken != 16 || asked != 16 || len(listed) != 64 {
		t.Errorf("80 collections: %d taken, %d looked up, %d listed", taken, asked, len(listed))
	}
	if taken, asked, listed := count(frags, same); taken != 64 || asked != 1 || len(listed) != 16 {
		t.Errorf("80 fragments: %d taken, %d looked up, %d listed", taken, asked, len(listed))
	}
	big := json.RawMessage(`{"notes":["` + strings.Repeat("x", 700<<10) + `"]}`)
	if taken, _, listed := count([]string{"acme.base.big", "acme.base.big2", "acme.base.tiny"}, func(name string) json.RawMessage {
		if name == "tiny" {
			return small
		}
		return big
	}); taken != 2 || !slices.Equal(listed, []string{"acme.base.big2"}) {
		t.Errorf("past the bound of an entry: %d taken, listed %v", taken, listed)
	}
}

// TestR_ANS_063_WhichHeldVersionIsTakenFirst: the nearest repository first, in a tier the highest version the dependency admits, a release
// before a pre-release, of one version the repository named first; without a dependency, or with one that cannot be read, any version. Unit, microseconds.
func TestR_ANS_063_WhichHeldVersionIsTakenFirst(t *testing.T) {
	key := func(repo int64, v string) rows.DocVersionKey {
		return rows.DocVersionKey{RepoID: repo, Name: "acme.base", Version: v}
	}
	held := []rows.DocVersionKey{
		key(3, "9.0.0"), key(2, "3.0.0-rc1"), key(2, "2.0.0"), key(3, "2.0.0"), key(1, "1.0.0"), key(2, "1.5.0"), key(1, "0.9.0"), key(7, "1.0.0"), key(1, "nonsense"),
	}
	tiers := [][]int64{{1}, {3, 2}, {1, 4}}
	for requirement, want := range map[string]string{
		"":               "1@1.0.0 1@0.9.0 3@9.0.0 3@2.0.0 2@2.0.0 2@1.5.0 2@3.0.0-rc1",
		"*":              "1@1.0.0 1@0.9.0 3@9.0.0 3@2.0.0 2@2.0.0 2@1.5.0",
		">=1.0.0,<2.0.0": "1@1.0.0 2@1.5.0",
		"==3.0.0-rc1":    "2@3.0.0-rc1",
		">=10.0.0":       "",
		"not a range":    "1@1.0.0 1@0.9.0 3@9.0.0 3@2.0.0 2@2.0.0 2@1.5.0 2@3.0.0-rc1",
	} {
		var got []string
		for _, k := range docgen.PickHeld(tiers, held, requirement) {
			got = append(got, fmt.Sprintf("%d@%s", k.RepoID, k.Version))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: %v, want %s", requirement, got, want)
		}
	}
}

// TestR_ANS_063_AnArchiveGivesItsFragmentsAndItsChangelog: the generator and the reader of a remote's archive keep the same fragments, each
// attribute that can be read, without a warning for one that cannot; the reader wants nothing but the fragments and the changelog.
// Unit, bytes, about a millisecond.
func TestR_ANS_063_AnArchiveGivesItsFragmentsAndItsChangelog(t *testing.T) {
	files := map[string]string{
		"plugins/doc_fragments/conn.py":   fragmentFile("DOCUMENTATION", "options:\n  url: {type: str}", "NOTES", "notes: [only notes]", "TLS", "options:\n  cert: {type: path}"),
		"plugins/doc_fragments/broken.py": "class ModuleDocFragment:\n    DOCUMENTATION = PREFIX + 'x'\n",
		"plugins/modules/m.py":            "DOCUMENTATION = 'module: m'\n",
		"CHANGELOG.md":                    "# 1.0.0\n",
	}
	set := build(t, docgen.DefaultLimits(), "", files)
	r := docgen.NewArchiveTextsReader(t.Context())
	for p, body := range files {
		_, wants := r.Wants(p, int64(len(body)))
		if wants != (p != "plugins/modules/m.py") {
			t.Errorf("wants %s: %v", p, wants)
		}
		if wants {
			r.Take(p, []byte(body))
		}
	}
	got, err := r.Texts(testCollection)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range got.Fragments {
		names = append(names, f.Name+"/"+f.Attribute)
	}
	if !slices.Equal(names, []string{"conn/DOCUMENTATION", "conn/TLS"}) || !reflect.DeepEqual(got.Fragments, set.Fragments) || len(set.Warnings) != 0 {
		t.Errorf("the reader keeps %v, the generator %+v with %v", names, set.Fragments, set.Warnings)
	}
	if got.Changelog == nil || set.Changelog == nil || got.Changelog.Body != set.Changelog.Body {
		t.Errorf("changelog %+v, %+v", got.Changelog, set.Changelog)
	}
}

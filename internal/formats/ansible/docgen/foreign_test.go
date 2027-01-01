package docgen_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
// attribute that can be read, without a warning for one that cannot; beside them the reader wants the
// roles' argument specs and the changelog, nothing else. Unit, bytes, about a millisecond.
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

// TestR_ANS_052_TheAliasCopiesOfAnArchivesRolesShareOneBound: what the aliases of the roles' argument specs copy counts against one bound of
// the pass over an archive, for the reader of a remote's archive and for the generator alike: the first roles by name keep their entry
// points, a role past the bound has none and the code of its refusal, and a role without an alias is read all the same. Unit, 40 files of about 200
// bytes, under a second with the race detector.
func TestR_ANS_052_TheAliasCopiesOfAnArchivesRolesShareOneBound(t *testing.T) {
	list := func(anchor string, n int) string { return strings.TrimSuffix(strings.Repeat("*"+anchor+", ", n), ", ") }
	specs := "argument_specs: {main: {short_description: Run}}\n" +
		"a: &a [1, 2, 3, 4, 5, 6, 7, 8, 9, 0]\nb: &b [" + list("a", 10) + "]\nc: &c [" + list("b", 10) + "]\nd: [" + list("c", 16) + "]\n"
	files := map[string]string{"roles/zz_plain/meta/main.yml": "argument_specs: {main: {short_description: Run}}\n"}
	for i := range 40 {
		files[fmt.Sprintf("roles/r%02d/meta/main.yml", i)] = specs
	}
	// Each file copies 18,996 nodes, so ten stay within the 200,000 of a pass.
	want := []string{"r00", "r01", "r02", "r03", "r04", "r05", "r06", "r07", "r08", "r09", "zz_plain"}

	r := docgen.NewArchiveTextsReader(t.Context())
	for p, body := range files {
		if _, wants := r.Wants(p, int64(len(body))); wants {
			r.Take(p, []byte(body))
		}
	}
	texts, err := r.Texts(testCollection)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, role := range texts.Roles {
		if role.Refused == "" {
			got = append(got, role.Name)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the reader of a remote's archive keeps %v, want %v", got, want)
	}

	set := build(t, docgen.DefaultLimits(), "", files)
	got = nil
	for _, e := range set.Entries {
		if e.HasDocs {
			got = append(got, e.Name)
		}
	}
	if len(set.Entries) != 41 || !slices.Equal(got, want) {
		t.Errorf("of %d entries the generator documents %v, want %v", len(set.Entries), got, want)
	}
	if len(set.Warnings) == 0 || set.Warnings[0].Path != "roles/r10/meta/main.yml" || set.Warnings[0].Code != docgen.CodeYAMLRefused {
		t.Errorf("warnings = %v, want the first for r10", set.Warnings)
	}
}

// TestR_ANS_052_ARoleWhoseFirstSpecsFileWasNotReadHasNoEntryPoints: where the file ansible-doc reads does not fit the bytes the generator
// keeps, the role has no entry points and the warning says why; a file of a lower rank does not take its place, whichever came first in
// the archive, and one that is not read below a file that was changes nothing. Unit, bytes.
func TestR_ANS_052_ARoleWhoseFirstSpecsFileWasNotReadHasNoEntryPoints(t *testing.T) {
	const high, low = "argument_specs: {main: {short_description: High}}\n", "argument_specs: {main: {short_description: Low}}\n"
	lim := docgen.DefaultLimits()
	lim.Held = int64(len(high))
	for name, c := range map[string]struct {
		first, second docgen.Member
		want          string
	}{
		"the higher file is not read": {
			first:  docgen.Member{Path: "roles/web/meta/main.yml", Body: []byte(low)},
			second: docgen.Member{Path: "roles/web/meta/argument_specs.yml", Body: []byte(high)},
		},
		"the lower file is not read": {
			first:  docgen.Member{Path: "roles/web/meta/argument_specs.yml", Body: []byte(high)},
			second: docgen.Member{Path: "roles/web/meta/main.yml", Body: []byte(low)},
			want:   "High",
		},
	} {
		g := docgen.NewGenerator(t.Context(), lim)
		for _, m := range []docgen.Member{c.first, c.second} {
			if _, wants := g.Wants(m.Path, int64(len(m.Body))); wants {
				g.Take(m.Path, m.Body)
			}
		}
		set, err := g.Build("", testCollection)
		if err != nil {
			t.Fatal(err)
		}
		e := entry(t, set, "role", "web")
		if e.HasDocs != (c.want != "") || e.ShortDescription != c.want || (e.OptionsRefused == docgen.CodeBudgetExhausted) != (c.want == "") {
			t.Errorf("%s: hasDocs %v, %q, refused %q, want %q", name, e.HasDocs, e.ShortDescription, e.OptionsRefused, c.want)
		}
		if len(set.Warnings) != 1 || set.Warnings[0].Path != c.second.Path || set.Warnings[0].Code != docgen.CodeBudgetExhausted {
			t.Errorf("%s: warnings = %v", name, set.Warnings)
		}
	}
}

// TestR_ANS_052_ARemotesArchiveGivesItsRolesArgumentSpecs: the reader of a remote's archive takes the argument specs of the roles beside the
// texts, shaped as the generator shapes a local collection's roles, and nothing else of a role; a role whose argument specs are no YAML or
// larger than a file may be gives its name and the code of the refusal, as the generator's entry does, one whose unread meta/main.yml names
// no argument specs or whose name the generator lists no role under gives nothing, and the rest of the archive is read all the same.
// Unit, bytes and one file of 512 KiB, about a millisecond.
func TestR_ANS_052_ARemotesArchiveGivesItsRolesArgumentSpecs(t *testing.T) {
	const web = "argument_specs:\n  main:\n    short_description: Run a web server\n    options: {listen_port: {type: int, default: 8080, description: The port.}}\n  reload: {}\n"
	files := map[string]string{
		"roles/web/meta/argument_specs.yml":    web,
		"roles/web/meta/main.yml":              "galaxy_info: {license: MIT}\n",
		"roles/db/meta/main.yaml":              "argument_specs: {main: {options: {data_dir: {type: path}}}}\n",
		"roles/plain/meta/main.yml":            "galaxy_info: {license: MIT}\n",
		"roles/broken/meta/argument_specs.yml": "argument_specs: [\n",
		"roles/facts/meta/main.yml":            "galaxy_info: [\n",
		"roles/large/meta/argument_specs.yml":  "argument_specs: {main: {}}\n#" + strings.Repeat("x", 512<<10),
		"CHANGELOG.md":                         "# 1.0.0\n",
	}
	refused := map[string]string{
		"roles/web/README.md": "# web\n", "roles/web/tasks/main.yml": "[]\n", "roles/Not A Role/meta/main.yml": web, "roles/web/meta/deep/main.yml": web,
	}
	r := docgen.NewArchiveTextsReader(t.Context())
	for p, body := range refused {
		if _, wants := r.Wants(p, int64(len(body))); wants {
			t.Errorf("the reader wants %s", p)
		}
	}
	feed(r, files)
	got, err := r.Texts(testCollection)
	if err != nil {
		t.Fatal(err)
	}
	set := build(t, docgen.DefaultLimits(), "", files)
	codes := map[string]string{}
	for _, g := range got.Roles {
		codes[g.Name] = g.Refused
		e := entry(t, set, "role", g.Name)
		if string(g.Doc) != string(e.Doc) || g.Short != e.ShortDescription || g.Refused != e.OptionsRefused || g.Refused == "" && g.SearchText != e.SearchText {
			t.Errorf("%s: the reader keeps %+v, the generator %+v", g.Name, g, e)
		}
	}
	want := map[string]string{"broken": docgen.CodeYAMLRefused, "db": "", "large": docgen.CodeFileTooLarge, "web": ""}
	if !maps.Equal(codes, want) || len(got.Roles) != len(want) || got.Changelog == nil {
		t.Fatalf("the roles and their refusals %v, the changelog %v: want %v, and the changelog", codes, got.Changelog, want)
	}
	if of := set.ArchiveTexts().Roles; len(of) != 2 || of[0].Name != "broken" || of[1].Name != "large" {
		t.Errorf("a local version keeps %+v, want the refusals of broken and large", of)
	}
	if w := got.Roles[3]; w.Short != "Run a web server" || !strings.Contains(string(w.Doc), `"name":"listen_port"`) || !strings.Contains(w.SearchText, "listen") {
		t.Errorf("web: %+v", w)
	}
}

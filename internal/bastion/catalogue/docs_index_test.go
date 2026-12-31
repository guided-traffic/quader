package catalogue_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/textfold"
)

// TestR_BAS_125_TheIndexedSearchAnswersAsAScanOfEveryEntry: the search reads the range of its rarest word and keeps the best page in a
// bounded heap; its pages, followed to the end, are the matches a scan of every entry finds, in R-ANS-058's order (the name's tier,
// the name, the package, the repository, the type) and last, marked as similar, the entries whose name holds a word like the text
// (Q-ANS-20240), for words that are common, rare, prefixes, absent, misspelled or several, with and without a
// project and at several page sizes. 240 entries of three packages in two projects, a fixed seed; under 100 ms.
func TestR_BAS_125_TheIndexedSearchAnswersAsAScanOfEveryEntry(t *testing.T) {
	r := newRig(t)
	r.main.SetPublic(public("acme/galaxy", "beta/galaxy"))
	pkgs := []pkg{
		{id: "pkg_D1", name: "acme.tools", repo: "acme/galaxy", versions: []string{"1.0.0"}},
		{id: "pkg_D2", name: "acme.net", repo: "acme/galaxy", versions: []string{"1.0.0"}},
		{id: "pkg_D3", name: "beta.base", repo: "beta/galaxy", versions: []string{"1.0.0"}},
	}
	r.publish(pkgs...)
	vocab := []string{"host", "hostname", "mount", "disk", "net", "network", "file", "files", "user", "group", "a", "is", "of", "zz9"}
	rnd := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // G404: a fixture, not a secret
	type entry struct {
		project, repository, pkg, typ, name string
		words                               []string
	}
	var all []entry
	for _, p := range pkgs {
		var rows [][4]string
		for i := range 80 {
			n := 1 + rnd.IntN(5)
			words := make([]string, n)
			for j := range words {
				words[j] = vocab[rnd.IntN(len(vocab))]
			}
			name := vocab[rnd.IntN(len(vocab))] + fmt.Sprintf("_%d", i)
			if i < 3 {
				name = "host" // equal names across types and packages: the tie-breaks of the order
			}
			typ := []string{"module", "lookup", "filter"}[i%3]
			rows = append(rows, [4]string{typ, name, "entry " + name, strings.Join(words, " ")})
			project, repository, _ := strings.Cut(p.repo, "/")
			all = append(all, entry{project, repository, p.name, typ, name, words})
		}
		r.main.PutDocument(vpath(p.id, "1.0.0", iface.CatalogueDocs), docTree(t, p.repo, rows...))
	}
	r.on(true, true)
	r.tick()

	// The scan: every entry whose every query word begins one of its words, sorted by the order of R-ANS-058; then those whose
	// name holds one of the words like the text, each with ~.
	names := make([]string, len(all))
	for i, e := range all {
		names[i] = e.name
	}
	vocabulary := textfold.NewVocabulary(names)
	held := func(project string) func(string) bool { // by a name of the search's project
		return func(w string) bool {
			return slices.ContainsFunc(all, func(e entry) bool { return (project == "" || e.project == project) && textfold.HasWord(e.name, w) })
		}
	}
	scan := func(text, project string) []string {
		words := strings.FieldsFunc(text, func(c rune) bool { return (c < 'a' || c > 'z') && (c < '0' || c > '9') })
		type ranked struct {
			tier int
			e    entry
		}
		var out []ranked
		for _, e := range all {
			if project != "" && e.project != project {
				continue
			}
			ok := true
			for _, w := range words {
				ok = ok && slices.ContainsFunc(e.words, func(x string) bool { return strings.HasPrefix(x, w) })
			}
			tier := 3
			switch {
			case !ok || len(words) == 0:
				like := slices.IndexFunc(vocabulary.Like(text, held(project)), func(w string) bool { return textfold.HasWord(e.name, w) })
				if like < 0 {
					continue
				}
				tier = 4 + like
			case e.name == text:
				tier = 0
			case strings.HasPrefix(e.name, text):
				tier = 1
			case strings.Contains(e.name, text):
				tier = 2
			}
			out = append(out, ranked{tier, e})
		}
		slices.SortStableFunc(out, func(a, b ranked) int {
			if a.tier != b.tier {
				return a.tier - b.tier
			}
			return strings.Compare(
				a.e.name+"\x00"+a.e.pkg+"\x00"+a.e.project+"/"+a.e.repository+"\x00"+a.e.typ,
				b.e.name+"\x00"+b.e.pkg+"\x00"+b.e.project+"/"+b.e.repository+"\x00"+b.e.typ)
		})
		keys := make([]string, len(out))
		for i, x := range out {
			keys[i] = x.e.typ + "/" + x.e.name + "@" + x.e.pkg
			if x.tier > 3 {
				keys[i] += "~"
			}
		}
		return keys
	}
	for _, text := range []string{"host", "ho", "zz9", "mount disk", "net", "files user", "absent", "a is", "hostname", "is", "hots", "netwokr", "flies", "hots is"} {
		for _, project := range []string{"", "acme", "beta"} {
			want := scan(text, project)
			for _, limit := range []int{1, 3, 7, 100} {
				var got []string
				after := ""
				for page := 0; ; page++ {
					p, err := r.cat.SearchDocs(catalogue.DocQuery{Q: text, Project: project, Limit: limit, After: after})
					if err != nil {
						t.Fatalf("%q in %q, limit %d: %v", text, project, limit, err)
					}
					if len(p.Items) > limit || (p.Next != "" && len(p.Items) != limit) {
						t.Fatalf("%q in %q, limit %d, page %d: %d hits, next %q", text, project, limit, page, len(p.Items), p.Next)
					}
					for _, h := range p.Items {
						key := h.Type + "/" + h.Name + "@" + h.Package
						if h.Similar {
							key += "~"
						}
						got = append(got, key)
					}
					if p.Next == "" {
						break
					}
					after = p.Next
				}
				if !slices.Equal(got, want) {
					t.Fatalf("%q in %q, limit %d:\n got  %v\n want %v", text, project, limit, got, want)
				}
			}
		}
	}
}

// TestR_BAS_125_AnEntryThatIsNotShownTakesNoPlaceAmongTheSimilarWords: the words a text with a slip follows are those of the entries the
// search shows, also while the index still holds those of a repository whose documentation is closed. Two packages, nine entries;
// milliseconds.
func TestR_BAS_125_AnEntryThatIsNotShownTakesNoPlaceAmongTheSimilarWords(t *testing.T) {
	r := newRig(t)
	both := public("acme/galaxy", "beta/galaxy")
	r.main.SetPublic(both)
	r.publish(
		pkg{id: "pkg_D1", name: "acme.tools", repo: "acme/galaxy", versions: []string{"1.0.0"}},
		pkg{id: "pkg_D2", name: "beta.base", repo: "beta/galaxy", versions: []string{"1.0.0"}},
	)
	var rows [][4]string
	for _, name := range []string{"plugan", "plugbn", "plugcn", "plugdn", "plugen", "plugfn", "pluggn", "plughn"} {
		rows = append(rows, [4]string{"module", name, "", name})
	}
	r.main.PutDocument(vpath("pkg_D1", "1.0.0", iface.CatalogueDocs), docTree(t, "acme/galaxy", rows...))
	r.main.PutDocument(vpath("pkg_D2", "1.0.0", iface.CatalogueDocs), docTree(t, "beta/galaxy", [4]string{"module", "plugin", "", "plugin"}))
	r.on(true, true)
	r.tick()
	closed := both
	closed.Repositories = slices.Clone(both.Repositories)
	for i := range closed.Repositories {
		if closed.Repositories[i].Name == "acme/galaxy" {
			closed.Repositories[i].Wiki = false
		}
	}
	r.main.SetPublic(closed)
	r.tick()
	p, err := r.cat.SearchDocs(catalogue.DocQuery{Q: "plugn"})
	if err != nil || len(p.Items) != 1 || p.Items[0].Name != "plugin" || !p.Items[0].Similar {
		t.Fatalf("beside eight words of entries that are not shown: %+v, %v", p, err)
	}
}

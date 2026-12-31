package catalogue

import (
	"cmp"
	"container/heap"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The documentation of the catalogue across packages (R-BAS-125; formats/ansible.md R-ANS-058 at the Bastion): the entries (modules,
// plugins, roles) of the documentation tree of every public package's newest version, searched as the main installation searches
// them, and listed for the sitemap. The index is built with the snapshot from the trees the replica holds, and reads no format: a
// package whose newest version has a tree is in it.

// DocHit is an entry of a public package's documentation in its newest version, in the main installation's shape of a hit of
// GET /api/v1/search/documentation (DocumentationHit, R-ANS-058).
type DocHit struct {
	Format    string `json:"format"`
	PackageID string `json:"packageId"`
	// Package is the package's name (a collection's full name), Version its newest version, the one its page opens on (R-UI-218).
	Package string `json:"package"`
	Version string `json:"version"`
	// Project and Repository name the repository the tree was read from.
	Project          string          `json:"project"`
	Repository       string          `json:"repository"`
	Type             string          `json:"type"`
	Name             string          `json:"name"`
	ShortDescription string          `json:"shortDescription"`
	Deprecation      json.RawMessage `json:"deprecation,omitempty"`
	// Similar marks an entry found only because its name holds a word like the text (Q-ANS-20240).
	Similar bool `json:"similar,omitempty"`

	// words are the entry's search words (the tree's searchWords, R-BAS-124), lower is its name folded (textfold.Fold, Q-HA-511).
	words []string
	lower string
}

// docEntry is an entry of a parsed tree: what a hit takes of it.
type docEntry struct {
	typ, name, short string
	words            []string
}

// docTree is a parsed documentation tree: the repository it was read from and its entries; or a parsed index of a Terraform provider's
// documentation (R-TF-023): the repository and names, the whole names of its resources and data sources, which the package search finds
// the provider by (Q-BAS-585).
type docTree struct {
	repository string
	entries    []docEntry
	names      map[string]bool
	// bytes is the memory the index holds for it (weigh).
	bytes int64
}

// The fixed part of what the index holds in memory of an entry (its parsed form, its hit and the hit's pointer), of a search word or a
// word of a name (its header, and its place in the sorted list of every word) and of a provider's name (its place in the map), for weigh, which adds the bytes
// of their texts.
const (
	docEntryBytes = 72 + 208 + 8
	docWordBytes  = 16 + 24
	docNameBytes  = 40
	// docTrigramBytes is a word's place in the list of one of its trigrams, one more than it has characters.
	docTrigramBytes = 4
)

// weigh estimates the memory the index holds for the tree, against bastion.gui.docs_index_max_bytes: a name is held twice, as it is and
// folded.
func (t *docTree) weigh() int64 {
	var n int64
	for _, e := range t.entries {
		n += docEntryBytes + int64(len(e.typ)+2*len(e.name)+len(e.short))
		for _, w := range e.words {
			n += docWordBytes + int64(len(w)) + 1
		}
		for _, w := range textfold.NameWords(textfold.Fold(e.name)) {
			n += docWordBytes + docTrigramBytes*int64(len(w)+1)
		}
	}
	for name := range t.names {
		n += docNameBytes + int64(len(name))
	}
	return n
}

// docIndex is the snapshot's index of the documentation: one tree per public package that has one, by the package's catalogue ID, as far
// as the bound admits them (Q-BAS-44960).
type docIndex struct {
	// trees are the SHA-256 of the trees by package, so two indexes of the same trees are the same; providers those of the providers'
	// indexes. Both name the packages left out too.
	trees     map[string]string
	providers map[string]string
	// left are the packages the bound left out, bytes the estimated memory of the others (docTree.weigh).
	left  map[string]bool
	bytes int64
	// named are the providers' parsed indexes by package (Q-BAS-585).
	named map[string]*docTree
	hits  []*DocHit
	// words are every search word of every hit, in byte order (then by hit): the hits a query word begins a word of are one range,
	// found by binary search, so a search reads the range of its rarest word instead of every hit.
	words []docWord
	// names are the words of every hit's name in the same order, and similar is their vocabulary: the similar rung reads the hits that hold
	// one of the words most like the text (Q-ANS-20240).
	names   []docWord
	similar *textfold.Vocabulary
}

// docWord is a search word, or a word of the name, of the hit at an index of docIndex.hits, or a word of the name of an entry of index.entries.
type docWord struct {
	word string
	hit  int32
}

// indexWords builds the sorted lists of the hits' search words, each word of a hit once, and of the words of their names.
func (x *docIndex) indexWords() {
	n := 0
	for _, h := range x.hits {
		n += len(h.words)
	}
	x.words = make([]docWord, 0, n)
	for i, h := range x.hits {
		for j, w := range h.words {
			if !slices.Contains(h.words[:j], w) {
				x.words = append(x.words, docWord{word: w, hit: int32(i)}) //nolint:gosec // G115: a snapshot holds far fewer hits
			}
		}
	}
	sortWords(x.words)
	x.names, x.similar = similarNames(len(x.hits), func(i int) string { return x.hits[i].lower })
}

// similarNames are the words of n folded names, sorted as docIndex.names, and their vocabulary: what the similar rung of a search reads.
func similarNames(n int, name func(i int) string) ([]docWord, *textfold.Vocabulary) {
	names := make([]string, n)
	var words []docWord
	for i := range names {
		names[i] = name(i)
		for _, w := range textfold.NameWords(names[i]) {
			words = append(words, docWord{word: w, hit: int32(i)}) //nolint:gosec // G115: a snapshot holds far fewer names
		}
	}
	sortWords(words)
	return slices.Clip(words), textfold.NewVocabulary(names)
}

func sortWords(words []docWord) {
	slices.SortFunc(words, func(a, b docWord) int {
		return cmp.Or(strings.Compare(a.word, b.word), cmp.Compare(a.hit, b.hit))
	})
}

// namedWith is the range of the names, of similarNames, that hold the whole word w.
func namedWith(names []docWord, w string) []docWord {
	lo, _ := slices.BinarySearchFunc(names, w, func(d docWord, w string) int { return strings.Compare(d.word, w) })
	rest := names[lo:]
	return rest[:sort.Search(len(rest), func(i int) bool { return rest[i].word != w })]
}

// prefixed is the range of words that begin with w.
func (x *docIndex) prefixed(w string) []docWord {
	lo := sort.Search(len(x.words), func(i int) bool { return x.words[i].word >= w })
	rest := x.words[lo:]
	return rest[:sort.Search(len(rest), func(i int) bool { return !strings.HasPrefix(rest[i].word, w) })]
}

// candidates are the hits, by index and each once, that some word of the entry begins with the query word of the smallest range: a
// superset of the matches, which hitMatches then decides.
func (x *docIndex) candidates(words []string) []int32 {
	var best []docWord
	for i, w := range words {
		r := x.prefixed(w)
		if i == 0 || len(r) < len(best) {
			best = r
		}
	}
	out := make([]int32, 0, len(best))
	for _, d := range best {
		out = append(out, d.hit)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// docSource is a document the index is built from: the documentation tree of a package's newest version, or a provider's index.
type docSource struct {
	id  string
	ref docRef
	// kind names it in the log, of is where the index keeps its SHA-256, parse reads it.
	kind  string
	of    map[string]string
	parse func([]byte) (*docTree, error)
}

// docsOf builds the documentation index of a snapshot from the trees of its packages' newest versions, reading only the trees the
// replica has not parsed before, and reuses the index of cur when the trees are the same. The packages with the smallest documents come
// first, until the next one would pass bastion.gui.docs_index_max_bytes: that one and the larger ones are left out, so the most packages
// are found (Q-BAS-44960). A tree that cannot be read is left out and fetched again by the next round; it fails nothing else.
func (c *Catalogue) docsOf(ctx context.Context, next, cur *snapshot, idx *index) *docIndex {
	out := &docIndex{trees: map[string]string{}, providers: map[string]string{}, named: map[string]*docTree{}, left: map[string]bool{}}
	if idx == nil {
		return out
	}
	var sources []docSource
	for _, e := range idx.entries {
		if e.LatestVersion == "" {
			continue
		}
		for _, d := range []struct {
			path  iface.CatalogueKind
			kind  string
			of    map[string]string
			parse func([]byte) (*docTree, error)
		}{
			{iface.CatalogueDocs, "documentation tree", out.trees, parseTree},
			{iface.CatalogueProviderDocs, "provider's documentation index", out.providers, parseProviderIndex},
		} {
			// A role of its own has a tree for its page; the search of the documentation covers collections (formats/ansible.md H-5114).
			if d.path == iface.CatalogueDocs && roleOfItsOwn(e) {
				continue
			}
			if r, ok := next.lookup(iface.CataloguePath{Kind: d.path, Package: e.ID, Version: e.LatestVersion}.String()); ok {
				d.of[e.ID] = r.sha
				sources = append(sources, docSource{id: e.ID, ref: r, kind: d.kind, of: d.of, parse: d.parse})
			}
		}
	}
	if cur != nil && cur.docIndex != nil && equalTrees(cur.docIndex.trees, out.trees) && equalTrees(cur.docIndex.providers, out.providers) {
		return cur.docIndex
	}
	trees := c.admit(ctx, out, sources)
	for _, e := range idx.entries {
		if t := trees[e.ID]; t != nil {
			out.addHits(e, t)
		}
	}
	out.indexWords()
	return out
}

// admit parses the sources the bound has room for, the smallest first, keeps their parsed form for the next index, and answers the trees
// by package; the providers' indexes go into out.named.
func (c *Catalogue) admit(ctx context.Context, out *docIndex, sources []docSource) map[string]*docTree {
	slices.SortStableFunc(sources, func(a, b docSource) int { return cmp.Compare(a.ref.size, b.ref.size) })
	trees, parsed := map[string]*docTree{}, map[string]*docTree{}
	for i, d := range sources {
		t, err := c.parsed(ctx, d.ref, d.parse)
		if err != nil {
			c.log.Warn("a document of the public catalogue's documentation cannot be read; it is fetched again", "document", d.kind, "package", d.id, "error", err)
			c.lost(d.ref.name)
			delete(d.of, d.id)
			continue
		}
		if out.bytes+t.bytes > c.o.DocsIndexMaxBytes {
			for _, l := range sources[i:] {
				out.left[l.id] = true
			}
			c.log.Warn("the index of the public catalogue's documentation is at its bound: the documentation search and the sitemap miss the packages with the largest documentation",
				"maxBytes", c.o.DocsIndexMaxBytes, "bytes", out.bytes, "packagesLeftOut", len(out.left), "setting", "bastion.gui.docs_index_max_bytes")
			break
		}
		out.bytes += t.bytes
		parsed[d.ref.sha] = t
		if t.names != nil {
			out.named[d.id] = t
		} else {
			trees[d.id] = t
		}
	}
	c.trees = parsed
	return trees
}

// addHits adds the entries of a package's tree.
func (x *docIndex) addHits(e *Entry, t *docTree) {
	project, repository, _ := strings.Cut(t.repository, "/")
	var deprecation json.RawMessage
	var s struct {
		Deprecation json.RawMessage `json:"deprecation"`
	}
	if json.Unmarshal(e.Summary, &s) == nil && len(s.Deprecation) > 0 && string(s.Deprecation) != "null" {
		deprecation = s.Deprecation
	}
	for _, en := range t.entries {
		x.hits = append(x.hits, &DocHit{
			Format: e.Format, PackageID: e.ID, Package: e.Name, Version: e.LatestVersion, Project: project, Repository: repository,
			Type: en.typ, Name: en.name, ShortDescription: en.short, Deprecation: deprecation,
			words: en.words, lower: textfold.Fold(en.name),
		})
	}
}

// roleOfItsOwn reports whether the package is a role an Ansible Galaxy remote read (formats/ansible.md R-ANS-056), and no collection.
func roleOfItsOwn(e *Entry) bool { return e.Format == "ansible" && strings.HasPrefix(e.Key, "role/") }

// parsed is the document of r parsed by parse: the replica's parse of the same bytes when it holds one, else read from the store and
// verified.
func (c *Catalogue) parsed(ctx context.Context, r docRef, parse func([]byte) (*docTree, error)) (*docTree, error) {
	if t, ok := c.trees[r.sha]; ok {
		return t, nil
	}
	gz, err := c.o.Store.GetCatalogueDocument(ctx, r.sha, maxDocGzip)
	if err != nil {
		return nil, err
	}
	raw, err := open(gz, r.sha, r.size)
	if err != nil {
		return nil, err
	}
	t, err := parse(raw)
	if err != nil {
		return nil, err
	}
	t.bytes = t.weigh()
	return t, nil
}

// parseProviderIndex reads a Terraform provider's documentation index in the main installation's shape (GET …/provider-docs,
// formats/terraform.md R-TF-023): the repository and the names of its resources and data sources, the pages the main installation's
// package search finds a provider by (Q-TF-82).
func parseProviderIndex(raw []byte) (*docTree, error) {
	var ix struct {
		Repository string `json:"repository"`
		Groups     []struct {
			Kind          string `json:"kind"`
			Subcategories []struct {
				Entries []struct {
					Name string `json:"name"`
				} `json:"entries"`
			} `json:"subcategories"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(raw, &ix); err != nil {
		return nil, fmt.Errorf("a provider's documentation index does not decode: %w", err)
	}
	out := &docTree{repository: ix.Repository, names: map[string]bool{}}
	for _, g := range ix.Groups {
		if g.Kind != "resources" && g.Kind != "data-sources" {
			continue
		}
		for _, sub := range g.Subcategories {
			for _, e := range sub.Entries {
				if e.Name != "" {
					out.names[e.Name] = true
				}
			}
		}
	}
	return out, nil
}

// namedBy reports whether the package search finds the entry by the documentation of its newest version alone (Q-BAS-585, R-API-029's
// wiki match): q, trimmed and in lower case, is the whole name of a resource or a data source of the provider's index, docs is on and
// the repository the index was read from is public with a public wiki. The main installation compares the text in lower case with the
// stored names, so a name with a capital letter is found by neither.
func (s *snapshot) namedBy(e *Entry, q string) bool {
	if !s.docs || q == "" || s.docIndex == nil {
		return false
	}
	t := s.docIndex.named[e.ID]
	if t == nil || !t.names[q] {
		return false
	}
	r, ok := s.repos[t.repository]
	return ok && r.Wiki
}

func equalTrees(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// parseTree reads a documentation tree in the main installation's shape (GET …/docs, R-ANS-036) with the catalogue's searchWords.
func parseTree(raw []byte) (*docTree, error) {
	var t struct {
		Repository string `json:"repository"`
		Groups     []struct {
			Types []struct {
				Entries []struct {
					Type             string `json:"type"`
					Name             string `json:"name"`
					ShortDescription string `json:"shortDescription"`
					SearchWords      string `json:"searchWords"`
				} `json:"entries"`
			} `json:"types"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("a documentation tree does not decode: %w", err)
	}
	out := &docTree{repository: t.Repository}
	for _, g := range t.Groups {
		for _, ty := range g.Types {
			for _, e := range ty.Entries {
				out.entries = append(out.entries, docEntry{typ: e.Type, name: e.Name, short: e.ShortDescription, words: strings.Fields(e.SearchWords)})
			}
		}
	}
	return out, nil
}

// DocQuery is a search of the documentation across packages (R-BAS-125, R-ANS-058): Q the text, of 2 to 100 characters after its
// control characters are taken out; Project a filter; After the Next of the page before; Limit 50 by default, at most 100.
type DocQuery struct {
	Q       string
	Project string
	After   string
	Limit   int
}

// DocPage is one page of hits: Next is the cursor of the following page, "" for the last.
type DocPage struct {
	Items []DocHit
	Next  string
}

// The bounds of the text of a search across packages: the main installation's (R-ANS-058).
const (
	docTextMin = 2
	docTextMax = 100
)

// docText is the text of a search as the main installation reads it: white space a space, control characters taken out, trimmed, in
// lower case; ok is false outside the bounds.
func docText(raw string) (string, bool) {
	text := strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, raw))
	if n := utf8.RuneCountInString(text); n < docTextMin || n > docTextMax {
		return "", false
	}
	return strings.Join(strings.Fields(textfold.Fold(text)), " "), true
}

// docWords are the words of a text the search matches: the folded words of the main installation's search (textfold.Words, Q-HA-511).
func docWords(text string) []string { return textfold.Words(text) }

// hitMatches reports whether every word begins a word of the entry's search words (the vector's prefix match).
func (h *DocHit) hitMatches(words []string) bool {
	for _, w := range words {
		found := false
		for _, x := range h.words {
			if strings.HasPrefix(x, w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// docTierSimilar is the tier of a name with the word most like the text; one with the next word is a tier further down.
const docTierSimilar = 4

// tier ranks the entry's name against the text: 0 equal, 1 starts with it, 2 holds it, 3 a match of the words elsewhere.
func (h *DocHit) tier(text string) int {
	switch {
	case h.lower == text:
		return 0
	case strings.HasPrefix(h.lower, text):
		return 1
	case strings.Contains(h.lower, text):
		return 2
	}
	return 3
}

// docKey is a hit's place in the order: the tier, the entry's name, the collection, the repository and the type.
type docKey struct {
	T int    `json:"t"`
	N string `json:"n"`
	P string `json:"p"`
	R string `json:"r"`
	Y string `json:"y"`
}

func (k docKey) less(o docKey) bool {
	if k.T != o.T {
		return k.T < o.T
	}
	for _, c := range [][2]string{{k.N, o.N}, {k.P, o.P}, {k.R, o.R}, {k.Y, o.Y}} {
		if c[0] != c[1] {
			return c[0] < c[1]
		}
	}
	return false
}

// visibleHit reports whether the snapshot shows the hit: docs is on and the repository its tree was read from is public with a
// public wiki (R-BAS-112, R-AUTHZ-034), and its package is public.
func (s *snapshot) visibleHit(h *DocHit) bool {
	if !s.docs {
		return false
	}
	r, ok := s.repos[h.Project+"/"+h.Repository]
	return ok && r.Wiki && s.entry(h.PackageID) != nil
}

// SearchDocs implements [Reader]: the entries of the newest version of every public package with documentation whose every word
// begins a word of the entry's search words, the best first (R-ANS-058's order), then those whose name holds a word like the text, a page at a time. A text the search does not take
// is [ErrQuery]; a text without a letter or a digit finds nothing.
func (c *Catalogue) SearchDocs(q DocQuery) (DocPage, error) {
	s, err := c.served()
	if err != nil {
		return DocPage{}, err
	}
	limit, err := pageLimit(q.Limit)
	if err != nil {
		return DocPage{}, err
	}
	text, ok := docText(q.Q)
	if !ok {
		return DocPage{}, fmt.Errorf("%w: the text holds %d to %d characters", ErrQuery, docTextMin, docTextMax)
	}
	var from *docKey
	if q.After != "" {
		raw, err := base64.RawURLEncoding.DecodeString(q.After)
		var k docKey
		if err != nil || json.Unmarshal(raw, &k) != nil {
			return DocPage{}, fmt.Errorf("%w: the cursor", ErrQuery)
		}
		from = &k
	}
	words := docWords(text)
	page := DocPage{Items: []DocHit{}}
	if len(words) == 0 || s.docIndex == nil {
		return page, nil
	}
	best := &docBest{from: from, most: limit + 1}
	x := s.docIndex
	shown := func(h *DocHit) bool { return (q.Project == "" || h.Project == q.Project) && s.visibleHit(h) }
	for _, i := range x.candidates(words) {
		if h := x.hits[i]; shown(h) && h.hitMatches(words) {
			best.take(h, h.tier(text), i)
		}
	}
	if !best.full() {
		// The page has room: the entries with a name like the text, those of the most similar word first (Q-ANS-20240).
		similar := x.similar.Like(text, func(w string) bool {
			return slices.ContainsFunc(namedWith(x.names, w), func(d docWord) bool { return shown(x.hits[d.hit]) })
		})
		for place, w := range similar {
			for _, d := range namedWith(x.names, w) {
				h := x.hits[d.hit]
				above := slices.ContainsFunc(similar[:place], func(o string) bool { return textfold.HasWord(h.lower, o) })
				if !above && shown(h) && !h.hitMatches(words) {
					best.take(h, docTierSimilar+place, d.hit)
				}
			}
			if best.full() {
				break // the names with the next word come after these
			}
		}
	}
	hits := best.sorted()
	for i, h := range hits {
		if i == limit {
			b, _ := json.Marshal(hits[i-1].k)
			page.Next = base64.RawURLEncoding.EncodeToString(b)
			break
		}
		item := *h.h
		item.Similar = h.k.T >= docTierSimilar
		page.Items = append(page.Items, item)
	}
	return page, nil
}

// docRanked is a match with its place in the order; i, its index in the index, breaks a tie of two equal keys.
type docRanked struct {
	h *DocHit
	k docKey
	i int32
}

func (a docRanked) before(b docRanked) bool {
	if a.k.less(b.k) {
		return true
	}
	return !b.k.less(a.k) && a.i < b.i
}

// docBest are the best hits after a cursor, at most most of them, in a heap whose top is the worst: one more than a page holds says whether
// another follows, and a common word costs the selection, not a sort of every match.
type docBest struct {
	from *docKey
	most int
	heap docHeap
}

func (b *docBest) full() bool { return len(b.heap) >= b.most }

// take adds a match on a tier; i is its index in the index.
func (b *docBest) take(h *DocHit, tier int, i int32) {
	k := docKey{T: tier, N: h.Name, P: h.Package, R: h.Project + "/" + h.Repository, Y: h.Type}
	if b.from != nil && !b.from.less(k) {
		return
	}
	e := docRanked{h: h, k: k, i: i}
	switch {
	case !b.full():
		heap.Push(&b.heap, e)
	case e.before(b.heap[0]):
		b.heap[0] = e
		heap.Fix(&b.heap, 0)
	}
}

// sorted are the hits, the best first.
func (b *docBest) sorted() []docRanked {
	slices.SortFunc(b.heap, func(x, y docRanked) int {
		if x.before(y) {
			return -1
		}
		return 1
	})
	return b.heap
}

// docHeap is a heap of matches whose top is the last in the order.
type docHeap []docRanked

func (h docHeap) Len() int           { return len(h) }
func (h docHeap) Less(i, j int) bool { return h[j].before(h[i]) }
func (h docHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *docHeap) Push(x any)        { *h = append(*h, x.(docRanked)) } //nolint:forcetypeassert // only docRanked is pushed
func (h *docHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// DocEntries implements [Reader]: every entry the documentation search could find, in the order of their packages and their tree,
// for the sitemap (W-35's B.11: the newest version's entries while docs is on). Nothing while docs is off.
func (c *Catalogue) DocEntries() ([]DocHit, error) {
	s, err := c.served()
	if err != nil {
		return nil, err
	}
	out := []DocHit{}
	if s.docIndex == nil {
		return out, nil
	}
	for _, h := range s.docIndex.hits {
		if s.visibleHit(h) {
			out = append(out, *h)
		}
	}
	return out, nil
}

// Doc is the hit's page below its package's address: the value of the query parameter doc (R-ANS-049).
func (h DocHit) Doc() string { return h.Type + "/" + h.Name }

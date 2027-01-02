package ansible

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// answering is an upstream whose stored documents and answers of a request are those of its maps, by a part of the path.
type answering struct {
	*documents
	docs, gets map[string][]byte
}

func (a answering) of(m map[string][]byte, path string) ([]byte, bool) {
	for part, doc := range m {
		if strings.Contains(path, part) {
			return doc, true
		}
	}
	return nil, false
}

func (a answering) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	doc, ok := a.of(a.docs, path)
	return doc, ok, nil
}

func (a answering) Get(_ context.Context, u *url.URL, _ string, _ int64) (*discover.Response, error) {
	doc, ok := a.of(a.gets, u.Path)
	if !ok {
		return &discover.Response{Status: 404}, nil
	}
	return &discover.Response{Status: 200, Body: doc}, nil
}

// TestR_ANS_031_AnUpstreamsDocumentIsCountedBeforeItIsBuilt: every document an upstream sends is read up to the number of values of the
// format, wherever it is read: a fill, the catalogue, a mirror's pass. One past it is 502 before anything of it is built, with the mark of
// Quader's bound, which a failed download names (remote-curation.md R-CUR-034); at the bound it is read. The bound is lowered to 100.
// Unit tier, documents of below 1 KB.
func TestR_ANS_031_AnUpstreamsDocumentIsCountedBeforeItIsBuilt(t *testing.T) {
	defer func(l untrusted.Limits) { galaxydoc.DocumentLimits = l }(galaxydoc.DocumentLimits)
	galaxydoc.DocumentLimits.JSONMembers = 100

	ctx, cat := context.Background(), remoteAdapter{f: New()}
	root := []byte(`{"available_versions":{"v3":"v3/","v1":"v1/"}}`)
	with := func(path string, doc []byte) answering { // the catalogue reads doc at path, a document of the remote
		return answering{docs: map[string][]byte{
			path: doc, RootDocument: root,
			VersionsDocumentPath("acme", "tools"): []byte(`{"meta":{"count":1},"links":{"next":null},"data":[{"version":"1.0.0"}]}`),
		}}
	}
	asked := func(path string, doc []byte) answering { // the same of a document it asks the upstream for
		u := with("none", nil)
		u.gets = map[string][]byte{path: doc}
		return u
	}
	lookup := func(u answering) error {
		_, err := cat.Package(ctx, u, "acme.tools", discover.VersionsRequest{Limit: 10})
		return err
	}
	for _, c := range []struct {
		what, members string
		read          func(doc []byte) error
	}{
		{"a role lookup", `"results":[]`, func(doc []byte) error {
			_, err := renderRoleLookup(doc, "https://t/", "a", "b", keepEveryRole, false)
			return err
		}},
		{"the facts of a lookup's roles", `"results":[]`, func(doc []byte) error { _, err := parseRoleFacts(doc); return err }},
		{"a role's version list", `"results":[]`, func(doc []byte) error {
			_, err := parseRoleVersions(doc, func(string) bool { return true })
			return err
		}},
		{"a role search", `"results":[]`, func(doc []byte) error {
			_, err := renderRoleSearch(doc, "https://t/", url.Values{}, keepEveryRole, false)
			return err
		}},
		{"a role's content", `"readme":""`, func(doc []byte) error { _, err := parseRoleContent(doc); return err }},
		{"an API root", `"available_versions":{"v3":"v3/"}`, func(doc []byte) error { _, err := parseDiscovery(doc); return err }},
		{"a collection document", `"namespace":"a","name":"b"`, func(doc []byte) error { _, err := parseUpstreamCollection(doc); return err }},
		{"a version list", `"meta":{"count":0},"data":[]`, func(doc []byte) error { _, err := parsePage(doc); return err }},
		{
			"a version document", `"namespace":{"name":"a"},"name":"b","version":"1.0.0","download_url":"/x","artifact":{"sha256":"` + strings.Repeat("a", 64) + `"}`,
			func(doc []byte) error { _, _, err := galaxydoc.ParseUpstreamVersion(doc); return err },
		},
		{"a documentation document", `"docs_blob":{}`, func(doc []byte) error { _, err := galaxydoc.ParseUpstreamDocs(doc); return err }},
		{"a page of the mirror's index", `"meta":{"count":0},"data":[]`, func(doc []byte) error {
			_, _, err := indexPage(ctx, asked("collections", doc), &discovery{v3: "v3/"}, 0)
			return err
		}},
		{"a page of the search", `"meta":{"count":0},"data":[]`, func(doc []byte) error {
			_, err := cat.Search(ctx, asked("search/collection-versions", doc), discover.SearchQuery{Text: "x"})
			return err
		}},
		{"the collection document of a lookup", `"deprecated":true`, func(doc []byte) error {
			return lookup(with(CollectionDocumentPath("acme", "tools"), doc))
		}},
		{"the highest version of a lookup", `"signatures":[]`, func(doc []byte) error {
			u := with(VersionDocumentPath("acme", "tools", "1.0.0"), doc)
			u.docs[CollectionDocumentPath("acme", "tools")] = []byte(`{"highest_version":{"version":"1.0.0"}}`)
			return lookup(u)
		}},
		{"the collection document of a README", `"highest_version":null`, func(doc []byte) error {
			_, err := cat.Readme(ctx, with(CollectionDocumentPath("acme", "tools"), doc), "acme.tools", "")
			return err
		}},
		{"the documentation of a README", `"docs_blob":{}`, func(doc []byte) error {
			_, err := cat.Readme(ctx, with(DocsDocumentPath("acme", "tools", "1.0.0"), doc), "acme.tools", "1.0.0")
			return err
		}},
		{"the version list of a role's lookup", `"results":[]`, func(doc []byte) error {
			_, _, err := catalogueRoleVersions(ctx, with(RoleVersionsDocumentPath("7"), doc), "7")
			return err
		}},
		{"the role document of a role's lookup", `"id":7`, func(doc []byte) error {
			_, _, err := roleByID(ctx, asked("roles/7", doc), "7")
			return err
		}},
		{"the lookup of a role's name", `"results":[]`, func(doc []byte) error {
			_, _, err := roleByName(ctx, with(RoleLookupDocument, doc), "acme.web", discover.VersionsRequest{Limit: 10})
			return err
		}},
	} {
		if err := c.read(filled(c.members, 100)); err != nil {
			t.Errorf("%s at the bound: %v", c.what, err)
		}
		err := c.read(filled(c.members, 101))
		e, _ := errs.As(err)
		b, ok := errs.BoundIs(err, errs.BoundUpstreamDocumentValues)
		if e == nil || e.Kind != errs.UpstreamFailed && e.Kind != errs.TooLarge || !ok || b.Limit != 100 || b.Value != 101 {
			t.Errorf("%s past the bound: %v, the bound %+v (%t)", c.what, err, b, ok)
		}
	}
}

// filled is a JSON object of members and of small numbers, of n values in all as the shared reader counts them.
func filled(members string, n int) []byte {
	for i := 1; ; i++ {
		doc := []byte(`{` + members + `,"filler":[0` + strings.Repeat(",0", i) + `]}`)
		if untrusted.CheckJSON(doc, untrusted.Limits{JSONMembers: n}) == nil && untrusted.CheckJSON(doc, untrusted.Limits{JSONMembers: n - 1}) != nil {
			return doc
		}
	}
}

// TestR_ANS_031_ABoundOfAnUpstreamsDocumentIsNamed: a document larger than Quader holds in memory, a version list longer than a remote
// reads, a documentation of more entries than a version keeps and a role's README above its size each name their own bound; a document
// that is no JSON names none. Unit tier, 16 MiB of zeros once, else below 200 KB.
func TestR_ANS_031_ABoundOfAnUpstreamsDocumentIsNamed(t *testing.T) {
	big := make([]byte, MaxDocumentBytes+1)
	contents := `{"docs_blob":{"contents":[` + strings.Repeat("0,", rows.MaxDocEntriesPerVersion) + `0]}}`
	readme, _ := json.Marshal(map[string]string{"readme_html": strings.Repeat("x", rows.MaxRoleReadmeBytes+1)}) //nolint:errcheck // a map of strings
	content := func(doc []byte) error { _, err := parseRoleContent(doc); return err }
	docs := func(doc []byte) error { _, err := galaxydoc.ParseUpstreamDocs(doc); return err }
	list := func(doc []byte) error { _, err := parsePage(doc); return err }
	for _, c := range []struct {
		what  string
		read  func([]byte) error
		doc   []byte
		key   errs.BoundKey
		limit int64
	}{
		{"a large role's content", content, big, errs.BoundUpstreamDocumentBytes, MaxDocumentBytes},
		{"a large documentation document", docs, big, errs.BoundUpstreamDocumentBytes, MaxDocumentBytes},
		{"a long documentation", docs, []byte(contents), errs.BoundUpstreamListEntries, rows.MaxDocEntriesPerVersion},
		{"a long version list", list, []byte(`{"meta":{"count":51201},"data":[]}`), errs.BoundUpstreamListEntries, MaxListVersions},
		{"a large README", content, readme, errs.BoundUpstreamEntryBytes, rows.MaxRoleReadmeBytes},
	} {
		if b, ok := errs.BoundIs(c.read(c.doc), c.key); !ok || b.Limit != c.limit || b.Value != c.limit+1 {
			t.Errorf("%s: the bound %+v (%t), want %s at %d", c.what, b, ok, c.key, c.limit)
		}
	}
	for what, read := range map[string]func([]byte) error{"a role's content": content, "a documentation document": docs, "a version list": list} {
		if err := read([]byte(`{`)); err == nil || galaxydoc.Crossed(err) != nil {
			t.Errorf("%s that is no JSON: %v, want a refusal without a bound", what, err)
		}
	}
}

// partOf is the reason of a function that reads a member of a document galaxydoc.Decode has read.
const partOf = "a member of a document Decode read"

// ownDocuments are the functions that read JSON themselves, each with what it reads: anything but a whole document of an upstream.
var ownDocuments = map[string]string{
	"galaxydoc/decode.go decode": "every document of an upstream",

	"catalogue.go Search":                         partOf,
	"catalogue.go Children":                       partOf,
	"paths.go roleIDIn":                           partOf,
	"paths.go UnmarshalJSON":                      partOf,
	"remote_docs.go parseRoleVersions":            partOf,
	"remote_docs.go renderRoleLookup":             partOf,
	"remote_docs.go renderRolePage":               partOf,
	"role_search.go renderRoleSearch":             partOf,
	"role_search.go keptCount":                    partOf,
	"roles.go roleFacts":                          partOf,
	"roles.go roleWords":                          partOf,
	"signatures.go Detect":                        partOf,
	"galaxydoc/docs.go ParseUpstreamDocs":         partOf,
	"galaxydoc/docs.go addContents":               partOf,
	"galaxydoc/docs.go upstreamEntry":             partOf,
	"galaxydoc/docs.go examples":                  partOf,
	"galaxydoc/docs.go namesOf":                   partOf,
	"galaxydoc/galaxydoc.go ParseUpstreamVersion": partOf,

	"deprecation.go readDeprecated":         "the body of a client's request",
	"hub.go ReadExchange":                   "the answer of a token service, as short as the engine reads one",
	"hub.go memberSettings":                 "the settings of the repository",
	"settings.go SettingsOf":                "the settings of the repository",
	"mirror.go offsetCursor":                "a cursor of Quader's own",
	"import_warnings.go namesLicence":       "the metadata of an upload, which its reader checked",
	"view.go describe":                      "the metadata Quader stored of a version",
	"galaxydoc/galaxydoc.go RenderVersion":  "the metadata Quader stored of a version",
	"virtual.go decodeList":                 "a list Quader merged",
	"handlers_virtual.go virtualCollection": "a document Quader merged",
	"virtual_roles.go rewriteRoleFind":      "the answer of a member, which Quader rendered",
}

// TestR_ANS_031_OneFunctionReadsAnUpstreamsDocument: encoding/json is called by the functions of ownDocuments alone, so a new reader of an
// upstream's document takes galaxydoc.Decode, which counts it first. Unit tier, the sources of two packages.
func TestR_ANS_031_OneFunctionReadsAnUpstreamsDocument(t *testing.T) {
	seen := map[string]bool{}
	for _, dir := range []string{".", "galaxydoc"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			src, err := os.ReadFile(file) //nolint:gosec // the package's own sources
			if err != nil {
				t.Fatal(err)
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || !decodesJSON(fn) {
					continue
				}
				at := filepath.ToSlash(file) + " " + fn.Name.Name
				seen[at] = true
				if ownDocuments[at] == "" {
					t.Errorf("%s decodes JSON itself: read an upstream's document with galaxydoc.Decode, or name what it reads in ownDocuments", at)
				}
			}
		}
	}
	for at := range ownDocuments {
		if !seen[at] {
			t.Errorf("ownDocuments names %s, which decodes nothing", at)
		}
	}
}

// decodesJSON reports whether fn calls a reader of encoding/json or the shared one.
func decodesJSON(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			from, _ := s.X.(*ast.Ident)
			found = found || from != nil && (from.Name == "json" || from.Name == "untrusted") &&
				slices.Contains([]string{"Unmarshal", "NewDecoder", "UnmarshalJSON", "DecodeJSON", "ReadListing"}, s.Sel.Name)
		}
		return !found
	})
	return found
}

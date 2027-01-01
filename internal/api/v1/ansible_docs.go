package v1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/virtual"
)

// The documentation operations of the screens (R-ANS-036, R-UI-060 to R-UI-064, Q-API-260 to Q-API-269): the tree, one entry and one file
// of the documentation of a package version. Each is declared wiki content in the document (x-quader-part: wiki, [Operation.Part]) and
// reads rows only, never an upstream.

// The bounds of the operations (R-ANS-036).
const (
	maxDocDepth      = 12
	maxQueryTerms    = rows.MaxDocSearchTerms
	maxQueryTermRune = rows.MaxDocSearchTermLength
)

// docsRead is a documentation read resolved to one repository.
type docsRead struct {
	ps   PackageServices
	st   AnsibleStore
	ctx  context.Context //nolint:containedctx // the request's context, carrying the holder of its index
	name string
	// role is the display name of a role of its own, whose documentation is its one entry (R-ANS-056); "" for a collection.
	role string
	ver  string
	repo repository.Repository
	// asked is the repository the caller named, nil for none; an answer on an endpoint with exposure rules names it (repoName).
	asked *gen.DocRepository
	state rows.DocState
	// others are the further repositories that hold the version and whose wiki the caller may read, local before remote: one of them may
	// keep the changelog repo does not (R-ANS-053). None for a read that names its repository.
	others []repository.Repository
	// collections is the lookup of the references to other collections (R-ANS-048), nil where none links (a Bastion's catalogue).
	collections func(collection string) (project string, ok bool)
	// fragments merges the fragments of other collections into an entry (R-ANS-063), nil where none is merged: an upstream's
	// documentation, which has them, and a Bastion's catalogue.
	fragments *docgen.Foreign
}

// DocsReadCounter counts a documentation operation by the outcome of its error (R-ANS-045).
type DocsReadCounter interface {
	Read(operation string, err error)
}

// The operation label of each documentation operation in quader_ansible_docs_read_total.
const (
	docsReadTree  = "docs_tree"
	docsReadEntry = "docs_entry"
	docsReadFile  = "docs_file"
)

// countDocsRead counts one documentation operation.
func (s *Server) countDocsRead(operation string, err error) {
	if s.o.AnsibleDocsReads != nil {
		s.o.AnsibleDocsReads.Read(operation, err)
	}
}

// isRolePackage reports whether an Ansible Galaxy package is a role a remote read, role/<id> (formats/ansible.md R-ANS-056).
func isRolePackage(name string) bool { return strings.HasPrefix(name, "role/") }

// fullName is the name an entry's page is titled by: the collection's with the entry's, and a role of its own by its owner and name.
func (d *docsRead) fullName(entry string) string {
	if d.role != "" {
		return d.role
	}
	return d.name + "." + entry
}

func docsNotFound() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
}

// resolveDocs finds the repository a documentation read is answered from (R-ANS-036): the one named by repository, a virtual one resolved to the
// first of its members, in the order of the tiers, that holds the version and whose wiki the caller may read (Q-ANS-5391); or, without repository, the
// first repository that holds the version, local before remote, with a state other than none. A version the caller cannot see, a repository
// that does not hold it, a format other than Ansible Galaxy and a repository whose wiki the caller may not read are all the same 404.
func (s *Server) resolveDocs(r *http.Request, id gen.PackageId, version gen.PackageVersionPath, repoParam *gen.DocRepository) (*docsRead, error) {
	ps, err := s.packageServices()
	if err != nil {
		return nil, err
	}
	st := s.o.Ansible
	if st == nil {
		return nil, unavailable("The Ansible Galaxy documentation")
	}
	format, name, ok := view.ParseID(id)
	if !ok || format != "ansible" {
		return nil, docsNotFound()
	}
	ctx, scopeOf, err := s.packageScopes(r, ps)
	if err != nil {
		return nil, err
	}
	sc, err := scopeOf(view.ScopeRequest{Formats: []string{format}, ExactName: name})
	if err != nil {
		return nil, err
	}
	d, found, err := ps.View.Version(ctx, sc, format, name, version)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, docsNotFound()
	}
	held := map[qname.Repo]string{}
	for _, e := range d.Repositories {
		held[e.Repo] = e.Class
	}
	cands, err := s.docsCandidates(ctx, ps, held, repoParam, name, version)
	if err != nil {
		return nil, err
	}
	mayRead := func(c repository.Repository) bool { return sc.MayReadWiki(c.Name, name, version) }
	repo, state, err := docsHolder(ctx, st, cands, repoParam != nil, name, version, mayRead)
	if err != nil {
		return nil, err
	}
	out := s.docsReadOf(ctx, ps, scopeOf, name, version, repo, state, held)
	out.asked = repoParam
	if repoParam == nil {
		out.others = slices.DeleteFunc(cands, func(c repository.Repository) bool { return c.Name == repo.Name || !mayRead(c) })
	}
	if isRolePackage(name) {
		out.role = d.Name
	}
	return out, nil
}

// docsHolder picks the candidate whose documentation is read, with its state. mayRead asks the wiki of the repository the documentation
// would come from (R-ANS-037, R-API-058): the caller's read scope decides, without an audit event. With named the caller asks for one
// repository: the first readable candidate is read whatever its documentation, for it is the member an install takes the version from and a
// later one may hold other bytes under the number (R-ANS-041, Q-ANS-5391). Otherwise the first readable candidate with documentation is
// read, and without one the first readable.
func docsHolder(ctx context.Context, st AnsibleStore, cands []repository.Repository, named bool, name, version string,
	mayRead func(repository.Repository) bool,
) (repository.Repository, rows.DocState, error) {
	var first *repository.Repository
	for i := range cands {
		c := &cands[i]
		if !mayRead(*c) {
			continue
		}
		state, err := st.DocState(ctx, c.NumericID(), name, version)
		if err != nil {
			return repository.Repository{}, rows.DocState{}, err
		}
		if named || state.State != rows.DocNone {
			return *c, state, nil
		}
		if first == nil {
			first = c
		}
	}
	if first == nil {
		return repository.Repository{}, rows.DocState{}, docsNotFound()
	}
	return *first, rows.DocState{State: rows.DocNone}, nil
}

// maxCollectionLookups is how many other collections the references of one entry are looked up for (R-ANS-048); a reference to a further
// one stays code. Each lookup is a scope and a package read.
const maxCollectionLookups = 16

// docsReadOf is the read of the version in repo; held are the repositories the caller is shown the version in, with their classes.
func (s *Server) docsReadOf(ctx context.Context, ps PackageServices, scopeOf func(view.ScopeRequest) (view.Scope, error), name, version string,
	repo repository.Repository, state rows.DocState, held map[qname.Repo]string,
) *docsRead {
	d := &docsRead{ps: ps, st: s.o.Ansible, ctx: ctx, name: name, ver: version, repo: repo, state: state}
	// A Bastion's catalogue keeps the pages it renders for its anonymous readers: the main installation's projects are no address
	// there (bastion.md R-BAS-124), so a reference to another collection stays code. It renews a page by the rows of the version alone, so
	// what another collection adds to it would go stale: no fragment of one is merged there (Q-ANS-9940).
	if httpcaller.BastionFrom(ctx) != "" {
		return d
	}
	d.collections = collectionLookup(ctx, ps, scopeOf, repo.Name.Project)
	if state.Source == rows.DocSourceGenerated && !isRolePackage(name) {
		f := foreignDocs{ps: ps, st: d.st, scopeOf: scopeOf, repo: repo, name: name, ver: version}
		for n, class := range held {
			if class == string(repository.Virtual) {
				f.virtuals = append(f.virtuals, n)
			}
		}
		d.fragments = docgen.NewForeign(ctx, name, func(coll string) (*docgen.Holding, error) { return f.hold(ctx, coll) })
	}
	return d
}

// collectionLookup finds the page of another collection a reference of the documentation names (R-ANS-048): the project of a
// repository that holds a version of it the caller may read, the project of the documentation's own repository first, else the first
// by the order of the package view (local, remote, virtual, each by name). Each collection is looked up once per request, at most
// maxCollectionLookups of them; a failed lookup is no link.
func collectionLookup(ctx context.Context, ps PackageServices, scopeOf func(view.ScopeRequest) (view.Scope, error), own string,
) func(string) (string, bool) {
	type found struct {
		project string
		ok      bool
	}
	seen := map[string]found{}
	return func(coll string) (string, bool) {
		if f, done := seen[coll]; done {
			return f.project, f.ok
		}
		if len(seen) >= maxCollectionLookups {
			return "", false
		}
		f := found{}
		if sc, err := scopeOf(view.ScopeRequest{Formats: []string{"ansible"}, ExactName: coll}); err == nil {
			if p, held, err := ps.View.Package(ctx, sc, "ansible", coll); err == nil && held && len(p.Repositories) > 0 {
				f = found{project: p.Repositories[0].Project, ok: true}
				for _, r := range p.Repositories {
					if r.Project == own {
						f.project = own
					}
				}
			}
		}
		seen[coll] = f
		return f.project, f.ok
	}
}

// docsCandidates lists the physical repositories a read may come from, in the order they are tried. A virtual repository's are the members
// its route for the version takes (the claims, the pin rules and the patterns of R-REPO-023 applied, as an install through it takes them),
// in the order of the tiers.
func (s *Server) docsCandidates(ctx context.Context, ps PackageServices, held map[qname.Repo]string, repoParam *gen.DocRepository, name, version string) ([]repository.Repository, error) {
	byTier := func(rs []repository.Repository) []repository.Repository {
		var local, remote []repository.Repository
		for _, m := range rs {
			switch m.Class {
			case repository.Local:
				local = append(local, m)
			case repository.Remote:
				remote = append(remote, m)
			}
		}
		return append(local, remote...)
	}
	physical := func(names []qname.Repo) ([]repository.Repository, error) {
		var rs []repository.Repository
		for _, n := range names {
			if held[n] == "" {
				continue
			}
			rep, err := ps.Reader.ByName(ctx, n)
			if err != nil {
				if errs.KindOf(err) == errs.NotFound {
					continue
				}
				return nil, err
			}
			rs = append(rs, rep)
		}
		return byTier(rs), nil
	}
	if repoParam == nil {
		names := make([]qname.Repo, 0, len(held))
		for n, class := range held {
			if class != string(repository.Virtual) {
				names = append(names, n)
			}
		}
		sort.Slice(names, func(i, j int) bool { return view.CompareNames(names[i], names[j]) < 0 })
		return physical(names)
	}
	project, key, ok := strings.Cut(*repoParam, "/")
	n := qname.Repo{Project: project, Key: key}
	if _, listed := held[n]; !ok || !listed {
		return nil, docsNotFound()
	}
	rep, err := ps.Reader.ByName(ctx, n)
	if err != nil {
		return nil, err
	}
	if rep.Class != repository.Virtual {
		return []repository.Repository{rep}, nil
	}
	plan, err := s.docsPlan(ctx, rep, name, version)
	if err != nil || !plan.Admitted {
		return nil, err
	}
	names := make([]qname.Repo, len(plan.Members))
	for i, m := range plan.Members {
		names[i] = m.Repo.Name
	}
	return physical(names)
}

// docsPlan is the virtual engine's plan of the version through the virtual repository for the caller: the members an install of it
// would take, planned as a read of the version's content on the package's path, the path grants decide it on (authorization.md
// Q-AUTHZ-255). Without the engine on this replica the read is unavailable, never answered from every member.
func (s *Server) docsPlan(ctx context.Context, v repository.Repository, name, version string) (*virtual.Plan, error) {
	if s.o.Resolution == nil {
		return nil, unavailable("The resolution of a virtual repository")
	}
	acc, ok := edge.AccessFrom(ctx)
	if !ok || acc == nil {
		return nil, errNoDecisionPoint()
	}
	e, ok := catalog.Default().Lookup(v.Format)
	if !ok || e.DocumentPath == nil {
		return nil, docsNotFound()
	}
	path, ok := e.DocumentPath(name)
	if !ok {
		return nil, docsNotFound()
	}
	f, ok := formats.Lookup(v.Format)
	if !ok {
		return nil, docsNotFound()
	}
	d, err := storedDescriptor(f, v, path)
	if err != nil {
		return nil, err
	}
	d.Kind, d.Version = catalog.KindArtifact, version
	return s.o.Resolution.Plan(ctx, virtual.Caller{Subject: acc.Subject, Index: acc.Index()}, v, d)
}

// repoName is the name an answer read from holder gives its repository, <projectKey>/<repoKey>: the holder's, and on an endpoint with
// exposure rules the one the caller asked for, where they named one (R-EP-018).
func repoName(ctx context.Context, asked *gen.DocRepository, holder repository.Repository) string {
	var addressed qname.Repo
	if asked != nil {
		addressed.Project, addressed.Key, _ = strings.Cut(*asked, "/")
	}
	shown := SubjectFrom(ctx).Shown(addressed, holder.Name)
	return shown.Project + "/" + shown.Key
}

// GetPackageVersionDocs implements GET /api/v1/packages/{packageId}/versions/{version}/docs (R-ANS-036).
func (s *Server) GetPackageVersionDocs(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath, params gen.GetPackageVersionDocsParams) {
	d, err := s.resolveDocs(r, id, version, params.Repository)
	defer func() { s.countDocsRead(docsReadTree, err) }()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	query, err := parseDocQuery(params.Q)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out, err := d.tree(query)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getPackageVersionDocs"))
		return
	}
	writeTagged(w, r, out)
}

// tree is the documentation tree of the version, cut to the entries query finds; nil finds every one.
func (d *docsRead) tree(query *rows.DocQuery) (gen.PackageDocTree, error) {
	out := gen.PackageDocTree{State: gen.PackageDocTreeState(d.state.State), Repository: repoName(d.ctx, d.asked, d.repo)}
	if d.state.State == rows.DocUnavailable && d.state.Reason != "" {
		reason := gen.PackageDocTreeReason(d.state.Reason)
		out.Reason = &reason
	}
	if d.state.State == rows.DocAvailable {
		tree, err := d.st.DocTree(d.ctx, d.repo.NumericID(), d.name, d.ver, query)
		if err != nil {
			return out, err
		}
		out = treeOf(out, tree, query != nil, d.canSeeWarnings())
	}
	// The changelog is read in every state: it comes with the archive, before or without the rest (R-ANS-053).
	if query != nil && !matchesChangelog(query) {
		return out, nil
	}
	var err error
	out.Changelog, err = d.changelogHead()
	return out, err
}

// changelog reads the changelog of the version with read, one of the store's two reads: the documentation's repository first, then the
// others the caller may read, until one keeps it (R-ANS-053, Q-UI-51480). It answers that repository with it.
func (d *docsRead) changelog(read func(ctx context.Context, repoID int64, name, version string) (rows.DocChangelog, bool, error),
) (rows.DocChangelog, repository.Repository, bool, error) {
	for _, c := range append([]repository.Repository{d.repo}, d.others...) {
		if log, found, err := read(d.ctx, c.NumericID(), d.name, d.ver); err != nil || found {
			return log, c, found, err
		}
	}
	return rows.DocChangelog{}, repository.Repository{}, false, nil
}

// changelogHead is the tree's member changelog, nil for a version without one.
func (d *docsRead) changelogHead() (*gen.PackageDocChangelogHead, error) {
	c, from, found, err := d.changelog(d.st.ChangelogHead)
	if err != nil || !found {
		return nil, err
	}
	return &gen.PackageDocChangelogHead{Name: gen.Changelog, Repository: repoName(d.ctx, d.asked, from), Source: c.Source, Format: c.Format, Truncated: c.Truncated}, nil
}

// matchesChangelog is the rule of a file's title for the changelog (R-ANS-036): every term is a substring of "changelog", whatever the case.
func matchesChangelog(q *rows.DocQuery) bool {
	for _, t := range q.Terms {
		if !strings.Contains(rows.ChangelogFile, textfold.Fold(t)) {
			return false
		}
	}
	return true
}

// canSeeWarnings reports whether the caller holds deploy on the repository: the warnings describe the publisher's sources and are shown as the
// import task is (R-ANS-036).
func (d *docsRead) canSeeWarnings() bool {
	acc, ok := edge.AccessFrom(d.ctx)
	if !ok {
		return false
	}
	// Check audits nothing: a reader who is not shown the warnings is no refusal.
	res, err := acc.Check([]authz.CheckItem{{Repository: d.repo.Name, Action: authz.Deploy}})
	return err == nil && len(res) == 1 && res[0]
}

// parseDocQuery validates the search text (R-ANS-036): control characters are removed, a text of fewer than 2 characters or of more than
// 512 is 422 invalid_query, and the text is split on white space into at most 8 terms of at most 64 characters.
func parseDocQuery(q *string) (*rows.DocQuery, error) {
	if q == nil {
		return nil, nil
	}
	if len(*q) > 4*rows.MaxDocQueryLength {
		return nil, invalidQuery()
	}
	text := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, *q)
	text = strings.TrimSpace(text)
	if n := utf8.RuneCountInString(text); n < rows.MinDocQueryLength || n > rows.MaxDocQueryLength {
		return nil, invalidQuery()
	}
	terms := strings.Fields(text)
	if len(terms) > maxQueryTerms {
		terms = terms[:maxQueryTerms]
	}
	for i, t := range terms {
		if r := []rune(t); len(r) > maxQueryTermRune {
			terms[i] = string(r[:maxQueryTermRune])
		}
	}
	return &rows.DocQuery{Terms: terms}, nil
}

func invalidQuery() error {
	return errs.E(errs.Unprocessable, errs.CodeInvalidQuery, "The search text has at least 2 and at most 512 characters.")
}

// category is the group a content type belongs to (R-ANS-036).
func category(typ string) (gen.PackageDocGroupCategory, string) {
	switch typ {
	case "module":
		return gen.PackageDocGroupCategoryModule, "Modules"
	case "role":
		return gen.PackageDocGroupCategoryRole, "Roles"
	}
	return gen.PackageDocGroupCategoryPlugin, "Plugins"
}

// treeOf fills the answer of an available version from the rows: the groups in the order modules, plugins, roles, the types and entries in
// alphabetical order, and counts that are those before the search (R-ANS-036).
func treeOf(out gen.PackageDocTree, tree rows.DocTree, searched, warnings bool) gen.PackageDocTree {
	if tree.State.Source != "" {
		src := gen.PackageDocTreeSource(tree.State.Source)
		out.Source = &src
	}
	if !tree.State.BuiltAt.IsZero() {
		at := tree.State.BuiltAt
		out.BuiltAt = &at
	}
	truncated := tree.State.Truncated
	out.Truncated = &truncated
	if searched {
		n := int32(min(len(tree.Entries), 1<<30)) //nolint:gosec // at most 5,000
		out.MatchCount = &n
	}
	files := make([]gen.PackageDocFileHead, 0, len(tree.Files))
	for _, f := range tree.Files {
		files = append(files, gen.PackageDocFileHead{Name: f.Name, Title: f.Title})
	}
	out.Files = &files
	byType := map[string][]gen.PackageDocEntryHead{}
	for _, e := range tree.Entries {
		byType[e.Type] = append(byType[e.Type], gen.PackageDocEntryHead{Type: e.Type, Name: e.Name, ShortDescription: e.ShortDescription, HasDocs: e.HasDocs})
	}
	types := make([]string, 0, len(tree.Counts))
	for t := range tree.Counts {
		types = append(types, t)
	}
	sort.Strings(types)
	groups := []gen.PackageDocGroup{
		{Category: gen.PackageDocGroupCategoryModule, Label: "Modules", Types: []gen.PackageDocType{}},
		{Category: gen.PackageDocGroupCategoryPlugin, Label: "Plugins", Types: []gen.PackageDocType{}},
		{Category: gen.PackageDocGroupCategoryRole, Label: "Roles", Types: []gen.PackageDocType{}},
	}
	for _, t := range types {
		cat, _ := category(t)
		for i := range groups {
			if groups[i].Category != cat {
				continue
			}
			entries := byType[t]
			if entries == nil {
				entries = []gen.PackageDocEntryHead{}
			}
			n := int32(min(tree.Counts[t], 1<<30)) //nolint:gosec // at most 5,000
			groups[i].Types = append(groups[i].Types, gen.PackageDocType{Type: t, Count: n, Entries: entries})
			groups[i].Count += n
		}
	}
	out.Groups = &groups
	if warnings && len(tree.Warnings) > 0 {
		ws := make([]gen.PackageDocWarning, 0, len(tree.Warnings))
		for _, w := range tree.Warnings {
			ws = append(ws, gen.PackageDocWarning{Path: w.Path, Code: w.Code, Message: w.Message})
		}
		out.Warnings = &ws
	}
	return out
}

// typeOK and nameOK are the grammars of the path parameters of an entry: a type or a name outside them names no entry.
func typeOK(s string) bool { return grammar(s, false) }
func nameOK(s string) bool { return grammar(s, true) }

// entryNameOK is nameOK for an entry of the package: a role of its own is named by its upstream, with capital letters and hyphens too.
func (d *docsRead) entryNameOK(s string) bool {
	if d.role != "" {
		s = strings.ReplaceAll(strings.ToLower(s), "-", "_")
	}
	return nameOK(s)
}

func grammar(s string, dots bool) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter, digit := c >= 'a' && c <= 'z', c >= '0' && c <= '9'
		if !letter && !digit && c != '_' && (!dots || c != '.') {
			return false
		}
	}
	return true
}

// GetPackageVersionDocEntry implements GET /api/v1/packages/{packageId}/versions/{version}/docs/entries/{type}/{name} (R-ANS-036).
func (s *Server) GetPackageVersionDocEntry(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath, typ, name string, params gen.GetPackageVersionDocEntryParams) {
	d, err := s.resolveDocs(r, id, version, params.Repository)
	defer func() { s.countDocsRead(docsReadEntry, err) }()
	if err == nil && (!typeOK(typ) || !d.entryNameOK(name) || d.state.State != rows.DocAvailable) {
		err = docsNotFound()
	}
	var e rows.DocEntry
	found := false
	if err == nil {
		e, found, err = d.st.DocEntry(d.ctx, d.repo.NumericID(), d.name, d.ver, typ, name)
	}
	if err == nil && !found {
		err = docsNotFound()
	}
	var taken []docgen.Taken
	if err == nil {
		e.Doc, taken, err = d.fragments.Merge(e.Doc)
		d.fragments.Release()
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := entryOf(d, e)
	out.MergedFragments = mergedFragments(taken)
	writeTagged(w, r, out)
}

// markupHTML converts the Ansible markup of a prose string and sanitizes the result with the README policy (R-ANS-039). links is the page the
// prose is shown on (R-ANS-048), nil for none; addedIn is the collection a version_added counts in when the source names none.
type markupHTML struct {
	rd      *readme.Renderer
	links   *docgen.Links
	addedIn string
}

// keepPageLink keeps a relative link only when it is one of the addresses the converter builds (Q-ANS-94).
func keepPageLink(href string) (string, bool) { return href, docgen.PageLink(href) }

// pageLinkRule names keepPageLink in the renderer's cache: the converted prose is sanitized once per replica and policy, not at every read.
var pageLinkRule = "ansible-page-link/" + strconv.Itoa(docgen.MarkupVersion)

func (m markupHTML) html(s string) string {
	return m.rd.SanitizeHTMLLinked(docgen.RenderMarkup(s, m.links), keepPageLink, pageLinkRule)
}

// added is the collection of a version_added: the one the source names, else addedIn; nil without a version_added.
func (m markupHTML) added(o map[string]any) *string {
	if textOf(o["version_added"]) == nil {
		return nil
	}
	if c := textOf(o["version_added_collection"]); c != nil && *c != "" {
		return c
	}
	if m.addedIn == "" {
		return nil
	}
	c := m.addedIn
	return &c
}

func (m markupHTML) list(v any) *[]string {
	var src []string
	switch t := v.(type) {
	case string:
		src = []string{t}
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok {
				src = append(src, s)
			}
		}
	}
	if len(src) == 0 {
		return nil
	}
	out := make([]string, len(src))
	for i, s := range src {
		out[i] = m.html(s)
	}
	return &out
}

// entryOf builds the page of an entry from its row (R-ANS-036): the prose as sanitized HTML with the links of R-ANS-048, everything else as
// text and typed values.
func entryOf(d *docsRead, e rows.DocEntry) gen.PackageDocEntry {
	m := markupHTML{rd: d.ps.Readme}
	out := gen.PackageDocEntry{
		Type: e.Type, Name: e.Name, FullName: d.fullName(e.Name), HasDocs: e.HasDocs, Source: gen.PackageDocEntrySource(d.state.Source),
	}
	if e.ShortDescription != "" {
		sd := e.ShortDescription
		out.ShortDescription = &sd
	}
	if !d.state.BuiltAt.IsZero() {
		at := d.state.BuiltAt
		out.BuiltAt = &at
	}
	switch {
	case e.ReadmeMD != "":
		h := d.ps.Readme.Render(e.ReadmeMD).HTML
		out.ReadmeHtml = &h
	case e.ReadmeHTML != "":
		h := d.ps.Readme.SanitizeHTML(e.ReadmeHTML)
		out.ReadmeHtml = &h
	}
	if e.OptionsRefused != "" {
		code := e.OptionsRefused
		out.OptionsRefused = &code
	}
	if !e.HasDocs || len(e.Doc) == 0 {
		return out
	}
	var ds struct {
		Doc      map[string]any `json:"doc"`
		Return   []any          `json:"return"`
		Examples string         `json:"examples"`
	}
	if json.Unmarshal(e.Doc, &ds) != nil {
		return out
	}
	doc := ds.Doc
	m.links = d.links(e.Doc, doc["options"], ds.Return)
	if d.state.Source == rows.DocSourceGenerated && d.role == "" {
		// ansible-doc counts a version_added in the collection being documented when the source names none; the generator is that reader.
		m.addedIn = d.name
	}
	out.VersionAdded, out.VersionAddedCollection = textOf(doc["version_added"]), m.added(doc)
	out.Description, out.Notes, out.Requirements = m.list(doc["description"]), m.list(doc["notes"]), m.list(doc["requirements"])
	out.Author = textList(doc["author"])
	out.ExtendsFragments = textList(doc["extends_documentation_fragment"])
	out.Positional = positionalOf(doc["positional"])
	out.Options = optionsOf(m, doc["options"], 0)
	out.ReturnValues = returnsOf(m, ds.Return, 0)
	if ds.Examples != "" {
		ex := ds.Examples
		out.Examples = &ex
	}
	out.Seealso = seeAlsoOf(m, doc["seealso"])
	out.Attributes = attributesOf(m, doc["attributes"])
	out.Deprecated = deprecatedOf(m, doc["deprecated"])
	if d.role == "" {
		m.addedIn = d.name // a remote's entry points are read by the generator too, from the archive (R-ANS-052)
	}
	out.EntryPoints = entryPointsOf(m, doc["entry_points"])
	return out
}

// entryPointsOf builds the entry points of a role (R-ANS-052): each with its prose as sanitized HTML whose O() links the entry point's own
// options to the anchors parameter-<entry point>--<path>, and its options as the tables of a plugin's.
func entryPointsOf(m markupHTML, v any) *[]gen.PackageDocEntryPoint {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []gen.PackageDocEntryPoint
	for _, x := range list {
		ep, _ := x.(map[string]any)
		name, _ := ep["name"].(string)
		if name == "" {
			continue
		}
		em := m
		if m.links != nil {
			l := *m.links
			l.Options, l.Returns, l.EntryPoint = map[string]bool{}, map[string]bool{}, name
			pathsOf(l.Options, ep["options"], "suboptions", "", 0)
			em.links = &l
		}
		p := gen.PackageDocEntryPoint{
			Name: name, ShortDescription: textOf(ep["short_description"]), VersionAdded: textOf(ep["version_added"]),
			VersionAddedCollection: em.added(ep), Description: em.list(ep["description"]), Notes: em.list(ep["notes"]),
			Requirements: em.list(ep["requirements"]), Author: textList(ep["author"]), Options: optionsOf(em, ep["options"], 0),
			Seealso: seeAlsoOf(em, ep["seealso"]), Attributes: attributesOf(em, ep["attributes"]),
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

// links is the page an entry's prose is shown on (R-ANS-048): the paths of its options (with their aliases) and return values, and the names
// of the version's tree. The tree is read, one query over the version's rows, only when the entry's source holds a reference to another
// entry (M(), P(), an O() or RV() with a "#", or a see-also list), and once.
func (d *docsRead) links(raw []byte, options any, returns []any) *docgen.Links {
	l := &docgen.Links{Collection: d.name, Options: map[string]bool{}, Returns: map[string]bool{}, Collections: d.collections}
	pathsOf(l.Options, options, "suboptions", "", 0)
	pathsOf(l.Returns, returns, "contains", "", 0)
	if !bytes.Contains(raw, []byte("M(")) && !bytes.Contains(raw, []byte("P(")) && !bytes.Contains(raw, []byte("#")) &&
		!bytes.Contains(raw, []byte(`"seealso"`)) {
		return l
	}
	var names map[string]bool
	l.Entries = func(typ, name string) bool {
		if names == nil {
			names = map[string]bool{}
			if tree, err := d.st.DocTree(d.ctx, d.repo.NumericID(), d.name, d.ver, nil); err == nil {
				for _, h := range tree.Entries {
					names[h.Type+"/"+h.Name] = true
				}
			}
		}
		return names[typ+"/"+name]
	}
	return l
}

// pathsOf adds the paths of a list of named objects and of the lists nested below key to set: "name", "name/sub", and an alias in the place
// of its option's name.
func pathsOf(set map[string]bool, v any, key, prefix string, depth int) {
	list, ok := v.([]any)
	if !ok || depth >= maxDocDepth {
		return
	}
	for _, x := range list {
		o, ok := x.(map[string]any)
		name, _ := o["name"].(string)
		if !ok || name == "" {
			continue
		}
		set[prefix+name] = true
		if aliases := textList(o["aliases"]); aliases != nil {
			for _, a := range *aliases {
				set[prefix+a] = true
			}
		}
		pathsOf(set, o[key], key, prefix+name+"/", depth+1)
	}
}

// positionalOf is the list of positional parameters, which a source writes as a list or as one string with commas (R-ANS-050).
func positionalOf(v any) *[]string {
	list := textList(v)
	if list == nil {
		return nil
	}
	var out []string
	for _, s := range *list {
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

// configurationOf is how an option of a plugin is configured besides the task (R-ANS-049): the text members of its ini, env, vars, keyword
// and cli entries; nil when it has none.
func configurationOf(o map[string]any) *gen.PackageDocOptionConfiguration {
	var c gen.PackageDocOptionConfiguration
	field := func(v any, k string) *string {
		e, _ := v.(map[string]any)
		return textOf(e[k])
	}
	each := func(key string, f func(v any)) {
		if list, ok := o[key].([]any); ok {
			for _, v := range list {
				f(v)
			}
		}
	}
	names := func(key string) *[]gen.PackageDocConfigName {
		var out []gen.PackageDocConfigName
		each(key, func(v any) {
			if n := field(v, "name"); n != nil && *n != "" {
				out = append(out, gen.PackageDocConfigName{Name: *n})
			}
		})
		if out == nil {
			return nil
		}
		return &out
	}
	var ini []gen.PackageDocConfigIni
	each("ini", func(v any) {
		if s, k := field(v, "section"), field(v, "key"); s != nil || k != nil {
			ini = append(ini, gen.PackageDocConfigIni{Section: s, Key: k})
		}
	})
	var cli []gen.PackageDocConfigCli
	each("cli", func(v any) {
		if n, opt, sw := field(v, "name"), field(v, "option"), field(v, "switch"); n != nil || opt != nil || sw != nil {
			cli = append(cli, gen.PackageDocConfigCli{Name: n, Option: opt, Switch: sw})
		}
	})
	if ini != nil {
		c.Ini = &ini
	}
	if cli != nil {
		c.Cli = &cli
	}
	c.Env, c.Vars, c.Keyword = names("env"), names("vars"), names("keyword")
	if c.Ini == nil && c.Cli == nil && c.Env == nil && c.Vars == nil && c.Keyword == nil {
		return nil
	}
	return &c
}

func textOf(v any) *string {
	switch t := v.(type) {
	case string:
		return &t
	case float64:
		s := strconv.FormatFloat(t, 'f', -1, 64)
		return &s
	case bool:
		s := strconv.FormatBool(t)
		return &s
	}
	return nil
}

func textList(v any) *[]string {
	var out []string
	switch t := v.(type) {
	case string:
		out = []string{t}
	case []any:
		for _, x := range t {
			if s := textOf(x); s != nil {
				out = append(out, *s)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

func optionsOf(m markupHTML, v any, depth int) *[]gen.PackageDocOption {
	list, ok := v.([]any)
	if !ok || depth >= maxDocDepth {
		return nil
	}
	out := make([]gen.PackageDocOption, 0, len(list))
	for _, x := range list {
		o, ok := x.(map[string]any)
		name, _ := o["name"].(string)
		if !ok || name == "" {
			continue
		}
		opt := gen.PackageDocOption{
			Name: name, Type: textOf(o["type"]), Elements: textOf(o["elements"]), VersionAdded: textOf(o["version_added"]),
			VersionAddedCollection: m.added(o), Configuration: configurationOf(o),
			Default: o["default"], Description: m.list(o["description"]), Aliases: textList(o["aliases"]),
		}
		if b, ok := o["required"].(bool); ok {
			opt.Required = &b
		}
		if c, ok := o["choices"].([]any); ok {
			opt.Choices = &c
		}
		opt.Suboptions = optionsOf(m, o["suboptions"], depth+1)
		out = append(out, opt)
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

func returnsOf(m markupHTML, list []any, depth int) *[]gen.PackageDocReturnValue {
	if depth >= maxDocDepth {
		return nil
	}
	out := make([]gen.PackageDocReturnValue, 0, len(list))
	for _, x := range list {
		o, ok := x.(map[string]any)
		name, _ := o["name"].(string)
		if !ok || name == "" {
			continue
		}
		rv := gen.PackageDocReturnValue{
			Name: name, Type: textOf(o["type"]), Elements: textOf(o["elements"]), Returned: textOf(o["returned"]),
			VersionAdded: textOf(o["version_added"]), VersionAddedCollection: m.added(o), Sample: o["sample"],
			Description: m.list(o["description"]),
		}
		if c, ok := o["contains"].([]any); ok {
			rv.Contains = returnsOf(m, c, depth+1)
		}
		out = append(out, rv)
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

// seeAlsoTarget is what a see-also entry names (R-ANS-048): the entry of the tree, "<type>/<name>", or else the address of the entry
// in another collection, its page here or ansible.builtin's in the public documentation; both nil for neither. A module is named by module,
// a plugin by plugin and plugin_type.
func seeAlsoTarget(m markupHTML, o map[string]any) (entry, href *string) {
	full, typ := textOf(o["module"]), "module"
	if full == nil {
		full, typ = textOf(o["plugin"]), ""
		if t := textOf(o["plugin_type"]); t != nil {
			typ = *t
		}
	}
	if full == nil || typ == "" {
		return nil, nil
	}
	if name, ok := m.links.Entry(*full, typ); ok {
		s := typ + "/" + name
		return &s, nil
	}
	if t := m.links.Target(*full, typ); t != "" {
		return nil, &t
	}
	return nil, nil
}

// seeAlsoOf keeps module, description and link of the entries of seealso; a link only for http and https, and the entry of the tree the
// module or plugin names.
func seeAlsoOf(m markupHTML, v any) *[]gen.PackageDocSeeAlso {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []gen.PackageDocSeeAlso
	for _, x := range list {
		o, ok := x.(map[string]any)
		if !ok {
			continue
		}
		var item gen.PackageDocSeeAlso
		for _, k := range []string{"module", "name", "plugin", "ref"} {
			if s := textOf(o[k]); s != nil && item.Module == nil {
				item.Module = s
			}
		}
		item.Entry, item.Href = seeAlsoTarget(m, o)
		if s, ok := o["description"].(string); ok {
			h := m.html(s)
			item.Description = &h
		}
		if s, ok := o["link"].(string); ok {
			if l := strings.ToLower(s); strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
				item.Link = &s
			}
		}
		if item.Module != nil || item.Description != nil || item.Link != nil {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

func attributesOf(m markupHTML, v any) *[]gen.PackageDocAttribute {
	mp, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(mp))
	for k := range mp {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]gen.PackageDocAttribute, 0, len(names))
	for _, n := range names {
		spec, _ := mp[n].(map[string]any)
		out = append(out, gen.PackageDocAttribute{Name: n, Support: textOf(spec["support"]), Description: m.list(spec["description"]), Details: m.list(spec["details"])})
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

func deprecatedOf(m markupHTML, v any) *gen.PackageDocDeprecated {
	o, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := gen.PackageDocDeprecated{RemovedIn: textOf(o["removed_in"]), RemovedAtDate: textOf(o["removed_at_date"])}
	if s, ok := o["why"].(string); ok {
		h := m.html(s)
		out.Why = &h
	}
	if s, ok := o["alternative"].(string); ok {
		h := m.html(s)
		out.Alternative = &h
	}
	return &out
}

// GetPackageVersionDocFile implements GET /api/v1/packages/{packageId}/versions/{version}/docs/files/{file} (R-ANS-036): the answer and
// its strong tag follow the README operation (R-API-029).
func (s *Server) GetPackageVersionDocFile(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath, file string, params gen.GetPackageVersionDocFileParams) {
	d, err := s.resolveDocs(r, id, version, params.Repository)
	defer func() { s.countDocsRead(docsReadFile, err) }()
	if err == nil && d.state.State != rows.DocAvailable && file != rows.ChangelogFile {
		err = docsNotFound()
	}
	var f rows.DocFile
	found, cut := false, false
	switch {
	case err == nil && file == rows.ChangelogFile:
		// The changelog is answered in every state of the documentation (R-ANS-053).
		var c rows.DocChangelog
		c, _, found, err = d.changelog(d.st.DocChangelog)
		f, cut = rows.DocFile{Name: rows.ChangelogFile, Format: c.Format, Body: c.Body}, c.Truncated
	case err == nil:
		f, found, err = d.st.DocFile(d.ctx, d.repo.NumericID(), d.name, d.ver, file)
	}
	if err == nil && !found {
		err = docsNotFound()
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	tag := docFileTag(d.ps.Readme, f)
	if NotModified(w, r, tag) {
		return
	}
	out := gen.PackageDocFile{Name: f.Name, ContentType: gen.PackageDocFileContentTypeTextmarkdown}
	switch f.Format {
	case rows.DocFormatHTML:
		out.Html = d.ps.Readme.SanitizeHTML(f.Body)
	case rows.DocFormatText:
		// reStructuredText is not rendered: the text, escaped, in a pre element (R-ANS-053, Q-ANS-64).
		out.ContentType = gen.PackageDocFileContentTypeTextplain
		out.Html, out.Truncated = preText(f.Body)
		out.Html = d.ps.Readme.SanitizeHTML(out.Html)
	default:
		res := d.ps.Readme.Render(f.Body)
		out.Html, out.Truncated, out.ExternalImagesBlocked = res.HTML, res.Truncated, res.ExternalImagesBlocked
	}
	out.Truncated = out.Truncated || cut
	b, err := json.Marshal(out)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.writeJSON"))
		return
	}
	w.Header().Set("ETag", tag)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(b, '\n'))
}

// preText is a text in a pre element, escaped, and cut on a character so that it stays within the bound of a rendered document; cut says
// it was.
func preText(s string) (string, bool) {
	out := "<pre>" + html.EscapeString(s) + "</pre>"
	if len(out) <= readme.MaxHTMLBytes {
		return out, false
	}
	n := readme.MaxHTMLBytes/6 - 16
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return "<pre>" + html.EscapeString(s[:n]) + "</pre>", true
}

// docFileTag is the strong tag of a file: the source, its format, the renderer version and the image policy (the README rule of R-API-029).
func docFileTag(rd *readme.Renderer, f rows.DocFile) string {
	h := sha256.New()
	h.Write([]byte(f.Format))
	h.Write([]byte{0})
	h.Write([]byte(f.Body))
	h.Write([]byte{0})
	h.Write([]byte(strconv.Itoa(readme.Version)))
	h.Write([]byte{0})
	h.Write([]byte(rd.PolicyHash()))
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// docsAnnouncement is the member metadata.docs of the version details of a package of the format Ansible Galaxy (R-ANS-036, Q-API-263). It
// is absent for a version that has none to announce, a role whose archive names no entry point (R-ANS-056) and for a caller who may not read the wiki of the repositories that hold it.
func (s *Server) docsAnnouncement(r *http.Request, id gen.PackageId, version gen.PackageVersionPath) *gen.PackageVersionDocs {
	d, err := s.resolveDocs(r, id, version, nil)
	if err != nil || d.role != "" && d.state.State != rows.DocAvailable {
		return nil
	}
	return d.announcement()
}

// announcement is the member metadata.docs of the documentation that was resolved: its state, the source and the count of an available
// one, and whether a repository the caller may read keeps a changelog of the version, which comes with the archive in every state
// (R-ANS-053): the page shows it also where the state is none (Q-API-263). A failed read of the changelog announces none rather than
// failing the version's page.
func (d *docsRead) announcement() *gen.PackageVersionDocs {
	_, _, changelog, err := d.changelog(d.st.ChangelogHead)
	out := gen.PackageVersionDocs{State: gen.PackageVersionDocsState(d.state.State), Changelog: err == nil && changelog}
	if d.state.State == rows.DocAvailable {
		src := gen.PackageVersionDocsSource(d.state.Source)
		n := int32(min(d.state.Entries, 1<<30)) //nolint:gosec // at most 5,000
		out.Source, out.Entries = &src, &n
	}
	return &out
}

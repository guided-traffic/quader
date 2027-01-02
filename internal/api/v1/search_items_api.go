package v1

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The file search (R-API-028): GET /api/v1/search/items and the suggestions' kind file. The repositories are taken from the snapshot
// of the repositories and decided on the request's index by the read scope of a listing (authz.ReadScope): a repository the caller
// reads whole is searched as it is, one it reads in part through the files service, which decides each hit as the Files listing
// decides an entry (files.Service.Search). Nothing here differs by format.

// The bounds of the parameters.
const (
	searchNameMin = 2
	searchNameMax = 100
	searchGlobMax = 1024
	// searchGlobStars bounds the star wildcards of a glob (`**/`, `**` and `*` one each): every one is a repetition of the expression,
	// which PostgreSQL holds against the path of each file the other filters leave (Q-API-631, docs/security/search.md).
	searchGlobStars = 32
	// searchPropertiesMax bounds the properties of one search: each is a join of item_properties in every statement.
	searchPropertiesMax = 10
)

// searchItemsSpec declares the parameters of the file search.
func searchItemsSpec() ListSpec {
	return ListSpec{
		Filters: []string{
			"name", "checksum", "pathGlob", "property", "repository", "project", "format", "class", "createdFrom", "createdTo", "modifiedFrom",
			"modifiedTo", "lastDownloadedFrom", "lastDownloadedTo", "notDownloadedSince",
		},
		Sorts: []string{"relevance", "name", "modifiedAt", "-modifiedAt"},
	}
}

// fileSearch is a file search after its parameters were checked: the query of the store without its repositories, and the
// repositories' filters.
type fileSearch struct {
	sq           items.SearchQuery
	repositories []qname.Repo
	hasRepos     bool
	project      string
	formats      []string
	classes      []string
}

// parseFileSearch checks the parameters (R-API-028): each one's form, then that one of name, checksum, property or a selective glob is
// asked.
func parseFileSearch(lq ListQuery) (fileSearch, error) {
	fs := fileSearch{sq: items.SearchQuery{Limit: lq.Limit, After: lq.After}, project: lq.First("project")}
	switch lq.Sort {
	case "modifiedAt":
		fs.sq.Sort, fs.sq.Desc = items.SortModified, lq.Desc
	case "name":
		fs.sq.Sort = items.SortName
	}
	if raw, ok := lq.Filter["name"]; ok {
		text := strings.TrimSpace(firstOf(raw))
		if n := utf8.RuneCountInString(text); n < searchNameMin || n > searchNameMax {
			return fs, refusedParam(errs.Between("name", searchNameMin, searchNameMax, errs.UnitCharacters).Saying("must hold 2 to 100 characters after trimming"))
		}
		fs.sq.Text = textfold.Fold(text)
	}
	if raw := lq.First("checksum"); raw != "" {
		cs, ok := parseChecksum(raw)
		if !ok {
			return fs, refusedParam(errs.InvalidValue("checksum", errs.ReasonSyntax,
				"must be 32, 40, 64 or 128 hexadecimal digits, sha256:<hex>, sha512-<base64> or sha1-<base64>"))
		}
		fs.sq.Checksum = cs
	}
	props, err := parseProperties(lq.Filter["property"])
	if err != nil {
		return fs, err
	}
	fs.sq.Properties = props
	selective := fs.sq.Text != "" || fs.sq.Checksum.Kind != "" || len(props) > 0
	if raw, ok := lq.Filter["repository"]; ok {
		fs.repositories, fs.hasRepos = repoFilter(splitValues(raw)), true
	}
	if raw := lq.First("pathGlob"); raw != "" {
		g, err := compileGlob(raw)
		if err != nil {
			return fs, err
		}
		fs.sq.PathLow, fs.sq.PathHigh, fs.sq.PathRegexp, fs.sq.GlobLike = g.low, g.high, g.regexp, g.like
		selective = selective || g.like != "" || (g.low != "" && fs.hasRepos)
	}
	fs.formats = splitValues(lq.Filter["format"])
	fs.classes = splitValues(lq.Filter["class"])
	for _, c := range fs.classes {
		if c != string(repository.Local) && c != string(repository.Remote) {
			return fs, refusedParam(errs.NotOneOf("class", repository.Local, repository.Remote))
		}
	}
	for _, p := range []struct {
		name string
		to   **time.Time
	}{
		{"createdFrom", &fs.sq.CreatedFrom},
		{"createdTo", &fs.sq.CreatedTo},
		{"modifiedFrom", &fs.sq.ModifiedFrom},
		{"modifiedTo", &fs.sq.ModifiedTo},
		{"lastDownloadedFrom", &fs.sq.DownloadedFrom},
		{"lastDownloadedTo", &fs.sq.DownloadedTo},
		{"notDownloadedSince", &fs.sq.NotDownloadedSince},
	} {
		if raw := lq.First(p.name); raw != "" {
			t, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return fs, unreadParam(p.name, errs.ReasonTime, "must be an RFC 3339 date and time")
			}
			*p.to = &t
		}
	}
	if !selective {
		return fs, filterRequired()
	}
	return fs, nil
}

// parseProperties reads the parameter property (R-API-028), repeated, never split at a comma, which a value may hold: each `key=value`,
// cut at its first `=` (no key holds one), the key held to the rules of a stored one, the value to those of a value (R-STOR-020), at most
// searchPropertiesMax distinct pairs. A file is kept when it holds every pair.
func parseProperties(raw []string) ([]items.PropertyMatch, error) {
	var out []items.PropertyMatch
	for _, v := range raw {
		key, value, ok := strings.Cut(v, "=")
		if !ok {
			return nil, refusedParam(errs.InvalidValue("property", errs.ReasonSyntax, "must be key=value"))
		}
		if why := properties.CheckStoredKey(key); why != "" {
			return nil, refusedParam(errs.InvalidValue("property", errs.ReasonSyntax, "the key "+why))
		}
		if why := properties.CheckValue(value); why != "" {
			return nil, refusedParam(errs.InvalidValue("property", errs.ReasonSyntax, "the value "+why))
		}
		if p := (items.PropertyMatch{Key: key, Value: value}); !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) > searchPropertiesMax {
		return nil, refusedParam(errs.AtMost("property", searchPropertiesMax, errs.UnitEntries))
	}
	return out, nil
}

// filterRequired is the refusal of a search without a selective filter (R-API-028).
func filterRequired() error {
	detail := "name, checksum, property or a selective pathGlob is required"
	return errs.E(errs.Invalid, errs.CodeValidation, "The file search needs a name of 2 characters or more, a checksum, a property, or a path glob with a literal part.",
		errs.WithFields(errs.InvalidValue("name", errs.ReasonAtLeastOne, detail)))
}

func firstOf(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// parseChecksum reads a checksum in one of its forms (R-API-028): hexadecimal of 32 (MD5), 40 (SHA-1), 64 (SHA-256) or 128 (SHA-512)
// digits in either case, sha256:<hex>, or an npm integrity sha512-<base64> or sha1-<base64>.
func parseChecksum(raw string) (items.Checksum, bool) {
	s := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(s, "sha256:"):
		h := strings.ToLower(strings.TrimPrefix(s, "sha256:"))
		if len(h) == 64 && isHex(h) {
			return items.Checksum{Kind: "sha256", Hex: h}, true
		}
		return items.Checksum{}, false
	case strings.HasPrefix(s, "sha512-"), strings.HasPrefix(s, "sha1-"):
		kind, b64, _ := strings.Cut(s, "-")
		b, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || (kind == "sha512" && len(b) != 64) || (kind == "sha1" && len(b) != 20) {
			return items.Checksum{}, false
		}
		return items.Checksum{Kind: kind, Hex: hex.EncodeToString(b)}, true
	}
	h := strings.ToLower(s)
	if !isHex(h) {
		return items.Checksum{}, false
	}
	switch len(h) {
	case 32:
		return items.Checksum{Kind: "md5", Hex: h}, true
	case 40:
		return items.Checksum{Kind: "sha1", Hex: h}, true
	case 64:
		return items.Checksum{Kind: "sha256", Hex: h}, true
	case 128:
		return items.Checksum{Kind: "sha512", Hex: h}, true
	}
	return items.Checksum{}, false
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return s != ""
}

// glob is a compiled path glob: the bounds of its literal start, the anchored regular expression of the whole glob and the LIKE
// pattern of the folded name from its last segment ("" when the segment holds fewer than textfold.MinPart literal characters).
type glob struct {
	low, high, regexp, like string
}

// compileGlob compiles a path glob (R-API-028): `*` any characters within a segment, `**` any segments, `?` one character, every other
// character literal and case-sensitive. Every literal of the regular expression is written as a \u escape and every literal of the
// LIKE pattern escaped, so no character of the glob reaches the database as an operator; a glob of more than searchGlobStars star
// wildcards is refused.
func compileGlob(raw string) (glob, error) {
	if len(raw) > searchGlobMax || strings.ContainsRune(raw, 0) || !utf8.ValidString(raw) {
		return glob{}, refusedParam(errs.InvalidValue("pathGlob", errs.ReasonSyntax, "must be valid UTF-8 of at most 1024 bytes"))
	}
	g := glob{}
	lit := raw
	if i := strings.IndexAny(raw, "*?"); i >= 0 {
		lit = raw[:i]
	}
	if j := strings.LastIndexByte(lit, '/'); j >= 0 {
		g.low = lit[:j+1]
		if _, high, ok := textfold.PrefixBounds(g.low); ok {
			g.high = high
		}
	}
	var re strings.Builder
	re.WriteString("^")
	stars := 0
	for i := 0; i < len(raw); {
		switch {
		case strings.HasPrefix(raw[i:], "**/"):
			re.WriteString("(?:.*/)?")
			stars++
			i += 3
		case strings.HasPrefix(raw[i:], "**"):
			re.WriteString(".*")
			stars++
			i += 2
		case raw[i] == '*':
			re.WriteString("[^/]*")
			stars++
			i++
		case raw[i] == '?':
			re.WriteString("[^/]")
			i++
		default:
			r, size := utf8.DecodeRuneInString(raw[i:])
			re.WriteString(textfold.RegexpLiteral(string(r)))
			i += size
		}
	}
	if stars > searchGlobStars {
		return glob{}, refusedParam(errs.InvalidValue("pathGlob", errs.ReasonSyntax, "must hold at most 32 wildcards (**/, ** and * count one each)"))
	}
	re.WriteString("$")
	g.regexp = re.String()
	last := raw[strings.LastIndexByte(raw, '/')+1:]
	var like strings.Builder
	literal := 0
	for _, r := range last {
		switch r {
		case '*':
			if !strings.HasSuffix(like.String(), "%") {
				like.WriteByte('%')
			}
		case '?':
			like.WriteByte('_')
		default:
			like.WriteString(textfold.LikeEscaped(textfold.Fold(string(r))))
			literal++
		}
	}
	if literal >= textfold.MinPart {
		g.like = like.String()
	}
	return g, nil
}

// searchScope is the repositories of a file search the caller reads, decided on the request's index, and what the answer needs of
// them.
type searchScope struct {
	repos []files.SearchRepo
	topo  view.Topology
}

// fileSearchScope decides the repositories of a search: the named ones (a virtual repository by its members, read through it, when the
// caller may read the virtual repository) or every physical one, narrowed by project, format and class, each by its read shape on the
// request's index.
func (s *Server) fileSearchScope(ctx context.Context, fs fileSearch) (context.Context, *edge.Access, searchScope, error) {
	if err := s.anonymousGate(ctx); err != nil {
		return ctx, nil, searchScope{}, err
	}
	ps, err := s.packageServices()
	if err != nil {
		return ctx, nil, searchScope{}, err
	}
	repos, err := ps.Reader.List(ctx)
	if err != nil {
		return ctx, nil, searchScope{}, err
	}
	topo := view.NewTopology(mainAreaRepositories(repos))
	ctx, acc, err := requestHolder(ctx, ps.Decider, topo.Names(append(topo.Physical(), topo.Virtual()...))...)
	if err != nil {
		return ctx, nil, searchScope{}, err
	}
	if acc == nil {
		return ctx, nil, searchScope{}, errNoDecisionPoint()
	}
	groups := map[qname.Repo][]int64{} // addressed repository -> physical repositories
	if !fs.hasRepos {
		groups[qname.Repo{}] = topo.Physical()
	}
	for _, name := range fs.repositories {
		id := topo.ID(name)
		if id == 0 {
			continue // unknown, or not visible: nothing, as for an unknown repository
		}
		if c, _ := topo.Class(id); c == repository.Virtual {
			ok, err := acc.Readable(ctx, []qname.Repo{name})
			if err != nil {
				return ctx, nil, searchScope{}, err
			}
			if len(ok) == 1 {
				groups[name] = append(groups[name], topo.Members(id)...)
			}
			continue
		}
		groups[qname.Repo{}] = append(groups[qname.Repo{}], id)
	}
	sc := searchScope{topo: topo}
	for addressed, ids := range groups {
		ids = slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return !fs.keeps(topo, id, topo.ID(acc.Subject.Shown(addressed, topo.Name(id)))) })
		if len(ids) == 0 {
			continue
		}
		rs, err := ps.Scoper.ReadScopeOn(ctx, acc.Index(), acc.Subject, addressed, topo.Names(ids))
		if err != nil {
			return ctx, nil, searchScope{}, err
		}
		for _, id := range ids {
			r, _ := topo.Repository(id)
			switch rs.Shape(r.Name) {
			case authz.ReadAll:
				sc.repos = append(sc.repos, files.SearchRepo{Repo: r, Addressed: addressed, Whole: true})
			case authz.ReadRows:
				sc.repos = append(sc.repos, files.SearchRepo{Repo: r, Addressed: addressed})
			}
		}
	}
	// A repository named directly and reached through a virtual one is decided by its direct entry (the zero name sorts first),
	// unless the virtual one reads it whole (files.Service.Search keeps the whole entry).
	slices.SortFunc(sc.repos, func(a, b files.SearchRepo) int {
		return cmp.Or(view.CompareNames(a.Repo.Name, b.Repo.Name), strings.Compare(a.Addressed.String(), b.Addressed.String()))
	})
	return ctx, acc, sc, nil
}

// keeps reports whether the filters project, format and class keep a physical repository. They read the repository its files are shown in:
// itself, and the virtual repository a search on an endpoint with exposure rules reads it through, so that no filter tells what the row
// does not (R-EP-018): a virtual repository is of neither class a filter names.
func (fs fileSearch) keeps(topo view.Topology, id, shown int64) bool {
	held, ok := topo.Repository(id)
	r, known := topo.Repository(shown)
	switch {
	case !ok, !known, held.Class == repository.Virtual:
		return false
	case fs.project != "" && r.Name.Project != fs.project:
		return false
	case len(fs.formats) > 0 && !slices.Contains(fs.formats, r.Format):
		return false
	case len(fs.classes) > 0 && !slices.Contains(fs.classes, string(r.Class)):
		return false
	}
	return true
}

// SearchItems implements GET /api/v1/search/items (R-API-028).
func (s *Server) SearchItems(w http.ResponseWriter, r *http.Request, _ gen.SearchItemsParams) {
	out, err := s.searchItems(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, out)
}

func (s *Server) searchItems(r *http.Request) (Page[gen.FileHit], error) {
	svc, err := s.filesService()
	if err != nil {
		return Page[gen.FileHit]{}, err
	}
	lq, err := ParseList(r, searchItemsSpec(), s.o.API.Paging)
	if err != nil {
		return Page[gen.FileHit]{}, err
	}
	fs, err := parseFileSearch(lq)
	if err != nil {
		return Page[gen.FileHit]{}, err
	}
	ctx, acc, sc, err := s.fileSearchScope(r.Context(), fs)
	if err != nil {
		return Page[gen.FileHit]{}, err
	}
	caller := files.Caller{Access: acc, Subject: acc.Subject}
	page, err := svc.Search(ctx, caller, sc.repos, fs.sq)
	if err != nil {
		return Page[gen.FileHit]{}, err
	}
	hits, err := s.fileHits(ctx, svc, caller, sc, page.Hits, s.links(ctx))
	if err != nil {
		return Page[gen.FileHit]{}, err
	}
	out := Page[gen.FileHit]{Items: hits}
	if page.Next != nil {
		c := lq.EncodeCursor(page.Next)
		out.NextCursor = &c
	}
	return out, nil
}

// fileHits makes the rows of a page: the repository and format of each hit, on an endpoint with exposure rules those of the virtual
// repository the caller searched it through (R-EP-018), its package and version (one statement for the page) and
// its malware member (R-MAL-039, one read for the page).
func (s *Server) fileHits(ctx context.Context, svc *files.Service, c files.Caller, sc searchScope, page []items.Hit, links edge.Links) ([]gen.FileHit, error) {
	out := make([]gen.FileHit, len(page))
	if len(page) == 0 {
		return out, nil
	}
	versions, err := svc.HitVersions(ctx, page)
	if err != nil {
		return nil, err
	}
	sub := SubjectFrom(ctx)
	for i, h := range page {
		repo, _ := sc.topo.Repository(h.RepoID)
		if shown := sub.Shown(h.Addressed, repo.Name); shown != repo.Name {
			disabled := repo.Disabled
			repo, _ = sc.topo.Repository(sc.topo.ID(shown))
			repo.Disabled = repo.Disabled || disabled
		}
		mt := s.o.ContentTypes.Served(h.Path, h.MediaType) // the type a raw download serves the file with (R-OPS-034)
		out[i] = fileHit(repo, h, mt, versions, links)
	}
	labels := make([]labelledFile, len(page))
	for i, h := range page {
		labels[i] = labelledFile{repo: sc.topo.Name(h.RepoID), through: h.Addressed, path: h.Path, to: &out[i].Label}
	}
	if err := s.labelFiles(ctx, c, labels); err != nil {
		return nil, err
	}
	return out, s.hitsMalware(ctx, sc, page, out)
}

// fileHit is one row of the file search: the hit in the repository the row names, whether that repository is disabled (it then answers
// the row's addresses 404, Q-UI-2139), and the package and version of the file where versions names its version.
func fileHit(repo repository.Repository, h items.Hit, mediaType string, versions map[int64]items.HitVersion, links edge.Links) gen.FileHit {
	out := gen.FileHit{
		Project: repo.Name.Project, Repository: repo.Name.Key, Disabled: repo.Disabled, Format: repo.Format, Path: h.Path, Name: h.Name,
		Size: h.Size, MediaType: mediaType, CreatedAt: h.CreatedAt, ModifiedAt: h.ModifiedAt, Sha256: h.SHA256, Match: nameMatch(h.Match),
		ContentUrl: edge.ContentPath(repo.Name, h.Path), DownloadUrl: optString(links.File(repo.Name, h.Path, false)),
	}
	if v, ok := versions[h.VersionID]; ok && h.VersionID != 0 {
		p := filePackage(v)
		out.Package = &gen.FilePackage{Id: p.ID, Name: p.Name, Key: p.Key, Version: p.Version}
	}
	return out
}

// filePackage names the package and version of a stored file, the same in the file search and in the file's description (R-API-028,
// R-STOR-016, Q-API-573).
func filePackage(v items.HitVersion) edge.ItemPackage {
	return edge.ItemPackage{ID: view.ID(v.Format, v.Name), Name: v.DisplayName, Key: v.Name, Version: v.Version}
}

// formatHasPackageNames reports whether a format's content has package names (catalog.Facts.PackageNames).
func formatHasPackageNames(format string) bool {
	e, ok := catalog.Default().Lookup(format)
	return ok && e.PackageNames
}

// nameMatch is the member match of a rung, nil without a name.
func nameMatch(m textfold.Match) *gen.NameMatch {
	if m == textfold.MatchNone {
		return nil
	}
	v := gen.NameMatch(m.String())
	return &v
}

// hitsMalware sets the malware member of each hit as a folder's listing sets it (childrenMalware): the verdicts of the page's contents
// in one read, each described for the repository that holds the file.
func (s *Server) hitsMalware(ctx context.Context, sc searchScope, page []items.Hit, out []gen.FileHit) error {
	hexes := make([]string, 0, len(page))
	for _, h := range page {
		if !h.Generated && h.SHA256 != "" {
			hexes = append(hexes, h.SHA256)
		}
	}
	if len(hexes) == 0 {
		return nil
	}
	mc, err := s.malwareContexts(ctx)
	if err != nil || !mc.on {
		return err
	}
	verdicts, err := s.malwareVerdicts(ctx, hexes)
	if err != nil {
		return err
	}
	for i, h := range page {
		dg, ok := blob.ParseDigest(h.SHA256)
		if h.Generated || !ok {
			continue
		}
		m, err := mc.describe(sc.topo.Name(h.RepoID), h.Path, verdicts[dg], false)
		if err != nil {
			return err
		}
		out[i].Malware = malwareStatusRep(m)
	}
	return nil
}

// suggestFiles answers the suggestions' kind file (R-API-060, Q-API-501): a text that is a checksum finds the files with that content,
// of every format; any other text finds files by name on the ladder, of every format when packages are not asked alongside, else of
// the formats without package names only (a file of a package format is found as its package).
func (s *Server) suggestFiles(ctx context.Context, sr suggestRequest) (*gen.FileSuggestions, error) {
	svc, err := s.filesService()
	if err != nil {
		return nil, err
	}
	fs := fileSearch{sq: items.SearchQuery{Limit: sr.limit}}
	cs, isChecksum := parseChecksum(sr.typed)
	if isChecksum {
		fs.sq.Checksum = cs
	} else {
		fs.sq.Text = sr.text
	}
	ctx, acc, sc, err := s.fileSearchScope(ctx, fs)
	if err != nil {
		return nil, err
	}
	if !isChecksum && sr.wants(kindPackage) {
		sc.repos = slices.DeleteFunc(sc.repos, func(r files.SearchRepo) bool { return formatHasPackageNames(r.Repo.Format) })
	}
	caller := files.Caller{Access: acc, Subject: acc.Subject}
	page, err := svc.Search(ctx, caller, sc.repos, fs.sq)
	if err != nil {
		return nil, err
	}
	out := &gen.FileSuggestions{Items: make([]gen.FileSuggestion, 0, len(page.Hits)), More: page.More}
	for _, h := range page.Hits {
		repo, _ := sc.topo.Repository(h.RepoID)
		out.Items = append(out.Items, gen.FileSuggestion{
			Project: repo.Name.Project, Repository: repo.Name.Key, Format: repo.Format, Path: h.Path, Name: h.Name, Match: nameMatch(h.Match),
		})
	}
	labels := make([]labelledFile, len(page.Hits))
	for i, h := range page.Hits {
		labels[i] = labelledFile{repo: sc.topo.Name(h.RepoID), through: h.Addressed, path: h.Path, to: &out.Items[i].Label}
	}
	return out, s.labelFiles(ctx, caller, labels)
}

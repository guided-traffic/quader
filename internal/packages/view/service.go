package view

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The bounds of what one request decides or matches in process. A request above a
// bound is refused, never answered with a partial set, because a partial set would
// make a count wrong without saying so.
const (
	// DefaultMaxRows bounds the versions of the repositories whose rows the decision
	// point decides one by one in Go: those whose row decision it cannot compile
	// (authz.RowCompiler, Q-API-489), an exposure rule with a version range among them.
	DefaultMaxRows = 200_000
	// DefaultMaxMatches bounds the versions a search term may match.
	DefaultMaxMatches = 100_000
)

// Options configure [New].
type Options struct {
	DB       meta.Runner
	Adapters Adapters
	// MaxRows and MaxMatches override the defaults; zero keeps them.
	MaxRows, MaxMatches int
	// Withheld reads what the requests' examinations keep from a caller who may not decide a remote's requests (remote-curation.md
	// Q-CUR-283); nil withholds nothing.
	Withheld rc.WithheldReader
	// Claims states the names global claims refuse a remote repository (repositories-and-proxy.md Q-REPO-18850); nil refuses none.
	Claims Claims
}

// Service is the read model.
type Service struct {
	db         meta.Runner
	adapters   Adapters
	maxRows    int
	maxMatches int
	examined   rc.WithheldReader
	claims     Claims
}

// New creates the service.
func New(o Options) (*Service, error) {
	if o.DB == nil || o.Adapters == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "view: a transaction runner and the adapters are required")
	}
	s := &Service{db: o.DB, adapters: o.Adapters, maxRows: o.MaxRows, maxMatches: o.MaxMatches, examined: o.Withheld, claims: o.Claims}
	if s.maxRows <= 0 {
		s.maxRows = DefaultMaxRows
	}
	if s.maxMatches <= 0 {
		s.maxMatches = DefaultMaxMatches
	}
	return s, nil
}

// read runs the statements of fn in one transaction with the server's JIT compilation off (Q-API-428): the view's statements read
// package_version_listing, whose estimates the planner cannot know (a remote OCI repository's tags are cache entries behind a view), so
// a statement that runs in milliseconds was costed above jit_above_cost and compiled for 0.3 to 0.5 s (measured on 2026-11-23, H-829).
func (s *Service) read(ctx context.Context, fn func(*q.Queries) error) error {
	return s.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("view: the transaction is not one of internal/meta/postgres")
		}
		if _, err := ptx.Exec(ctx, readSettings); err != nil {
			return err
		}
		return fn(q.New(ptx))
	})
}

// readSettings are the settings of every transaction of the service: no JIT compilation (Q-API-428), and the similarity of a similar
// word that the operator % of SearchSimilarWords reads (textfold.SimilarityThreshold, Q-API-500).
const readSettings = "SELECT set_config('jit', 'off', true), set_config('pg_trgm.similarity_threshold', '" +
	textfold.SimilarityThreshold + "', true)"

// SimilarRe is the expression of the names that hold a word of the vocabulary like the text as a whole word ([similarWords],
// textfold.WholeWords), "" for a text shorter than textfold.MinSimilar or without similar words. The similar rung of the package
// searches reads it (Q-API-500).
func SimilarRe(ctx context.Context, qs *q.Queries, text string) (string, error) {
	words, _, err := similarWords(ctx, qs, text)
	return textfold.WholeWords(words), err
}

// SimilarWords are the words of the vocabulary most like the folded text, the most similar first (Q-API-500), for a search of names
// outside the package statements (the documentation's, Q-ANS-20240).
func (s *Service) SimilarWords(ctx context.Context, text string) (words []string, err error) {
	if !textfold.HasSimilar(text) {
		return nil, nil
	}
	err = s.read(ctx, func(qs *q.Queries) (err error) {
		words, _, err = similarWords(ctx, qs, text)
		return err
	})
	return words, err
}

// similarWords reads the similar words in a transaction with the service's settings (SearchSimilarWords); near are those one edit away
// from the text, the first of them (Q-API-13410).
func similarWords(ctx context.Context, qs *q.Queries, text string) (words, near []string, err error) {
	if !textfold.HasSimilar(text) {
		return nil, nil, nil
	}
	n := textfold.NearOf(text)
	rows, err := qs.SearchSimilarWords(ctx, q.SearchSimilarWordsParams{
		NameText: text, HeadLow: n.HeadLow, HeadHigh: n.HeadHigh, TailLow: n.TailLow, TailHigh: n.TailHigh, Swaps: n.Swaps,
		MaxRows: textfold.SimilarWords,
	})
	words = make([]string, len(rows))
	for i, r := range rows {
		words[i] = r.Word
		if r.Score >= 1 {
			near = words[:i+1]
		}
	}
	return words, near, err
}

// tooBroad refuses a list whose parameter param matches more than one request decides.
func tooBroad(param, what string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, what+" covers more versions than one request decides; narrow it by format, repository or name.",
		errs.WithFields(errs.InvalidValue(param, errs.ReasonTooBroad, "covers more versions than one request decides; narrow it by format, repository or name")))
}

// Scope is what a caller may read, as the statements of the view take it.
type Scope struct {
	topo  Topology
	whole []int64
	// readable are the compiled row decisions of the repositories the statements decide row by row themselves (Q-API-489), and
	// readableJSON the form the statements take; compiled are their IDs, sorted.
	readable     rowfilter.Filter
	readableJSON json.RawMessage
	compiled     []int64
	rows         []string
	// rowRepos are the repositories that have any of rows, sorted.
	rowRepos        []int64
	virtualReadable map[int64]bool
	// wiki is the wiki question of the caller's read scope (authz.ReadScope.MayReadWiki); nil answers no.
	wiki func(repo qname.Repo, pkg, version string) bool
	// path is the question of a file of a version by its path (authz.PathReader.MayReadPath); nil answers no.
	path func(repo qname.Repo, pkg, version, path string) bool
	// packageRead says whether the caller may read every version of a package of a repository the statements decide with a compiled
	// filter without a version expression: the repository's patterns admit the name, no examination withholds the package whole
	// (Q-CUR-123680), no global claim refuses the name, and the decision point allows the package.
	packageRead func(repoID int64, name string) bool
	// through says which virtual repositories put a request for a name to a member (claimed.go); nil leaves none out.
	through *Through
	// hold is the question of the serve point of stored content whether a download of the file would be served to the caller now
	// (WithHold); nil asks nothing.
	hold Hold
	// uploaders: the caller is told who uploaded (ScopeRequest.Uploaders).
	uploaders bool
}

// Hold answers what a download of the stored file at a path of a repository would answer the caller now: the code of the check that
// would refuse it or that it would wait for (the malware gate, the vulnerability block, the delivery rules, the signature gate), ""
// when it would be served (internal/files Service.Hold over sgate.Serve.Hold).
type Hold func(ctx context.Context, repo qname.Repo, path string) (string, error)

// WithHold returns the scope with the question of the serve point (formats/oci.md R-OCI-040): a member the format read from a file's
// content goes to a caller only while a download of every such file would be served to the caller.
func (sc Scope) WithHold(h Hold) Scope {
	sc.hold = h
	return sc
}

// MayReadPath reports whether the caller may read the file at a canonical path of a version in a repository: the decision the
// format's serving of that file makes for a read (formats.ViewData.ContentPaths). A scope without the question answers no.
func (sc Scope) MayReadPath(repo qname.Repo, pkg, version, path string) bool {
	return sc.path != nil && sc.path(repo, pkg, version, path)
}

// MayReadWiki reports whether the caller may read the wiki of a package version in a repository (R-AUTHZ-034, R-API-058): the
// question of a management answer that carries wiki content. It asks nothing of the audit: the caller reads the version and asked
// about a part of it.
func (sc Scope) MayReadWiki(repo qname.Repo, pkg, version string) bool {
	return sc.wiki != nil && sc.wiki(repo, pkg, version)
}

// Repos returns the physical repositories the scope may have a row of, sorted: those read whole, those whose rows the statements
// decide, and those with a row the decision point decided readable.
func (sc Scope) Repos() []int64 {
	out := append(append(slices.Clone(sc.whole), sc.rowRepos...), sc.compiled...)
	slices.Sort(out)
	return slices.Compact(out)
}

// Topology returns the topology the scope was built on.
func (sc Scope) Topology() Topology { return sc.topo }

// holders returns the repositories that show a version of the package held by the physical
// repositories: those, and the virtual repositories of the same format that contain them
// and that the caller may read, without one whose route puts a request for the name to none of them
// (repositories-and-proxy.md Q-REPO-234560). A generic virtual repository whose member is of another
// format serves that member's stored files by path, never its packages to the format's
// clients (formats/generic.md R-GENERIC-027), so it holds no version. Local repositories
// come first, then remote, then virtual; each group is sorted.
func (sc Scope) holders(ctx context.Context, name string, physical []int64) ([]int64, error) {
	set := map[int64]bool{}
	for _, id := range physical {
		set[id] = true
		held, _ := sc.topo.Repository(id)
		for _, v := range sc.topo.Containers(id) {
			if vr, _ := sc.topo.Repository(v); set[v] || !sc.virtualReadable[v] || vr.Format != held.Format {
				continue
			}
			refused, err := sc.through.Refuses(ctx, v, id, name)
			if err != nil {
				return nil, err
			}
			if !refused {
				set[v] = true
			}
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	rank := func(id int64) int {
		c, _ := sc.topo.Class(id)
		switch c {
		case repository.Local:
			return 0
		case repository.Remote:
			return 1
		}
		return 2
	}
	sort.Slice(out, func(i, j int) bool {
		if ri, rj := rank(out[i]), rank(out[j]); ri != rj {
			return ri < rj
		}
		return sc.topo.Less(out[i], out[j])
	})
	return out, nil
}

// holderNames are the names of the repositories of holders.
func (sc Scope) holderNames(ctx context.Context, name string, physical []int64) ([]qname.Repo, error) {
	ids, err := sc.holders(ctx, name, physical)
	return sc.topo.Names(ids), err
}

// ScopeRequest narrows the rows the scope has to decide one by one: the statements
// of the request intersect with it anyway, so a narrower request decides less.
type ScopeRequest struct {
	Formats    []string
	NamePrefix string
	ExactName  string
	// Decides reports whether the caller decides the requests of a remote repository (manage, remote-curation.md R-CUR-005); nil
	// decides none. Of a remote it does not decide, the caller is not shown what a request's examination withholds (Q-CUR-283).
	Decides func(repoID int64) bool
	// Uploaders says that the caller is told who uploaded a file (edge.InternalCaller, signatures.md Q-SIG-2240); false replaces the
	// members of a version's metadata that name it (Data.OutsideMetadata).
	Uploaders bool
}

// Scope builds the scope of a caller: the repositories that need no per-row
// decision, and the readable rows of the others. virtualReadable are the virtual
// repositories the caller may read; they decide which of them a version is shown
// in.
func (s *Service) Scope(ctx context.Context, rs authz.ReadScope, topo Topology, virtualReadable []int64, r ScopeRequest) (Scope, error) {
	sc := Scope{topo: topo, virtualReadable: map[int64]bool{}, wiki: rs.MayReadWiki, readable: rowfilter.Filter{}, uploaders: r.Uploaders}
	var (
		examined map[int64]rc.Withheld
		refused  refusedIn
	)
	sc.packageRead = func(id int64, name string) bool {
		key := topo.Name(id)
		return topo.Admits(id, name) && !examined[id].Package(name) && !refused.holds(id, name) &&
			(rs.Shape(key) == authz.ReadAll || rs.MayRead(key, name, ""))
	}
	if pr, ok := rs.(authz.PathReader); ok {
		sc.path = pr.MayReadPath
	}
	for _, v := range virtualReadable {
		sc.virtualReadable[v] = true
	}
	var rowIDs []int64
	for _, id := range topo.Physical() {
		switch shape := rs.Shape(topo.Name(id)); {
		case shape == authz.ReadAll && !topo.Restricts(id):
			sc.whole = append(sc.whole, id)
		case shape == authz.ReadNone:
		default:
			// A repository with include or exclude patterns serves only the names they admit (R-REPO-005), whatever the caller may
			// read, and a narrowed read depends on the row: the statements decide its rows with the compiled decision (Q-API-489),
			// and the decision point decides them one by one where it cannot compile it.
			if f, ok := compiledRows(rs, shape, topo, id); ok {
				switch {
				case slices.ContainsFunc(f.Alts, func(a [][]rowfilter.Set) bool { return len(a) == 0 }):
					// An alternative without a factor reads every row: the repository is read whole.
					sc.whole = append(sc.whole, id)
				case len(f.Alts) > 0:
					sc.readable[id] = f
					sc.compiled = append(sc.compiled, id)
				}
				continue
			}
			rowIDs = append(rowIDs, id)
		}
	}
	read := append(append(slices.Clone(sc.whole), sc.compiled...), rowIDs...)
	var err error
	examined, err = s.examinedOf(ctx, topo, read, r.Decides)
	if err != nil {
		return Scope{}, err
	}
	sc.withhold(examined)
	refused, err = s.refusedOf(ctx, topo, read, r.Decides, func(v int64) bool { return sc.virtualReadable[v] })
	if err != nil {
		return Scope{}, err
	}
	sc.refuse(refused)
	sc.through = NewThrough(s.claims, topo)
	sc.readableJSON = sc.readable.JSON()
	if len(rowIDs) == 0 {
		return sc, nil
	}
	formats := s.formatsOf(r.Formats)
	if len(formats) == 0 {
		return sc, nil
	}
	var cands []q.PackageViewCandidatesRow
	err = s.read(ctx, func(qs *q.Queries) (err error) {
		cands, err = qs.PackageViewCandidates(ctx, q.PackageViewCandidatesParams{
			Keys: ids(rowIDs), Formats: keys(formats), NamePrefix: textfold.Fold(r.NamePrefix), ExactName: r.ExactName, MaxRows: rows32(s.maxRows + 1),
		})
		return err
	})
	if err != nil {
		return Scope{}, err
	}
	if len(cands) > s.maxRows {
		return Scope{}, tooBroad("repository", "The repositories you may read only in part")
	}
	for _, c := range cands {
		if !topo.Admits(c.RepoID, c.Name) || examined[c.RepoID].Version(c.Name, c.Version) || refused.holds(c.RepoID, c.Name) {
			continue
		}
		if name := topo.Name(c.RepoID); rs.Shape(name) == authz.ReadAll || rs.MayRead(name, c.Name, c.Version) {
			sc.rows = append(sc.rows, rowKey(c.RepoID, c.Name, c.Version))
			sc.rowRepos = append(sc.rowRepos, c.RepoID)
		}
	}
	slices.Sort(sc.rowRepos)
	sc.rowRepos = slices.Compact(sc.rowRepos)
	return sc, nil
}

// examinedOf reads what the requests' examinations withhold in the remote repositories of ids the caller does not decide.
func (s *Service) examinedOf(ctx context.Context, topo Topology, ids []int64, decides func(int64) bool) (map[int64]rc.Withheld, error) {
	if s.examined == nil {
		return nil, nil
	}
	var remotes []int64
	for _, id := range ids {
		if c, _ := topo.Class(id); c == repository.Remote && (decides == nil || !decides(id)) {
			remotes = append(remotes, id)
		}
	}
	if len(remotes) == 0 {
		return nil, nil
	}
	return s.examined(ctx, remotes)
}

// withhold narrows the row decision of each repository by what is withheld in it (Q-CUR-283): a repository read whole is then decided
// row by row with that factor, one decided with a filter gets the factor added. A package withheld whole is excluded by its name, the
// withheld versions of another by its name and their versions (an exclude of either holds the row back only where both match).
func (sc *Scope) withhold(withheld map[int64]rc.Withheld) {
	for id, w := range withheld {
		factors := withheldFactors(w)
		if len(factors) == 0 {
			continue
		}
		sc.narrow(id, func(f rowfilter.Repo) rowfilter.Repo {
			for _, factor := range factors {
				f = f.And(factor)
			}
			return f
		})
	}
}

// narrow adds to the row decision of a repository: one read whole is then decided row by row by what is added alone.
func (sc *Scope) narrow(id int64, add func(rowfilter.Repo) rowfilter.Repo) {
	f, ok := sc.readable[id]
	if slices.Contains(sc.whole, id) {
		sc.whole = slices.DeleteFunc(sc.whole, func(x int64) bool { return x == id })
		sc.compiled = append(sc.compiled, id)
		slices.Sort(sc.compiled)
		f, ok = rowfilter.All(), true
	}
	if ok { // else decided row by row in Go: the candidates leave the rows out
		sc.readable[id] = add(f)
	}
}

// withheldFactors are the factors of a row decision that hold back what w withholds.
func withheldFactors(w rc.Withheld) [][]rowfilter.Set {
	var out [][]rowfilter.Set
	for _, name := range w.Names() {
		exact := "^" + regexp.QuoteMeta(name) + "$"
		if w.Package(name) {
			out = append(out, []rowfilter.Set{{NameExclude: exact}})
			continue
		}
		versions := w.Versions(name)
		if len(versions) == 0 {
			continue
		}
		quoted := make([]string, len(versions))
		for i, v := range versions {
			quoted[i] = regexp.QuoteMeta(v)
		}
		// Versions compare without case (rc.Withheld.Version); (?i) leads the expression, where both PostgreSQL and Go read it.
		out = append(out, []rowfilter.Set{{NameExclude: exact}, {VersionExclude: "(?i)^(?:" + strings.Join(quoted, "|") + ")$"}})
	}
	return out
}

// compiledRows is the row decision of a repository the caller reads whole or row by row, with the repository's include and exclude
// patterns, as the statements apply it; ok is false where the decision point cannot compile it or the patterns are not over the name.
func compiledRows(rs authz.ReadScope, shape authz.ReadShape, topo Topology, id int64) (rowfilter.Repo, bool) {
	include, exclude, ok := topo.NameRegexps(id)
	if !ok {
		return rowfilter.Repo{}, false
	}
	f := rowfilter.All()
	if shape != authz.ReadAll {
		rc, ok := rs.(authz.RowCompiler)
		if !ok {
			return rowfilter.Repo{}, false
		}
		if f, ok = rc.CompileRows(topo.Name(id)); !ok {
			return rowfilter.Repo{}, false
		}
	}
	return f.And([]rowfilter.Set{{NameInclude: include, NameExclude: exclude}}), true
}

// readableArg is the readable argument of the statements across repositories, "{}" for none.
func (sc Scope) readableArg() json.RawMessage {
	if sc.readableJSON == nil {
		return json.RawMessage("{}")
	}
	return sc.readableJSON
}

// keys and ids turn a nil slice into an empty one: the driver sends a nil slice as
// NULL, and "= ANY(NULL)" is NULL, which would drop every row of a statement that
// negates it.
func keys(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func ids(in []int64) []int64 {
	if in == nil {
		return []int64{}
	}
	return in
}

// rows32 is a row limit as the statements take it.
func rows32(n int) int32 { return int32(min(max(n, 0), math.MaxInt32)) }

// rowKey is the entry of the readable rows: "<repository id>\x1f<name>\x1f<version>", the form the statements compare
// (packages.repo_id, never the qualified name they return). The text stands for one row: the ID is digits, no name holds U+001F
// (packages.Insert refuses it), and the version is the last part, whatever it holds.
func rowKey(repoID int64, name, version string) string {
	return strconv.FormatInt(repoID, 10) + "\x1f" + name + "\x1f" + version
}

// formatsOf narrows the asked formats to those with an adapter; no asked format
// means every format that has one.
func (s *Service) formatsOf(asked []string) []string {
	have := s.adapters.Formats()
	if len(asked) == 0 {
		return have
	}
	var out []string
	for _, f := range asked {
		if slices.Contains(have, f) && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// Filter narrows the list of packages (R-API-029).
type Filter struct {
	Formats []string
	// Repositories are the keys as sent; a virtual repository stands for its
	// members. HasRepositories distinguishes no filter from a filter that names
	// nothing.
	Repositories    []qname.Repo
	HasRepositories bool
	// Project narrows the list to the physical repositories of that project
	// (Q-UI-129); it combines with Repositories by intersection.
	Project     string
	Q           string
	Keyword     string
	NamePrefix  string
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	// Deprecated keeps the packages whose latest visible version is deprecated (R-API-085).
	Deprecated bool
	// Signed keeps a package whose latest visible version carries a verified signature (R-ANS-057, Q-ANS-122).
	Signed bool
	// DependsOn keeps a package with a visible version that depends on the package of this normalized name, or on a name it provides
	// (R-API-086); the filter takes one format, the name's.
	DependsOn string
	// Names keeps the packages of these normalized names of the one format asked (R-API-029): a version's page asks which of its
	// dependencies the repositories that hold it hold. HasNames tells no filter from a filter that names no package.
	Names    []string
	HasNames bool
}

// Order is the sort of the list: name, createdAt, updatedAt, relevance (the best match first, R-ANS-057) or grade (the best grade of
// R-VULN-038 first, -grade the worst; a package without a stored grade last in both directions, api-and-ui.md Q-UI-373).
type Order struct {
	Sort string
	Desc bool
}

// After is the position after which a page starts: the sort-key values of the last
// package of the previous page.
type After struct {
	Time      time.Time
	Name      string
	Format    string
	Relevance int64
	// Grade is the grade key of the sort grade (Package.GradeKey).
	Grade int64
}

// Key returns the sort-key values of a package in the order the statement compares
// them, for the cursor. The statement compares the normalized name, which the display
// name of a case-preserving format does not equal.
func (o Order) Key(p Package) []string {
	switch o.Sort {
	case "createdAt":
		return []string{p.CreatedAt.UTC().Format(time.RFC3339Nano), p.Key, p.Format}
	case "updatedAt":
		return []string{p.UpdatedAt.UTC().Format(time.RFC3339Nano), p.Key, p.Format}
	case "relevance":
		return []string{strconv.FormatInt(p.Relevance, 10), p.Key, p.Format}
	case "grade":
		return []string{strconv.FormatInt(p.GradeKey, 10), p.Key, p.Format}
	}
	return []string{p.Key, p.Format}
}

// ParseAfter reads the cursor values of [Order.Key].
func (o Order) ParseAfter(key []string) (*After, error) {
	switch o.Sort {
	case "createdAt", "updatedAt":
		if len(key) != 3 {
			return nil, errBadCursor
		}
		t, err := time.Parse(time.RFC3339Nano, key[0])
		if err != nil {
			return nil, errBadCursor
		}
		return &After{Time: t, Name: key[1], Format: key[2]}, nil
	case "relevance", "grade":
		if len(key) != 3 {
			return nil, errBadCursor
		}
		r, err := strconv.ParseInt(key[0], 10, 64)
		if err != nil {
			return nil, errBadCursor
		}
		if o.Sort == "grade" {
			return &After{Grade: r, Name: key[1], Format: key[2]}, nil
		}
		return &After{Relevance: r, Name: key[1], Format: key[2]}, nil
	}
	if len(key) != 2 {
		return nil, errBadCursor
	}
	return &After{Name: key[0], Format: key[1]}, nil
}

var errBadCursor = errors.New("view: the cursor does not hold the values of the sort")

// errNoContents is a VersionFilter.Text or a VersionFilter.Tags on a format whose versions name no content (Q-API-51940).
var errNoContents = errors.New("view: the versions of the format name no content")

// IsNoContents reports whether err is the refusal of a text for a format whose versions name no content.
func IsNoContents(err error) bool { return errors.Is(err, errNoContents) }

// IsBadCursor reports whether err came from [Order.ParseAfter].
func IsBadCursor(err error) bool { return errors.Is(err, errBadCursor) }

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// expand maps the repositories a request names to the physical ones they stand for, a virtual repository the caller does not read to
// none ([Topology.ExpandFor]). Every filter by repository of the package view goes through it.
func (sc Scope) expand(names []qname.Repo) []int64 {
	return sc.topo.ExpandFor(sc.topo.IDs(names), func(v int64) bool { return sc.virtualReadable[v] })
}

// reposOf expands the repository filter to physical repositories.
func (sc Scope) reposOf(f Filter) []int64 {
	if !f.HasRepositories {
		return nil
	}
	return sc.expand(f.Repositories)
}

// inProject turns the project of a filter into a repository filter: the physical repositories of the project,
// intersected with the repositories the filter names (a virtual repository the caller reads standing for its members). A filter
// without a project is returned as it is. A project whose repositories the filter excludes lists nothing.
func (sc Scope) inProject(f Filter) Filter {
	if f.Project == "" {
		return f
	}
	physical := sc.topo.physical
	if f.HasRepositories {
		physical = sc.expand(f.Repositories)
	}
	var in []qname.Repo
	for _, id := range physical {
		if n := sc.topo.Name(id); n.Project == f.Project {
			in = append(in, n)
		}
	}
	f.Repositories, f.HasRepositories, f.Project = in, true, ""
	return f
}

// List returns at most limit+1 packages after the position, in the order, so that
// the caller learns whether a next page exists. Every member counts the versions the
// scope holds.
func (s *Service) List(ctx context.Context, sc Scope, f Filter, o Order, after *After, limit int) ([]Package, error) {
	formats := s.formatsOf(f.Formats)
	if len(formats) == 0 || (f.HasNames && len(f.Names) == 0) {
		return nil, nil
	}
	f = sc.inProject(f)
	repos := intersectOrAll(sc.Repos(), sc.reposOf(f), f.HasRepositories)
	var qIDs, kwIDs []int64
	var qRanks []int32
	var err error
	if f.Q != "" {
		if qIDs, qRanks, err = s.findRanked(ctx, formats, Find{Repos: sc.topo.Texts(repos), Text: f.Q}); err != nil {
			return nil, err
		}
		wiki, err := s.findWiki(ctx, sc, formats, Find{Repos: sc.topo.Texts(repos), Text: f.Q})
		if err != nil {
			return nil, err
		}
		if qIDs, qRanks = withWiki(qIDs, qRanks, wiki); len(qIDs) > s.maxMatches {
			return nil, tooBroad("q", "The search term")
		}
	}
	if f.Keyword != "" {
		if kwIDs, err = s.find(ctx, formats, Find{Repos: sc.topo.Texts(repos), Keyword: f.Keyword}); err != nil {
			return nil, err
		}
	}
	var depIDs []int64
	if f.Deprecated {
		if depIDs, err = s.deprecated(ctx, formats, sc.topo.Texts(repos)); err != nil {
			return nil, err
		}
	}
	var dependIDs []int64
	if f.DependsOn != "" {
		if dependIDs, err = s.dependentVersions(ctx, sc, f.DependsOn, sc.ofFormats(repos, formats)); err != nil {
			return nil, err
		}
	}
	withheld, err := s.withheld(ctx, sc, formats, repos)
	if err != nil {
		return nil, err
	}
	similar := ""
	if f.Q != "" {
		if err := s.read(ctx, func(qs *q.Queries) (err error) {
			similar, err = SimilarRe(ctx, qs, textfold.Fold(f.Q))
			return err
		}); err != nil {
			return nil, err
		}
	}
	walk := walks(f, o)
	var walkRepos []int64
	if walk {
		if walkRepos = sc.ofFormats(repos, formats); len(walkRepos) == 0 {
			return nil, nil
		}
	}
	p := q.PackageViewListParams{
		Sort: o.Sort, Descending: o.Desc, MaxRows: rows32(limit + 1), Walk: walk, WalkRepos: ids(walkRepos),
		Withheld: ids(withheld), Formats: keys(formats), HasRepos: f.HasRepositories, Repos: ids(repos),
		NamePrefix: textfold.Fold(f.NamePrefix), Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
		Q: textfold.Fold(f.Q), QLike: textfold.Contains(textfold.Fold(f.Q)), QWord: textfold.WordStart(textfold.Fold(f.Q)),
		QSimilar: similar, QIds: ids(qIDs), QRanks: ranks(qRanks),
		Keyword: f.Keyword, KeywordIds: ids(kwIDs), Signed: f.Signed,
		Deprecated: f.Deprecated, DeprecatedIds: ids(depIDs), Depends: f.DependsOn != "", DependsIds: ids(dependIDs), Names: keys(f.Names),
		HasFrom: f.CreatedFrom != nil, CreatedFrom: stamp(f.CreatedFrom),
		HasTo: f.CreatedTo != nil, CreatedTo: stamp(f.CreatedTo),
	}
	if after != nil {
		p.HasAfter, p.AfterName, p.AfterFormat, p.AfterRelevance, p.AfterGrade = true, after.Name, after.Format, after.Relevance, after.Grade
		p.AfterTime = stamp(&after.Time)
	}
	pkgs, err := s.packages(ctx, sc, p, withheld, f.HasRepositories, repos)
	return listed(pkgs), err
}

// maxListedDescription is how many characters of a description a list carries (Q-API-94810).
const maxListedDescription = 500

// listed cuts the packages' descriptions to what a list carries: a longer one ends with an ellipsis. Package answers it whole.
func listed(pkgs []Package) []Package {
	for i := range pkgs {
		if d := pkgs[i].Description; d != nil && utf8.RuneCountInString(*d) > maxListedDescription {
			short := string([]rune(*d)[:maxListedDescription-1]) + "…"
			pkgs[i].Description = &short
		}
	}
	return pkgs
}

// walks reports whether the list statement reads the page's packages first, in the order of the name (the walk of PackageViewList,
// H-1683): only the name decides the order and no filter needs the versions of every package to decide a package. A text, a keyword,
// deprecated, signed, dependsOn and the creation times are decided on a package's visible versions, the sorts by time and by relevance
// on all of them, and the name prefix matches the lower-cased name, which the order of the name does not hold together. Names keep a
// handful of packages, whose versions the statement reads without a walk.
func walks(f Filter, o Order) bool {
	return o.Sort == "name" && f.Q == "" && f.Keyword == "" && f.NamePrefix == "" && !f.Deprecated && !f.Signed && f.DependsOn == "" &&
		f.CreatedFrom == nil && f.CreatedTo == nil && !f.HasNames
}

// Package returns one package, found false when the scope holds no version of it.
func (s *Service) Package(ctx context.Context, sc Scope, format, name string) (Package, bool, error) {
	if len(s.formatsOf([]string{format})) == 0 {
		return Package{}, false, nil
	}
	universe := sc.Repos()
	withheld, err := s.withheld(ctx, sc, []string{format}, universe)
	if err != nil {
		return Package{}, false, err
	}
	p := q.PackageViewListParams{
		Sort: "name", MaxRows: 1, Withheld: ids(withheld), Formats: []string{format},
		ExactFormat: format, ExactName: name, Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
		Repos: []int64{}, QIds: []int64{}, QRanks: []int32{}, KeywordIds: []int64{}, DeprecatedIds: []int64{}, DependsIds: []int64{},
		WalkRepos: []int64{}, Names: []string{},
	}
	ps, err := s.packages(ctx, sc, p, withheld, false, nil)
	if err != nil || len(ps) == 0 {
		return Package{}, false, err
	}
	return ps[0], true, nil
}

func intersectOrAll(all, only []int64, restricted bool) []int64 {
	if !restricted {
		return all
	}
	var out []int64
	for _, k := range all {
		if slices.Contains(only, k) {
			out = append(out, k)
		}
	}
	return out
}

// find asks the adapters of the formats for the versions that match and keeps the
// ones in scope. The list is a superset the statement intersects with the rows the
// caller may read.
func (s *Service) find(ctx context.Context, formats []string, f Find) ([]int64, error) {
	var ids []int64
	for _, fm := range formats {
		a, ok := s.adapters.For(fm)
		if !ok {
			continue
		}
		got, err := a.Find(ctx, f, s.maxMatches)
		if err != nil {
			return nil, err
		}
		ids = append(ids, got...)
	}
	if len(ids) > s.maxMatches {
		return nil, tooBroad("q", "The search term")
	}
	return ids, nil
}

// deprecated asks the adapters of the formats for the stored versions they call deprecated (R-API-085), bounded as a search is: the
// statement keeps a package whose latest visible version is among them.
func (s *Service) deprecated(ctx context.Context, formats []string, repos []string) ([]int64, error) {
	var ids []int64
	for _, fm := range formats {
		a, ok := s.adapters.For(fm)
		if !ok {
			continue
		}
		got, err := a.Deprecated(ctx, repos, s.maxMatches)
		if err != nil {
			return nil, err
		}
		ids = append(ids, got...)
	}
	if len(ids) > s.maxMatches {
		return nil, tooBroad("deprecated", "The filter deprecated")
	}
	return ids, nil
}

// findRanked is find with the rank of each version (R-ANS-057): an adapter that is a [Ranker] ranks its matches, every other
// adapter's matches rank 0. The two lists are side by side, as the list statement takes them.
func (s *Service) findRanked(ctx context.Context, formats []string, f Find) ([]int64, []int32, error) {
	var out []int64
	var rs []int32
	for _, fm := range formats {
		a, ok := s.adapters.For(fm)
		if !ok {
			continue
		}
		if r, ok := a.(Ranker); ok {
			got, err := r.FindRanked(ctx, f, s.maxMatches)
			if err != nil {
				return nil, nil, err
			}
			for _, m := range got {
				out, rs = append(out, m.ID), append(rs, int32(min(max(m.Rank, 0), 999))) //nolint:gosec // bounded to 0..999
			}
			continue
		}
		got, err := a.Find(ctx, f, s.maxMatches)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, got...)
		rs = append(rs, make([]int32, len(got))...)
	}
	if len(out) > s.maxMatches {
		return nil, nil, tooBroad("q", "The search term")
	}
	return out, rs, nil
}

// findWiki asks the formats with a wiki finder ([WikiFinder]) for the versions whose wiki text matches, bounded as a search is, and keeps
// those whose wiki the caller may read (R-API-029, R-AUTHZ-034, Q-API-568): one lookup of the found versions' repositories, names and
// versions, then the scope's wiki question for each in the repository whose row it is, a virtual repository's member included. A version
// the caller may read and whose wiki it may not is found by its name and description only.
func (s *Service) findWiki(ctx context.Context, sc Scope, formats []string, f Find) ([]int64, error) {
	var found []int64
	for _, fm := range formats {
		a, ok := s.adapters.For(fm)
		if !ok {
			continue
		}
		w, ok := a.(WikiFinder)
		if !ok {
			continue
		}
		got, err := w.FindWiki(ctx, f, s.maxMatches)
		if err != nil {
			return nil, err
		}
		found = append(found, got...)
	}
	if len(found) > s.maxMatches {
		return nil, tooBroad("q", "The search term")
	}
	rows, err := s.versionsByID(ctx, found)
	if err != nil {
		return nil, err
	}
	return sc.wikiReadable(rows), nil
}

// versionsByID reads the live versions among ids with their repository, package and format, in one statement; none for no id.
func (s *Service) versionsByID(ctx context.Context, found []int64) ([]q.PackageViewVersionsByIDRow, error) {
	if len(found) == 0 {
		return nil, nil
	}
	var rows []q.PackageViewVersionsByIDRow
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewVersionsByID(ctx, found)
		return err
	})
	return rows, err
}

// wikiReadable keeps the ids of the versions whose wiki the caller may read in the repository whose row each is (MayReadWiki).
func (sc Scope) wikiReadable(rows []q.PackageViewVersionsByIDRow) []int64 {
	var out []int64
	for _, r := range rows {
		if sc.MayReadWiki(sc.topo.Name(r.RepoID), r.Name, r.Version) {
			out = append(out, r.ID)
		}
	}
	return out
}

// withWiki adds the versions found by their wiki text to the matches of the search with the rank [WikiRank]; a version found by its name,
// description or keywords keeps that match and its rank.
func withWiki(ids []int64, rs []int32, wiki []int64) ([]int64, []int32) {
	if len(wiki) == 0 {
		return ids, rs
	}
	have := make(map[int64]bool, len(ids))
	for _, id := range ids {
		have[id] = true
	}
	for _, id := range wiki {
		if !have[id] {
			have[id] = true
			ids, rs = append(ids, id), append(rs, WikiRank)
		}
	}
	return ids, rs
}

// ranks turns a nil slice into an empty one, as [ids] does.
func ranks(in []int32) []int32 {
	if in == nil {
		return []int32{}
	}
	return in
}

func (s *Service) withheld(ctx context.Context, sc Scope, formats []string, repos []int64) ([]int64, error) {
	texts := sc.topo.Texts(repos)
	var ids []int64
	for _, fm := range formats {
		a, ok := s.adapters.For(fm)
		if !ok {
			continue
		}
		got, err := a.Withheld(ctx, texts)
		if err != nil {
			return nil, err
		}
		ids = append(ids, got...)
	}
	return ids, nil
}

// packages runs the list statement and decorates its rows.
func (s *Service) packages(ctx context.Context, sc Scope, p q.PackageViewListParams, withheld []int64, hasRepos bool, repos []int64) ([]Package, error) {
	var rows []q.PackageViewListRow
	p.AnyFile, p.LeadName, p.Document = s.fetchRules()
	// A list of ids (a search's matches, a keyword's, the deprecated versions, the dependents of dependsOn) is planned for its values: a
	// generic plan, which a prepared statement takes after its fifth run, knows neither its length nor the clause it makes void, and the
	// list filtered by 5,000 dependents ran 1.5 s with it and 0.15 s planned for its values (Q-API-459, docs/developer/packages.md). So
	// is the walk of a page by the name, the one package of exact_name and the packages of names: a generic plan keeps the clauses not
	// asked and cannot take the index of the names through "NOT walk OR …" or "cardinality(names) = 0 OR …", and read every version of
	// the scope again (H-1683).
	custom := len(p.QIds) > 0 || len(p.KeywordIds) > 0 || len(p.DeprecatedIds) > 0 || len(p.DependsIds) > 0 || len(p.Names) > 0 || p.Walk ||
		p.ExactName != ""
	if err := s.read(ctx, func(qs *q.Queries) (err error) {
		if custom {
			if err := qs.SearchCustomPlans(ctx); err != nil {
				return err
			}
		}
		rows, err = qs.PackageViewList(ctx, p)
		return err
	}); err != nil || len(rows) == 0 {
		return nil, err
	}
	pkgs := make([]Package, len(rows))
	keys := make([]string, len(rows))
	for i, r := range rows {
		pkgs[i] = Package{
			ID: ID(r.Format, r.Name), Format: r.Format, Name: r.DisplayName, Key: r.Name,
			CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
			VersionCount: r.VersionCount, DownloadCount: r.Downloads, Relevance: r.Relevance, GradeKey: r.GradeKey, Similar: r.SimilarName,
		}
		keys[i] = r.Format + "\x1f" + r.Name
	}
	vrows, err := s.latestCandidates(ctx, sc, keys, withheld, hasRepos, repos)
	if err != nil {
		return nil, err
	}
	// The candidates of each package row: its highest release, its highest pre-release and a remote OCI repository's highest tag
	// (PackageViewLatest); a row with a candidate is a repository that holds a visible version.
	byPkg := map[string][]q.PackageViewVersionsRow{}
	pkgOf := map[int64]int64{}
	lf := listFlags{rowsOf: map[string][]int64{}}
	for _, v := range vrows {
		k := v.Format + "\x1f" + v.Name
		byPkg[k] = append(byPkg[k], q.PackageViewVersionsRow{
			VersionID: v.VersionID, Format: v.Format, Name: v.Name, Version: v.Version, CreatedAt: v.CreatedAt, RepoID: v.RepoID,
		})
		pkgOf[v.VersionID] = v.PackageID
		lf.add(s.adapters, v.Format, k, v.PackageID)
	}
	if lf.flagged, err = s.flaggedVersions(ctx, lf.ids); err != nil {
		return nil, err
	}
	// The latest version of each package, by the format's order or as its format names it (namedLatest), and the row to describe it by.
	latests := make([]q.PackageViewVersionsRow, len(pkgs))
	var picks []latestPick
	var picked []int
	for i := range pkgs {
		vs := byPkg[keys[i]]
		a, _ := s.adapters.For(pkgs[i].Format)
		l, ok := latestOf(lf.adapter(a, keys[i]), vs)
		if !ok {
			continue
		}
		picks, picked = append(picks, latestPick{pkgID: pkgOf[l.VersionID], row: l}), append(picked, i)
		held := make([]int64, 0, len(vs))
		for _, v := range vs {
			held = append(held, v.RepoID)
		}
		if pkgs[i].Repositories, err = sc.holderNames(ctx, pkgs[i].Key, held); err != nil {
			return nil, err
		}
	}
	if err := namedLatest(ctx, s.adapters, sc.topo, picks, func(ctx context.Context, pkgIDs []int64, versions []string) ([]q.PackageViewVersionsRow, error) {
		return s.versionRows(ctx, sc, pkgIDs, versions, false, withheld)
	}); err != nil {
		return nil, err
	}
	byFormat := map[string][]Version{}
	for j, i := range picked {
		l := picks[j].row
		latests[i] = l
		pkgs[i].LatestVersion, pkgs[i].LatestVersionID, pkgs[i].LatestRepo = l.Version, l.VersionID, sc.topo.Name(l.RepoID)
		byFormat[pkgs[i].Format] = append(byFormat[pkgs[i].Format], sc.topo.Version(l.VersionID, l.Format, l.RepoID, l.Name, l.Version))
	}
	data := map[int64]Data{}
	for format, vs := range byFormat {
		a, _ := s.adapters.For(format)
		got, err := a.Describe(ctx, vs, FieldSummary, func(string) bool { return true })
		if err != nil {
			return nil, err
		}
		for id, d := range got {
			data[id] = d
		}
	}
	for i := range pkgs {
		if d, ok := data[latests[i].VersionID]; ok {
			pkgs[i].Keywords, pkgs[i].Deprecation = d.Keywords, d.Deprecation
			if kind, ok := d.Metadata["kind"].(string); ok {
				pkgs[i].Kind = kind
			}
			if p, ok := d.Metadata["modelPackaging"].(string); ok {
				pkgs[i].ModelPackaging = p
			}
			// A model's latest commit is named by its refs in the lists, never by its hash (R-UI-283).
			if raw, ok := d.Metadata["refs"]; ok {
				pkgs[i].LatestRefs = append([]Ref{}, refsOf(raw)...)
				pkgs[i].LatestCommittedAt = committedAtOf(d.Metadata)
			}
			if d.Description != "" {
				desc := d.Description
				pkgs[i].Description = &desc
			}
		}
		if pkgs[i].Keywords == nil {
			pkgs[i].Keywords = []string{}
		}
		if pkgs[i].Repositories == nil {
			pkgs[i].Repositories = []qname.Repo{}
		}
	}
	return pkgs, nil
}

// latestOf is the latest visible version (R-API-029, Q-API-431): the highest stable version, the highest pre-release while no stable version
// is visible, and while the format ranks none of the visible versions the newest of the others by its time (an image whose tags are
// latest and main alone).
func latestOf(a Adapter, rows []q.PackageViewVersionsRow) (q.PackageViewVersionsRow, bool) {
	class := func(v string) int {
		switch {
		case !ranked(a, v):
			return 0
		case a.Prerelease(v):
			return 1
		}
		return 2
	}
	var best q.PackageViewVersionsRow
	found, bestClass := false, 0
	for _, r := range rows {
		c := class(r.Version)
		switch {
		case !found, c > bestClass:
		case c < bestClass:
			continue
		case c > 0 && a.Compare(r.Version, best.Version) <= 0:
			continue
		case c == 0 && newer(best, r):
			continue
		}
		best, found, bestClass = r, true, c
	}
	return best, found
}

// newer reports whether x is not older than y in the unranked part of the order: by time, then by the version's bytes.
func newer(x, y q.PackageViewVersionsRow) bool {
	if c := x.CreatedAt.Time.Compare(y.CreatedAt.Time); c != 0 {
		return c > 0
	}
	return x.Version >= y.Version
}

// fetchRules names the formats whose versions are fetched as any of their files, those fetched as any file under the lead file's name and
// those fetched as their document; every other format counts the lead file (R-API-079). The statements count a version's downloads by them.
func (s *Service) fetchRules() (anyFile, leadName, document []string) {
	anyFile, leadName, document = []string{}, []string{}, []string{}
	for _, f := range s.adapters.Formats() {
		a, ok := s.adapters.For(f)
		if !ok {
			continue
		}
		switch a.Fetch() {
		case FetchAnyFile:
			anyFile = append(anyFile, f)
		case FetchLeadName:
			leadName = append(leadName, f)
		case FetchDocument:
			document = append(document, f)
		}
	}
	return anyFile, leadName, document
}

// versionRows reads the visible rows of the given versions of the packages with the given ids, with the per-row size and downloads:
// the rows of one page of a version list, or of one version (Q-API-417). versions empty reads every version of the packages.
func (s *Service) versionRows(ctx context.Context, sc Scope, pkgIDs []int64, versions []string, withSize bool, withheld []int64) ([]q.PackageViewVersionsRow, error) {
	var rows []q.PackageViewVersionsRow
	anyFile, leadName, document := s.fetchRules()
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewVersions(ctx, q.PackageViewVersionsParams{
			WithSize: withSize, PackageIds: ids(pkgIDs), Versions: keys(versions), Withheld: ids(withheld),
			Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(), AnyFile: anyFile, LeadName: leadName, Document: document,
		})
		return err
	})
	return rows, err
}

// latestCandidates reads, for each package row of the given packages ("<format>\x1f<name>") in the scope, the candidates of its latest
// visible version by the format's stored sort key (PackageViewLatest, Q-API-429): one index walk each, no row per version.
func (s *Service) latestCandidates(ctx context.Context, sc Scope, pkgs []string, withheld []int64, hasRepos bool, repos []int64) ([]q.PackageViewLatestRow, error) {
	var rows []q.PackageViewLatestRow
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewLatest(ctx, q.PackageViewLatestParams{
			Withheld: ids(withheld), Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(), Packages: pkgs, Scope: ids(sc.Repos()),
			HasRepos: hasRepos, Repos: ids(repos),
		})
		return err
	})
	return rows, err
}

// versionNames reads the visible versions of the given packages ("<format>\x1f<name>") without the per-row size and downloads, one
// cheap row per version per repository, oldest first.
func (s *Service) versionNames(ctx context.Context, sc Scope, pkgs []string, withheld []int64, hasRepos bool, repos []int64) ([]q.PackageViewVersionNamesRow, error) {
	var rows []q.PackageViewVersionNamesRow
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewVersionNames(ctx, q.PackageViewVersionNamesParams{
			Withheld: ids(withheld), Packages: pkgs, HasRepos: hasRepos, Repos: ids(repos), Whole: ids(sc.whole), Rows: keys(sc.rows), Readable: sc.readableArg(),
		})
		return err
	})
	return rows, err
}

// holdersOf reads the packages of a format and a name in the repositories of the scope, one per repository.
func (s *Service) holdersOf(ctx context.Context, sc Scope, format, name string) ([]q.PackageViewHoldersRow, error) {
	var out []q.PackageViewHoldersRow
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		out, err = qs.PackageViewHolders(ctx, q.PackageViewHoldersParams{Format: format, Name: name, Repos: ids(sc.Repos())})
		return err
	})
	return out, err
}

func packageIDs(hs []q.PackageViewHoldersRow) []int64 {
	out := make([]int64, len(hs))
	for i, h := range hs {
		out[i] = h.PackageID
	}
	return out
}

// A VersionSet is the visible rows of one package, grouped per version.
type versionGroup struct {
	version   string
	rows      []q.PackageViewVersionsRow
	published time.Time
}

func (g versionGroup) primary() q.PackageViewVersionsRow { return g.rows[0] }

// shown is the row whose date and arrival a list shows: in a list narrowed to repositories (only, virtual ones expanded), the oldest
// row of those, whose dates order the list; else the oldest row.
func (g versionGroup) shown(only []int64) q.PackageViewVersionsRow {
	for _, r := range g.rows {
		if slices.Contains(only, r.RepoID) {
			return r
		}
	}
	return g.rows[0]
}

// arrivalOf is how the version of a row came to be in its repository, as the row stores it (storage.md Q-STOR-797, Q-STOR-810).
func arrivalOf(r q.PackageViewVersionsRow) Arrival { return Arrival(r.ArrivedBy) }

// upstreamGoneOf is when Quader learned that the upstream no longer offers a version, from its rows (R-REPO-079, Q-REPO-622): the latest
// mark of the rows of remote repositories, when each of them carries one, and of those in only when the list is narrowed to repositories;
// nil while a remote holds it unmarked, and for a version no remote holds. A local copy says nothing of an upstream.
func upstreamGoneOf(sc Scope, rows []q.PackageViewVersionsRow, only []int64) *time.Time {
	var latest *time.Time
	for _, r := range rows {
		if class, _ := sc.topo.Class(r.RepoID); class != repository.Remote || (len(only) > 0 && !slices.Contains(only, r.RepoID)) {
			continue
		}
		if !r.UpstreamGoneAt.Valid {
			return nil
		}
		if at := r.UpstreamGoneAt.Time; latest == nil || at.After(*latest) {
			latest = &at
		}
	}
	return latest
}

// holderEntries are the repositories that show a version, from its rows: each physical repository with its oldest row's date and how
// the version arrived there, and each virtual repository that contains one with the oldest of its members' (a virtual repository holds
// nothing of its own), without the members its route does not ask for the name. marks are the marks of the rows' copies by row id
// (HolderMarker): a physical repository carries those of its own rows, a virtual one those of its members' rows, whose copies it serves
// (formats/terraform.md Q-TF-109).
func holderEntries(ctx context.Context, sc Scope, name string, rows []q.PackageViewVersionsRow, marks map[int64][]string) ([]RepositoryEntry, error) {
	oldest := map[int64]q.PackageViewVersionsRow{}
	ids := map[int64][]int64{}
	var held []int64
	for _, r := range rows {
		held = append(held, r.RepoID)
		ids[r.RepoID] = append(ids[r.RepoID], r.VersionID)
		if o, ok := oldest[r.RepoID]; !ok || r.CreatedAt.Time.Before(o.CreatedAt.Time) {
			oldest[r.RepoID] = r
		}
	}
	holders, err := sc.holders(ctx, name, held)
	if err != nil {
		return nil, err
	}
	var out []RepositoryEntry
	for _, id := range holders {
		class, _ := sc.topo.Class(id)
		r, ok := oldest[id]
		copies := ids[id]
		if class == repository.Virtual {
			for _, m := range sc.topo.Members(id) {
				o, found := oldest[m]
				if !found {
					continue
				}
				if refused, err := sc.through.Refuses(ctx, id, m, name); err != nil {
					return nil, err
				} else if refused {
					continue
				}
				if !ok || o.CreatedAt.Time.Before(r.CreatedAt.Time) {
					r, ok = o, true
				}
				copies = append(copies, ids[m]...)
			}
		}
		e := RepositoryEntry{
			Repo: sc.topo.Name(id), Class: string(class), PublishedAt: r.CreatedAt.Time, ArrivedBy: arrivalOf(r), VersionIDs: ids[id],
			Marks: marksOf(copies, marks),
		}
		if class == repository.Remote {
			e.UpstreamGoneAt = upstreamGoneOf(sc, rows, []int64{id})
		}
		e.UpstreamCopy = class == repository.Local && r.UpstreamCopy
		out = append(out, e)
	}
	return out, nil
}

// marksOf is the sorted union of the marks of the rows, nil for none.
func marksOf(rows []int64, marks map[int64][]string) []string {
	var out []string
	for _, id := range rows {
		for _, m := range marks[id] {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (g versionGroup) downloads() (n int64) {
	for _, r := range g.rows {
		n += r.Downloads
	}
	return n
}

// lastDownload is the latest download of the lead file of the version's rows, nil when none of them was fetched (R-API-065).
func (g versionGroup) lastDownload() *time.Time {
	var out *time.Time
	for _, r := range g.rows {
		if r.LastDownloadAt.Valid && (out == nil || r.LastDownloadAt.Time.After(*out)) {
			at := r.LastDownloadAt.Time
			out = &at
		}
	}
	return out
}

func (g versionGroup) repoIDs() []int64 {
	out := make([]int64, 0, len(g.rows))
	for _, r := range g.rows {
		out = append(out, r.RepoID)
	}
	return out
}

// groupRows groups the rows of one package per version, in the order of the rows (by creation, so the first row of a group is its
// oldest).
func groupRows(rows []q.PackageViewVersionsRow) []versionGroup {
	idx := map[string]int{}
	var out []versionGroup
	for _, r := range rows {
		i, ok := idx[r.Version]
		if !ok {
			i = len(out)
			idx[r.Version] = i
			out = append(out, versionGroup{version: r.Version, published: r.CreatedAt.Time})
		}
		out[i].rows = append(out[i].rows, r)
	}
	return out
}

// VersionFilter narrows the versions of a package.
type VersionFilter struct {
	// Text keeps, in the list by content, the contents one of whose visible versions holds it in any case (Q-API-51940); folded
	// (textfold.Fold), "" for every one. The plain list does not read it.
	Text string
	// Tags keeps one part of the list by content, TagsAll the whole (Q-API-432). The plain list does not read it.
	Tags            TagsPart
	Prerelease      *bool
	Repositories    []qname.Repo
	HasRepositories bool
	// WithDigest asks for the digest of each listed version from the format's metadata (R-UI-052).
	WithDigest bool
	// WithState asks for the state of each listed version from the format's metadata (R-UI-194).
	WithState bool
	// WithKind asks for the kind of each listed version from the format's metadata (an OCI artifact's, formats/oci.md R-OCI-041).
	WithKind bool
	// WithRefs asks for the branches and tags that resolve to each listed version, WithDeclaredSize for the size its upstream declares,
	// from the format's metadata (a Hugging Face commit's, formats/huggingface.md R-HF-014).
	WithRefs, WithDeclaredSize bool
	// WithPlatforms asks for the platforms of each listed version's files from the format's metadata (a gem's, formats/rubygems.md
	// R-GEMS-024).
	WithPlatforms bool
}

// TagsPart is a part of the list by content by what names its images: a name a person reads, or commit tags alone, the tags that are a hash
// (formats/oci.md Q-OCI-356).
type TagsPart string

// The parts: TagsNamed and TagsCommit share no image and are together the whole list, each in its order.
const (
	TagsAll    TagsPart = ""
	TagsNamed  TagsPart = "named"
	TagsCommit TagsPart = "commit"
)

// VersionOrder is the sort of the version list: publishedAt or version.
type VersionOrder struct {
	Sort string
	Desc bool
}

// VersionKey is the sort-key of a version summary for the cursor: the sort value and
// the version.
func (o VersionOrder) VersionKey(v VersionSummary) []string {
	if o.Sort == "version" {
		return orderKey(v)
	}
	return []string{v.PublishedAt.UTC().Format(time.RFC3339Nano), v.Version}
}

// pageKey is a version of a page of the version list, with what it is ordered by: the time of its oldest visible row in the order
// of publication, the format's stored sort key in the order of the versions.
type pageKey struct {
	version   string
	published time.Time
	key       []byte
	// unranked says that the format does not rank the version: it is in the second part of the order of the versions (Q-API-431).
	unranked bool
	// digests are the contents the version names in its holders (package_versions.document_sha256, a remote tag's manifest), each once:
	// what the list by content groups by (Q-API-432); empty for a version of a format whose version is no document.
	digests [][]byte
	// pos is the version's place in the unranked part of several holders, read whole (walk.sorted).
	pos int
}

// withDigest adds a content to the version's, once.
func (k *pageKey) withDigest(d []byte) {
	if d == nil {
		return
	}
	for _, have := range k.digests {
		if bytes.Equal(have, d) {
			return
		}
	}
	k.digests = append(k.digests, d)
}

// keysetBatch is the least number of versions one statement of a keyset page asks for: a filter the statement cannot apply (the
// format's pre-release rule) drops versions, and the page asks again from the last one read.
const keysetBatch = 64

// Versions returns at most limit+1 versions after the cursor values, found false when the scope holds no version of the package
// (R-API-029, R-API-010). The order of the format's versions is read a page at a time by keyset queries on the stored sort key, for
// one repository or several (keyPage, Q-API-429); a package that one repository of the scope holds, listed in the order of publication,
// by a keyset query on the creation time (keysetPage, Q-API-417); a package several repositories hold, listed in the order of
// publication, whose version is ordered by its oldest row, reads the versions' names and sorts them here (sortedPage, H-1683). Either
// way only the rows of the page's versions are read with their sizes and downloads.
func (s *Service) Versions(ctx context.Context, sc Scope, format, name string, f VersionFilter, o VersionOrder, after []string, limit int) ([]VersionSummary, bool, error) {
	a, ok := s.adapters.For(format)
	if !ok {
		return nil, false, nil
	}
	withheld, err := s.withheld(ctx, sc, []string{format}, sc.Repos())
	if err != nil {
		return nil, false, err
	}
	hs, err := s.holdersOf(ctx, sc, format, name)
	if err != nil || len(hs) == 0 {
		return nil, false, err
	}
	var only []int64
	if f.HasRepositories {
		only = sc.expand(f.Repositories)
	}
	pre, err := s.prereleaseOf(ctx, a, packageIDs(hs))
	if err != nil {
		return nil, false, err
	}
	pa := prereleaseAdapter{Adapter: a, pre: pre}
	var page []pageKey
	var found bool
	switch {
	case o.Sort == "version":
		page, found, err = s.orderPage(ctx, sc, pa, hs, name, withheld, f, only, o, after, limit)
	case len(hs) == 1:
		page, found, err = s.keysetPage(ctx, sc, pa, hs[0], name, withheld, f, only, o, after, limit)
	default:
		page, found, err = s.sortedPage(ctx, sc, pa, format, name, withheld, f, only, o, after, limit)
	}
	if found, err = s.foundBehind(ctx, sc, pa, hs, name, withheld, after, len(page) == 0, found, err); err != nil || !found {
		return nil, found, err
	}
	if len(page) == 0 {
		return []VersionSummary{}, true, nil
	}
	versions := make([]string, len(page))
	for i, k := range page {
		versions[i] = k.version
	}
	rows, err := s.versionRows(ctx, sc, packageIDs(hs), versions, true, withheld)
	if err != nil {
		return nil, true, err
	}
	groupOf := map[string]versionGroup{}
	for _, g := range groupRows(rows) {
		groupOf[g.version] = g
	}
	out := make([]VersionSummary, 0, len(page))
	for _, k := range page {
		g, ok := groupOf[k.version]
		if !ok {
			continue // removed between the two reads; the next request is right
		}
		files, shown := g.primary().SizeBytes, g.shown(only)
		holders, err := sc.holderNames(ctx, name, g.repoIDs())
		if err != nil {
			return nil, true, err
		}
		out = append(out, VersionSummary{
			Version: k.version, Prerelease: pre(k.version), PublishedAt: shown.CreatedAt.Time, ArrivedBy: arrivalOf(shown),
			UpstreamGoneAt: upstreamGoneOf(sc, g.rows, only), SizeBytes: &files, Repositories: holders, DownloadCount: g.downloads(),
			LastDownloadedAt: g.lastDownload(), Unranked: k.unranked,
			VersionID: g.primary().VersionID, Repo: sc.topo.Name(g.primary().RepoID), ShownID: shown.VersionID,
		})
	}
	if err := s.adapterSizes(ctx, sc, a, format, groupOf, out); err != nil {
		return nil, true, err
	}
	if err := s.fillFromMetadata(ctx, sc, a, format, groupOf, out, f); err != nil {
		return nil, true, err
	}
	if err := s.fillCurrent(ctx, sc, a, format, name, hs, withheld, groupOf, out, f); err != nil {
		return nil, true, err
	}
	return out, true, nil
}

// foundBehind is found and err of a page behind a cursor: an empty page, and a cursor nobody handed out, answer a package without a
// version the caller may see as a missing one, as the first page does.
func (s *Service) foundBehind(ctx context.Context, sc Scope, a Adapter, hs []q.PackageViewHoldersRow, name string, withheld []int64,
	after []string, empty, found bool, err error,
) (bool, error) {
	if behind := IsBadCursor(err) || (err == nil && empty); after == nil || !behind {
		return found, err
	}
	if seen, seenErr := s.anyVersion(ctx, sc, a, hs, name, withheld); seenErr != nil || !seen {
		return false, seenErr
	}
	return found, err
}

// keyCursor reads the cursor values of the order of publication: the time and the version.
func keyCursor(after []string) (pageKey, error) {
	if len(after) != 2 {
		return pageKey{}, errBadCursor
	}
	t, err := time.Parse(time.RFC3339Nano, after[0])
	if err != nil {
		return pageKey{}, errBadCursor
	}
	return pageKey{version: after[1], published: t}, nil
}

// startOf is the cursor's time of a first page: every version is below 'infinity' and above '-infinity'.
func startOf(o VersionOrder) string {
	if o.Desc {
		return "infinity"
	}
	return "-infinity"
}

// keysetPage reads a page of the versions of the one package that holds them, in the order of publication, by keyset statements of at
// least keysetBatch versions each until limit+1 versions passed the pre-release filter or none is left. The cursor is the version's
// creation time and its name: the statement's order, with the name compared bytewise, so a version keeps its place while others come and
// go. found is false when the first page of the package without its filters is empty.
func (s *Service) keysetPage(ctx context.Context, sc Scope, a Adapter, h q.PackageViewHoldersRow, name string, withheld []int64, f VersionFilter,
	only []int64, o VersionOrder, after []string, limit int,
) ([]pageKey, bool, error) {
	at := startOf(o)
	var cur string
	if after != nil {
		k, err := keyCursor(after)
		if err != nil {
			return nil, true, err
		}
		at, cur = stamp(&k.published), k.version
	}
	batch := max(limit+1, keysetBatch)
	k := keysetQueryOf(sc, h, name, withheld, o)
	fetch := func(at, cur string, n int) ([]pageKey, error) { return s.keysetBatchOf(ctx, k, at, cur, n) }
	var page []pageKey
	if !f.HasRepositories || slices.Contains(only, h.RepoID) {
		for len(page) < limit+1 {
			got, err := fetch(at, cur, batch)
			if err != nil {
				return nil, true, err
			}
			for _, k := range got {
				if f.Prerelease == nil || *f.Prerelease == a.Prerelease(k.version) {
					page = append(page, k)
				}
			}
			if len(got) < batch {
				break
			}
			last := got[len(got)-1]
			at, cur = stamp(&last.published), last.version
		}
	}
	if len(page) > limit+1 {
		page = page[:limit+1]
	}
	if len(page) > 0 || after != nil || (f.Prerelease == nil && !f.HasRepositories) {
		return page, len(page) > 0 || after != nil, nil
	}
	// An empty first page under a filter: the package is found when it has a version at all.
	any, err := fetch(startOf(o), "", 1)
	return page, len(any) > 0, err
}

// keysetQueryOf is what the batches of a keyset page ask of the statements for one holder: a local repository's versions are its rows
// of package_versions, a remote OCI repository's tags its cache entries (R-OCI-036), and a remote repository's two ordered lists of
// one batch are merged; the scope is the whole repository or the versions the caller may read of it.
func keysetQueryOf(sc Scope, h q.PackageViewHoldersRow, name string, withheld []int64, o VersionOrder) keysetQuery {
	whole := slices.Contains(sc.whole, h.RepoID)
	var allowed []string
	readable := json.RawMessage("{}")
	f, compiled := sc.readable[h.RepoID]
	switch {
	case whole:
	case compiled && f.Versioned():
		// The statements decide the holder's versions one by one (row_readable).
		readable = rowfilter.Filter{h.RepoID: f}.JSON()
	case compiled:
		// A filter without a version expression decides the package and every version of it alike (Q-AUTHZ-255): the holder is
		// read whole or not at all, which the decision point answers once.
		whole = sc.packageRead != nil && sc.packageRead(h.RepoID, name)
	default:
		prefix := rowKey(h.RepoID, name, "") // no other row begins so: no name holds U+001F
		for _, r := range sc.rows {
			if v, ok := strings.CutPrefix(r, prefix); ok {
				allowed = append(allowed, v)
			}
		}
	}
	class, _ := sc.topo.Class(h.RepoID)
	return keysetQuery{
		holder: h, name: name, desc: o.Desc, remote: class == repository.Remote, withheld: ids(withheld), whole: whole,
		allowed: keys(allowed), readable: readable,
	}
}

// keysetQuery is what every batch of a keyset page asks of the statements.
type keysetQuery struct {
	holder       q.PackageViewHoldersRow
	name         string
	desc, remote bool
	withheld     []int64
	whole        bool
	allowed      []string
	// readable is the holder's compiled decision when it has a version expression, else "{}".
	readable json.RawMessage
}

// keysetBatchOf reads at most n versions after the cursor (at, cur) in the order of the query: the package's rows and, for a remote
// repository, its tags, merged in that order.
func (s *Service) keysetBatchOf(ctx context.Context, k keysetQuery, at, cur string, n int) ([]pageKey, error) {
	var out []pageKey
	err := s.read(ctx, func(qs *q.Queries) error {
		out = out[:0]
		var err error
		if out, err = keysetRows(ctx, qs, k, at, cur, n, out); err != nil || !k.remote {
			return err
		}
		out, err = keysetTags(ctx, qs, k, at, cur, n, out)
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(x, y pageKey) int {
		c := x.published.Compare(y.published)
		if c == 0 {
			c = strings.Compare(x.version, y.version)
		}
		if k.desc {
			return -c
		}
		return c
	})
	if len(out) > n {
		out = out[:n]
	}
	return out, nil
}

// keysetRows appends a batch of the package's version rows to out.
func keysetRows(ctx context.Context, qs *q.Queries, k keysetQuery, at, cur string, n int, out []pageKey) ([]pageKey, error) {
	if k.desc {
		rs, err := qs.PackageViewVersionPageDesc(ctx, q.PackageViewVersionPageDescParams{
			PackageID: k.holder.PackageID, AfterAt: at, AfterVersion: cur, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
		})
		for _, r := range rs {
			out = append(out, pageKey{version: r.Version, published: r.CreatedAt.Time})
		}
		return out, err
	}
	rs, err := qs.PackageViewVersionPageAsc(ctx, q.PackageViewVersionPageAscParams{
		PackageID: k.holder.PackageID, AfterAt: at, AfterVersion: cur, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
	})
	for _, r := range rs {
		out = append(out, pageKey{version: r.Version, published: r.CreatedAt.Time})
	}
	return out, err
}

// keysetTags appends a batch of a remote OCI repository's tags of the name to out.
func keysetTags(ctx context.Context, qs *q.Queries, k keysetQuery, at, cur string, n int, out []pageKey) ([]pageKey, error) {
	if k.desc {
		rs, err := qs.PackageViewTagPageDesc(ctx, q.PackageViewTagPageDescParams{
			RepoID: k.holder.RepoID, Name: k.name, AfterAt: at, AfterVersion: cur, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
		})
		for _, r := range rs {
			out = append(out, pageKey{version: r.Version, published: r.CreatedAt.Time})
		}
		return out, err
	}
	rs, err := qs.PackageViewTagPageAsc(ctx, q.PackageViewTagPageAscParams{
		RepoID: k.holder.RepoID, Name: k.name, AfterAt: at, AfterVersion: cur, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
	})
	for _, r := range rs {
		out = append(out, pageKey{version: r.Version, published: r.CreatedAt.Time})
	}
	return out, err
}

// keyStart is the cursor's key of a first page: every key is above the empty one and below 0x02 (a key starts with its class, 0x00 or
// 0x01, internal/formats/versionkey).
func keyStart(o VersionOrder) []byte {
	if o.Desc {
		return []byte{0x02}
	}
	return []byte{}
}

// keyBatch reads at most n versions of every holder after the key at, in the order of the keys, merges them and takes each version
// once. Of the merged list the first n distinct versions are complete: a version among them is preceded in its holder's list only by
// versions among them. more says that a holder had more than it gave, so the list is cut after n versions; when no holder had more,
// every version after at is in the list.
func (s *Service) keyBatch(ctx context.Context, ks []keysetQuery, at []byte, n int) ([]pageKey, bool, error) {
	var out []pageKey
	more := false
	err := s.read(ctx, func(qs *q.Queries) error {
		out, more = out[:0], false
		for _, k := range ks {
			before := len(out)
			var err error
			if out, err = keyRows(ctx, qs, k, at, n, out); err != nil {
				return err
			}
			more = more || len(out)-before >= n
			if !k.remote {
				continue
			}
			before = len(out)
			if out, err = keyTags(ctx, qs, k, at, n, out); err != nil {
				return err
			}
			more = more || len(out)-before >= n
		}
		return nil
	})
	if err != nil || len(out) == 0 {
		return nil, false, err
	}
	desc := ks[0].desc
	slices.SortStableFunc(out, func(x, y pageKey) int {
		if desc {
			return bytes.Compare(y.key, x.key)
		}
		return bytes.Compare(x.key, y.key)
	})
	distinct := out[:1]
	for _, k := range out[1:] {
		if last := &distinct[len(distinct)-1]; bytes.Equal(k.key, last.key) {
			for _, d := range k.digests {
				last.withDigest(d)
			}
			continue
		}
		distinct = append(distinct, k)
	}
	if more && len(distinct) > n {
		distinct = distinct[:n]
	}
	return distinct, more, nil
}

// keyRows appends a batch of the package's version rows after the key at, in the order of the keys, to out: every row carries the key
// its format gave it when it was written (Q-API-430).
func keyRows(ctx context.Context, qs *q.Queries, k keysetQuery, at []byte, n int, out []pageKey) ([]pageKey, error) {
	add := func(version string, created time.Time, key, digest []byte) {
		p := pageKey{version: version, published: created, key: key}
		p.withDigest(digest)
		out = append(out, p)
	}
	if k.desc {
		rs, err := qs.PackageViewVersionKeyDesc(ctx, q.PackageViewVersionKeyDescParams{
			PackageID: k.holder.PackageID, AfterKey: at, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
		})
		for _, r := range rs {
			add(r.Version, r.CreatedAt.Time, r.SortKey, r.Digest)
		}
		return out, err
	}
	rs, err := qs.PackageViewVersionKeyAsc(ctx, q.PackageViewVersionKeyAscParams{
		PackageID: k.holder.PackageID, AfterKey: at, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
	})
	for _, r := range rs {
		add(r.Version, r.CreatedAt.Time, r.SortKey, r.Digest)
	}
	return out, err
}

// keyTags appends a batch of a remote OCI repository's tags of the name after the key at, in the order of the keys, to out.
func keyTags(ctx context.Context, qs *q.Queries, k keysetQuery, at []byte, n int, out []pageKey) ([]pageKey, error) {
	if k.desc {
		rs, err := qs.PackageViewTagKeyDesc(ctx, q.PackageViewTagKeyDescParams{
			RepoID: k.holder.RepoID, Name: k.name, AfterKey: at, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
		})
		for _, r := range rs {
			out = append(out, pageKey{version: r.Version, published: r.CreatedAt.Time, key: r.SortKey, digests: digestsOf(r.Digest)})
		}
		return out, err
	}
	rs, err := qs.PackageViewTagKeyAsc(ctx, q.PackageViewTagKeyAscParams{
		RepoID: k.holder.RepoID, Name: k.name, AfterKey: at, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, MaxRows: rows32(n),
	})
	for _, r := range rs {
		out = append(out, pageKey{version: r.Version, published: r.CreatedAt.Time, key: r.SortKey, digests: digestsOf(r.Digest)})
	}
	return out, err
}

// digestsOf is the content of a version row as pageKey.digests holds it.
func digestsOf(d []byte) [][]byte {
	if d == nil {
		return nil
	}
	return [][]byte{d}
}

// sortedPage reads the names of every visible version of the package, one cheap row per version per repository, groups them, filters
// and sorts them by publication (a version by its oldest row) and cuts the page after the cursor. It is the way for a package that
// several repositories of the scope hold, listed in the order of publication (H-1683).
func (s *Service) sortedPage(ctx context.Context, sc Scope, a Adapter, format, name string, withheld []int64, f VersionFilter,
	only []int64, o VersionOrder, after []string, limit int,
) ([]pageKey, bool, error) {
	rows, err := s.versionNames(ctx, sc, []string{format + "\x1f" + name}, withheld, false, nil)
	if err != nil || len(rows) == 0 {
		return nil, false, err
	}
	idx := map[string]int{}
	var all []pageKey
	inOnly := map[string]bool{}
	for _, r := range rows { // oldest first: a version's first row is its publication
		if _, ok := idx[r.Version]; !ok {
			idx[r.Version] = len(all)
			all = append(all, pageKey{version: r.Version, published: r.CreatedAt.Time})
		}
		if slices.Contains(only, r.RepoID) {
			inOnly[r.Version] = true
		}
	}
	out := all[:0:0]
	for _, k := range all {
		if f.Prerelease != nil && *f.Prerelease != a.Prerelease(k.version) {
			continue
		}
		if f.HasRepositories && !inOnly[k.version] {
			continue
		}
		out = append(out, k)
	}
	cmp := func(x, y pageKey) int {
		c := x.published.Compare(y.published)
		if c == 0 {
			c = strings.Compare(x.version, y.version)
		}
		if o.Desc {
			return -c
		}
		return c
	}
	slices.SortFunc(out, cmp)
	if after != nil {
		pos, err := keyCursor(after)
		if err != nil {
			return nil, true, err
		}
		i := sort.Search(len(out), func(i int) bool { return cmp(out[i], pos) > 0 })
		out = out[i:]
	}
	if len(out) > limit+1 {
		out = out[:limit+1]
	}
	return out, true, nil
}

// adapterSizes replaces the summed size of the files of the listed versions with the size the format reports for them, when the
// format reports one (an OCI tag's file is the manifest document, its size the image's, R-OCI-031, Q-OCI-130). The adapter is asked
// once for the page, after the cut; an adapter without Sizer is not asked. The version rows and the sizes are read in separate
// transactions, so a version deleted between them, or replaced (a tag re-pushed, the purge of its old row), is absent from the sizes and
// shows the sum of its files in that one answer; the next request is right.
func (s *Service) adapterSizes(ctx context.Context, sc Scope, a Adapter, format string, groupOf map[string]versionGroup, page []VersionSummary) error {
	z, ok := a.(Sizer)
	if !ok || len(page) == 0 {
		return nil
	}
	vs := make([]Version, 0, len(page))
	for _, v := range page {
		pri := groupOf[v.Version].primary()
		vs = append(vs, sc.topo.Version(pri.VersionID, format, pri.RepoID, pri.Name, v.Version))
	}
	got, err := z.Sizes(ctx, vs)
	if err != nil {
		return err
	}
	for i, v := range vs {
		if n, ok := got[v.ID]; ok {
			page[i].SizeBytes, page[i].SizePartial = sizeOf(n)
		}
	}
	return nil
}

// sizeOf is a size a format reported as the API carries it (R-API-080): no number when it is not known.
func sizeOf(n Size) (*int64, bool) {
	if n.Unknown {
		return nil, false
	}
	b := max(n.Bytes, 0)
	return &b, n.Partial
}

// fillFromMetadata sets the deprecation and the unlisted mark of the listed versions from the format's summary (R-API-085), and their
// digest, state, kind (with a model's packaging), refs and declared size from the format's metadata (the members `digest`, `state`,
// `kind`, `modelPackaging`, `refs` and `declaredSizeBytes` of Describe's details, R-UI-052, R-UI-194, R-OCI-041, R-OCI-050,
// formats/huggingface.md R-HF-014): the adapter is asked once
// for the page, after the cut; a version absent from the answer, or a format whose metadata has no such member, has none. The details
// are read only for a caller that asks for them (the With members of VersionFilter); the summary always.
func (s *Service) fillFromMetadata(ctx context.Context, sc Scope, a Adapter, format string, groupOf map[string]versionGroup, page []VersionSummary, f VersionFilter) error {
	if len(page) == 0 {
		return nil
	}
	vs := make([]Version, 0, len(page))
	for _, v := range page {
		pri := groupOf[v.Version].primary()
		vs = append(vs, sc.topo.Version(pri.VersionID, format, pri.RepoID, pri.Name, v.Version))
	}
	fields := FieldSummary
	if f.WithDigest || f.WithState || f.WithRefs || f.WithDeclaredSize || f.WithPlatforms {
		fields |= FieldDetails
	}
	got, err := a.Describe(ctx, vs, fields, func(version string) bool { _, ok := groupOf[version]; return ok })
	if err != nil {
		return err
	}
	for i, v := range vs {
		page[i].Deprecation, page[i].Unlisted, page[i].Yanked = got[v.ID].Deprecation, got[v.ID].Unlisted, got[v.ID].Yanked
		md := got[v.ID].Metadata
		if digest, ok := md["digest"].(string); ok && f.WithDigest {
			page[i].Digest = digest
		}
		if state, ok := md["state"].(string); ok && f.WithState {
			page[i].State = state
		}
		if kind, ok := md["kind"].(string); ok && f.WithKind {
			page[i].Kind = kind
		}
		if p, ok := md["modelPackaging"].(string); ok && f.WithKind {
			page[i].ModelPackaging = p
		}
		if f.WithRefs {
			page[i].Refs = refsOf(md["refs"])
			page[i].CommittedAt = committedAtOf(md)
			page[i].CommitSummary, _ = md["summary"].(string)
		}
		if n, ok := md["declaredSizeBytes"].(int64); ok && f.WithDeclaredSize {
			page[i].DeclaredSizeBytes = &n
		}
		if f.WithPlatforms {
			page[i].Platforms = platformsOf(md["platforms"])
		}
	}
	return nil
}

// platformsOf reads the member `platforms` of a format's metadata: a list of entries each with its `platform` (a gem's files,
// formats/rubygems.md R-GEMS-024), each platform once, in its order; nil for none. An entry the format marks `yanked`, a gem's file that
// was yanked beside others, is left out: the version is listed for its other platforms alone. The adapter's
// entries are its own types, so they are read as their JSON.
func platformsOf(v any) []string {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var entries []struct {
		Platform string `json:"platform"`
		Yanked   bool   `json:"yanked"`
	}
	if json.Unmarshal(b, &entries) != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.Platform != "" && !e.Yanked && !slices.Contains(out, e.Platform) {
			out = append(out, e.Platform)
		}
	}
	return out
}

// refsOf reads the member `refs` of a format's metadata: a list of objects with a name and a kind; nil for none.
// committedAtOf is the upstream's date of a model's commit from Describe's metadata (`committedAt`, Q-HF-42); nil where none is recorded.
func committedAtOf(md map[string]any) *time.Time {
	s, ok := md["committedAt"].(string)
	if !ok {
		return nil
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &at
}

func refsOf(v any) []Ref {
	list, _ := v.([]map[string]any)
	var out []Ref
	for _, m := range list {
		name, _ := m["name"].(string)
		kind, _ := m["kind"].(string)
		if name != "" && kind != "" {
			out = append(out, Ref{Name: name, Kind: kind})
		}
	}
	return out
}

// Version returns the details of one version, found false when the scope does not
// hold it.
func (s *Service) Version(ctx context.Context, sc Scope, format, name, version string) (VersionDetail, bool, error) {
	g, a, one, ok, err := s.oneVersionHeld(ctx, sc, format, name, version, true)
	if err != nil || !ok {
		return VersionDetail{}, false, err
	}
	pre, err := s.prereleaseOf(ctx, a, packageIDs(one.hs))
	if err != nil {
		return VersionDetail{}, false, err
	}
	pri := g.primary()
	files := pri.SizeBytes
	d := VersionDetail{
		PackageID: ID(format, name), Format: format, Name: pri.DisplayName, Version: version,
		Prerelease: pre(version), PublishedAt: g.published, ArrivedBy: arrivalOf(pri), UpstreamGoneAt: upstreamGoneOf(sc, g.rows, nil),
		SizeBytes: &files, DownloadCount: g.downloads(), LastDownloadedAt: g.lastDownload(), Repo: sc.topo.Name(pri.RepoID),
		VersionID: pri.VersionID, Licenses: []string{}, Keywords: []string{}, Metadata: map[string]any{},
	}
	// The marks of the copies are read for every row the caller may read, not only for the row the details describe: each repository's
	// entry says how its own copy came to be (formats/terraform.md Q-TF-109).
	var marks map[int64][]string
	if m, ok := a.(HolderMarker); ok {
		vs := make([]Version, len(g.rows))
		for i, r := range g.rows {
			vs[i] = sc.topo.Version(r.VersionID, format, r.RepoID, r.Name, version)
		}
		if marks, err = m.HolderMarks(ctx, vs); err != nil {
			return VersionDetail{}, false, err
		}
	}
	if d.Repositories, err = holderEntries(ctx, sc, name, g.rows, marks); err != nil {
		return VersionDetail{}, false, err
	}
	// The visible versions are read when the format asks about one (npm's dist-tags): a format that does not ask reads none of them, so
	// the detail of one tag of an image with many costs no read of every tag (Q-OCI-267).
	var visible map[string]bool
	isVisible := func(v string) bool {
		if visible == nil {
			visible = map[string]bool{}
			if withheld, err := s.withheld(ctx, sc, []string{format}, sc.Repos()); err == nil {
				if all, err := s.versionNames(ctx, sc, []string{format + "\x1f" + name}, withheld, false, nil); err == nil {
					for _, r := range all {
						visible[r.Version] = true
					}
				}
			}
		}
		return visible[v]
	}
	got, err := a.Describe(ctx, []Version{sc.topo.Version(pri.VersionID, format, pri.RepoID, pri.Name, version)},
		FieldSummary|FieldDetails|FieldFacts, isVisible)
	if err != nil {
		return VersionDetail{}, false, err
	}
	unreadLead := got[pri.VersionID].UnreadFile
	if data, ok := got[pri.VersionID]; ok {
		d.Deprecation, d.Unlisted, d.Yanked = data.Deprecation, data.Unlisted, data.Yanked
		// The README and the members of the metadata that are wiki content go to a caller who may read the wiki of the repository
		// the version was read from; the artifacts level alone does not give them (R-AUTHZ-034, R-API-058).
		wiki := sc.MayReadWiki(sc.topo.Name(pri.RepoID), name, version)
		d.HasReadme = data.HasReadme && wiki
		d.Runs = readableRuns(ctx, sc, sc.topo.Name(pri.RepoID), name, version, data)
		if data.Licenses != nil {
			d.Licenses = data.Licenses
		}
		if data.Keywords != nil {
			d.Keywords = data.Keywords
		}
		if data.Metadata != nil {
			d.Metadata = readableMetadata(ctx, sc, sc.topo.Name(pri.RepoID), name, version, data, wiki)
		}
		if lacks(data, wiki) {
			src, sd, found, err := s.lenderCopy(ctx, sc, a, g, format, name, data, FieldDetails|FieldFacts, isVisible)
			if err != nil {
				return VersionDetail{}, false, err
			}
			if found {
				sd.Runs = readableRuns(ctx, sc, sc.topo.Name(src.RepoID), name, version, sd)
				fillFromCopy(&d, data.Incomplete, sd, readableMetadata(ctx, sc, sc.topo.Name(src.RepoID), name, version, sd, true))
			}
		}
	}
	if a.Fetch() == FetchDocument {
		// The other versions that name the version's content (an image's other tags, formats/oci.md R-OCI-041), read and decided as the
		// list by content reads an entry's aliases (Q-API-432).
		if d.Aliases, d.AliasesMore, err = s.otherVersions(ctx, sc, a, one, name, version, d.Metadata); err != nil {
			return VersionDetail{}, false, err
		}
	}
	if z, ok := a.(Sizer); ok {
		sizes, err := z.Sizes(ctx, []Version{sc.topo.Version(pri.VersionID, format, pri.RepoID, pri.Name, version)})
		if err != nil {
			return VersionDetail{}, false, err
		}
		if n, ok := sizes[pri.VersionID]; ok {
			d.SizeBytes, d.SizePartial = sizeOf(n)
		}
	}
	err = s.read(ctx, func(qs *q.Queries) error {
		files, err := qs.PackageViewFiles(ctx, q.PackageViewFilesParams{VersionID: pri.VersionID, UnreadKey: unreadKey(a)})
		for _, f := range files {
			if f.Lead && unreadLead != "" {
				f.Unread = unreadLead
			}
			d.Files = append(d.Files, File{
				Path: f.Path, SizeBytes: f.Size.Int64, SHA256: f.Sha256, SHA1: f.Sha1, Repo: sc.topo.Name(pri.RepoID), Lead: f.Lead,
				StoredAt: f.CreatedAt.Time, Unread: f.Unread,
			})
		}
		return err
	})
	if err != nil {
		return VersionDetail{}, false, err
	}
	if d.Files == nil {
		d.Files = []File{}
	}
	if d.Repositories == nil {
		d.Repositories = []RepositoryEntry{}
	}
	return d, true, nil
}

// unreadKey is the key of the mark of a file Quader could not read, "" for a format without it.
func unreadKey(a Adapter) string {
	if m, ok := a.(UnreadMarker); ok {
		return m.UnreadKey()
	}
	return ""
}

// otherVersions are the visible versions of the package, other than version, that name the content the version's metadata names
// (`digest`, "sha256:<hex>"), in the order of the versions, at most maxAliases; more says that there are more. A version whose metadata
// names no content has none.
func (s *Service) otherVersions(ctx context.Context, sc Scope, a Adapter, held oneHolders, name, version string, md map[string]any) ([]string, bool, error) {
	text, _ := md["digest"].(string)
	digest, ok := sha256Digest(text)
	if !ok {
		return []string{}, false, nil
	}
	w, err := s.newWalk(sc, a, held.hs, name, held.withheld, VersionFilter{}, nil, true, nil)
	if err != nil {
		return nil, false, err
	}
	facts, err := s.imageFacts(ctx, w, [][]byte{digest})
	if err != nil {
		return nil, false, err
	}
	out, more := facts.others(string(digest), version, nil)
	return out, more, nil
}

// readableMetadata is the metadata of a version without the members the caller may not read: the wiki's for a caller who may not read
// the wiki (R-API-058), and those the format read from a file's content beyond the version's document for a caller who may not read
// that file (an image's configuration, formats/oci.md R-OCI-040) or to whom a download of it would not be served now. Such content
// that is held is named by the member contentHeld ({"code": …}, the code a download of the file would answer, see heldCode). A member
// that names who uploaded is the format's other one for a caller who is not told it (Data.OutsideMetadata).
func readableMetadata(ctx context.Context, sc Scope, repo qname.Repo, name, version string, data Data, wiki bool) map[string]any {
	var drop []string
	if !wiki {
		drop = data.WikiMetadata
	}
	held := ""
	if !mayReadAll(sc, repo, name, version, data.ContentPaths) {
		drop = append(slices.Clone(drop), data.ContentMetadata...)
	} else if held = heldCode(ctx, sc, repo, data); held != "" {
		drop = append(slices.Clone(drop), data.ContentMetadata...)
	}
	outside := data.OutsideMetadata
	if sc.uploaders {
		outside = nil
	}
	if len(drop) == 0 && len(outside) == 0 {
		return data.Metadata
	}
	out := make(map[string]any, len(data.Metadata)+1)
	for k, v := range data.Metadata {
		if o, replaced := outside[k]; replaced {
			if o == nil {
				continue
			}
			v = o
		}
		if !slices.Contains(drop, k) {
			out[k] = v
		}
	}
	if held != "" {
		out[MemberContentHeld] = map[string]any{"code": held}
	}
	return out
}

// MemberContentHeld is the member of a version's metadata that says why the content the format read from its files is not shown.
const MemberContentHeld = "contentHeld"

// MemberRuns is the name Data.ContentMetadata holds where Data.Runs is read from the content too (formats.ContentRuns).
const MemberRuns = "runs"

// readableRuns is what the version runs, nil for a caller who may not read the file it was read from or to whom it is not served now
// (MemberRuns), as readableMetadata leaves the members of that content out.
func readableRuns(ctx context.Context, sc Scope, repo qname.Repo, name, version string, data Data) []Run {
	if slices.Contains(data.ContentMetadata, MemberRuns) &&
		(!mayReadAll(sc, repo, name, version, data.ContentPaths) || heldCode(ctx, sc, repo, data) != "") {
		return nil
	}
	return data.Runs
}

// heldCode is the code of the first file of the version's content whose download would not be served to the caller now, "" when
// every one would be (or the scope asks nothing). A question that fails holds the content as unavailable: it fails closed.
func heldCode(ctx context.Context, sc Scope, repo qname.Repo, data Data) string {
	if sc.hold == nil || len(data.ContentMetadata) == 0 {
		return ""
	}
	for _, p := range data.ContentPaths {
		code, err := sc.hold(ctx, repo, p)
		if err != nil {
			if e, ok := errs.As(err); ok && e.Code != "" {
				return e.Code
			}
			return errs.CodeUnavailable
		}
		if code != "" {
			return code
		}
	}
	return ""
}

// sha256Digest reads "sha256:<64 hex digits>"; ok is false for anything else.
func sha256Digest(text string) ([]byte, bool) {
	hexDigest, named := strings.CutPrefix(text, "sha256:")
	digest, err := hex.DecodeString(hexDigest)
	return digest, named && err == nil && len(digest) == 32
}

// mayReadAll reports whether the caller may read the files at every one of the paths of a version.
func mayReadAll(sc Scope, repo qname.Repo, pkg, version string, paths []string) bool {
	for _, p := range paths {
		if !sc.MayReadPath(repo, pkg, version, p) {
			return false
		}
	}
	return true
}

// ReadmeOf returns the README source of a version, found false when the scope does
// not hold the version or it has none.
func (s *Service) ReadmeOf(ctx context.Context, sc Scope, format, name, version string) (Readme, bool, error) {
	g, a, ok, err := s.oneVersion(ctx, sc, format, name, version, false)
	if err != nil || !ok {
		return Readme{}, false, err
	}
	// A README the caller may not read is one that is not there (R-API-058): the described copy's text is read only when the caller may
	// read its wiki, and another copy's only from a repository whose wiki the caller may read (lenderCopy).
	never := func(string) bool { return false }
	src := g.primary()
	want := FieldDetails
	wiki := sc.MayReadWiki(sc.topo.Name(src.RepoID), name, version)
	if wiki {
		want |= FieldReadme
	}
	got, err := a.Describe(ctx, []Version{sc.topo.Version(src.VersionID, format, src.RepoID, src.Name, version)}, want, never)
	if err != nil {
		return Readme{}, false, err
	}
	data, ok := got[src.VersionID]
	if !wiki || !ok || blankReadme(data.Readme) {
		if !lacksReadme(data, wiki) {
			return Readme{}, false, nil
		}
		var found bool
		if src, data, found, err = s.lenderCopy(ctx, sc, a, g, format, name, data, FieldDetails|FieldReadme, never); err != nil || !found {
			return Readme{}, false, err
		}
	}
	rd := Readme{Source: data.Readme, FileName: data.ReadmeFile, HTML: data.ReadmeHTML, Text: data.ReadmeText}
	if data.ReadmeBase != "" {
		// The images are the files of the copy the README was read from.
		repo := sc.topo.Name(src.RepoID)
		rd.Linked = map[string]File{}
		err = s.read(ctx, func(qs *q.Queries) error {
			files, err := qs.PackageViewFiles(ctx, q.PackageViewFilesParams{VersionID: src.VersionID})
			for _, f := range files {
				rel, below := strings.CutPrefix(f.Path, data.ReadmeBase)
				if below && rel != "" && sc.MayReadPath(repo, src.Name, version, f.Path) {
					rd.Linked[rel] = File{Path: f.Path, SizeBytes: f.Size.Int64, SHA256: f.Sha256, Repo: repo}
				}
			}
			return err
		})
		if err != nil {
			return Readme{}, false, err
		}
	}
	return rd, true, nil
}

// lacks says whether a version page looks for another copy of the version (Q-UI-2411, ADR-805): the format names the described copy's
// content, and the copy is incomplete (it lacks what its kind of copy shows) or holds a README the caller may not read. A complete copy
// without a README asks no other: a copy of the same content has none either.
func lacks(described Data, wiki bool) bool {
	return described.ContentKey != "" && (described.Incomplete || described.HasReadme && !wiki)
}

// lacksReadme is lacks for the README answer, whose described copy has no README text the caller may read: the caller may not read its
// wiki (a format may look for the README only with its text, which is not asked then), its README's text came back blank, or the copy is
// incomplete. A complete copy without a README asks no other.
func lacksReadme(described Data, wiki bool) bool {
	return described.ContentKey != "" && (!wiki || described.HasReadme || described.Incomplete)
}

// lenderCopy is the copy of a version a page takes what it shows from when the copy it describes (described, the data of g's oldest
// row) lacks it (lacks, Q-UI-2411): the oldest other row of g whose copy holds the same content (an equal ContentKey, which a format sets
// only from a digest of the bytes), whose wiki the caller may read (R-API-058) and that gives what is lacking (firstLender), described
// with want. g holds only rows of the scope, so a repository the caller may not read is never asked. found is false when no copy gives
// it, or the format names no content: the page shows the described copy alone.
func (s *Service) lenderCopy(ctx context.Context, sc Scope, a Adapter, g versionGroup, format, name string, described Data, want Fields,
	visible func(string) bool,
) (src q.PackageViewVersionsRow, data Data, found bool, err error) {
	if described.ContentKey == "" || len(g.rows) < 2 {
		return src, data, false, nil
	}
	others := g.rows[1:]
	vs := make([]Version, 0, len(others))
	for _, r := range others {
		if sc.MayReadWiki(sc.topo.Name(r.RepoID), name, g.version) {
			vs = append(vs, sc.topo.Version(r.VersionID, format, r.RepoID, r.Name, g.version))
		}
	}
	if len(vs) == 0 {
		return src, data, false, nil
	}
	got, err := a.Describe(ctx, vs, want, visible)
	if err != nil {
		return src, data, false, err
	}
	i, ok := firstLender(others, got, described, want&FieldReadme != 0)
	if !ok {
		return src, data, false, nil
	}
	return others[i], got[others[i].VersionID], true, nil
}

// firstLender is the index of the first of rows, oldest first, whose described copy names the described copy's content and gives what
// it lacks: for the README's text (text) a README that is not blank; for the details a complete copy with a README, or any complete copy
// where the described one is incomplete. A row got does not describe (one not asked) is passed over.
func firstLender(rows []q.PackageViewVersionsRow, got map[int64]Data, described Data, text bool) (int, bool) {
	for i, r := range rows {
		d, ok := got[r.VersionID]
		if !ok || described.ContentKey == "" || d.ContentKey != described.ContentKey {
			continue
		}
		if text && d.HasReadme && !blankReadme(d.Readme) || !text && !d.Incomplete && (d.HasReadme || described.Incomplete) {
			return i, true
		}
	}
	return 0, false
}

// fillFromCopy adds to a version's details what the copy they borrow from (src) gives and the described copy lacks (Q-UI-2411,
// ADR-805): its README, the licences and the keywords where the details have none, what the version runs where it is not known, and every
// member of the metadata they do not hold.
// Where the described copy is incomplete, a member the copy read from its files' content (ContentMetadata) replaces the described one's,
// which was read from fewer of the same files, unless the described copy's content is held (MemberContentHeld): the page does not show
// the content the described repository withholds. md is the copy's metadata as the caller may read it (readableMetadata of the copy's
// repository); a hold of the copy's own content is not taken over.
func fillFromCopy(d *VersionDetail, incomplete bool, src Data, md map[string]any) {
	d.HasReadme = d.HasReadme || src.HasReadme
	if len(d.Licenses) == 0 && len(src.Licenses) > 0 {
		d.Licenses = src.Licenses
	}
	if len(d.Keywords) == 0 && len(src.Keywords) > 0 {
		d.Keywords = src.Keywords
	}
	_, held := d.Metadata[MemberContentHeld]
	if d.Runs == nil && (!held || !slices.Contains(src.ContentMetadata, MemberRuns)) {
		d.Runs = src.Runs
	}
	var filled map[string]any
	for k, v := range md {
		content := slices.Contains(src.ContentMetadata, k)
		_, has := d.Metadata[k]
		replaces := content && incomplete // a member of the content, read from more of the same files
		if k == MemberContentHeld || content && held || has && !replaces {
			continue
		}
		if filled == nil {
			filled = maps.Clone(d.Metadata)
			if filled == nil {
				filled = map[string]any{}
			}
		}
		filled[k] = v
	}
	if filled != nil {
		d.Metadata = filled
	}
}

// blankReadme says that a README is none: no text, or nothing but white space, which would render an empty tab (Q-UI-2156). Every
// format's README is asked through ReadmeOf, so the rule is one for all of them.
func blankReadme(source string) bool { return strings.TrimSpace(source) == "" }

// EmbeddedOf reads a file the package of a version embeds (formats/nuget.md R-NUGET-038: "icon", "license") from the version as the
// scope holds it, the copy of the repository the details are read from; found false when the scope does not hold the version, its
// format's packages embed nothing, or it embeds no such file. It is artifacts metadata, read with the version and no wiki.
func (s *Service) EmbeddedOf(ctx context.Context, sc Scope, format, name, version, file string) ([]byte, bool, error) {
	g, a, ok, err := s.oneVersion(ctx, sc, format, name, version, false)
	if err != nil || !ok {
		return nil, false, err
	}
	em, ok := a.(Embedder)
	if !ok {
		return nil, false, nil
	}
	pri := g.primary()
	return em.Embedded(ctx, sc.topo.Version(pri.VersionID, format, pri.RepoID, pri.Name, version), file)
}

// oneHolders are the holders of a version's package and the withheld versions of the scope, as oneVersion read them.
type oneHolders struct {
	hs       []q.PackageViewHoldersRow
	withheld []int64
}

func (s *Service) oneVersion(ctx context.Context, sc Scope, format, name, version string, withSize bool) (versionGroup, Adapter, bool, error) {
	g, a, _, ok, err := s.oneVersionHeld(ctx, sc, format, name, version, withSize)
	return g, a, ok, err
}

func (s *Service) oneVersionHeld(ctx context.Context, sc Scope, format, name, version string, withSize bool) (versionGroup, Adapter, oneHolders, bool, error) {
	a, ok := s.adapters.For(format)
	if !ok {
		return versionGroup{}, nil, oneHolders{}, false, nil
	}
	withheld, err := s.withheld(ctx, sc, []string{format}, sc.Repos())
	if err != nil {
		return versionGroup{}, nil, oneHolders{}, false, err
	}
	hs, err := s.holdersOf(ctx, sc, format, name)
	if err != nil || len(hs) == 0 {
		return versionGroup{}, nil, oneHolders{}, false, err
	}
	rows, err := s.versionRows(ctx, sc, packageIDs(hs), []string{version}, withSize, withheld)
	if err != nil {
		return versionGroup{}, nil, oneHolders{}, false, err
	}
	for _, g := range groupRows(rows) {
		if g.version == version {
			return g, a, oneHolders{hs: hs, withheld: withheld}, true, nil
		}
	}
	return versionGroup{}, nil, oneHolders{}, false, nil
}

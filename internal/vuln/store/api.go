package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// The statements of work package E (queries/vuln_api.sql): the report over the findings, the advisory view, the sources and
// the status change of a triager. Every read takes the caller's [Scope], the repositories and rows the decision point let
// the caller read (R-VULN-019), and applies it in the statement that selects, so that a count, a page and an export agree.

// DB is what the package needs of the database: reads with the failover retry, and transactions.
type DB interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// API reads and writes through the statements of the report and the triage.
type API struct{ db DB }

// NewAPI returns the package's access to the database.
func NewAPI(db DB) *API { return &API{db: db} }

// Scope is what a caller may read, as the statements take it: the IDs of the repositories whose every finding the caller may
// read, the "<repository id>\x1f<package>\x1f<version>" entries of the versions it may read in the others, and the
// "<repository id>\x1f<package>" entries of the packages it may read in the others at every version (the decision does not look
// at the version, Q-VULN-81). Repositories travel as IDs so that the statements compare the indexed column vuln_finding.repo_id
// and not an expression over the names they return (R-VULN-028).
//
// WithheldRows and WithheldPackages take away from the three what a caller who may not decide a remote's requests is not shown: what a
// request's examination keeps (remote-curation.md Q-CUR-283), [RowEntry] per withheld version as stored and [PackageEntry] per package
// withheld whole, and the packages a global claim refuses the remote (repositories-and-proxy.md Q-REPO-18850), a [PackageEntry] each. They
// are empty for a decider, an administrator and the system.
type Scope struct {
	Whole                          []int64
	Rows, Packages                 []string
	WithheldRows, WithheldPackages []string
}

// RowEntry is the entry of Scope.Rows for a version of a repository. It stands for one row: the ID is digits, no name holds U+001F
// (packages.Insert refuses it), and the version is the last part, whatever it holds.
func RowEntry(repoID int64, pkg, version string) string {
	return strconv.FormatInt(repoID, 10) + "\x1f" + pkg + "\x1f" + version
}

// PackageEntry is the entry of Scope.Packages for a package of a repository: the digits of the ID, then the name.
func PackageEntry(repoID int64, pkg string) string {
	return strconv.FormatInt(repoID, 10) + "\x1f" + pkg
}

// Filter narrows the findings a statement selects. The zero value selects every finding in scope that is not resolved.
type Filter struct {
	// Repos are the IDs of the physical repositories a repository filter stands for; HasRepos tells "no filter" from "names
	// nothing".
	Repos    []int64
	HasRepos bool
	Formats  []string
	// Packages are exact names; a NuGet finding is found by its ID in any case of its ASCII letters (NuGet's rule, R-NUGET-003).
	Packages []string
	// PackagePrefix begins the package name in any case (textfold, ha-and-helm.md Q-HA-511).
	PackagePrefix string
	Versions      []string
	// Ecosystem is exact; Advisory is a canonical identifier or an alias.
	Ecosystem, Advisory string
	Severities          []string
	// Statuses empty means every status but resolved.
	Statuses []string
	Kind     string
	// KnownExploited, FixAvailable and Blocked are tri-state: nil does not filter.
	KnownExploited, FixAvailable, Blocked *bool
	// BlockReason is malicious or triage.
	BlockReason string
	// EnabledRepos and MaliciousRepos carry the policy of the repositories, by ID (vuln.Policy.QueryEnforce,
	// QueryBlockMalicious).
	EnabledRepos, MaliciousRepos []int64
	DetectedFrom, DetectedTo     *time.Time
	IDs                          []string
	// Q is a text that occurs in the package name, the advisory identifier, one of its aliases or the summary, in any case; a Q
	// that is one CVE identifier also finds the advisories that name it upstream, exactly (Q-VULN-391). The list and the count read the
	// advisory records and the findings it matches first ([SearchRecords], [SearchFindings], Q-VULN-395).
	Q string
	// Upstream says that each row carries its advisory's upstream CVEs (Row.Upstream); the export asks for them, a page does not.
	Upstream bool
	// EPSS says that the source epss is on (R-VULN-030): the rows carry their score, and EPSSFrom and the sort epss may be used. The
	// report sets it from the configuration; while it is false no score is read, whatever the table holds.
	EPSS bool
	// EPSSFrom selects the findings whose EPSS score is at least this many 1/100,000; nil does not filter.
	EPSSFrom *int32
}

// folded are the case-folded forms of a filter's names and texts the statements compare (vuln_api.sql, Q-HA-511): the database folds
// no letter.
type folded struct {
	nugetPackages             []string
	prefix, q, qPattern, qCVE string
}

// cveQ is a search text that is one CVE identifier, in any case and with blanks around it.
var cveQ = regexp.MustCompile(`(?i)^CVE-[0-9]{4}-[0-9]{4,}$`)

// cveOf is the CVE identifier a search text is, in the case the records write it, or "".
func cveOf(text string) string {
	if t := strings.TrimSpace(text); cveQ.MatchString(t) {
		return strings.ToUpper(t)
	}
	return ""
}

func (f Filter) folded() folded {
	out := folded{
		nugetPackages: make([]string, len(f.Packages)), prefix: textfold.Fold(f.PackagePrefix), q: textfold.Fold(f.Q),
		qPattern: textfold.Pattern(f.Q), qCVE: cveOf(f.Q),
	}
	for i, p := range f.Packages {
		out.nugetPackages[i] = id.Lower(p)
	}
	return out
}

// PackageNames are the exact package names the filter asks for, each also as NuGet stores an ID; none for a filter without.
func (f Filter) PackageNames() []string {
	return slices.Concat(f.Packages, f.folded().nugetPackages)
}

// Order is the sort of a list: severity, detectedAt, package, advisory, status or epss.
type Order struct {
	Sort string
	Desc bool
}

// After is the position after which a page starts: the sort key of the last row of the previous page.
type After struct {
	Num int64
	Txt string
	ID  string
}

// ProjectOf is the project key of a repository's qualified name "<project>/<key>", the form the findings statements
// return as the repository (R-VULN-020); "" for a string that is none.
func ProjectOf(repository string) string {
	project, _, ok := strings.Cut(repository, "/")
	if !ok {
		return ""
	}
	return project
}

// Project is the key of the project of the finding's repository, the `project` of the findings API and the CSV column.
func (r Row) Project() string { return ProjectOf(r.Repository) }

// Project is the key of the project of the finding's repository.
func (l Locked) Project() string { return ProjectOf(l.Repository) }

// Row is one finding as the list reads it, with the lookups of its advisory.
type Row struct {
	// RepoID is the database ID of the finding's repository, the key of the topology; Repository is its qualified name for
	// the answer.
	RepoID                                                        int64
	ID, Repository, Format, Ecosystem, Package, Version, Advisory string
	Aliases                                                       []string
	// Upstream are the advisory's upstream CVEs that are none of its identifiers (Q-VULN-391), read only when Filter.Upstream asks.
	Upstream []string
	Kind     advisory.Kind
	Summary  string
	Severity advisory.Severity
	// CVSSScore is negative when the advisory carries none.
	CVSSScore               float64
	CVSSVersion, CVSSVector string
	KnownExploited          bool
	KnownExploitedAddedAt   string
	FixAvailable            bool
	FixedVersions           []string
	Status                  vuln.Status
	DismissalReason         string
	// DismissedUntil is the end of a dismissal (R-VULN-031), nil for a dismissal without one and for every other status.
	DismissedUntil      *time.Time
	ResolvedReason      string
	Comment             string
	Revision            int64
	DetectedAt          time.Time
	ResolvedAt          *time.Time
	StatusChangedAt     time.Time
	StatusChangedBy     string
	StatusChangedByName string
	KeyNum              int64
	KeyTxt              string
	// EPSS and EPSSPercentile are the finding's EPSS score and its percentile in 1/100,000 (R-VULN-030); -1 while the source is off
	// and for a finding none of whose CVE names the file scores.
	EPSS, EPSSPercentile int32
	// Components is the JSON of the packages inside an image the advisory affects (R-VULN-012); nil for a package finding.
	Components json.RawMessage
}

// rows32 is a row limit as the statements take it.
func rows32(n int) int32 { return int32(min(max(n, 0), math.MaxInt32)) }

func nid(s []int64) []int64 {
	if s == nil {
		return []int64{}
	}
	return s
}

func nn(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func tri(b *bool) (has, v bool) {
	if b == nil {
		return false, false
	}
	return true, *b
}

// Candidate is a (repository ID, package, version) triple a scope decides on.
type Candidate struct {
	RepoID           int64
	Package, Version string
}

// Candidates returns the triples of the findings of the repositories that match the filter, at most max; the caller asks for
// one more than it accepts.
func (a *API) Candidates(ctx context.Context, repoIDs []int64, f Filter, max int) ([]Candidate, error) {
	var rows []q.VulnScopeCandidatesRow
	fo := f.folded()
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnScopeCandidates(ctx, q.VulnScopeCandidatesParams{
			Keys: nid(repoIDs), Formats: nn(f.Formats), Packages: nn(f.Packages), NugetPackages: fo.nugetPackages, PackagePrefix: fo.prefix,
			Versions: nn(f.Versions), Ids: nn(f.IDs), Statuses: nn(f.Statuses), MaxRows: rows32(max),
		})
		return err
	})
	out := make([]Candidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version})
	}
	return out, err
}

// Pair is a (repository ID, package) pair a scope decides on once for every version.
type Pair struct {
	RepoID  int64
	Package string
}

// CandidatePackages returns the distinct pairs of the findings of the repositories that match the filter, read from at most max
// findings, and the number of findings read; the caller asks for one more than it accepts and compares the findings, not the pairs,
// with its limit. The statement does not group (the planner sorts a large number of packages to do it); the repeats are removed
// here.
func (a *API) CandidatePackages(ctx context.Context, repoIDs []int64, f Filter, max int) (pairs []Pair, findings int, err error) {
	var rows []q.VulnScopePackagesRow
	fo := f.folded()
	err = a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnScopePackages(ctx, q.VulnScopePackagesParams{
			Keys: nid(repoIDs), Formats: nn(f.Formats), Packages: nn(f.Packages), NugetPackages: fo.nugetPackages, PackagePrefix: fo.prefix,
			Versions: nn(f.Versions), Ids: nn(f.IDs), Statuses: nn(f.Statuses), MaxRows: rows32(max),
		})
		return err
	})
	seen := make(map[Pair]struct{}, len(rows)/4)
	for _, r := range rows {
		p := Pair{RepoID: r.RepoID, Package: r.Name}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		pairs = append(pairs, p)
	}
	return pairs, len(rows), err
}

// NameRange is the names from Low up to and without High, in byte order.
type NameRange struct{ Low, High string }

// RefusedPackages returns the distinct packages of the repositories with a finding, of any status, that have one of the names or lie in one
// of the ranges and start with the filter's prefix, at most max; the caller asks for one more than it accepts. cut says that the ranges
// hold max names or more with a finding in any repository: the walk through them ended there, and no package is returned.
func (a *API) RefusedPackages(ctx context.Context, repoIDs []int64, names []string, ranges []NameRange, f Filter, max int) (pairs []Pair, cut bool, err error) {
	p := q.VulnRefusedPackagesParams{
		Repos: nid(repoIDs), Names: nn(names), Lows: make([]string, len(ranges)), Highs: make([]string, len(ranges)),
		PackagePrefix: f.folded().prefix, MaxRows: rows32(max),
	}
	for i, r := range ranges {
		p.Lows[i], p.Highs[i] = r.Low, r.High
	}
	var rows []q.VulnRefusedPackagesRow
	err = a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnRefusedPackages(ctx, p)
		return err
	})
	pairs = make([]Pair, 0, len(rows))
	for _, r := range rows {
		if r.Cut {
			return nil, true, err
		}
		pairs = append(pairs, Pair{RepoID: r.RepoID, Package: r.Name})
	}
	return pairs, false, err
}

// PackageCandidates returns the triples of one package's stored versions in the repositories; version "" means every one.
func (a *API) PackageCandidates(ctx context.Context, repoIDs []int64, format, name, version string, max int) ([]Candidate, error) {
	var rows []q.VulnPackageCandidatesRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnPackageCandidates(ctx, q.VulnPackageCandidatesParams{
			Keys: nid(repoIDs), Format: format, Name: name, Version: version, MaxRows: rows32(max),
		})
		return err
	})
	out := make([]Candidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version})
	}
	return out, err
}

// SearchRecords is the most advisory records a free-text search hands on as parameters (VulnSearchRecords, Q-VULN-395): the planner
// estimates an array it is planned with by its length, a walk hashes it, and an index of the findings reads its identifiers. A text
// that matches more records, and one without a trigram ([readsRecords]), looks up and tests the record of each finding the walk passes
// instead (q_each).
const SearchRecords = 1000

// SearchFindings is the most findings a free-text search reads by their IDs (VulnSearchFindings, q_found): a text that matches more
// findings in the whole table is walked, and the planner weighs the indexes of its parts against the walk by its estimate.
const SearchFindings = 1000

// textRecords are the advisory records a free-text search matches, in the parameters of the list and the count: the distinct canonical
// identifiers, their ecosystems and the "<ecosystem>\x1f<identifier>" keys, or each when the statement tests every finding's record.
type textRecords struct {
	ids, ecosystems, keys []string
	each                  bool
}

// readsRecords reports whether a folded search text is looked up in the advisory records before the list: it has a trigram, three
// ASCII letters or digits in a row, which pg_trgm reads under the database's C classification (Q-HA-510); a text without one would
// read the whole index.
func readsRecords(folded string) bool {
	run := 0
	for i := range len(folded) {
		if c := folded[i]; ('0' > c || c > '9') && ('a' > c || c > 'z') {
			run = 0
		} else if run++; run == 3 {
			return true
		}
	}
	return false
}

// trgmPattern is a textfold.Pattern without the two code points outside ASCII that share a class with ASCII letters, the Kelvin sign
// (k) and the long s (s): the statements compare it with vuln_trgm_fold of a text (00322), which writes them as k and s, and pg_trgm,
// which reads no trigram through a class with a member that is no letter to it, then reads one in every run of three letters or digits.
var trgmPattern = strings.NewReplacer(`\u212a`, "", `\u017f`, "").Replace

// textRecordsOf is what VulnSearchRecords returned, as the statements take it: more than SearchRecords rows are tested per finding.
func textRecordsOf(rows []q.VulnSearchRecordsRow) textRecords {
	if len(rows) > SearchRecords {
		return textRecords{ids: []string{}, ecosystems: []string{}, keys: []string{}, each: true}
	}
	ids, ecosystems, keys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		ids[r.CanonicalID], ecosystems[r.Ecosystem], keys[r.Ecosystem+"\x1f"+r.CanonicalID] = true, true, true
	}
	sorted := func(m map[string]bool) []string { return slices.Sorted(maps.Keys(m)) }
	return textRecords{ids: nn(sorted(ids)), ecosystems: nn(sorted(ecosystems)), keys: nn(sorted(keys))}
}

// readText reads what the filter's free-text search matches before the list or the count, in the read or the transaction that then
// runs it, and sets p's form of the search (Q-VULN-395): a text with a trigram reads its advisory records (VulnSearchRecords) and, with
// at most SearchRecords of them, the findings it matches in the whole table (VulnSearchFindings); at most SearchFindings of them are
// q_found, more are walked with the records as values (q_walk). A filter without a text keeps p as listParams made it, and a text
// without a trigram or of more records is walked testing each finding's record (q_each).
func readText(ctx context.Context, qs *q.Queries, f Filter, p *q.VulnFindingsListParams) error {
	fo := f.folded()
	if !readsRecords(fo.q) {
		return nil
	}
	rows, err := qs.VulnSearchRecords(ctx, q.VulnSearchRecordsParams{
		QTrgm: p.QTrgm, QPattern: p.QPattern, QCve: p.QCve, MaxRows: SearchRecords + 1,
	})
	if err != nil {
		return err
	}
	t := textRecordsOf(rows)
	if t.each {
		return nil
	}
	p.QIds, p.QEcosystems, p.QKeys, p.QEach = t.ids, t.ecosystems, t.keys, false
	found, err := qs.VulnSearchFindings(ctx, q.VulnSearchFindingsParams{
		QLike: p.QLike, QTrgm: p.QTrgm, QIds: p.QIds, QEcosystems: p.QEcosystems, QKeys: p.QKeys, MaxRows: SearchFindings + 1,
	})
	if err != nil {
		return err
	}
	if len(found) <= SearchFindings {
		p.QFound, p.QWalk = nn(found), false
	}
	return nil
}

// listParams are the list's parameters of the filter in the scope. A free-text search is walked testing the record of each finding
// (q_walk, q_each) until readText has read what it matches.
func (f Filter) listParams(sc Scope) q.VulnFindingsListParams {
	hasKE, ke := tri(f.KnownExploited)
	hasFix, fix := tri(f.FixAvailable)
	hasBl, bl := tri(f.Blocked)
	fo := f.folded()
	return q.VulnFindingsListParams{
		Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages), HasRepos: f.HasRepos, Repos: nid(f.Repos), Formats: nn(f.Formats),
		Packages: nn(f.Packages), NugetPackages: fo.nugetPackages, PackagePrefix: fo.prefix, Versions: nn(f.Versions), Ecosystem: f.Ecosystem,
		Advisory: f.Advisory, Severities: nn(f.Severities), Statuses: nn(f.Statuses), Kind: f.Kind,
		HasKnownExploited: hasKE, KnownExploited: ke, HasFixAvailable: hasFix, FixAvailable: fix, HasBlocked: hasBl, Blocked: bl,
		EnabledRepos: nid(f.EnabledRepos), MaliciousRepos: nid(f.MaliciousRepos), BlockReason: f.BlockReason,
		HasFrom: f.DetectedFrom != nil, DetectedFrom: stamp(f.DetectedFrom), HasTo: f.DetectedTo != nil, DetectedTo: stamp(f.DetectedTo),
		Ids: nn(f.IDs), QLike: textfold.Contains(fo.q), QTrgm: trgmPattern(fo.qPattern), QPattern: fo.qPattern, QIds: []string{}, QEcosystems: []string{}, QKeys: []string{},
		QFound: []string{}, QWalk: fo.q != "", QEach: fo.q != "", QCve: fo.qCVE, WithUpstream: f.Upstream,
		EpssOn: f.EPSS, EpssRows: f.EPSS && f.EPSSFrom != nil, HasEpssFrom: f.EPSS && f.EPSSFrom != nil, EpssFrom: deref(f.EPSSFrom),
	}
}

func deref(v *int32) int32 {
	if v == nil {
		return 0
	}
	return *v
}

// sortedByEPSS says that a list reads the score of every finding for its order.
func sortedByEPSS(f Filter, o Order) bool { return f.EPSS && o.Sort == "epss" }

// List returns at most max findings after the position in the order, so that the caller learns whether a next page exists.
func (a *API) List(ctx context.Context, sc Scope, f Filter, o Order, after *After, max int) ([]Row, error) {
	p := f.listParams(sc)
	p.Sort, p.Descending, p.MaxRows = o.Sort, o.Desc, rows32(max)
	p.EpssRows = p.EpssRows || sortedByEPSS(f, o)
	if after != nil {
		p.HasAfter, p.AfterNum, p.AfterTxt, p.AfterID = true, after.Num, after.Txt, after.ID
	}
	var rows []q.VulnFindingsListRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		qs := q.New(db)
		if err := readText(ctx, qs, f, &p); err != nil {
			return err
		}
		rows, err = qs.VulnFindingsList(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowOf(r))
	}
	return out, nil
}

// ListTx is List inside a transaction, for the read that follows a change.
func (a *API) ListTx(ctx context.Context, tx meta.Tx, sc Scope, f Filter, o Order, max int) ([]Row, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	p := f.listParams(sc)
	p.Sort, p.Descending, p.MaxRows = o.Sort, o.Desc, rows32(max)
	p.EpssRows = p.EpssRows || sortedByEPSS(f, o)
	if err := readText(ctx, qs, f, &p); err != nil {
		return nil, err
	}
	rows, err := qs.VulnFindingsList(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowOf(r))
	}
	return out, nil
}

func rowOf(r q.VulnFindingsListRow) Row {
	out := Row{
		ID: r.ID, RepoID: r.RepoID, Repository: r.RepoKey, Format: r.Format, Ecosystem: r.Ecosystem, Package: r.PackageName, Version: r.Version,
		Advisory: r.AdvisoryID, Aliases: r.Aliases, Upstream: r.Upstream, Kind: advisory.Kind(r.Kind), Summary: r.Summary,
		Severity: advisory.Severity(r.Severity), CVSSScore: r.CvssScore, CVSSVersion: r.CvssVersion, CVSSVector: r.CvssVector,
		KnownExploited: r.KnownExploited, KnownExploitedAddedAt: r.KevAdded, FixAvailable: r.FixAvailable,
		FixedVersions: r.FixedVersions, Status: vuln.Status(r.Status), DismissalReason: r.DismissalReason,
		ResolvedReason: r.ResolvedReason, Comment: r.Comment, Revision: r.Revision, DetectedAt: r.DetectedAt.Time.UTC(),
		StatusChangedAt: r.StatusChangedAt.Time.UTC(), StatusChangedBy: r.StatusChangedBy, StatusChangedByName: r.StatusChangedByName,
		KeyNum: r.KNum, KeyTxt: r.KTxt, EPSS: r.Epss, EPSSPercentile: r.EpssPercentile,
	}
	if r.ResolvedAt.Valid {
		t := r.ResolvedAt.Time.UTC()
		out.ResolvedAt = &t
	}
	out.DismissedUntil = timeOrNil(r.DismissedUntil.Time, r.DismissedUntil.Valid)
	return out
}

// Count returns the number of findings the filter selects in scope, at most cap.
func (a *API) Count(ctx context.Context, sc Scope, f Filter, limit int) (int64, error) {
	lp := f.listParams(sc)
	var n int64
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		qs := q.New(db)
		if err := readText(ctx, qs, f, &lp); err != nil {
			return err
		}
		n, err = qs.VulnFindingsCount(ctx, countParams(lp, limit))
		return err
	})
	return n, err
}

// countParams are the count's parameters of the list's, at most limit.
func countParams(lp q.VulnFindingsListParams, limit int) q.VulnFindingsCountParams {
	return q.VulnFindingsCountParams{
		Whole: lp.Whole, Rows: lp.Rows, PackageRows: lp.PackageRows, WithheldRows: lp.WithheldRows, WithheldPackages: lp.WithheldPackages, HasRepos: lp.HasRepos, Repos: lp.Repos, Formats: lp.Formats, Packages: lp.Packages,
		NugetPackages: lp.NugetPackages, PackagePrefix: lp.PackagePrefix, Versions: lp.Versions, Ecosystem: lp.Ecosystem, Advisory: lp.Advisory,
		Severities: lp.Severities, Statuses: lp.Statuses, Kind: lp.Kind, HasKnownExploited: lp.HasKnownExploited,
		KnownExploited: lp.KnownExploited, HasFixAvailable: lp.HasFixAvailable, FixAvailable: lp.FixAvailable,
		HasBlocked: lp.HasBlocked, Blocked: lp.Blocked, EnabledRepos: lp.EnabledRepos, MaliciousRepos: lp.MaliciousRepos,
		BlockReason: lp.BlockReason, HasFrom: lp.HasFrom, DetectedFrom: lp.DetectedFrom, HasTo: lp.HasTo, DetectedTo: lp.DetectedTo,
		Ids: lp.Ids, QLike: lp.QLike, QTrgm: lp.QTrgm, QPattern: lp.QPattern, QIds: lp.QIds, QEcosystems: lp.QEcosystems, QKeys: lp.QKeys, QFound: lp.QFound, QWalk: lp.QWalk, QEach: lp.QEach,
		QCve: lp.QCve, EpssRows: lp.EpssRows, HasEpssFrom: lp.HasEpssFrom, EpssFrom: lp.EpssFrom, Cap: rows32(limit),
	}
}

// Event is one row of a finding's history.
type Event struct {
	At                                                    time.Time
	ActorID, ActorName, Change, From, To, Reason, Comment string
	Details                                               json.RawMessage
}

// Events returns the history of a finding, oldest first.
func (a *API) Events(ctx context.Context, id string) ([]Event, error) {
	var rows []q.VulnFindingEventsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnFindingEvents(ctx, id)
		return err
	})
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		e := Event{
			At: r.At.Time.UTC(), ActorID: r.ActorID, ActorName: r.ActorName, Change: r.Change, From: r.FromStatus,
			To: r.ToStatus, Reason: r.Reason, Comment: r.Comment,
		}
		if r.Details != "" {
			e.Details = json.RawMessage(r.Details)
		}
		out = append(out, e)
	}
	return out, err
}

// Advisory is an advisory group as the API shows it: the record of the canonical identifier, with the aliases of the group.
type Advisory struct {
	advisory.Advisory
	// Upstream are the upstream CVEs of the group's records that are neither a member's identifier nor an alias (Q-VULN-391).
	Upstream []string
	// License is the license the record states for itself (advisory.SourceOfRecord); "" for none.
	License string
	// CVSSScore is negative when the advisory carries none.
	CVSSScore             float64
	KnownExploitedAddedAt string
}

// Advisory resolves an identifier or alias of an ecosystem; found is false for an unknown one.
func (a *API) Advisory(ctx context.Context, ecosystem, id string) (out Advisory, found bool, err error) {
	var r q.VulnAdvisoryResolveRow
	err = a.db.Read(ctx, func(db q.DBTX) (err error) {
		r, err = q.New(db).VulnAdvisoryResolve(ctx, q.VulnAdvisoryResolveParams{Ecosystem: ecosystem, ID: id})
		return err
	})
	if postgres.IsNoRows(err) {
		return Advisory{}, false, nil
	}
	if err != nil {
		return Advisory{}, false, err
	}
	adv := advisory.Advisory{
		Ecosystem: r.Ecosystem, ID: r.ID, CanonicalID: r.ID, Kind: advisory.Kind(r.Kind), Aliases: r.Aliases, Summary: r.Summary,
		Details: r.Details, Severity: advisory.Severity(r.Severity), KnownExploited: r.KnownExploited, CWEIDs: r.CweIds,
		CVSS:     advisory.CVSS{Version: r.CvssVersion, Vector: r.CvssVector, Score: max(r.CvssScore, 0)},
		Modified: r.Modified.Time.UTC(),
	}
	if r.Published.Valid {
		adv.Published = r.Published.Time.UTC()
	}
	if r.Withdrawn.Valid {
		adv.Withdrawn = r.Withdrawn.Time.UTC()
	}
	if len(r.Refs) > 0 {
		if err := json.Unmarshal(r.Refs, &adv.References); err != nil {
			return Advisory{}, false, errs.Wrap(err, "vuln store: the references of an advisory")
		}
	}
	var raw []struct {
		Name     string           `json:"name"`
		Ranges   []advisory.Range `json:"ranges"`
		Versions []string         `json:"versions"`
		Fixed    []string         `json:"fixed"`
	}
	if r.Affected != "" {
		if err := json.Unmarshal([]byte(r.Affected), &raw); err != nil {
			return Advisory{}, false, errs.Wrap(err, "vuln store: the affected entries of an advisory")
		}
	}
	for _, e := range raw {
		adv.Affected = append(adv.Affected, advisory.Affected{Name: e.Name, Ranges: e.Ranges, Versions: e.Versions, Fixed: e.Fixed})
	}
	return Advisory{Advisory: adv, Upstream: r.Upstream, License: r.License, CVSSScore: r.CvssScore, KnownExploitedAddedAt: r.KevAdded}, true, nil
}

// NameVersion is one version of one package, by its stored name: what a grade is asked for (R-VULN-039).
type NameVersion struct {
	Name, Version string
}

// split returns the parallel arrays of the grade statements.
func split(pairs []NameVersion) (names, versions []string) {
	names, versions = make([]string, len(pairs)), make([]string, len(pairs))
	for i, p := range pairs {
		names[i], versions[i] = p.Name, p.Version
	}
	return names, versions
}

// GradeCount is the number of open findings of one severity of one version in one repository, and how many of them name a fixed
// version (R-VULN-040).
type GradeCount struct {
	RepoID        int64
	Name, Version string
	Severity      advisory.Severity
	N, Fixable    int64
}

// GradeHolders returns the repositories that hold the versions and that the scope may read, narrowed by f's repositories: whose
// grades make the grade of a version (R-VULN-038). The versions are of one format.
func (a *API) GradeHolders(ctx context.Context, sc Scope, format string, pairs []NameVersion, f Filter) ([]Candidate, error) {
	names, versions := split(pairs)
	var rows []q.VulnGradeHoldersRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnGradeHolders(ctx, q.VulnGradeHoldersParams{
			Names: names, Versions: versions, Format: format, HasRepos: f.HasRepos, Repos: nid(f.Repos),
			Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages),
		})
		return err
	})
	out := make([]Candidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version})
	}
	return out, err
}

// FetchedHolders returns those of the holders whose version a copy brought out of a remote (package_versions.fetched, R-VULN-010), in
// one statement however many.
func (a *API) FetchedHolders(ctx context.Context, holders []Candidate) ([]Candidate, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	repos, names, versions := holderArrays(holders)
	var rows []q.VulnFetchedHoldersRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnFetchedHolders(ctx, q.VulnFetchedHoldersParams{RepoIds: repos, Names: names, Versions: versions})
		return err
	})
	out := make([]Candidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version})
	}
	return out, err
}

// CopiedVersion is a live version of a package that some repository of a question holds by a copy out of a remote; Fetched says
// whether RepoID does, or holds only files of its own under the same name and version.
type CopiedVersion struct {
	RepoID        int64
	Name, Version string
	Fetched       bool
}

// CopiedVersions returns the versions a copy brought out of a remote (R-VULN-010) of the holders, each a repository and a package name
// whose Version is not read, with what every other holder of the name holds under that version: one statement however many, none for none.
func (a *API) CopiedVersions(ctx context.Context, holders []Candidate) ([]CopiedVersion, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	repos, names, _ := holderArrays(holders)
	var rows []q.VulnCopiedVersionsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnCopiedVersions(ctx, q.VulnCopiedVersionsParams{RepoIds: repos, Names: names})
		return err
	})
	out := make([]CopiedVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, CopiedVersion{RepoID: r.RepoID, Name: r.Name, Version: r.Version, Fetched: r.Fetched})
	}
	return out, err
}

// GradeCounts returns the open findings of the versions of one format in scope, per repository, version and severity, in one
// statement however many versions (R-VULN-039). An image's versions are its tags: [API.ImageGradeCounts] counts them.
func (a *API) GradeCounts(ctx context.Context, sc Scope, format string, pairs []NameVersion, f Filter) ([]GradeCount, error) {
	names, versions := split(pairs)
	var rows []q.VulnGradeCountsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnGradeCounts(ctx, q.VulnGradeCountsParams{
			Names: names, Versions: versions, Format: format, HasRepos: f.HasRepos, Repos: nid(f.Repos),
			Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages),
		})
		return err
	})
	out := make([]GradeCount, 0, len(rows))
	for _, r := range rows {
		out = append(out, GradeCount{RepoID: r.RepoID, Name: r.PackageName, Version: r.Version, Severity: advisory.Severity(r.Severity), N: r.N, Fixable: r.Fixable})
	}
	return out, err
}

// SummaryRow counts the open findings of one severity and kind.
type SummaryRow struct {
	Severity                       advisory.Severity
	Kind                           advisory.Kind
	Total, NeedsTriage, FixAvailab int64
}

// SummaryCounts returns the open findings in scope per severity and kind, narrowed by repositories and formats.
func (a *API) SummaryCounts(ctx context.Context, sc Scope, f Filter) ([]SummaryRow, error) {
	var rows []q.VulnSummaryCountsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnSummaryCounts(ctx, q.VulnSummaryCountsParams{
			Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages), HasRepos: f.HasRepos, Repos: nid(f.Repos), Formats: nn(f.Formats),
		})
		return err
	})
	out := make([]SummaryRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, SummaryRow{
			Severity: advisory.Severity(r.Severity), Kind: advisory.Kind(r.Kind), Total: r.Total,
			NeedsTriage: r.NeedsTriage, FixAvailab: r.FixAvailable,
		})
	}
	return out, err
}

// BlockedVersions counts the versions in scope that an open finding blocks under the repositories' policy.
func (a *API) BlockedVersions(ctx context.Context, sc Scope, f Filter) (int64, error) {
	var n int64
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		n, err = q.New(db).VulnSummaryBlocked(ctx, q.VulnSummaryBlockedParams{
			EnabledRepos: nid(f.EnabledRepos), MaliciousRepos: nid(f.MaliciousRepos), Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages),
			HasRepos: f.HasRepos, Repos: nid(f.Repos), Formats: nn(f.Formats),
		})
		return err
	})
	return n, err
}

// DayCount is the number of findings of one severity on one day (YYYY-MM-DD).
type DayCount struct {
	Day      string
	Severity advisory.Severity
	N        int64
}

// Trend returns the detections and the resolutions in scope up to the last day, per day and severity; the days before the
// first day are summed into the day before it.
func (a *API) Trend(ctx context.Context, sc Scope, f Filter, from, to string) (detected, resolved []DayCount, err error) {
	err = a.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		d, err := qs.VulnTrendDetected(ctx, q.VulnTrendDetectedParams{
			FromDay: from, ToDay: to, Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages),
			HasRepos: f.HasRepos, Repos: nid(f.Repos), Formats: nn(f.Formats), Kind: f.Kind,
		})
		if err != nil {
			return err
		}
		for _, r := range d {
			detected = append(detected, DayCount{Day: r.Day, Severity: advisory.Severity(r.Severity), N: r.N})
		}
		rs, err := qs.VulnTrendResolved(ctx, q.VulnTrendResolvedParams{
			FromDay: from, ToDay: to, Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages),
			HasRepos: f.HasRepos, Repos: nid(f.Repos), Formats: nn(f.Formats), Kind: f.Kind,
		})
		if err != nil {
			return err
		}
		for _, r := range rs {
			resolved = append(resolved, DayCount{Day: r.Day, Severity: advisory.Severity(r.Severity), N: r.N})
		}
		return nil
	})
	return detected, resolved, err
}

// SourceRow is a row of vuln_source_state as the sources operation shows it (SourceState is the gauges' and facts' view).
type SourceRow struct {
	Source, Ecosystem, State                 string
	SyncedAt, FullSyncedAt, AttemptedAt      *time.Time
	Failures, Records, Rejected, Unevaluable int
	// FullRejected is the rejected count of the last full sync; Rejected is that of the last run of any kind.
	FullRejected int
	// LastError is the problem object of the last failed run, nil when there is none.
	LastError json.RawMessage
}

func optT(valid bool, t time.Time) *time.Time {
	if !valid {
		return nil
	}
	u := t.UTC()
	return &u
}

// Sources returns every source row.
func (a *API) Sources(ctx context.Context) ([]SourceRow, error) { return ReadSources(ctx, a.db) }

// ReleasesWithEntries returns which of the releases the imported data of the ecosystem has an entry of; its entries are keyed
// "<release>/<name>" (Alpine's branches, formats/alpine.md Q-APK-11840). One statement, one index probe per release.
func (a *API) ReleasesWithEntries(ctx context.Context, ecosystem string, releases []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(releases) == 0 {
		return out, nil
	}
	var rows []string
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnReleasesWithEntries(ctx, q.VulnReleasesWithEntriesParams{Releases: releases, Ecosystem: ecosystem})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("releases with advisories: %w", err)
	}
	for _, r := range rows {
		out[r] = true
	}
	return out, nil
}

// ReadSources is the one read of vuln_source_state: the sources operation, the system information and the gauges all go through
// it (A6), so that they cannot disagree on a row.
func ReadSources(ctx context.Context, db Database) ([]SourceRow, error) {
	var rows []q.VulnSourceStatesRow
	err := db.Read(ctx, func(c q.DBTX) (err error) {
		rows, err = q.New(c).VulnSourceStates(ctx)
		return err
	})
	out := make([]SourceRow, 0, len(rows))
	for _, r := range rows {
		s := SourceRow{
			Source: r.Source, Ecosystem: r.Ecosystem, State: r.State,
			SyncedAt: optT(r.SyncedAt.Valid, r.SyncedAt.Time), FullSyncedAt: optT(r.FullSyncedAt.Valid, r.FullSyncedAt.Time),
			AttemptedAt: optT(r.AttemptedAt.Valid, r.AttemptedAt.Time), Failures: int(r.Failures), Records: int(r.Records),
			Rejected: int(r.Rejected), Unevaluable: int(r.Unevaluable), FullRejected: int(r.FullRejected),
		}
		if r.LastError != "" {
			s.LastError = json.RawMessage(r.LastError)
		}
		out = append(out, s)
	}
	return out, err
}

// ClaimedMatch is a public advisory that names an internal name.
type ClaimedMatch struct {
	Ecosystem, Advisory, Name string
	Kind                      advisory.Kind
	FirstSeenAt               time.Time
}

// ClaimedAfter is the position of a page of claimed-name matches.
type ClaimedAfter struct{ Ecosystem, Advisory, Name string }

// ClaimedMatches returns at most max matches after the position, in the order of (ecosystem, advisory, name).
func (a *API) ClaimedMatches(ctx context.Context, after *ClaimedAfter, max int) ([]ClaimedMatch, error) {
	p := q.VulnClaimedMatchesParams{MaxRows: rows32(max)}
	if after != nil {
		p.HasAfter, p.AfterEcosystem, p.AfterAdvisory, p.AfterName = true, after.Ecosystem, after.Advisory, after.Name
	}
	var rows []q.VulnClaimedMatch
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnClaimedMatches(ctx, p)
		return err
	})
	out := make([]ClaimedMatch, 0, len(rows))
	for _, r := range rows {
		out = append(out, ClaimedMatch{
			Ecosystem: r.Ecosystem, Advisory: r.AdvisoryID, Name: r.Name, Kind: advisory.Kind(r.Kind),
			FirstSeenAt: r.FirstSeenAt.Time.UTC(),
		})
	}
	return out, err
}

// Locked is a finding the caller may read, locked for a status change.
type Locked struct {
	RepoID                                                        int64
	ID, Repository, Format, Ecosystem, Package, Version, Advisory string
	Kind                                                          advisory.Kind
	Severity                                                      string
	Status                                                        vuln.Status
	DismissalReason, Comment                                      string
	Revision                                                      int64
	// DismissedUntil is the end of a dismissal (nil: none); BeforeDismissal the status the finding had before it was dismissed
	// (R-VULN-031), empty for a finding that is not dismissed.
	DismissedUntil  *time.Time
	BeforeDismissal vuln.Status
}

// timeOrNil is a nullable time of a row (its time and whether it is set) as the package's structs carry it.
func timeOrNil(t time.Time, valid bool) *time.Time {
	if !valid {
		return nil
	}
	u := t.UTC()
	return &u
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("vuln store: the transaction is not one of internal/meta/postgres")
	}
	return q.New(ptx), nil
}

// uuidShape is the canonical text of a finding id, the only form the old text comparison matched.
var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// uuidTexts keeps the ids that are canonical UUID text: the lock compares the array with the primary key (uuid[]), and an id
// that is none can match no finding but would fail the cast of the whole statement.
func uuidTexts(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if uuidShape.MatchString(id) {
			out = append(out, id)
		}
	}
	return out
}

// Lock locks the findings of the ids that are in scope, in id order; an id that is not in scope, or does not exist, is absent
// from the result.
func (a *API) Lock(ctx context.Context, tx meta.Tx, sc Scope, ids []string) ([]Locked, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForVulnFinding, "One of the findings is being changed"), func() ([]q.VulnFindingsLockRow, error) {
		return qs.VulnFindingsLock(ctx, q.VulnFindingsLockParams{Ids: uuidTexts(ids), Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages), WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages)})
	})
	if err != nil {
		return nil, err
	}
	out := make([]Locked, 0, len(rows))
	for _, r := range rows {
		out = append(out, Locked{
			ID: r.ID, RepoID: r.RepoID, Repository: r.RepoKey, Format: r.Format, Ecosystem: r.Ecosystem, Package: r.PackageName,
			Version: r.Version, Advisory: r.AdvisoryID, Kind: advisory.Kind(r.Kind), Severity: r.Severity, Status: vuln.Status(r.Status),
			DismissalReason: r.DismissalReason, Comment: r.Comment, Revision: r.Revision,
			DismissedUntil: timeOrNil(r.DismissedUntil.Time, r.DismissedUntil.Valid), BeforeDismissal: vuln.Status(r.StatusBeforeDismissal),
		})
	}
	return out, nil
}

// DismissalsEnded locks at most max dismissed findings whose end has passed, the oldest end first, skipping rows another
// transaction holds (R-VULN-031). The caller's transaction returns them.
func (a *API) DismissalsEnded(ctx context.Context, tx meta.Tx, max int) ([]Locked, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.VulnDismissalsEndedLock(ctx, rows32(max))
	if err != nil {
		return nil, err
	}
	out := make([]Locked, 0, len(rows))
	for _, r := range rows {
		out = append(out, Locked{
			ID: r.ID, RepoID: r.RepoID, Repository: r.RepoKey, Format: r.Format, Ecosystem: r.Ecosystem, Package: r.PackageName,
			Version: r.Version, Advisory: r.AdvisoryID, Kind: advisory.Kind(r.Kind), Severity: r.Severity, Status: vuln.Status(r.Status),
			DismissalReason: r.DismissalReason, Comment: r.Comment, Revision: r.Revision,
			DismissedUntil: timeOrNil(r.DismissedUntil.Time, r.DismissedUntil.Valid), BeforeDismissal: vuln.Status(r.StatusBeforeDismissal),
		})
	}
	return out, nil
}

// Change is a status change of one locked finding.
type Change struct {
	ID, From, To, DismissalReason string
	// DismissedUntil is the end of a dismissal, nil for none; it is stored with the status dismissed only.
	DismissedUntil *time.Time
	// Comment is stored when HasComment, else the finding keeps its comment.
	Comment    string
	HasComment bool
	// Actor is the principal's ID, "" for none. Expected is the revision the caller read, negative for any.
	Actor    string
	Expected int64
	// Details is the JSON object of the event's details ("" for none): the bulk operation id.
	Details string
}

// ErrStale says the finding's revision is no longer the expected one.
var ErrStale = errors.New("vuln store: the finding changed")

// SetStatus writes the change and its history row, and returns the new revision. A stale revision is [ErrStale].
func (a *API) SetStatus(ctx context.Context, tx meta.Tx, c Change) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	until := ""
	if c.DismissedUntil != nil {
		until = c.DismissedUntil.UTC().Format(time.RFC3339Nano)
	}
	rev, err := qs.VulnFindingSetStatus(ctx, q.VulnFindingSetStatusParams{
		Status: c.To, DismissalReason: c.DismissalReason, DismissedUntil: until, HasComment: c.HasComment, Comment: c.Comment, Actor: c.Actor,
		ID: c.ID, Expected: c.Expected,
	})
	if postgres.IsNoRows(err) {
		return 0, ErrStale
	}
	if err != nil {
		return 0, err
	}
	comment := ""
	if c.HasComment {
		comment = c.Comment
	}
	err = qs.VulnFindingEventInsert(ctx, q.VulnFindingEventInsertParams{
		FindingID: c.ID, FromStatus: c.From, ToStatus: c.To, Reason: c.DismissalReason, Comment: comment, Actor: c.Actor, Details: c.Details,
	})
	return rev, err
}

// EPSSFile returns the model and the day of the stored EPSS file (R-VULN-030); found is false before the first import and while the
// source is off.
func (a *API) EPSSFile(ctx context.Context) (model, day string, found bool, err error) {
	var r q.VulnEPSSFileRow
	err = a.db.Read(ctx, func(db q.DBTX) (err error) {
		r, err = q.New(db).VulnEPSSFile(ctx)
		return err
	})
	if postgres.IsNoRows(err) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return r.ModelVersion, r.ScoreDate, true, nil
}

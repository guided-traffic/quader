package evaluate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	vmetrics "github.com/guided-traffic/quader/internal/vuln/metrics"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// BatchNames is the number of package names (and of queued advisories) one batch of the jobs evaluates in one transaction
// (R-VULN-011).
const BatchNames = 1000

// Options configure [New].
type Options struct {
	Runner meta.Runner
	// Repos is the replica's repository snapshot.
	Repos repository.Reader
	// Claims is the replica's claim index (repository.Routing).
	Claims ClaimIndex
	// States answers the state of an ecosystem's data from the replica's cache; nil is a replica that has not wired it, which
	// reads as "not complete" on the paths that must not query (the commit hook and the miss).
	States vuln.States
	// Recorder writes the audit events; nil writes none.
	Recorder audit.Recorder
	// Metrics are the collectors of R-VULN-024; nil counts nothing.
	Metrics *vmetrics.Metrics
	// Ecosystems are the ecosystems of the formats that have the adapter.
	Ecosystems []Ecosystem
	// Imports is the data the installation imports (vuln.Imports, vulnerabilities.sources.osv.ecosystems); the zero value imports every
	// ecosystem. A version of an ecosystem not imported is not covered (Q-VULN-344): its data never comes, so the missing-data rule
	// never holds it.
	Imports vuln.Imports
	// Enabled is vulnerabilities.enabled, Enforcement vulnerabilities.enforcement.
	Enabled     bool
	Enforcement vuln.Enforcement
	// PublicUpstreams is vulnerabilities.matching.public_upstreams by format ID.
	PublicUpstreams map[string][]string
	// Retention is vulnerabilities.findings.resolved_retention.
	Retention time.Duration
	Log       *slog.Logger
	// BatchNames overrides [BatchNames]; tests only.
	BatchNames int
	// ImageRescan is the image scanning's part of a rescan of a repository of the format oci, whose work is not this package's
	// (R-VULN-011); nil skips such a repository. The composition root sets it after the image scanning exists.
	ImageRescan func(ctx context.Context, repoID int64, enabled bool) error
	// FindingsChanged is told, in the writing transaction, of a write of findings in a repository (0: in repositories the write does not
	// name), so that the signal vuln_findings is published after the commit (R-VULN-054); nil tells nobody.
	FindingsChanged func(tx meta.Tx, repoID int64)
}

// Service is the evaluation: the [vuln.Evaluator] port and the jobs. A replica builds one; it holds no state between calls
// beyond its configuration.
type Service struct {
	o    Options
	rule ClaimRule
	eco  map[string]Ecosystem
	// byFmt are the ecosystems of each format, more than one for a format whose repositories are matched each in the ecosystem its settings
	// or its upstream name (ecosystemFor).
	byFmt map[string][]Ecosystem
	log   *slog.Logger
}

var _ vuln.Evaluator = (*Service)(nil)

// New builds the service.
func New(o Options) (*Service, error) {
	switch {
	case o.Runner == nil:
		return nil, errors.New("evaluate: no transaction runner")
	case o.Repos == nil:
		return nil, errors.New("evaluate: no repository snapshot")
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.BatchNames <= 0 {
		o.BatchNames = BatchNames
	}
	if o.Enforcement == "" {
		o.Enforcement = vuln.EnforceBlocks
	}
	s := &Service{o: o, rule: ClaimRule{Claims: o.Claims, Repos: o.Repos}, eco: map[string]Ecosystem{}, byFmt: map[string][]Ecosystem{}, log: o.Log}
	for _, e := range o.Ecosystems {
		if e.Name == "" || e.Adapter == nil {
			return nil, fmt.Errorf("evaluate: the ecosystem %q has no adapter", e.Name)
		}
		s.eco[e.Name] = e
		for _, f := range e.Formats {
			s.byFmt[f] = append(s.byFmt[f], e)
		}
	}
	return s, nil
}

// ecosystemFor is the ecosystem the repository of a row is matched in, by its class, a remote's upstream URL and its settings, and whether
// the settings name it; known is false for a format without the adapter and for a repository that none of its format's ecosystems matches
// (ADR-714).
func (s *Service) ecosystemFor(row store.RepoInputs) (eco Ecosystem, named, known bool) {
	for _, e := range s.byFmt[row.Format] {
		if e.Repositories == nil {
			return e, false, true
		}
		if matched, named := e.Repositories(repository.Class(row.Class), rowUpstreamURL(row), []byte(row.Config)); matched {
			return e, named, true
		}
	}
	return Ecosystem{}, false, false
}

// perRepository reports whether the format's repositories are matched each in an ecosystem of its own (Ecosystem.Repositories): the
// ecosystem of one is known only from its row.
func (s *Service) perRepository(format string) bool {
	list := s.byFmt[format]
	return len(list) > 1 || len(list) == 1 && list[0].Repositories != nil
}

// Claims returns the internal-names rule of R-VULN-010 over this service's claim index and snapshot: the one rule the
// evaluation and the client audits share.
func (s *Service) Claims() ClaimRule { return s.rule }

// stats are what one evaluation did, for the metrics.
type stats struct {
	versions    int
	unevaluable int
}

// affEntry is one affected entry of a name with what the evaluation reads of it.
type affEntry struct {
	row store.AffectedRow
	// prepared is the entry as the matcher reads it for many versions, set by prepare; nil for a withdrawn record's.
	prepared *match.Entry
}

// nameAdvisories is everything the advisory data says about one name.
type nameAdvisories struct {
	entries []affEntry
	// prepared is true once prepare ran.
	prepared bool
	// builds are the fixed versions of the name by the record that names them, of the records that name more than one; set by prepare where
	// a fixed version is one build (match.ExactFix).
	builds map[string][]string
	// withdrawn is the set of canonical identifiers whose every entry for the name is withdrawn.
	withdrawn map[string]bool
	// live is the set of canonical identifiers that have a non-withdrawn entry for the name, with the kind (malicious when
	// a record of the group that is not withdrawn says so).
	live map[string]advisory.Kind
}

func groupAffected(rows []store.AffectedRow) map[string]*nameAdvisories {
	out := map[string]*nameAdvisories{}
	total := map[string]map[string]int{}
	gone := map[string]map[string]int{}
	for _, r := range rows {
		na := out[r.Name]
		if na == nil {
			na = &nameAdvisories{withdrawn: map[string]bool{}, live: map[string]advisory.Kind{}}
			out[r.Name] = na
			total[r.Name], gone[r.Name] = map[string]int{}, map[string]int{}
		}
		na.entries = append(na.entries, affEntry{row: r})
		total[r.Name][r.CanonicalID]++
		if r.Withdrawn {
			gone[r.Name][r.CanonicalID]++
		} else if na.live[r.CanonicalID] != advisory.KindMalicious {
			na.live[r.CanonicalID] = r.Kind
		}
	}
	for name, na := range out {
		for id, n := range total[name] {
			if gone[name][id] == n {
				na.withdrawn[id] = true
			}
		}
	}
	return out
}

// prepare prepares the entries that are not withdrawn, once, at the first version matched: a name none of whose versions is matched
// (none is stored, or the name is internal) costs nothing.
func (na *nameAdvisories) prepare(a match.Adapter) {
	if na.prepared {
		return
	}
	na.prepared = true
	var live []*affEntry
	var entries []advisory.Affected
	for i := range na.entries {
		if e := &na.entries[i]; !e.row.Withdrawn {
			live, entries = append(live, e), append(entries, e.row.Entry)
		}
	}
	for i, p := range match.PrepareAll(a, entries) {
		live[i].prepared = p
	}
	if x, ok := a.(match.ExactFix); !ok || !x.FixIsABuild() {
		return
	}
	na.builds = map[string][]string{}
	for _, e := range live {
		na.builds[e.row.RecordID] = append(na.builds[e.row.RecordID], e.row.Entry.Fixed...)
	}
	for record, fixed := range na.builds {
		slices.Sort(fixed) // a record repeats an entry for each architecture or package list
		if fixed = slices.Compact(fixed); len(fixed) > 1 {
			na.builds[record] = fixed
		} else {
			delete(na.builds, record)
		}
	}
}

// fixedBy answers whether a record names the version as one of several fixed builds; each record is compared once.
func (na *nameAdvisories) fixedBy(a match.Adapter, version string) func(record string) bool {
	known := map[string]bool{}
	return func(record string) bool {
		builds := na.builds[record]
		if len(builds) == 0 {
			return false
		}
		named, asked := known[record]
		if !asked {
			named = slices.ContainsFunc(builds, func(fixed string) bool {
				c, err := a.CompareVersions(version, fixed)
				return err == nil && c == 0
			})
			known[record] = named
		}
		return named
	}
}

// matchVersion evaluates one stored version against the entries of its name with the format's own order (R-VULN-009): the
// canonical advisories that affect it, and the number of ranges the order could not evaluate. Where a fixed version is one build
// (match.ExactFix), a record that names the version as fixed does not affect it by another of its entries.
func matchVersion(a match.Adapter, na *nameAdvisories, version string, st *stats) map[string]*matched {
	out := map[string]*matched{}
	if na == nil {
		return out
	}
	na.prepare(a)
	fixed := na.fixedBy(a, version)
	for _, e := range na.entries {
		r := e.row
		if e.prepared == nil {
			continue
		}
		res := e.prepared.Affects(version)
		st.unevaluable += res.Unevaluable
		if r.RangesInvalid {
			st.unevaluable++
		}
		if !res.Affected || fixed(r.RecordID) {
			continue
		}
		m := out[r.CanonicalID]
		if m == nil {
			m = &matched{
				ID: r.CanonicalID, Kind: r.Kind, Severity: r.Severity, CVSS: r.CVSS, KnownExploited: r.KnownExploited,
				ModifiedUs: r.ModifiedUs,
			}
			out[r.CanonicalID] = m
		}
		// The kind is that of the records whose entry affects the version (Q-VULN-65): a malicious record of the group that does
		// not affect it makes nothing malicious.
		if r.Kind == advisory.KindMalicious {
			m.Kind = advisory.KindMalicious
		}
		m.FixAvailable = m.FixAvailable || res.FixAvailable
		m.Fixed = union(m.Fixed, shownFixed(a, version, r.Entry.Fixed))
	}
	return out
}

// shownFixed are an entry's fixed versions as a finding of the version shows them (match.FixedShower).
func shownFixed(a match.Adapter, version string, fixed []string) []string {
	shower, ok := a.(match.FixedShower)
	if !ok {
		return fixed
	}
	out := make([]string, len(fixed))
	for i, f := range fixed {
		out[i] = shower.FixedFor(version, f)
	}
	return out
}

// repoLookup resolves a repository id to its view; false for one the scanning does not apply to.
type repoLookup func(id int64) (repoView, bool)

// run is one evaluation in one transaction.
type run struct {
	s       *Service
	tx      meta.Tx
	ev      *store.Eval
	eco     Ecosystem
	repos   repoLookup
	trigger vuln.Trigger
	// canResolve is false while the ecosystem's data is not complete: the evaluation then only adds (R-VULN-011).
	canResolve bool
	// rule is the claims rule of the run: the replica's for a job, the transaction's own for the commit hook (txClaims), whose
	// evaluation must not take a second pool connection.
	rule ClaimRule
	// single is true for the commit hook's evaluation of one version.
	single bool
	// holdsPackage is true where the run's transaction holds the package of the version, as the commit of a format that locks it does: no
	// other row of the version can be stored meanwhile, so a finding's link moves to it whatever the finding's revision (refresh).
	holdsPackage bool
	// holdBlocked is true for the commit hook's evaluation while the ecosystem's data cannot judge a blocked finding whose version
	// is gone (incomplete, or not synced since the last restore): such a finding of the committed version returns as blocked
	// (Q-VULN-132).
	holdBlocked bool
	// journaled are the findings whose block this run recorded: a finding that a merge blocks and the upsert after it changes
	// again is recorded once.
	journaled map[string]bool
	st        stats
	// affected are the affected entries of the names when the caller read them with its other reads (the commit hook, one round
	// trip); nil makes evaluateNames read them.
	affected *[]store.AffectedRow
	// told are the repositories whose write of findings this run told of (wrote), once each.
	told map[int64]bool
	// claimed is the write of the claimed-name matches the commit hook sent with its reads (Q-VULN-384); nil for a job.
	claimed *claimedWrite
	// opened collects the findings a job's batch inserted or opened again, which the job looks at once more after its commit (lookAgain). It
	// is nil, and nothing is noted, for the commit hook, whose transaction holds the package, and for an image, whose findings link no version.
	opened *[]openedFinding
	// again collects the names of a job's batch whose findings were not as the run read them when it resolved them: evaluateBatch evaluates
	// them again. nil for the commit hook and for an image.
	again map[string]bool
}

// wrote tells of a write of findings in a repository, once per run and repository (R-VULN-054).
func (r *run) wrote(repoID int64) {
	if r.told[repoID] {
		return
	}
	if r.told == nil {
		r.told = map[int64]bool{}
	}
	r.told[repoID] = true
	r.s.changed(r.tx, repoID)
}

// changed tells the hook of a write of findings in tx (Options.FindingsChanged).
func (s *Service) changed(tx meta.Tx, repoID int64) {
	if s.o.FindingsChanged != nil && tx != nil {
		s.o.FindingsChanged(tx, repoID)
	}
}

// evaluateNames evaluates stored versions against the advisory data in tx: for the versions given (a commit) or every stored
// version of the names (a job), the findings are upserted and resolved by their identity (R-VULN-012). existing are the
// findings of those names, resolved ones included; a finding whose version is not among the versions is not touched.
func (r *run) evaluateNames(ctx context.Context, names []string, versions []store.StoredVersion, existing []store.Finding) error {
	// An ecosystem with keys matches each version under its keys: the advisories are read for the names the keys name (R-VULN-009).
	var keys map[int64][]Key
	lookup := names
	if r.eco.Keys != nil {
		var err error
		if keys, err = r.eco.Keys.Versions(ctx, r.ev, versions); err != nil {
			return err
		}
		if keys == nil {
			keys = map[int64][]Key{} // no version has a key: none is matched
		}
		lookup = keyNames(keys)
	}
	var rows []store.AffectedRow
	switch {
	case r.affected != nil:
		rows = *r.affected
	case len(lookup) > 0:
		var err error
		if rows, err = r.ev.AffectedForNames(ctx, r.eco.Name, lookup); err != nil {
			return err
		}
	}
	byName := groupAffected(rows)
	rekey, err := r.rekeyTargets(ctx, existing, byName)
	if err != nil {
		return err
	}
	type key struct {
		repo          int64
		name, version string
	}
	byKey := map[key][]*store.Finding{}
	for i := range existing {
		f := &existing[i]
		k := key{f.RepoID, f.Name, f.Version}
		byKey[k] = append(byKey[k], f)
	}
	sort.SliceStable(versions, func(i, j int) bool {
		a, b := versions[i], versions[j]
		if a.RepoID != b.RepoID {
			return a.RepoID < b.RepoID
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Version < b.Version
	})
	scopes := map[string]scopeResult{}
	for _, v := range versions {
		rv, ok := r.repos(v.RepoID)
		if !ok || !rv.Settings.Enabled || rv.Ecosystem != r.eco.Name {
			continue
		}
		sk := fmt.Sprintf("%d/%t/%s", v.RepoID, v.Fetched, v.Name)
		sc, ok := scopes[sk]
		if !ok {
			var err error
			sc.scope, sc.claimRepo, err = r.s.scopeOf(ctx, rv, v.Name, v.Fetched, r.rule)
			if err != nil {
				return err
			}
			scopes[sk] = sc
		}
		var found map[string]*matched
		var withdrawn map[string]bool
		switch {
		case keys != nil:
			if sc.scope == ScopeMatched {
				found = matchKeys(r.eco.Adapter, byName, keys[v.VersionID], &r.st)
			}
			withdrawn = withdrawnOf(byName, keys[v.VersionID])
		default:
			if sc.scope == ScopeMatched {
				found = matchVersion(r.eco.Adapter, byName[v.Name], v.Version, &r.st)
			}
			if na := byName[v.Name]; na != nil {
				withdrawn = na.withdrawn
			}
		}
		r.st.versions++
		held := r.holdBlocked && sc.scope == ScopeMatched
		if err := r.apply(ctx, rv, v, found, byKey[key{v.RepoID, v.Name, v.Version}], withdrawn, rekey, held); err != nil {
			return err
		}
	}
	if keys != nil {
		// An advisory of an ecosystem with keys names a key, never a stored name, so no advisory names an internal name (R-VULN-010).
		return nil
	}
	return r.recordClaimed(ctx, names, byName)
}

type scopeResult struct {
	scope     Scope
	claimRepo string
}

// rekeyTargets finds, for the advisory identifiers that findings carry and that are no canonical identifier of the advisory
// data any more, the identifier of the alias group the record belongs to now (R-VULN-006): the findings follow it, resolved ones
// too (Q-VULN-65).
func (r *run) rekeyTargets(ctx context.Context, existing []store.Finding, byName map[string]*nameAdvisories) (map[string]string, error) {
	canonical := map[string]bool{}
	for _, na := range byName {
		for id := range na.live {
			canonical[id] = true
		}
		for id := range na.withdrawn {
			canonical[id] = true
		}
	}
	seen := map[string]bool{}
	var candidates []string
	for _, f := range existing {
		if canonical[f.AdvisoryID] || seen[f.AdvisoryID] {
			continue
		}
		seen[f.AdvisoryID] = true
		candidates = append(candidates, f.AdvisoryID)
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	return r.ev.RekeyTargets(ctx, r.eco.Name, candidates)
}

// apply brings the findings of one stored version in line with what the evaluation found. held says that the data cannot judge a
// blocked finding whose version is gone and the version is in the scope of the advisories: such a finding that no advisory
// matches returns as blocked (Q-VULN-132).
func (r *run) apply(ctx context.Context, rv repoView, v store.StoredVersion, found map[string]*matched, existing []*store.Finding,
	withdrawn map[string]bool, rekey map[string]string, held bool,
) error {
	// The findings are taken in the order of their ids: two evaluations of one version decide the same way (Q-VULN-65).
	sort.SliceStable(existing, func(i, j int) bool { return existing[i].ID < existing[j].ID })
	// A group whose canonical identifier changed: the finding follows it and keeps its status and history, a resolved one too
	// (a blocked finding that was evicted stays blocked when its advisory joined another group). When the version has a finding
	// of the new identifier already, the two merge, the stronger status first.
	gone := map[*store.Finding]bool{}
	for _, f := range existing {
		if gone[f] || found[f.AdvisoryID] != nil {
			continue
		}
		to := rekey[f.AdvisoryID]
		if to == "" || to == f.AdvisoryID || found[to] == nil {
			continue
		}
		if g := findingOfAdvisory(existing, gone, f, to); g != nil {
			if err := r.merge(ctx, rv, v, found[to], f, g); err != nil {
				return err
			}
			gone[f] = true
			continue
		}
		if err := r.ev.Rekey(ctx, f.ID, to); err != nil {
			return err
		}
		r.wrote(rv.ID)
		if err := r.ev.AddEvent(ctx, f.ID, vuln.ChangeAdvisoryChanged, f.Status, f.Status, "", map[string]any{"canonicalId": map[string]string{"from": f.AdvisoryID, "to": to}}); err != nil {
			return err
		}
		f.AdvisoryID = to
		f.Revision++
	}
	live := make([]*store.Finding, 0, len(existing))
	for _, f := range existing {
		if !gone[f] {
			live = append(live, f)
		}
	}
	have := map[string]*store.Finding{}
	for _, f := range live {
		have[f.AdvisoryID] = f
	}
	for _, id := range sortedIDs(found) {
		m := found[id]
		if err := r.upsert(ctx, rv, v, m, have[id]); err != nil {
			return err
		}
	}
	// A finding the data cannot judge returns as blocked and is not resolved by the same evaluation, whose complete but older data
	// would read its missing advisory as "no longer affected" (Q-VULN-132).
	returned, err := r.redetectHeldAll(ctx, rv, v, live, found, held)
	if err != nil {
		return err
	}
	if !r.canResolve {
		return nil
	}
	byReason := map[vuln.ResolvedReason][]store.ReadFinding{}
	for _, f := range live {
		if f.Status == vuln.StatusResolved || found[f.AdvisoryID] != nil || returned[f] {
			continue
		}
		reason := vuln.ResolvedNoLongerAffected
		if withdrawn[f.AdvisoryID] {
			reason = vuln.ResolvedWithdrawn
		}
		byReason[reason] = append(byReason[reason], store.ReadFinding{ID: f.ID, Revision: f.Revision})
	}
	for _, reason := range []vuln.ResolvedReason{vuln.ResolvedWithdrawn, vuln.ResolvedNoLongerAffected} {
		if err := r.resolve(ctx, v, byReason[reason], reason); err != nil {
			return err
		}
		if len(byReason[reason]) > 0 {
			r.wrote(rv.ID)
		}
	}
	return nil
}

// findingOfAdvisory returns the finding of the version that carries the advisory identifier, other than self and than a merged one.
func findingOfAdvisory(list []*store.Finding, gone map[*store.Finding]bool, self *store.Finding, id string) *store.Finding {
	for _, f := range list {
		if f != self && !gone[f] && f.AdvisoryID == id {
			return f
		}
	}
	return nil
}

// resolve resolves findings of the version as the run read them and writes their history. A finding it leaves was written meanwhile, or
// belongs to another stored row of the version, or to one that a copy has brought fetched files into since. A job then judges the name again
// (run.again): the version, or what it is matched under, may not be what the job read. The version of a commit and an image are what they
// were, so there the finding alone is read again.
func (r *run) resolve(ctx context.Context, v store.StoredVersion, read []store.ReadFinding, reason vuln.ResolvedReason) error {
	for range transitionAttempts {
		done, err := r.ev.Resolve(ctx, read, v, reason)
		if err != nil {
			return err
		}
		if err := r.s.resolvedEvents(ctx, r.ev, done, reason); err != nil || len(done) == len(read) {
			return err
		}
		if r.again != nil {
			r.again[v.Name] = true
			return nil
		}
		if read, err = r.openOnes(ctx, read); err != nil {
			return err
		}
	}
	return nil
}

// openOnes reads the findings again and returns those that are not resolved.
func (r *run) openOnes(ctx context.Context, read []store.ReadFinding) ([]store.ReadFinding, error) {
	var open []store.ReadFinding
	for _, f := range read {
		cur, exists, err := r.ev.FindingByID(ctx, f.ID)
		if err != nil {
			return nil, err
		}
		if exists && cur.Status != vuln.StatusResolved {
			open = append(open, store.ReadFinding{ID: cur.ID, Revision: cur.Revision})
		}
	}
	return open, nil
}

func (s *Service) resolvedEvents(ctx context.Context, ev *store.Eval, done []store.Resolved, reason vuln.ResolvedReason) error {
	for _, d := range done {
		if err := ev.AddEvent(ctx, d.ID, vuln.ChangeResolved, d.Old, vuln.StatusResolved, string(reason), nil); err != nil {
			return err
		}
	}
	return nil
}

// transition changes the status of a finding as the evaluation decides it, and only while the finding still is what the
// decision was made on (Q-VULN-65): the update holds the status and the revision that were read. When it lost to a triage that
// came between, the finding is read again and decide runs on what is stored now, so a block or a decision of a person is never
// overwritten by a stale read. decide returns the status to set, false when no change applies any more. The finding is updated
// to what it is after the change.
func (r *run) transition(ctx context.Context, f *store.Finding, decide func(cur *store.Finding) (vuln.Status, bool)) (done bool, from, to vuln.Status, err error) {
	for range transitionAttempts {
		want, ok := decide(f)
		if !ok {
			return false, "", "", nil
		}
		set, err := r.ev.SetStatus(ctx, f.ID, f.Status, f.Revision, want)
		if err != nil {
			return false, "", "", err
		}
		if set {
			r.wrote(f.RepoID)
			from = f.Status
			f.Status, f.BeforeResolution, f.ResolvedReason = want, "", ""
			f.Revision++
			if from == vuln.StatusResolved {
				r.open(f.RepoID, f.Name, f.ID)
			}
			return true, from, want, nil
		}
		cur, exists, err := r.ev.FindingByID(ctx, f.ID)
		if err != nil || !exists {
			return false, "", "", err
		}
		*f = cur
	}
	return false, "", "", nil
}

// transitionAttempts bounds how often a status change reads the finding again after it lost a race.
const transitionAttempts = 3

// flapWindow is how long a resolution must last to stay in the history of a finding that is re-detected: a version that is
// evicted and fetched again within it (a cache that flaps) leaves one `redetected` event and no `resolved` event (Q-VULN-66).
const flapWindow = time.Hour

// redetectedEvent writes the history of a resolved finding that is re-detected. A removal of the version (a cache eviction) that
// did not last (the last event is a `resolved` younger than [flapWindow]) is taken back, and when the event before it already
// says `redetected`, nothing is added: a flapping finding keeps one such event, not a pair per cycle. A resolution for any other
// reason (a withdrawn advisory, a claim, a disabled scan) is a fact of the advisory data or of the setting and stays.
func (r *run) redetectedEvent(ctx context.Context, f *store.Finding, was vuln.ResolvedReason, to vuln.Status) error {
	if was != vuln.ResolvedVersionRemoved {
		return r.ev.AddEvent(ctx, f.ID, vuln.ChangeRedetected, vuln.StatusResolved, to, "", nil)
	}
	recent, err := r.ev.RecentEvents(ctx, f.ID, 2)
	if err != nil {
		return err
	}
	if len(recent) > 0 && recent[0].Change == vuln.ChangeResolved && recent[0].AgeSeconds < flapWindow.Seconds() {
		if err := r.ev.DeleteEvent(ctx, f.ID, recent[0].Seq); err != nil {
			return err
		}
		if len(recent) > 1 && recent[1].Change == vuln.ChangeRedetected {
			return nil
		}
	}
	return r.ev.AddEvent(ctx, f.ID, vuln.ChangeRedetected, vuln.StatusResolved, to, "", nil)
}

// strength orders the statuses for a merge of two findings of one version: a block first, a dismissal last.
func strength(s vuln.Status) int {
	switch s {
	case vuln.StatusBlocked:
		return 4
	case vuln.StatusConfirmed:
		return 3
	case vuln.StatusNeedsTriage:
		return 2
	case vuln.StatusDismissed:
		return 1
	}
	return 0
}

// effective is the status a finding stands for in a merge: its own, a resolved one's status before it resolved.
func effective(f *store.Finding) vuln.Status {
	if f.Status != vuln.StatusResolved {
		return f.Status
	}
	if f.BeforeResolution.Valid() && f.BeforeResolution != vuln.StatusResolved {
		return f.BeforeResolution
	}
	return vuln.StatusNeedsTriage
}

// mergeInto moves the history of f to g and deletes f as the run read it. A finding that was written meanwhile is read again, so what g takes
// over is what f says; false when another evaluation has merged it already.
func (r *run) mergeInto(ctx context.Context, f, g *store.Finding) (bool, error) {
	for range transitionAttempts {
		merged, err := r.ev.MergeInto(ctx, f.ID, f.Revision, g.ID)
		if err != nil || merged {
			return merged, err
		}
		cur, exists, err := r.ev.FindingByID(ctx, f.ID)
		if err != nil || !exists {
			return false, err
		}
		*f = cur
	}
	return false, fmt.Errorf("vuln evaluate: the finding %s changed at each of %d attempts to merge it", f.ID, transitionAttempts)
}

// merge folds the finding f, whose advisory joined the alias group of g's advisory, into g (Q-VULN-65). Both say that the same
// advisory affects the version; the survivor g takes the stronger status (blocked, confirmed, needs_triage, dismissed), f's
// history moves to it and f is deleted, so the version never has a finding that resolves as no longer affected while it is, and
// never loses a block by the order the rows were read in. A change of the version's block is an audit event.
func (r *run) merge(ctx context.Context, rv repoView, v store.StoredVersion, m *matched, f, g *store.Finding) error {
	if merged, err := r.mergeInto(ctx, f, g); err != nil || !merged {
		return err
	}
	pol := vuln.PolicyFor(rv.Settings, rv.Ecosystem, r.s.o.Enabled, r.s.o.Enforcement)
	_, fBlocked := pol.BlockReasonOf(f.Kind, f.Status)
	_, gBlocked := pol.BlockReasonOf(g.Kind, g.Status)
	fromAdvisory, fromStatus := f.AdvisoryID, f.Status
	r.wrote(rv.ID)
	if err := r.ev.AddEvent(ctx, g.ID, vuln.ChangeAdvisoryChanged, g.Status, g.Status, "", map[string]any{
		"canonicalId": map[string]string{"from": fromAdvisory, "to": g.AdvisoryID}, "mergedFinding": f.ID, "mergedStatus": string(fromStatus),
	}); err != nil {
		return err
	}
	was := g.Status
	done, _, to, err := r.transition(ctx, g, func(cur *store.Finding) (vuln.Status, bool) {
		want := effective(cur)
		if strength(effective(f)) > strength(want) {
			want = effective(f)
		}
		if cur.Status == vuln.StatusResolved {
			return want, true // re-detected: the finding stands for the affected version again
		}
		return want, want != cur.Status
	})
	if err != nil {
		return err
	}
	after := g.Status
	if done {
		change := vuln.ChangeStatusChanged
		if was == vuln.StatusResolved {
			change = vuln.ChangeRedetected
		}
		if err := r.ev.AddEvent(ctx, g.ID, change, was, to, "merged", nil); err != nil {
			return err
		}
	}
	_, afterBlocked := pol.BlockReasonOf(m.Kind, after)
	block := ""
	switch {
	case afterBlocked && !fBlocked && !gBlocked:
		block = vuln.BlockSet
	case !afterBlocked && (fBlocked || gBlocked):
		block = "lifted"
	}
	if block == "" || r.s.o.Recorder == nil {
		return nil
	}
	// The change that sets a block carries the journal entry and its cause when the installation enforces (Q-VULN-130).
	if block == vuln.BlockSet && pol.Enforcement == vuln.EnforceBlocks {
		ev, err := blockEvent(rv, v, blockFacts{ID: g.ID, AdvisoryID: g.AdvisoryID, Kind: m.Kind, Severity: g.Severity}, was, after, causeMerged)
		if err != nil {
			return err
		}
		return r.recordOnce(ctx, g.ID, ev)
	}
	details, err := json.Marshal(map[string]string{
		"finding": g.ID, "package": v.Name, "version": v.Version, "advisory": g.AdvisoryID, "from": string(was), "to": string(after), "block": block,
	})
	if err != nil {
		return err
	}
	return r.s.o.Recorder.RecordTx(ctx, r.tx, audit.Event{
		Type: audit.EventVulnFindingStatusChanged, Actor: audit.Actor{Kind: "system", Name: "vulnerability-scanning"}, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "finding", ID: g.ID, Name: v.Name + "@" + v.Version},
		Repository: rv.Key, Details: details,
	})
}

// upsert inserts, re-detects or refreshes the finding of one canonical advisory on one version.
func (r *run) upsert(ctx context.Context, rv repoView, v store.StoredVersion, m *matched, f *store.Finding) error {
	nf := store.NewFinding{
		RepoID: v.RepoID, Ecosystem: r.eco.Name, Name: v.Name, Version: v.Version, AdvisoryID: m.ID, PackageID: v.PackageID,
		VersionID: v.VersionID, Kind: m.Kind, Severity: m.Severity, CVSS: m.CVSS, KnownExploited: m.KnownExploited,
		FixAvailable: m.FixAvailable, FixedVersions: m.Fixed, AdvisoryModifiedU: m.ModifiedUs, Components: m.Components,
	}
	if f == nil {
		nf.ID = store.NewFindingID()
		inserted, err := r.ev.InsertFinding(ctx, nf)
		if err != nil {
			return err
		}
		if inserted {
			r.wrote(v.RepoID)
			r.open(v.RepoID, v.Name, nf.ID)
			if err := r.ev.AddEvent(ctx, nf.ID, vuln.ChangeDetected, "", vuln.StatusNeedsTriage, "", nil); err != nil {
				return err
			}
			return r.recordBlockSet(ctx, rv, v, blockFacts{ID: nf.ID, AdvisoryID: m.ID, Kind: m.Kind, Severity: m.Severity}, nil, "", vuln.StatusNeedsTriage, causeDetected)
		}
		// Another evaluation wrote the finding between the read and the insert: it is the finding now, and no event is written
		// for a row that this statement did not create.
		got, exists, err := r.ev.FindingByIdentity(ctx, v.RepoID, r.eco.Name, v.Name, v.Version, m.ID)
		if err != nil || !exists {
			return err
		}
		f = &got
	}
	changed := m.changes(f)
	pointsElsewhere := f.VersionID != v.VersionID || f.PackageID != v.PackageID
	switch f.Status {
	case vuln.StatusResolved:
		var status vuln.Status
		var reopened bool
		var change map[string]any
		was := f.ResolvedReason
		before := *f
		done, _, _, err := r.transition(ctx, f, func(cur *store.Finding) (vuln.Status, bool) {
			if cur.Status != vuln.StatusResolved {
				return "", false
			}
			status, reopened, change = redetected(cur, m)
			return status, true
		})
		if err != nil {
			return err
		}
		if err := r.refresh(ctx, f, nf); err != nil {
			return err
		}
		r.wrote(v.RepoID)
		f.Revision++
		switch {
		case !done:
			return nil
		case reopened:
			return r.reopen(ctx, rv, v, f, m, vuln.StatusResolved, status, change)
		}
		if err := r.redetectedEvent(ctx, f, was, status); err != nil {
			return err
		}
		return r.recordBlockSet(ctx, rv, v, blockFacts{ID: f.ID, AdvisoryID: m.ID, Kind: m.Kind, Severity: m.Severity}, &before, vuln.StatusResolved, status, causeRedetected)
	case vuln.StatusDismissed:
		if change, yes := m.material(f); yes {
			done, _, _, err := r.transition(ctx, f, func(cur *store.Finding) (vuln.Status, bool) {
				return vuln.StatusNeedsTriage, cur.Status == vuln.StatusDismissed
			})
			if err != nil {
				return err
			}
			if err := r.refresh(ctx, f, nf); err != nil {
				return err
			}
			r.wrote(v.RepoID)
			f.Revision++
			if !done {
				return nil
			}
			return r.reopen(ctx, rv, v, f, m, vuln.StatusDismissed, vuln.StatusNeedsTriage, change)
		}
	}
	// Only the record's modification time moved: it is stored without a new revision and without an event, so that an upstream
	// that touches records does not write a history entry to every finding or fail a triage's If-Match (Q-VULN-66).
	bare := len(changed) == 1 && changed[0] == "modified"
	if bare && !pointsElsewhere {
		return r.ev.TouchModified(ctx, f.ID, m.ModifiedUs)
	}
	if len(changed) > 0 || pointsElsewhere {
		if err := r.refresh(ctx, f, nf); err != nil {
			return err
		}
		r.wrote(v.RepoID)
	}
	if len(changed) > 0 && !bare {
		if err := r.ev.AddEvent(ctx, f.ID, vuln.ChangeAdvisoryChanged, f.Status, f.Status, "", map[string]any{"changed": changed}); err != nil {
			return err
		}
		// An open finding whose advisory turned malicious blocks under blockMalicious: the kind sets the block (Q-VULN-130).
		return r.recordBlockSet(ctx, rv, v, blockFacts{ID: f.ID, AdvisoryID: m.ID, Kind: m.Kind, Severity: m.Severity}, f, f.Status, f.Status, causeKindChanged)
	}
	return nil
}

// refresh stores what the run found of a finding, and the version the finding points to (store.Eval.RefreshFinding).
func (r *run) refresh(ctx context.Context, f *store.Finding, nf store.NewFinding) error {
	revision := f.Revision
	if r.holdsPackage {
		revision = store.AnyRevision
	}
	return r.ev.RefreshFinding(ctx, f.ID, revision, nf)
}

// reopen writes the history of a dismissed finding that returned to needs_triage after a material change of its advisory, or to
// the status it had before the dismissal whose end passed while it was resolved (R-VULN-031), and the audit event of it
// (R-VULN-012): block is set when the reopened finding blocks again (malicious, or blocked in triage before the dismissal).
func (r *run) reopen(ctx context.Context, rv repoView, v store.StoredVersion, f *store.Finding, m *matched, from, to vuln.Status, change map[string]any) error {
	if err := r.ev.AddEvent(ctx, f.ID, vuln.ChangeReopened, from, to, "", change); err != nil {
		return err
	}
	if r.s.o.Recorder == nil {
		return nil
	}
	pol := vuln.PolicyFor(rv.Settings, rv.Ecosystem, r.s.o.Enabled, r.s.o.Enforcement)
	body := map[string]any{"finding": f.ID, "advisory": m.ID, "change": change}
	if c, ok := change["change"]; ok {
		// The end of a dismissal: the change is its name, and the event says what the finding returned to.
		body["change"], body["from"], body["to"] = c, string(from), string(to)
	}
	ev := audit.Event{
		Type: audit.EventVulnFindingReopened, Actor: audit.Actor{Kind: "system", Name: "vulnerability-scanning"}, Outcome: audit.Success,
		Repository: rv.Key, Path: v.Name + "@" + v.Version,
	}
	if _, ok := pol.BlockReasonOf(m.Kind, to); ok && pol.Enforcement == vuln.EnforceBlocks {
		body["block"] = "set"
		// The block the reopen sets is journaled like a triage's: a restore to a point before it replays it (R-HA-054,
		// Q-VULN-48, Q-VULN-114).
		entry, err := vuln.NewBlockEntry(f.ID, rv.ID, rv.Key, rv.Ecosystem, v.Name, v.Version, m.ID, string(m.Kind), string(m.Severity)).JSON()
		if err != nil {
			return err
		}
		ev.Journal = entry
	}
	details, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ev.Details = details
	return r.s.o.Recorder.RecordTx(ctx, r.tx, ev)
}

// claimedMatch is one claimed-name match an evaluation keeps: an advisory that names a name a claim covers.
type claimedMatch struct {
	name, id, claimRepo string
	kind                advisory.Kind
	isNew               bool
}

// recordClaimed records the public advisories that name a name any local repository claims (R-VULN-010, [ClaimRule.Claimant]): one
// row per advisory and name and, when the row is new, the security event `vulnerability.claimed_name_match` after the transaction
// committed. A name no claim covers any longer, or that an advisory no longer names, loses its rows. The inserts and the prune are independent of each
// other's answers, so they are sent in one round trip (Q-VULN-82). The commit hook sent the inserts with its reads already
// (Q-VULN-384): when they are the matches the rule decides here, only a prune with rows to remove is left; otherwise the rows it
// inserted are removed in the round trip that writes the matches as above.
func (r *run) recordClaimed(ctx context.Context, names []string, byName map[string]*nameAdvisories) error {
	matches, anyClaimed, err := r.claimedMatches(ctx, names, byName)
	if err != nil {
		return err
	}
	var steps []func(*store.Eval) error
	if w := r.claimed; w != nil {
		w.settled = true
		if anyClaimed && w.agrees(names, matches) {
			for i := range matches {
				matches[i].isNew = w.got.Inserted[matches[i].id]
			}
			if w.got.Stale {
				steps = append(steps, r.pruneStep(ctx, names, matches))
			}
			return r.writeClaimed(ctx, steps, matches)
		}
		if undo := w.undo(ctx, r.eco.Name); undo != nil {
			steps = append(steps, undo)
		}
	}
	// The commit of one version (a publish, a fill) that names no claimed name has nothing to prune and costs no statement; the
	// matches of a claim that went are removed by the next job's evaluation of the name (Q-VULN-66).
	if !anyClaimed && r.single {
		return r.writeClaimed(ctx, steps, nil)
	}
	for i := range matches {
		m := &matches[i]
		steps = append(steps, func(e *store.Eval) (err error) {
			m.isNew, err = e.InsertClaimedMatch(ctx, r.eco.Name, m.id, m.name, m.kind)
			return err
		})
	}
	steps = append(steps, r.pruneStep(ctx, names, matches))
	return r.writeClaimed(ctx, steps, matches)
}

// claimedMatches are the matches of the names a claim of the installation covers, and whether there is such a name.
func (r *run) claimedMatches(ctx context.Context, names []string, byName map[string]*nameAdvisories) ([]claimedMatch, bool, error) {
	var matches []claimedMatch
	anyClaimed := false
	for _, name := range names {
		var claimRepo string
		claimed := false
		for _, f := range r.eco.Formats {
			repo, yes, err := r.rule.Claimant(ctx, f, name)
			if err != nil {
				return nil, false, err
			}
			if yes {
				claimRepo, claimed = repo, true
				break
			}
		}
		if !claimed {
			continue
		}
		anyClaimed = true
		na := byName[name]
		if na == nil {
			continue
		}
		ids := make([]string, 0, len(na.live))
		for id := range na.live {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			matches = append(matches, claimedMatch{name: name, id: id, claimRepo: claimRepo, kind: na.live[id]})
		}
	}
	return matches, anyClaimed, nil
}

// pruneStep removes the matches of the names that are not among the matches kept.
func (r *run) pruneStep(ctx context.Context, names []string, matches []claimedMatch) func(*store.Eval) error {
	keepNames, keepIDs := make([]string, len(matches)), make([]string, len(matches))
	for i, m := range matches {
		keepNames[i], keepIDs[i] = m.name, m.id
	}
	return func(e *store.Eval) error { return e.PruneClaimedMatches(ctx, r.eco.Name, names, keepNames, keepIDs) }
}

// writeClaimed sends the steps, when there are any, as one round trip and queues the security event of every new match.
func (r *run) writeClaimed(ctx context.Context, steps []func(*store.Eval) error, matches []claimedMatch) error {
	if len(steps) > 0 {
		if err := r.ev.Pipeline(ctx, steps...); err != nil {
			return err
		}
	}
	for _, m := range matches {
		if m.isNew {
			r.claimedEvent(ctx, m.name, m.id, m.kind, m.claimRepo)
		}
	}
	return nil
}

// claimedWrite is the write of the claimed-name matches that the commit hook sent with its reads (Q-VULN-384), and whether the
// evaluation settled it: kept it as the rule's decision, or took back what it inserted.
type claimedWrite struct {
	got     store.ClaimedForItem
	settled bool
}

// agrees reports whether the write is the one the rule decided: the one name it evaluated, claimed, with exactly the
// advisories and kinds the evaluation read.
func (w *claimedWrite) agrees(names []string, matches []claimedMatch) bool {
	if len(names) != 1 || w.got.Name != names[0] || len(matches) != len(w.got.Live) {
		return false
	}
	for _, m := range matches {
		if k, ok := w.got.Live[m.id]; !ok || k != m.kind || m.name != w.got.Name {
			return false
		}
	}
	return true
}

// undo is the step that removes the rows the write inserted, nil when it inserted none. The rows were new in the transaction, so
// the table is as it was before the write.
func (w *claimedWrite) undo(ctx context.Context, ecosystem string) func(*store.Eval) error {
	w.settled = true
	if len(w.got.Inserted) == 0 {
		return nil
	}
	ids := make([]string, 0, len(w.got.Inserted))
	for id := range w.got.Inserted {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	name := w.got.Name
	return func(e *store.Eval) error { return e.DeleteClaimedMatches(ctx, ecosystem, name, ids) }
}

// claimedEvent queues the security event for after the commit: a transaction that rolls back and runs again writes it once.
func (r *run) claimedEvent(ctx context.Context, name, id string, kind advisory.Kind, claimRepo string) {
	rec := r.s.o.Recorder
	if rec == nil {
		return
	}
	details, err := json.Marshal(map[string]string{"package": name, "advisory": id, "kind": string(kind), "claimRepository": claimRepo})
	if err != nil {
		return
	}
	bg := context.WithoutCancel(ctx)
	r.tx.After(func() {
		rec.Record(bg, audit.Event{
			Type: audit.EventVulnClaimedNameMatch, Actor: audit.Actor{Kind: "system", Name: "vulnerability-scanning"}, Outcome: audit.Success,
			Repository: claimRepo, Path: name, Details: details,
		})
	})
}

// finish counts one evaluation in the metrics.
func (r *run) finish(started time.Time) {
	m := r.s.o.Metrics
	if m == nil {
		return
	}
	t := string(r.trigger)
	m.Evaluations.WithLabelValues(t).Add(float64(max(r.st.versions, 1)))
	m.EvaluationDuration.WithLabelValues(t).Observe(time.Since(started).Seconds())
	if r.st.unevaluable > 0 {
		m.UnevaluableRanges.WithLabelValues(r.eco.Name).Add(float64(r.st.unevaluable))
	}
}

// snapshotLookup is the repoLookup over the replica's snapshot: the repositories of a batch are read once.
func (s *Service) snapshotLookup(ctx context.Context) (repoLookup, error) {
	list, err := s.o.Repos.List(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]repoView, len(list))
	for _, repo := range list {
		if repo.Lifecycle != repository.Active {
			continue
		}
		if v, ok := viewOf(repo); ok {
			byID[v.ID] = v
		}
	}
	return func(id int64) (repoView, bool) { v, ok := byID[id]; return v, ok }, nil
}

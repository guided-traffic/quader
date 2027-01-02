package evaluate

import (
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// state is the ecosystem's data state from the replica's cache. A replica without the state cache reads as not complete, so the
// evaluation only adds (R-VULN-011).
func (s *Service) state(ecosystem string) advisory.DataState {
	if s.o.States == nil {
		return advisory.DataState{}
	}
	return s.o.States.State(ecosystem)
}

// view returns the view of a repository by key; false for a repository that does not exist or that the scanning does not
// apply to.
func (s *Service) view(ctx context.Context, name qname.Repo) (repoView, repository.Repository, bool, error) {
	repo, err := s.o.Repos.ByName(ctx, name)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return repoView{}, repository.Repository{}, false, nil
		}
		return repoView{}, repository.Repository{}, false, err
	}
	if repo.Lifecycle != repository.Active {
		return repoView{}, repo, false, nil
	}
	v, ok := viewOf(repo)
	return v, repo, ok, nil
}

// viewOfInputs builds the view of a repository the scanning applies to from the repository row read in the transaction: false
// for one that is gone, not active, virtual or of a format without the adapter.
func (s *Service) viewOfInputs(row store.RepoInputs, found bool) (repoView, Ecosystem, bool, error) {
	if !found || row.Lifecycle != string(repository.Active) || repository.Class(row.Class) == repository.Virtual {
		return repoView{}, Ecosystem{}, false, nil
	}
	eco, named, known := s.ecosystemFor(row)
	if !known {
		return repoView{}, Ecosystem{}, false, nil
	}
	v, err := viewOfRow(row, eco, named)
	return v, eco, err == nil, err
}

// OnVersionCommitted implements [vuln.Evaluator]: it evaluates the version of the item a commit wrote, in the commit's
// transaction, after the format's OnCommit linked the item to its version (R-VULN-011). It costs one round trip (Q-VULN-82,
// Q-VULN-384): the repository row, the item's version, the findings of its package in the repository, the ecosystem's state row,
// the affected entries of the package, the namespace claims that can cover it and the insert of the claimed-name matches a claim
// may give it are sent as one batch, the package named by the item inside each statement. The claims rule then decides whether the
// name is internal; when it decides other than the insert assumed, or the name has matches to prune, a second round trip corrects
// the matches. Findings are written in the same transaction. A version that is committed again (a re-fill) changes nothing the
// second time.
func (s *Service) OnVersionCommitted(ctx context.Context, tx meta.Tx, c vuln.CommittedVersion) error {
	if !s.o.Enabled {
		return nil
	}
	if len(s.byFmt[c.Format]) == 0 {
		return nil // a format without the adapter: nothing to read
	}
	ev, err := store.EvalOf(tx)
	if err != nil {
		return err
	}
	eco, known, err := s.commitEcosystem(ctx, ev, c)
	if err != nil || !known {
		return err
	}
	// Nothing here takes a second pool connection: the commit holds one, and concurrent commits that wait for one row lock hold the
	// connections a cache load would need. The repository row, the claims and the data state are read in the transaction; the
	// replica's snapshot, claim index and state cache load through the pool on a miss, so they are not read.
	started := time.Now()
	var rd commitReads
	steps := rd.steps(ctx, tx, eco, c)
	if c.Copied {
		// A version that holds fetched files from this copy on is matched whatever a claim says: a job that read it before resolves none of
		// its open findings (Q-VULN-15570). The raise goes first, so the reads see what such a job resolved until then.
		if joined := packages.TakeMarkedFetched(tx); len(joined) > 0 {
			steps = slices.Insert(steps, 0, func(e *store.Eval) error { return e.RaiseOpenFindings(ctx, eco.Name, joined) })
		}
	}
	if err := ev.Pipeline(ctx, steps...); err != nil {
		return err
	}
	err = s.evaluateCommit(ctx, tx, ev, eco, c, &rd, started)
	if w := rd.claimed; err == nil && w != nil && !w.settled {
		// The evaluation ended before the claims rule (the scanning is off in the repository, a companion file): the inserted rows go.
		if undo := w.undo(ctx, eco.Name); undo != nil {
			err = ev.Pipeline(ctx, undo)
		}
	}
	return err
}

// commitEcosystem is the ecosystem the committed version is matched in. A format whose repositories are matched each in the ecosystem of
// its settings or upstream reads the repository row first, one round trip more (ADR-714); false for a repository matched in none.
func (s *Service) commitEcosystem(ctx context.Context, ev *store.Eval, c vuln.CommittedVersion) (Ecosystem, bool, error) {
	if !s.perRepository(c.Format) {
		e := s.byFmt[c.Format][0]
		return e, true, nil
	}
	row, found, err := ev.RepositoryInputs(ctx, c.RepoID)
	if err != nil || !found {
		return Ecosystem{}, false, err
	}
	e, _, ok := s.ecosystemFor(row)
	return e, ok, nil
}

// commitReads are the answers of the commit hook's one round trip.
type commitReads struct {
	row      store.RepoInputs
	rowOK    bool
	ver      store.StoredVersion
	verOK    bool
	existing []store.Finding
	gate     store.DataGate
	affected []store.AffectedRow
	holders  [][]store.ClaimHolder
	// claimed is the insert of the claimed-name matches; nil for an ecosystem with keys, whose advisories name no stored name.
	claimed *claimedWrite
}

// steps are the statements of the round trip, each keeping its answer in rd.
func (rd *commitReads) steps(ctx context.Context, tx meta.Tx, eco Ecosystem, c vuln.CommittedVersion) []func(*store.Eval) error {
	rd.holders = make([][]store.ClaimHolder, len(eco.Formats))
	steps := []func(*store.Eval) error{
		func(e *store.Eval) (err error) { rd.row, rd.rowOK, err = e.RepositoryInputs(ctx, c.RepoID); return err },
		func(e *store.Eval) (err error) { rd.ver, rd.verOK, err = e.ItemVersion(ctx, c.ItemID); return err },
		func(e *store.Eval) (err error) {
			rd.existing, err = e.FindingsOfRepoItem(ctx, c.RepoID, eco.Name, c.ItemID)
			return err
		},
		func(e *store.Eval) (err error) { rd.gate, err = e.DataGate(ctx, eco.Name); return err },
	}
	if eco.Keys == nil {
		// An ecosystem with keys reads the affected entries by the keys of the version, which the evaluation reads first.
		steps = append(steps, func(e *store.Eval) (err error) {
			rd.affected, err = e.AffectedForItem(ctx, eco.Name, c.ItemID)
			return err
		})
	}
	for i, f := range eco.Formats {
		steps = append(steps, func(e *store.Eval) (err error) {
			rd.holders[i], err = e.ClaimHoldersForItem(ctx, f, c.ItemID, c.RepoID)
			return err
		})
	}
	if eco.Keys == nil {
		rd.claimed = &claimedWrite{}
		pending := repository.PendingAutoClaims(tx, c.RepoID)
		steps = append(steps, func(e *store.Eval) (err error) {
			rd.claimed.got, err = e.ClaimedMatchesForItem(ctx, eco.Name, c.RepoID, c.ItemID, eco.Formats, pending)
			return err
		})
	}
	return steps
}

// evaluateCommit evaluates the committed version from the answers of the round trip.
func (s *Service) evaluateCommit(ctx context.Context, tx meta.Tx, ev *store.Eval, eco Ecosystem, c vuln.CommittedVersion, rd *commitReads, started time.Time) error {
	row, ver := rd.row, rd.ver
	rv, rowEco, ok, err := s.viewOfInputs(row, rd.rowOK)
	if err != nil || !ok || !rv.Settings.Enabled || !rd.verOK {
		return err
	}
	if rowEco.Name != eco.Name {
		return errs.E(errs.Internal, errs.CodeInternal, "vuln evaluate: the commit names format "+c.Format+" and the repository row holds another")
	}
	ver.RepoID = rv.ID
	var ofVersion []store.Finding
	for _, f := range rd.existing {
		if f.Version == ver.Version {
			ofVersion = append(ofVersion, f)
		}
	}
	if ver.LeadItemID != 0 && ver.LeadItemID != c.ItemID && !joinsOwn(c, ver, ofVersion) {
		return nil // a companion file of a version the lead item's commit evaluates
	}
	trigger := c.Trigger
	if trigger == "" {
		trigger = vuln.TriggerPublish
	}
	claims := newTxClaims(ev, rv.ID)
	for i, f := range eco.Formats {
		holders := rd.holders[i]
		if f == row.Format {
			holders = withPendingAutoClaims(tx, row, holders)
		}
		if err := claims.prime(f, ver.Name, holders); err != nil {
			return err
		}
	}
	r := &run{
		s: s, tx: tx, ev: ev, eco: eco, trigger: trigger, canResolve: canResolveWith(rd.gate), rule: ClaimRule{Claims: claims}, single: true,
		holdsPackage: packages.Holds(tx, ver.PackageID),
		holdBlocked:  holdsEvictedBlocks(rd.gate.Complete, rd.gate.NotSyncedSinceRestore),
		repos:        func(id int64) (repoView, bool) { return rv, id == rv.ID },
		claimed:      rd.claimed,
	}
	if eco.Keys == nil {
		r.affected = &rd.affected
	}
	if err := r.evaluateNames(ctx, []string{ver.Name}, []store.StoredVersion{ver}, ofVersion); err != nil {
		return err
	}
	r.finish(started)
	return nil
}

// joinsOwn reports whether a copied companion file may have made a version of the repository's own one that holds fetched files, which its
// lead item's commit did not see (R-VULN-010): the version is marked and has no open finding. One with an open finding is matched already.
func joinsOwn(c vuln.CommittedVersion, ver store.StoredVersion, ofVersion []store.Finding) bool {
	return c.Copied && ver.Fetched && !slices.ContainsFunc(ofVersion, func(f store.Finding) bool { return f.Status != vuln.StatusResolved })
}

// VersionsRemoving implements [vuln.Evaluator]: it reads the findings of the versions a file is removed from, and after resolves the open
// ones whose version the format's hook took (delete, unpublish, cache eviction) with version_removed, in the removing transaction
// (R-VULN-011, Q-VULN-93710). The resolved ones are read too, and after always runs: the evaluation job may open or insert one meanwhile
// (Q-VULN-109880). A version that is still stored keeps its findings, whichever of its files went. A resolved finding keeps its identity:
// the version stored again re-detects it with the earlier status.
func (s *Service) VersionsRemoving(ctx context.Context, tx meta.Tx, versionIDs []int64) (after func(context.Context) error, err error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	ev, err := store.EvalOf(tx)
	if err != nil {
		return nil, err
	}
	findings, err := ev.FindingsOfVersions(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		done, err := ev.ResolveRemovedVersions(ctx, findings, versionIDs)
		if err != nil {
			return err
		}
		if len(done) > 0 {
			s.changed(tx, 0)
		}
		return s.resolvedEvents(ctx, ev, done, vuln.ResolvedVersionRemoved)
	}, nil
}

// EvaluateMiss implements [vuln.Evaluator]: the block a remote miss would carry once it was fetched, with nothing written
// (R-VULN-015 "Remote miss"). It evaluates the version the path maps to against the advisory data and applies the rule of the
// download: a finding of the version in the repository that resolved while blocked counts as blocked, since the fill would
// re-detect it so (R-VULN-012). The answer is the whole verdict of the download, `missing_data` included, so a caller does not
// add the data rule again. A repository that is not scanned, or whose upstream is not recognised, is no block.
func (s *Service) EvaluateMiss(ctx context.Context, m vuln.Miss) (vuln.Block, error) {
	if !s.o.Enabled {
		return vuln.Block{}, nil
	}
	rv, repo, ok, err := s.view(ctx, m.Repo)
	if err != nil || !ok || !rv.Settings.Enabled || rv.Class != repository.Remote {
		return vuln.Block{}, err // only a remote repository has a miss
	}
	eco, known := s.eco[rv.Ecosystem]
	if !known {
		return vuln.Block{}, nil
	}
	started := time.Now()
	if sc, _, err := s.scopeOf(ctx, rv, m.Name, false, s.rule); err != nil || sc != ScopeMatched {
		return vuln.Block{}, err
	}
	pol := repo.VulnerabilityPolicy(s.o.Enabled, s.o.Enforcement)
	in, st, err := s.readMiss(ctx, eco, rv.ID, m)
	if err != nil {
		return vuln.Block{}, err
	}
	if s.o.Metrics != nil {
		s.o.Metrics.Evaluations.WithLabelValues(string(vuln.TriggerMiss)).Inc()
		s.o.Metrics.EvaluationDuration.WithLabelValues(string(vuln.TriggerMiss)).Observe(time.Since(started).Seconds())
		if st.unevaluable > 0 {
			s.o.Metrics.UnevaluableRanges.WithLabelValues(eco.Name).Add(float64(st.unevaluable))
		}
	}
	b := missVerdict(pol, in, s.state(eco.Name))
	if b.Reason == vuln.BlockMissingData && !s.imported(eco.Name) {
		// The installation does not import the ecosystem's data, so it never comes: the version is not covered, and the missing-data
		// rule does not hold it (Q-VULN-344). A finding of data an earlier import left still blocks, as it does the stored version.
		b = vuln.Block{}
	}
	b.Provisional = in.provisional
	b.Assumed = in.assumed && b.AdvisoryID != "" // a finding's block; missing data refuse whatever the version is
	b.Package, b.Version = in.pkg, in.version
	return b, nil
}

// missInput is what the evaluation of a miss reads: the advisories that affect the version, the findings of the version in the
// repository, where the advisories of findings that are no canonical identifier any more went, and whether the fill may be matched under
// another name (MissKeys.Provisional) or version (MissKeys.Assumed). pkg and version are those of the row that names the file
// (MissKeys.Version), "" without one.
type missInput struct {
	provisional, assumed bool
	pkg, version         string

	found    map[string]*matched
	existing []store.Finding
	rekey    map[string]string
}

// readMiss reads the input of a miss in one transaction; it writes nothing.
func (s *Service) readMiss(ctx context.Context, eco Ecosystem, repoID int64, m vuln.Miss) (missInput, stats, error) {
	var in missInput
	var st stats
	err := s.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		ev, err := store.EvalOf(tx)
		if err != nil {
			return err
		}
		of := MissKeys{Name: m.Name, Stored: []string{m.Version}}
		if eco.Keys != nil {
			// The keys come from the upstream's index rows. What a version the index does not list is matched under is the format's: an
			// RPM package under its file name (Q-RPM-9830), any other by nothing (formats/debian.md Q-DEB-149).
			if of, err = eco.Keys.Miss(ctx, ev, repoID, m); err != nil {
				return err
			}
			in.provisional, in.assumed = of.Provisional, of.Assumed
			if in.version = of.Version; in.version != "" {
				in.pkg = of.Name
			}
			names := make([]string, 0, len(of.Keys))
			for _, k := range of.Keys {
				names = append(names, k.Name)
			}
			var rows []store.AffectedRow
			if len(names) > 0 {
				if rows, err = ev.AffectedForNames(ctx, eco.Name, names); err != nil {
					return err
				}
			}
			in.found = matchKeys(eco.Adapter, groupAffected(rows), of.Keys, &st)
		} else {
			rows, err := ev.AffectedForNames(ctx, eco.Name, []string{m.Name})
			if err != nil {
				return err
			}
			in.found = matchVersion(eco.Adapter, groupAffected(rows)[m.Name], m.Version, &st)
		}
		all, err := ev.FindingsOfRepoNames(ctx, repoID, eco.Name, []string{of.Name})
		if err != nil {
			return err
		}
		in.existing = in.existing[:0]
		var stray []string
		for _, f := range all {
			if of.stores(&f) {
				in.existing = append(in.existing, f)
				if in.found[f.AdvisoryID] == nil {
					stray = append(stray, f.AdvisoryID)
				}
			}
		}
		// A finding of an advisory that joined another group since (even a resolved one, a blocked finding that was evicted)
		// stands for the group's advisory: the fill's evaluation re-keys it (Q-VULN-65).
		if len(stray) > 0 {
			in.rekey, err = ev.RekeyTargets(ctx, eco.Name, stray)
		}
		return err
	})
	return in, st, err
}

// canResolveWith says whether an evaluation may resolve findings on the ecosystem's data: it is complete (R-VULN-011) and has synced
// since the last restore, since data older than the restore would read a block the journal replayed as "no longer affected"
// (R-VULN-026, Q-VULN-132).
func canResolveWith(g store.DataGate) bool { return g.Complete && !g.NotSyncedSinceRestore }

// holdsEvictedBlocks says whether the ecosystem's data is too little to judge a blocked finding whose version is gone: it is
// incomplete, or the installation was restored and the ecosystem has not synced since (R-VULN-015, Q-VULN-132). The remote miss
// counts such a finding as blocked, and a commit of the version re-detects it as blocked.
func holdsEvictedBlocks(complete, notSyncedSinceRestore bool) bool {
	return !complete || notSyncedSinceRestore
}

// isEvictedBlock is the shape a blocked finding takes when its version is evicted (VersionsRemoving), and the shape the replay of
// a block gives a finding whose version the restored repository does not store (Q-VULN-131).
func isEvictedBlock(f *store.Finding) bool {
	return f.Status == vuln.StatusResolved && f.ResolvedReason == vuln.ResolvedVersionRemoved && f.BeforeResolution == vuln.StatusBlocked
}

// missVerdict is the verdict of a remote miss over what was read: the finding of the strongest status of each advisory group of the
// version decides, and the data rule answers when none blocks. data is the state of the ecosystem's data.
func missVerdict(pol vuln.Policy, in missInput, data advisory.DataState) vuln.Block {
	enforced := pol.Enforcement != vuln.EnforceReport
	var best *blocking
	consider := func(mm *matched, f *store.Finding) {
		reason, blocks := pol.BlockReasonOf(mm.Kind, effectiveStatus(f, mm))
		if !blocks {
			return
		}
		b := blocking{m: mm, reason: reason}
		if f != nil {
			b.id = f.ID
		}
		if best == nil || betterBlock(b, *best) {
			best = &b
		}
	}
	have := map[string][]*store.Finding{}
	for i := range in.existing {
		f := &in.existing[i]
		id := f.AdvisoryID
		if in.found[id] == nil && in.found[in.rekey[id]] != nil {
			id = in.rekey[id]
		}
		have[id] = append(have[id], f)
	}
	for _, id := range sortedIDs(in.found) {
		// Several findings of one group stand for one: the one with the strongest status decides, as the merge keeps it.
		var strongest *store.Finding
		for _, f := range have[id] {
			if strongest == nil || strength(effectiveStatus(f, in.found[id])) > strength(effectiveStatus(strongest, in.found[id])) {
				strongest = f
			}
		}
		consider(in.found[id], strongest)
	}
	// A blocked finding that resolved with version_removed counts although no advisory matches now, while the data cannot
	// say that the advisory stopped applying: a restored installation has none (R-VULN-011, no resolution without data), and
	// one whose data is older than the restore has not seen the records the journal's blocks rest on (Q-VULN-132).
	if holdsEvictedBlocks(data.Complete, data.NotSyncedSinceRestore) {
		for i := range in.existing {
			f := &in.existing[i]
			if in.found[f.AdvisoryID] == nil && in.found[in.rekey[f.AdvisoryID]] == nil && isEvictedBlock(f) {
				consider(&matched{ID: f.AdvisoryID, Kind: f.Kind, Severity: f.Severity, KnownExploited: f.KnownExploited, ModifiedUs: f.AdvisoryModifiedU}, f)
			}
		}
	}
	if best != nil {
		return vuln.Block{Reason: best.reason, FindingID: best.id, AdvisoryID: best.m.ID, Enforced: enforced}
	}
	return vuln.Verdict(pol, vuln.BlockRow{}, data)
}

// Covers reports whether the evaluation applies to versions of the format: the format has an ecosystem adapter, the scanning is on
// (R-VULN-001) and the installation imports the ecosystem's advisory data (Q-VULN-344). The upstream catalogue asks it before it shows
// the verdicts of versions not stored (remote-curation.md R-CUR-009, vuln.MissVerdicts).
func (s *Service) Covers(format string) bool {
	if !s.o.Enabled {
		return false
	}
	for _, e := range s.byFmt[format] {
		if s.imported(e.Name) {
			return true
		}
	}
	return false
}

// withPendingAutoClaims adds to the holders read from the rows the auto claims the transaction decided to create in the
// repository of the commit and writes only in its pre-commit step (Q-ARCH-1118): the first publish's own claim makes its name
// internal in the evaluation of the same commit (R-VULN-010). The patterns are matched against the name with the read rows.
func withPendingAutoClaims(tx meta.Tx, row store.RepoInputs, holders []store.ClaimHolder) []store.ClaimHolder {
	pending := repository.PendingAutoClaims(tx, row.ID)
	if len(pending) == 0 {
		return holders
	}
	out := slices.Clip(holders)
	for _, p := range pending {
		out = append(out, store.ClaimHolder{
			RepoID: row.ID, Key: row.Key, Config: row.Config, Pattern: p, Scope: repository.ScopeMembers, Source: repository.SourceAuto,
		})
	}
	return out
}

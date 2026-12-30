package cleanup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// The reasons a run ends other than completed, its error code.
const (
	codeStopped         = "stopped"
	codeDeletionsPaused = "deletions_paused"
	codeMaxVersions     = "max_versions_per_run"
	codeMaxDuration     = "max_run_duration"
	codeErrorThreshold  = "error_threshold"
	codeRuleGone        = "rule_gone"
)

// minAttemptsForThreshold is how many removals a run tries before its error threshold applies (R-STOR-040).
const minAttemptsForThreshold = 100

// RunJob is the handler of [JobKind]: it runs the run its arguments name. A run released for shutdown keeps its row running and its
// counters, and the next worker goes on with a new evaluation, which is idempotent; a run whose worker is lost is failed by the
// dispatch (worker_lost).
func (s *Service) RunJob(ctx context.Context, jr *jobs.Run) error {
	var a RunArgs
	if err := json.Unmarshal(jr.Args, &a); err != nil || a.Run == "" {
		return jobs.Permanent(fmt.Errorf("cleanup-run: the arguments name no run: %w", err))
	}
	run, err := s.GetRun(ctx, a.Run)
	if errs.KindOf(err) == errs.NotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if run.Status != StatusRunning && run.Status != StatusStopping {
		return nil
	}
	x, err := s.newExecutor(ctx, run)
	if err != nil {
		return s.finish(context.WithoutCancel(ctx), run, StatusFailed, codeRuleGone, err.Error(), run.Counters)
	}
	x.exec(ctx)
	if cause := context.Cause(ctx); ctx.Err() != nil && (errors.Is(cause, jobs.ErrReleased) || errors.Is(cause, jobs.ErrLeaseLost)) {
		x.progress(context.WithoutCancel(ctx))
		return cause
	}
	status, code, detail := x.outcome()
	return s.finish(context.WithoutCancel(ctx), run, status, code, detail, x.c)
}

// executor is one run's evaluation and action.
type executor struct {
	s        *Service
	run      Run
	snap     Snapshot
	ruleID   string
	ev       eval
	c        Counters
	deadline time.Time
	batch    int
	maxUnits int64
	// maxKept is cleanup.max_kept_items_per_run: the kept units the run lists as items (listKept).
	maxKept int64
	pct     int
	// all executes every mark (the button); otherwise only the marks whose time came.
	all bool
	// stop is the reason the run stops early: one of the codes above; err the failure that ends it.
	stop   string
	detail string
	err    error
	// draft collects the preview of an unsaved rule in memory (PreviewDraft): no run row, no item row, no rule's marks or exceptions.
	draft *draftSink
}

func (s *Service) newExecutor(_ context.Context, run Run) (*executor, error) {
	var snap Snapshot
	if err := json.Unmarshal(run.Snapshot, &snap); err != nil {
		return nil, fmt.Errorf("the run's rule does not decode: %w", err)
	}
	if run.RuleID == nil {
		return nil, errors.New("the rule of the run was deleted")
	}
	st := s.o.Settings()
	start := s.o.Now()
	if run.StartedAt != nil {
		start = *run.StartedAt
	}
	x := &executor{
		s: s, run: run, snap: snap, ruleID: *run.RuleID, c: run.Counters, deadline: start.Add(st.MaxRunDuration),
		batch: max(st.BatchSize, 1), maxUnits: int64(st.MaxVersionsPerRun), maxKept: int64(st.MaxKeptItemsPerRun), pct: st.ErrorThresholdPercent,
		all: run.Trigger == "person",
	}
	ev, err := newEval(snap.Spec, nil, start)
	if err != nil {
		return nil, err
	}
	x.ev = ev
	return x, nil
}

// changes reports whether the run changes content: an apply of a deleting rule, or an execution.
func (x *executor) deletes() bool {
	return x.run.Kind == KindExecute || (x.run.Kind == KindApply && x.snap.Action == ActionDelete)
}

func (x *executor) marks() bool { return x.run.Kind == KindApply && x.snap.Action == ActionSchedule }

// done counts what the run's bound counts: what it removed or marked, and for a preview what it selected.
func (x *executor) done() int64 {
	if x.run.Kind == KindPreview {
		return x.c.Selected
	}
	return x.c.Removed + x.c.Marked
}

// rows is the page size of a statement: cleanup.batch_size, which the configuration bounds to 1..10000.
func (x *executor) rows() int32 {
	return int32(min(x.batch, 10000)) //nolint:gosec // bounded above
}

// budget is how many more units the run may take.
func (x *executor) budget() int {
	left := x.maxUnits - x.done()
	if left <= 0 {
		return 0
	}
	return int(min(left, int64(x.batch)))
}

// check decides before a batch whether the run goes on: a stop, the deletion pause (for a run that removes), the bounds.
func (x *executor) check(ctx context.Context) bool {
	if x.stop != "" || ctx.Err() != nil {
		return false
	}
	var status string
	var paused string
	var err error
	// An unsaved rule's preview has no run row to stop and deletes nothing: only its bounds hold.
	if x.draft == nil {
		err = x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
			var err error
			if status, err = qs.CleanupRunStatus(ctx, x.run.ID); err != nil {
				return err
			}
			if x.deletes() {
				st, err := qs.MaintenanceDeletionsState(ctx)
				paused = st.PausedAt
				return err
			}
			return nil
		})
	}
	switch {
	case err != nil:
		x.fail(err)
	case status == StatusStopping:
		x.stop, x.detail = codeStopped, "A person stopped the run."
	case paused != "":
		x.stop, x.detail = codeDeletionsPaused, "Deletions are paused (R-HA-025); nothing more is removed until an instance administrator resumes them on Settings › Storage."
	case !x.s.o.Now().Before(x.deadline):
		x.stop, x.detail = codeMaxDuration, "The run reached cleanup.max_run_duration; the next run goes on from what is left."
	case x.budget() == 0:
		x.stop, x.detail = codeMaxVersions, "The run reached cleanup.max_versions_per_run; the next run goes on from what is left."
	case x.c.Removed+x.c.Failed >= minAttemptsForThreshold && x.c.Failed*100 >= int64(x.pct)*(x.c.Removed+x.c.Failed):
		x.stop, x.detail = codeErrorThreshold, fmt.Sprintf("%d of %d removals failed, at least cleanup.error_threshold_percent.", x.c.Failed, x.c.Removed+x.c.Failed)
	}
	return x.stop == "" && x.err == nil
}

func (x *executor) fail(err error) {
	if x.err == nil {
		x.err = err
	}
}

// outcome is the run's end.
func (x *executor) outcome() (status, code, detail string) {
	switch {
	case x.err != nil:
		return StatusFailed, "failed", errText(x.err)
	case x.stop == codeStopped, x.stop == codeDeletionsPaused:
		return StatusStopped, x.stop, x.detail
	case x.stop == codeMaxDuration, x.stop == codeMaxVersions:
		return StatusStoppedLimit, x.stop, x.detail
	case x.stop == codeErrorThreshold:
		return StatusFailed, x.stop, x.detail
	case x.c.Failed > 0:
		return StatusCompletedWithErrors, "", ""
	}
	return StatusCompleted, "", ""
}

// errText is what a run's record says of an error: the code and detail of an errs.Error, else its text.
func errText(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code + ": " + e.Detail
	}
	return err.Error()
}

// progress writes the counters.
func (x *executor) progress(ctx context.Context) {
	if x.draft != nil {
		return
	}
	c := x.c
	err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		return qs.CleanupRunProgress(ctx, q.CleanupRunProgressParams{
			ID: x.run.ID, Evaluated: c.Evaluated, Selected: c.Selected, Marked: c.Marked,
			Unmarked: c.Unmarked, Removed: c.Removed, Unmatched: c.Unmatched, Failed: c.Failed, Kept: c.Kept,
			KeptUnlisted: c.KeptUnlisted, Bytes: c.Bytes, BytesFreed: c.BytesFreed,
		})
	})
	if err != nil {
		x.s.o.Log.Warn("cleanup: the run's counters could not be written", "run", x.run.ID, "error", err)
	}
}

// repos are the repositories the run reaches.
func (x *executor) repos(ctx context.Context) ([]repository.Repository, error) {
	if x.snap.Scope == ScopeRepository {
		if x.run.RepoID == nil {
			return nil, nil
		}
		repo, err := x.s.o.Repos.ByID(ctx, *x.run.RepoID)
		if errs.KindOf(err) == errs.NotFound {
			return nil, nil //nolint:nilerr // a repository that is gone has nothing left to clean
		}
		if err != nil {
			return nil, err
		}
		if ok := Eligible(repo) == nil; !ok || repo.Lifecycle == repository.Deleting {
			return nil, nil
		}
		return []repository.Repository{repo}, nil
	}
	all, err := x.s.o.Repos.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []repository.Repository
	for _, r := range all {
		if selects(x.snap.Spec, r) {
			out = append(out, r)
		}
	}
	return out, nil
}

// exec evaluates the rule over every repository it reaches and acts.
func (x *executor) exec(ctx context.Context) {
	repos, err := x.repos(ctx)
	if err != nil {
		x.fail(err)
		return
	}
	for _, repo := range repos {
		if !x.check(ctx) {
			return
		}
		if x.skipServed(ctx, repo) {
			continue
		}
		f := x.s.o.Formats.For(repo.Format)
		x.ev.fmt = f
		switch {
		case x.s.o.Formats.Versioned(repo.Format):
			x.versions(ctx, repo, f)
		case x.snap.Spec.versions():
			x.moduleFiles(ctx, repo, f)
		default:
			x.files(ctx, repo)
		}
	}
}

// itemRow is a run item as CleanupRunItemsInsert reads it.
type itemRow struct {
	RepoID         int64  `json:"repoId"`
	Repository     string `json:"repository"`
	Package        string `json:"package"`
	Version        string `json:"version"`
	Path           string `json:"path"`
	VersionID      int64  `json:"versionId"`
	ItemID         int64  `json:"itemId"`
	Size           int64  `json:"size"`
	BytesFreed     int64  `json:"bytesFreed"`
	CreatedUs      int64  `json:"createdUs"`
	LastDownloadUs int64  `json:"lastDownloadUs"`
	// RevisedUs is a revision's time, absent for every other unit.
	RevisedUs int64  `json:"revisedUs,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	// Reasons are why a kept unit was kept (ItemKept), none for another status.
	Reasons []Reason `json:"reasons,omitempty"`
}

func rowOf(repo repository.Repository, u Unit, freed int64, status, msg string) itemRow {
	r := itemRow{
		RepoID: repo.NumericID(), Repository: repo.Name.String(), Package: u.Package, Version: u.Version, Path: u.Path,
		VersionID: u.VersionID, ItemID: u.ItemID, Size: u.Size, BytesFreed: freed, CreatedUs: u.Created.UnixMicro(), Status: status, Message: msg,
	}
	if !u.LastDownload.IsZero() {
		r.LastDownloadUs = u.LastDownload.UnixMicro()
	}
	if !u.Revised.IsZero() {
		r.RevisedUs = u.Revised.UnixMicro()
	}
	if u.ItemID != 0 && u.Package == "" {
		r.Package = u.Path
	}
	return r
}

// keptMessage is what the row of a kept unit says when the run removed its mark: the rule matches it, a protection keeps it, and a
// mark would delete it once the protection ends.
const keptMessage = "Its scheduled deletion was removed."

// keptRows are the rows of held units; marked are the ids whose marks the run removes with them.
func keptRows(repo repository.Repository, held []Held, marked map[int64]bool) []itemRow {
	rows := make([]itemRow, len(held))
	for i, h := range held {
		msg := ""
		if marked[h.id()] {
			msg = keptMessage
		}
		rows[i] = rowOf(repo, h.Unit, 0, ItemKept, msg)
		rows[i].Reasons = h.Reasons
	}
	return rows
}

// listKept are the rows of held units the run still lists and how many it does not: its items of the status kept stop at
// cleanup.max_kept_items_per_run, its count goes on (R-STOR-042, Q-STOR-816). A run's latest versions are kept again in every run, so
// without the bound a rule over a repository of many packages would write a row per package each time. The caller counts both with
// countKept once its statements succeeded.
func (x *executor) listKept(repo repository.Repository, held []Held, marked map[int64]bool) (rows []itemRow, unlisted int64) {
	n := min(int64(len(held)), max(x.maxKept-(x.c.Kept-x.c.KeptUnlisted), 0))
	return keptRows(repo, held[:n], marked), int64(len(held)) - n
}

// countKept counts held units, of them unlisted without a row.
func (x *executor) countKept(held []Held, unlisted int64) {
	x.c.Kept += int64(len(held))
	x.c.KeptUnlisted += unlisted
}

// heldUnits are the units of held ones.
func heldUnits(held []Held) []Unit {
	out := make([]Unit, len(held))
	for i, h := range held {
		out[i] = h.Unit
	}
	return out
}

func insertItems(ctx context.Context, qs *q.Queries, runID string, rows []itemRow) error {
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return qs.CleanupRunItemsInsert(ctx, q.CleanupRunItemsInsertParams{RunID: runID, Items: string(raw)})
}

// versionUnits reads the units of packages, by package, from the statement's rows.
func versionUnits(rows []q.CleanupVersionUnitsRow) map[int64][]Unit {
	out := map[int64][]Unit{}
	for _, r := range rows {
		u := Unit{
			VersionID: r.ID, PackageID: r.PackageID, Package: r.Name, Version: r.Version, Path: r.LeadPath, SortKey: r.SortKey,
			Prerelease: r.Prerelease, Created: time.UnixMicro(r.CreatedUs).UTC(), Size: r.Size,
		}
		if r.LastDownloadUs != 0 {
			u.LastDownload = time.UnixMicro(r.LastDownloadUs).UTC()
		}
		out[r.PackageID] = append(out[r.PackageID], u)
	}
	return out
}

// unitIDs are the version, the item and the cache entry ids of units: a remote OCI repository's cached tag is its entry (Q-OCI-342).
func unitIDs(us []Unit) (versions, files, entries []int64) {
	versions, files, entries = []int64{}, []int64{}, []int64{}
	for _, u := range us {
		switch {
		case u.VersionID > 0:
			versions = append(versions, u.VersionID)
		case u.VersionID < 0:
			entries = append(entries, -u.VersionID)
		default:
			files = append(files, u.ItemID)
		}
	}
	return versions, files, entries
}

// ruleState is what a rule holds of units: its exceptions and its marks (with their times).
type ruleState struct {
	kept   map[int64]bool
	marked map[int64]int64 // unit id -> execute time in microseconds (0: the button)
}

func (x *executor) stateOf(ctx context.Context, qs *q.Queries, us []Unit) (ruleState, error) {
	vs, fs, es := unitIDs(us)
	st := ruleState{kept: map[int64]bool{}, marked: map[int64]int64{}}
	if x.ruleID == "" {
		// An unsaved rule has no exceptions and no marks.
		return st, nil
	}
	ex, err := qs.CleanupExceptionsOfUnits(ctx, q.CleanupExceptionsOfUnitsParams{
		RuleID: x.ruleID, VersionIds: append(slices.Clone(vs), versionsOf(us)...), ItemIds: fs, EntryIds: es,
	})
	if err != nil {
		return st, err
	}
	st.kept = keptBy(ex, us)
	ms, err := qs.CleanupMarksOfUnits(ctx, q.CleanupMarksOfUnitsParams{RuleID: x.ruleID, VersionIds: vs, ItemIds: fs, EntryIds: es})
	if err != nil {
		return st, err
	}
	for _, m := range ms {
		st.marked[m.VersionID+m.ItemID] = m.ExecuteUs
	}
	return st, nil
}

// due reports whether a marked unit is executed by this run: every mark for the button, else the marks whose time came.
func (x *executor) due(executeUs int64) bool {
	return x.all || (executeUs != 0 && executeUs <= x.s.o.Now().UnixMicro())
}

// candidates narrows a selection for an execution to the units it executes: the marks that are due. held keeps of the units the rule
// matched but kept those whose mark is due: their marks go and they stay (kept). unmatched are the due marks the rule no longer matches:
// their marks go ("no longer matches").
func (x *executor) candidates(sel []Unit, held []Held, all []Unit, st ruleState) (keep []Unit, keptDue []Held, unmatched []Unit) {
	if x.run.Kind != KindExecute {
		return sel, held, nil
	}
	in := map[int64]bool{}
	for _, u := range sel {
		if us, ok := st.marked[u.id()]; ok && x.due(us) {
			keep = append(keep, u)
		}
		in[u.id()] = true
	}
	for _, h := range held {
		if us, ok := st.marked[h.id()]; ok && x.due(us) {
			keptDue = append(keptDue, h)
		}
		in[h.id()] = true
	}
	for _, u := range all {
		if us, ok := st.marked[u.id()]; ok && x.due(us) && !in[u.id()] {
			unmatched = append(unmatched, u)
		}
	}
	return keep, keptDue, unmatched
}

// versions runs the rule over the packages of a repository whose unit is the version.
func (x *executor) versions(ctx context.Context, repo repository.Repository, f Format) {
	withheld, err := f.Withheld(ctx, repo.Name.String())
	if err != nil {
		x.fail(err)
		return
	}
	var after int64
	for x.check(ctx) {
		var pkgs []int64
		var more bool
		err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
			if x.run.Kind == KindExecute {
				ids, err := qs.CleanupMarkedPackages(ctx, q.CleanupMarkedPackagesParams{
					RuleID: x.ruleID, RepoID: repo.NumericID(), AllMarks: x.all,
					NowUs: x.s.o.Now().UnixMicro(), AfterID: after, MaxRows: x.rows(),
				})
				if err != nil || len(ids) == 0 {
					return err
				}
				pkgs, more, after = ids, len(ids) == x.batch, ids[len(ids)-1]
				return nil
			}
			rows, err := qs.CleanupPackagesPage(ctx, q.CleanupPackagesPageParams{RepoID: repo.NumericID(), AfterID: after, MaxRows: x.rows()})
			if err != nil || len(rows) == 0 {
				return err
			}
			more, after = len(rows) == x.batch, rows[len(rows)-1].ID
			for _, r := range rows {
				if x.ev.m.packages.Admits(r.Name) {
					pkgs = append(pkgs, r.ID)
				}
			}
			return nil
		})
		if err != nil {
			x.fail(err)
			return
		}
		if len(pkgs) > 0 {
			x.versionPage(ctx, repo, f, pkgs, withheld)
			x.progress(ctx)
		}
		if !more {
			return
		}
	}
}

// selection evaluates one package of a page: its units without the withheld, what the rule selects of them and what it matched but
// kept with every reason, the format's protections prot of the package included (Q-STOR-790), and for an execution the due marks it no
// longer matches.
func (x *executor) selection(units []Unit, prot map[string][]Reason, withheld map[int64]bool, st ruleState) (sel []Unit, held []Held, unmatched, live []Unit) {
	sel, held, live = x.ev.evaluate(units, withheld, prot, st.kept)
	sel, held, unmatched = x.candidates(sel, held, live, st)
	return sel, held, unmatched, live
}

// protections reads the format's protections of the packages pkgs in one call (Q-STOR-829): of each package the rule matches a version
// of, since a protection only changes what the rule matched. A page whose packages it matches nothing of asks nothing.
func (e eval) protections(ctx context.Context, f Format, repo repository.Repository, pkgs []int64, byPkg map[int64][]Unit, withheld, kept map[int64]bool) (map[string]map[string][]Reason, error) {
	var names []string
	for _, id := range pkgs {
		units := byPkg[id]
		if len(units) == 0 {
			continue
		}
		if sel, held, _ := e.evaluate(units, withheld, nil, kept); len(sel)+len(held) > 0 {
			names = append(names, units[0].Package)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	return f.Protected(ctx, repo, names)
}

// evaluate decides one package's units: the live ones (none withheld), what the rule selects of them, and what it matched but kept,
// the withheld it matches among them.
func (e eval) evaluate(units []Unit, withheld map[int64]bool, prot map[string][]Reason, kept map[int64]bool) (sel []Unit, held []Held, live []Unit) {
	var hidden bool
	for _, u := range units {
		if withheld[u.version()] {
			hidden = true
			continue
		}
		live = append(live, u)
	}
	if len(live) > 0 {
		sel, held = e.Package(live, prot, kept)
	}
	if hidden {
		held = append(held, e.Withheld(units, withheld, prot, kept)...)
	}
	return sel, held, live
}

// versionPage evaluates and acts on one page of packages.
func (x *executor) versionPage(ctx context.Context, repo repository.Repository, f Format, pkgs []int64, withheld map[int64]bool) {
	var byPkg map[int64][]Unit
	var st ruleState
	err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		var err error
		if byPkg, err = unitsOf(ctx, qs, repo, pkgs, x.ev.cond.revisions()); err != nil {
			return err
		}
		var all []Unit
		for _, us := range byPkg {
			all = append(all, us...)
		}
		st, err = x.stateOf(ctx, qs, all)
		return err
	})
	if err != nil {
		x.fail(err)
		return
	}
	prot, err := x.ev.protections(ctx, f, repo, pkgs, byPkg, withheld, st.kept)
	if err != nil {
		x.fail(err)
		return
	}
	var picked, unselected []Unit
	var held, keptOnly []Held
	defer func() { x.keep(ctx, repo, keptOnly) }()
	for _, id := range pkgs {
		var p map[string][]Reason
		if us := byPkg[id]; len(us) > 0 {
			p = prot[us[0].Package]
		}
		sel, h, um, live := x.selection(byPkg[id], p, withheld, st)
		x.c.Evaluated += int64(len(live))
		if x.deletes() {
			// A package with something to remove, or with due marks to drop, is decided again under its lock, which records what it
			// keeps; one that only keeps is recorded from this evaluation.
			if len(sel) > 0 || len(um) > 0 || (x.run.Kind == KindExecute && len(h) > 0) {
				x.removePackage(ctx, repo, f, id, withheld)
				if !x.check(ctx) {
					return
				}
				continue
			}
			keptOnly = append(keptOnly, h...)
			continue
		}
		picked = append(picked, sel...)
		held = append(held, h...)
		if x.marks() {
			unselected = append(unselected, unselectedOf(live, sel, h, st)...)
		}
	}
	if b := x.budget(); len(picked) > b {
		picked = picked[:b]
	}
	if len(picked) == 0 && len(unselected) == 0 && len(held) == 0 {
		return
	}
	if x.marks() {
		x.mark(ctx, repo, picked, unselected, held, st)
		return
	}
	x.preview(ctx, repo, picked, held)
}

// unselectedOf are the marked units the rule no longer matches: their marks go (unmarked). A marked unit it matches but keeps loses its
// mark as a kept one.
func unselectedOf(all, sel []Unit, held []Held, st ruleState) []Unit {
	in := map[int64]bool{}
	for _, u := range sel {
		in[u.id()] = true
	}
	for _, h := range held {
		in[h.id()] = true
	}
	var out []Unit
	for _, u := range all {
		if _, m := st.marked[u.id()]; m && !in[u.id()] {
			out = append(out, u)
		}
	}
	return out
}

// keep records units the rule matched and kept, outside a removal (a run that removes elsewhere, and keeps here).
func (x *executor) keep(ctx context.Context, repo repository.Repository, held []Held) {
	if len(held) == 0 || x.err != nil || ctx.Err() != nil {
		return
	}
	err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		rows, unlisted := x.listKept(repo, held, nil)
		if x.draft != nil {
			x.draft.add(rows)
		} else if err := insertItems(ctx, qs, x.run.ID, rows); err != nil {
			return err
		}
		x.countKept(held, unlisted)
		return nil
	})
	if err != nil {
		x.fail(err)
	}
}

// freed reads what the removal of units frees, by unit id; a cached tag's was read with it (Unit.Freed).
func freed(ctx context.Context, qs *q.Queries, us []Unit) (map[int64]int64, error) {
	vs, fs, _ := unitIDs(us)
	out := map[int64]int64{}
	for _, u := range us {
		if u.VersionID < 0 {
			out[u.VersionID] = u.Freed
		}
	}
	if len(vs) > 0 {
		rows, err := qs.CleanupVersionsFreed(ctx, vs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = r.Freed
		}
	}
	if revs := revisionItems(us); len(revs) > 0 {
		// A rule's units are all revisions or none.
		rows, err := qs.CleanupRevisionsFreed(ctx, revs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = r.Freed
		}
		return out, nil
	}
	if len(fs) > 0 {
		rows, err := qs.CleanupItemsFreed(ctx, fs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = r.Freed
		}
	}
	return out, nil
}

// preview records what the rule selects and what it matched but kept, nothing changed.
func (x *executor) preview(ctx context.Context, repo repository.Repository, picked []Unit, held []Held) {
	err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		fr, err := freed(ctx, qs, picked)
		if err != nil {
			return err
		}
		rows := make([]itemRow, len(picked))
		var bytes, free int64
		for i, u := range picked {
			rows[i] = rowOf(repo, u, fr[u.id()], ItemSelected, "")
			bytes += u.Size
			free += fr[u.id()]
		}
		kept, unlisted := x.listKept(repo, held, nil)
		rows = append(rows, kept...)
		if x.draft != nil {
			x.draft.add(rows)
		} else if err := insertItems(ctx, qs, x.run.ID, rows); err != nil {
			return err
		}
		x.c.Selected += int64(len(picked))
		x.countKept(held, unlisted)
		x.c.Bytes += bytes
		x.c.BytesFreed += free
		return nil
	})
	if err != nil {
		x.fail(err)
	}
}

// executeAt is the time a new mark of the rule is executed: the one-time rule's time, the days after marking of a permanent one, none
// for the button.
func (x *executor) executeAt() int64 {
	switch x.snap.Execute.Mode {
	case ExecuteAt:
		return micros(x.snap.Execute.At)
	case ExecuteAfterDays:
		return x.s.o.Now().Add(time.Duration(x.snap.Execute.AfterDays) * 24 * time.Hour).UnixMicro()
	}
	return 0
}

// markRow is a mark as CleanupMarksInsert reads it.
type markRow struct {
	ID        string `json:"id"`
	VersionID int64  `json:"versionId"`
	ItemID    int64  `json:"itemId"`
	EntryID   int64  `json:"entryId"`
	ExecuteUs int64  `json:"executeUs"`
}

// markOf is the mark of a unit: a version's, a file's or a cached tag's entry's.
func markOf(u Unit, at int64) markRow {
	m := markRow{ID: uuid.Must(uuid.NewV7()).String(), ItemID: u.ItemID, ExecuteUs: at}
	if u.VersionID < 0 {
		m.EntryID = -u.VersionID
	} else {
		m.VersionID = u.VersionID
	}
	return m
}

// mark marks what the rule selects and removes the marks of what it no longer selects and of what it matched but keeps, in one
// transaction with the run's items and the event cleanup.version.marked.
func (x *executor) mark(ctx context.Context, repo repository.Repository, picked, unselected []Unit, held []Held, st ruleState) {
	err := x.s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		fr, err := freed(ctx, qs, picked)
		if err != nil {
			return err
		}
		var marks []markRow
		var rows []itemRow
		var bytes, free int64
		at := x.executeAt()
		for _, u := range picked {
			rows = append(rows, rowOf(repo, u, fr[u.id()], ItemMarked, ""))
			bytes += u.Size
			free += fr[u.id()]
			if _, already := st.marked[u.id()]; !already {
				marks = append(marks, markOf(u, at))
			}
		}
		if len(marks) > 0 {
			raw, err := json.Marshal(marks)
			if err != nil {
				return err
			}
			if _, err := qs.CleanupMarksInsert(ctx, q.CleanupMarksInsertParams{
				RuleID: x.ruleID, RepoID: repo.NumericID(), RunID: x.run.ID,
				NowUs: x.s.o.Now().UnixMicro(), Marks: string(raw),
			}); err != nil {
				return err
			}
		}
		heldMarked := map[int64]bool{}
		drop := append([]Unit(nil), unselected...)
		for _, h := range held {
			if _, m := st.marked[h.id()]; m {
				heldMarked[h.id()] = true
				drop = append(drop, h.Unit)
			}
		}
		if len(drop) > 0 {
			vs, fs, es := unitIDs(drop)
			if _, err := qs.CleanupMarksDeleteUnits(ctx, q.CleanupMarksDeleteUnitsParams{RuleID: x.ruleID, VersionIds: vs, ItemIds: fs, EntryIds: es}); err != nil {
				return err
			}
		}
		for _, u := range unselected {
			rows = append(rows, rowOf(repo, u, 0, ItemUnmarked, "The rule no longer selects it."))
		}
		kept, unlisted := x.listKept(repo, held, heldMarked)
		rows = append(rows, kept...)
		if err := insertItems(ctx, qs, x.run.ID, rows); err != nil {
			return err
		}
		if len(marks) > 0 {
			if err := x.s.event(ctx, tx, Caller{Actor: SystemActor}, audit.EventCleanupVersionMarked, x.rule(),
				map[string]any{"run": x.run.ID, "count": len(marks)}); err != nil {
				return err
			}
		}
		x.c.Selected += int64(len(picked))
		x.c.Marked += int64(len(marks))
		x.c.Unmarked += int64(len(unselected))
		x.countKept(held, unlisted)
		x.c.Bytes += bytes
		x.c.BytesFreed += free
		return nil
	})
	if err != nil {
		x.fail(err)
	}
}

// rule is the run's rule for its events.
func (x *executor) rule() Rule {
	r := Rule{ID: x.ruleID, Key: x.snap.Key}
	if x.snap.Scope == ScopeRepository && x.run.RepoID != nil {
		r.RepoID = *x.run.RepoID
	}
	return r
}

// removePackage removes what the rule selects of one package, in a transaction that holds the package's row and evaluates the package
// again on what is committed then (the pattern of Q-OCI-71): a newer version pushed meanwhile becomes the latest, a download committed
// meanwhile counts, and the format's protections are asked again under the lock. A removal that fails is tried again version by version,
// and a version that fails alone is recorded as failed.
func (x *executor) removePackage(ctx context.Context, repo repository.Repository, f Format, pkgID int64, withheld map[int64]bool) {
	err := x.removeIn(ctx, repo, f, pkgID, withheld, nil)
	if err == nil || ctx.Err() != nil {
		if err != nil {
			x.fail(err)
		}
		return
	}
	// One by one: the versions the batch would have taken.
	var units []Unit
	if rerr := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		byPkg, err := unitsOf(ctx, qs, repo, []int64{pkgID}, x.ev.cond.revisions())
		units = byPkg[pkgID]
		return err
	}); rerr != nil {
		x.fail(rerr)
		return
	}
	for _, u := range units {
		if !x.check(ctx) {
			return
		}
		if err := x.removeIn(ctx, repo, f, pkgID, withheld, map[int64]bool{u.id(): true}); err != nil {
			if ctx.Err() != nil {
				x.fail(err)
				return
			}
			x.failed(ctx, repo, []Unit{u}, err)
		}
	}
}

// failed records units whose removal failed.
func (x *executor) failed(ctx context.Context, repo repository.Repository, us []Unit, cause error) {
	rows := make([]itemRow, len(us))
	for i, u := range us {
		rows[i] = rowOf(repo, u, 0, ItemFailed, errText(cause))
	}
	if err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error { return insertItems(ctx, qs, x.run.ID, rows) }); err != nil {
		x.fail(err)
		return
	}
	x.c.Failed += int64(len(us))
	x.s.o.Log.Warn("cleanup: a removal failed", "run", x.run.ID, "repository", repo.Name.String(), "count", len(us), "error", cause)
}

// removeIn is one attempt of a package's removal; only, when set, narrows it to those version ids. The format's protections are asked
// again after the package's row is locked: a writer of the package (a dist-tag set, a push) waits for the lock, so what it committed
// before counts, and what it commits after cannot change the versions this transaction removes.
func (x *executor) removeIn(ctx context.Context, repo repository.Repository, f Format, pkgID int64, withheld map[int64]bool, only map[int64]bool) error {
	rm := x.s.o.Remover()
	if rm == nil {
		return errors.New("cleanup: this replica has no item store to remove with")
	}
	return x.s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		locked, err := qs.CleanupPackageLock(ctx, pkgID)
		if err != nil || len(locked) == 0 {
			return err
		}
		byPkg, err := unitsOf(ctx, qs, repo, []int64{pkgID}, x.ev.cond.revisions())
		if err != nil {
			return err
		}
		units := byPkg[pkgID]
		if len(units) == 0 {
			return nil
		}
		st, err := x.stateOf(ctx, qs, units)
		if err != nil {
			return err
		}
		prot, err := x.ev.protections(ctx, f, repo, []int64{pkgID}, byPkg, withheld, st.kept)
		if err != nil {
			return err
		}
		sel, held, live := x.ev.evaluate(units, withheld, prot[units[0].Package], st.kept)
		sel, held, unmatched := x.candidates(sel, held, live, st)
		if only != nil {
			sel, held, unmatched = narrow(sel, only), narrowHeld(held, only), narrow(unmatched, only)
		}
		if b := x.budget(); len(sel) > b {
			sel = sel[:b]
		}
		return x.removeUnits(ctx, tx, qs, rm, repo, sel, unmatched, held)
	})
}

func narrow(us []Unit, only map[int64]bool) []Unit {
	var out []Unit
	for _, u := range us {
		if only[u.id()] {
			out = append(out, u)
		}
	}
	return out
}

func narrowHeld(hs []Held, only map[int64]bool) []Held {
	var out []Held
	for _, h := range hs {
		if only[h.id()] {
			out = append(out, h)
		}
	}
	return out
}

// removeUnits removes the selected units through the item store in tx, drops the marks of the unmatched and, in an execution, of the
// held ones, and records all three.
func (x *executor) removeUnits(ctx context.Context, tx meta.Tx, qs *q.Queries, rm Remover, repo repository.Repository, sel, unmatched []Unit, held []Held) error {
	if len(sel) == 0 && len(unmatched) == 0 && len(held) == 0 {
		return nil
	}
	var rows []itemRow
	var bytes, free int64
	if len(sel) > 0 {
		fr, err := freed(ctx, qs, sel)
		if err != nil {
			return err
		}
		if err := x.removeSelected(ctx, tx, qs, rm, repo, sel); err != nil {
			return err
		}
		for _, u := range sel {
			rows = append(rows, rowOf(repo, u, fr[u.id()], ItemRemoved, ""))
			bytes += u.Size
			free += fr[u.id()]
		}
	}
	// An execution's held units are due marks: they go with the unmatched ones'.
	drop := append([]Unit(nil), unmatched...)
	heldMarked := map[int64]bool{}
	if x.run.Kind == KindExecute {
		for _, h := range held {
			heldMarked[h.id()] = true
		}
		drop = append(drop, heldUnits(held)...)
	}
	if len(drop) > 0 {
		vs, fs, es := unitIDs(drop)
		if _, err := qs.CleanupMarksDeleteUnits(ctx, q.CleanupMarksDeleteUnitsParams{RuleID: x.ruleID, VersionIds: vs, ItemIds: fs, EntryIds: es}); err != nil {
			return err
		}
	}
	for _, u := range unmatched {
		rows = append(rows, rowOf(repo, u, 0, ItemUnmatched, "The rule no longer selects it: its mark went, it stays."))
	}
	kept, unlisted := x.listKept(repo, held, heldMarked)
	rows = append(rows, kept...)
	if err := insertItems(ctx, qs, x.run.ID, rows); err != nil {
		return err
	}
	x.c.Selected += int64(len(sel))
	x.c.Removed += int64(len(sel))
	x.c.Unmatched += int64(len(unmatched))
	x.countKept(held, unlisted)
	x.c.Bytes += bytes
	x.c.BytesFreed += free
	if m := x.s.o.Metrics.Removed; m != nil && len(sel) > 0 {
		m(len(sel), free)
	}
	return nil
}

// removeSelected removes the selected units in tx: a remote OCI or Ollama repository's cached tags the way its cache's eviction does
// (removeCached); every other unit through the item store as one deletion of the trash can each, restored as a whole (storage.md
// Q-STOR-745, Q-STOR-748), a system repository's files never the trash's.
func (x *executor) removeSelected(ctx context.Context, tx meta.Tx, qs *q.Queries, rm Remover, repo repository.Repository, sel []Unit) error {
	if layout, ok := cacheLayoutOf(repo); ok {
		return removeCached(ctx, tx, qs, rm, repo, layout, sel)
	}
	for _, u := range sel {
		paths, err := x.pathsOf(ctx, qs, []Unit{u})
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			continue
		}
		spec := items.RemoveSpec{Repo: items.RepoOf(repo), Paths: paths, Actor: SystemActor, Trash: !repo.Upstream.System(), Cause: items.CauseCleanup}
		if err := rm.RemoveIn(ctx, tx, spec); err != nil {
			return err
		}
	}
	return nil
}

// versionPaths are the paths of the files each version's removal takes, in the statement's order: the one decision the execution removes
// by (pathsOf) and a file's mark of its version is shown by (MarksOfItems, Q-STOR-815).
func versionPaths(ctx context.Context, qs *q.Queries, ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := qs.CleanupVersionPaths(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.VersionID] = append(out[r.VersionID], r.Path)
	}
	return out, nil
}

// pathsOf are the paths of the files the removal of units takes: a version's files and lead item (versionPaths), a revision's files with its
// binaries', a file itself.
func (x *executor) pathsOf(ctx context.Context, qs *q.Queries, us []Unit) ([]string, error) {
	vs, _, _ := unitIDs(us)
	var paths []string
	seen := map[string]bool{}
	byVersion, err := versionPaths(ctx, qs, vs)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		for _, p := range byVersion[v] {
			if !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
	}
	if revs := revisionItems(us); len(revs) > 0 {
		rows, err := qs.CleanupRevisionPaths(ctx, revs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if !seen[r.Path] {
				seen[r.Path] = true
				paths = append(paths, r.Path)
			}
		}
	}
	for _, u := range us {
		if u.version() == 0 && !seen[u.Path] {
			seen[u.Path] = true
			paths = append(paths, u.Path)
		}
	}
	return paths, nil
}

// fileUnits reads files of a repository from the statement's rows.
func fileUnits(rows []q.CleanupFileUnitsRow) []Unit {
	out := make([]Unit, len(rows))
	for i, r := range rows {
		out[i] = Unit{ItemID: r.ID, Path: r.Path, Size: r.Size, Created: time.UnixMicro(r.CreatedUs).UTC()}
		if r.LastDownloadUs != 0 {
			out[i].LastDownload = time.UnixMicro(r.LastDownloadUs).UTC()
		}
	}
	return out
}

// files runs the rule over the files of a repository whose unit is the file.
func (x *executor) files(ctx context.Context, repo repository.Repository) {
	var after int64
	for x.check(ctx) {
		var units []Unit
		var st ruleState
		var more bool
		err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
			p := q.CleanupFileUnitsParams{RepoID: repo.NumericID(), AfterID: after, Ids: []int64{}, MaxRows: x.rows()}
			if x.run.Kind == KindExecute {
				ids, err := qs.CleanupMarkedItems(ctx, q.CleanupMarkedItemsParams{
					RuleID: x.ruleID, RepoID: repo.NumericID(), AllMarks: x.all,
					NowUs: x.s.o.Now().UnixMicro(), AfterID: after, MaxRows: x.rows(),
				}) //nolint:gosec // bounded
				if err != nil || len(ids) == 0 {
					return err
				}
				more, after = len(ids) == x.batch, ids[len(ids)-1]
				p.AfterID, p.Ids = 0, ids
			}
			rows, err := qs.CleanupFileUnits(ctx, p)
			if err != nil {
				return err
			}
			if x.run.Kind != KindExecute && len(rows) > 0 {
				more, after = len(rows) == x.batch, rows[len(rows)-1].ID
			}
			units = fileUnits(rows)
			st, err = x.stateOf(ctx, qs, units)
			return err
		})
		if err != nil {
			x.fail(err)
			return
		}
		if len(units) > 0 {
			x.filePage(ctx, repo, units, st)
			x.progress(ctx)
		}
		if !more {
			return
		}
	}
}

// moduleFiles runs a rule that names versions over a repository whose unit is the file and whose setting names a layout of modules
// (R-GENERIC-012): a first pass over its files gathers the versions of each module and decides the rule over them, the second acts on
// the files of the selected versions as files does. A file stored after the first pass belongs to no selected version and stays. A
// repository that identifies no modules (its setting changed after the rule was saved) is noted as skipped: the rule's versions select
// nothing there.
func (x *executor) moduleFiles(ctx context.Context, repo repository.Repository, f Format) {
	mods := f.Modules(repo)
	if mods == nil {
		x.skip(ctx, repo, "Not judged: the repository identifies no modules, so the rule's conditions and patterns of versions select "+
			"nothing in it. They apply while its module layout names a layout.")
		return
	}
	g := newModuleVersions(mods)
	var after int64
	for x.check(ctx) {
		var units []Unit
		err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
			rows, err := qs.CleanupFileUnits(ctx, q.CleanupFileUnitsParams{RepoID: repo.NumericID(), AfterID: after, Ids: []int64{}, MaxRows: x.rows()})
			if err == nil {
				units = fileUnits(rows)
			}
			return err
		})
		if err != nil {
			x.fail(err)
			return
		}
		g.add(units)
		if len(units) < int(x.rows()) {
			break
		}
		after = units[len(units)-1].ItemID
	}
	if x.stop != "" || x.err != nil {
		return
	}
	x.ev.mods = x.ev.Modules(g)
	defer func() { x.ev.mods = nil }()
	x.files(ctx, repo)
}

// filePage evaluates and acts on one page of files.
func (x *executor) filePage(ctx context.Context, repo repository.Repository, units []Unit, st ruleState) {
	x.c.Evaluated += int64(len(units))
	sel, held := x.ev.Files(units, st.kept)
	sel, held, _ = x.candidates(sel, held, units, st)
	if b := x.budget(); len(sel) > b {
		sel = sel[:b]
	}
	switch {
	case x.deletes():
		rm := x.s.o.Remover()
		if rm == nil {
			x.fail(errors.New("cleanup: this replica has no item store to remove with"))
			return
		}
		err := x.s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
			ids := make([]int64, len(units))
			for i, u := range units {
				ids[i] = u.ItemID
			}
			rows, err := qs.CleanupFileUnits(ctx, q.CleanupFileUnitsParams{RepoID: repo.NumericID(), Ids: ids, MaxRows: int32(len(ids))}) //nolint:gosec // a page
			if err != nil {
				return err
			}
			now := fileUnits(rows)
			st2, err := x.stateOf(ctx, qs, now)
			if err != nil {
				return err
			}
			s2, h2 := x.ev.Files(now, st2.kept)
			s2, h2, u2 := x.candidates(s2, h2, now, st2)
			if b := x.budget(); len(s2) > b {
				s2 = s2[:b]
			}
			return x.removeUnits(ctx, tx, qs, rm, repo, s2, u2, h2)
		})
		if err != nil && ctx.Err() == nil {
			x.failed(ctx, repo, sel, err)
		} else if err != nil {
			x.fail(err)
		}
	case x.marks():
		unselected := unselectedOf(units, sel, held, st)
		if len(sel) > 0 || len(unselected) > 0 || len(held) > 0 {
			x.mark(ctx, repo, sel, unselected, held, st)
		}
	default:
		if len(sel) > 0 || len(held) > 0 {
			x.preview(ctx, repo, sel, held)
		}
	}
}

// finish ends a run: its status and counters, cleanup.run.finished, and the start of the runs that wait for its slot. The gate is locked
// before the run's row: a trigger holds it while it waits for the row of its rule's open run.
func (s *Service) finish(ctx context.Context, run Run, status, code, detail string, c Counters) error {
	var ended Run
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		if _, err := qs.CleanupGateLock(ctx); err != nil {
			return err
		}
		if err := qs.CleanupRunProgress(ctx, q.CleanupRunProgressParams{
			ID: run.ID, Evaluated: c.Evaluated, Selected: c.Selected, Marked: c.Marked,
			Unmarked: c.Unmarked, Removed: c.Removed, Unmatched: c.Unmatched, Failed: c.Failed, Kept: c.Kept,
			KeptUnlisted: c.KeptUnlisted, Bytes: c.Bytes, BytesFreed: c.BytesFreed,
		}); err != nil {
			return err
		}
		docs, err := qs.CleanupRunFinish(ctx, q.CleanupRunFinishParams{
			ID: run.ID, Status: status, NowUs: s.o.Now().UnixMicro(), ErrorCode: code,
			ErrorDetail: detail,
		})
		if err != nil {
			return err
		}
		var found bool
		if ended, found, err = one(docs, parseRun); err != nil || !found {
			return err
		}
		if err := s.runEvent(ctx, tx, Caller{Actor: SystemActor}, audit.EventCleanupRunFinished, ended); err != nil {
			return err
		}
		return s.startQueued(ctx, tx, qs, run.ID)
	})
	if err == nil && ended.ID != "" && s.o.Metrics.RunFinished != nil {
		s.o.Metrics.RunFinished(ended.Status)
	}
	return err
}

// Report writes a run's items as CSV rows (R-STOR-042): RFC 4180, UTF-8, a header and one row per item, as long as the items are kept.
func (s *Service) Report(ctx context.Context, runID string, write func(row []string) error) error {
	if err := write([]string{"repository", "package", "version", "path", "status", "size", "bytesFreed", "created", "lastDownload", "message", "reasons", "revision"}); err != nil {
		return err
	}
	var after int64
	for {
		page, err := s.RunItems(ctx, runID, "", after, 1000)
		if err != nil {
			return err
		}
		for _, it := range page {
			row := []string{
				it.Repository, it.Package, it.Version, it.Path, it.Status, strconv.FormatInt(it.Size, 10),
				strconv.FormatInt(it.BytesFreed, 10), timeText(it.CreatedAt), timeText(it.LastDownloadAt), "", reasonsText(it.Reasons),
				timeText(it.RevisedAt),
			}
			if it.Message != nil {
				row[9] = *it.Message
			}
			if err := write(row); err != nil {
				return err
			}
			after = it.Seq
		}
		if len(page) < 1000 {
			return nil
		}
	}
}

// reasonsText is a kept item's reasons in one cell of the report: each its kind and, where it has one, its detail, joined by "; "
// (`latest; dist-tag latest`, `suite-newest bookworm/main/amd64`).
func reasonsText(rs []Reason) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = r.Kind
		if r.Detail != "" {
			parts[i] += " " + r.Detail
		}
	}
	return strings.Join(parts, "; ")
}

func timeText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

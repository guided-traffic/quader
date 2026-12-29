package maven

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/servedknown"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The sweep of superseded snapshot builds (formats/maven.md R-MVN-009, Q-MVN-27). Off by default: only a local repository whose document
// sets maven.snapshotBuildSweep is swept. A build of a snapshot version is superseded from the first storing of a file of a live build
// above it (a higher number, then stamp); the sweep removes it once that moment and its last use (the latest storing or download of its
// files) both lie the repository's window ago (maven.snapshotBuildRetentionDays). The newest build of a version and a release's files are
// never candidates. The files go through the item store as a person's removal of them goes, with the system actor removal, so the storage
// hook makes their rows tombstones, drops a build's row with its last file and cascades its `.asc`, and the documents follow in the same
// transaction (R-MVN-011, R-MVN-013). Every removing transaction reads the switch and the window again under the lock of the repository's
// settings; where they changed the run leaves the repository (Q-ARCH-114060).

// SweepJobKind is the job of the sweep: queue maintenance, exclusive, every hour.
const SweepJobKind = "maven-sweep"

// SweepSchedule is the cron expression of the task, every hour at minute 30 (oci-sweep runs at minute 0); maintenance.tasks.maven-sweep
// overrides it (R-OPS-019).
const SweepSchedule = "30 * * * *"

// MaxFilesPerRun bounds the files one run removes; the next hourly run continues. A constant, as oci-sweep's: it bounds a run's length and
// its burst of events, which no operator needs to tune.
const MaxFilesPerRun = 10000

// SweepJobSpec is the registration of the kind. The composition root registers it with the handler of its sweeper, because the handler
// needs the item store and this package holds no package-level state (R-ARCH-032).
func SweepJobSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: h}
}

// sweepBatch is the number of snapshot versions read per statement.
const sweepBatch = 200

// buildsPerTx bounds the superseded builds one transaction removes, so that a save of the repository's settings and a deploy of the artifact
// wait for one batch at a time.
const buildsPerTx = 25

// systemRemoval is the actor of the removals the sweep makes: a removal no request asked for, as oci-sweep's.
var systemRemoval = audit.Actor{Kind: "system", Name: "removal"}

// Remover removes files in the transaction of the caller; *items.Store implements it.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// SweepOptions configure [NewSweeper].
type SweepOptions struct {
	Store *Store
	// DB opens the transaction of each snapshot version.
	DB meta.Runner
	// Items gives the item store; the function is called when a run needs it, because the store is built after the sweeper. A nil answer
	// fails the run.
	Items func() Remover
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Batch is the number of snapshot versions read per statement; 0 is 200.
	Batch int
	// Builds is the number of superseded builds of a version removed per transaction; 0 is 25.
	Builds int
	// Removed counts the builds a transaction of a run removed, once it committed, quader_maven_sweep_builds_removed_total (R-MVN-009); nil is
	// ignored. A dry run counts nothing.
	Removed func(n int)
	Log     *slog.Logger
}

// Sweeper is the job maven-sweep.
type Sweeper struct{ o SweepOptions }

// NewSweeper creates the sweeper.
func NewSweeper(o SweepOptions) (*Sweeper, error) {
	if o.Store == nil || o.DB == nil || o.Items == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "maven-sweep: the sweeper needs the data port, a database and the item store")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Batch <= 0 {
		o.Batch = sweepBatch
	}
	if o.Builds <= 0 {
		o.Builds = buildsPerTx
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Removed == nil {
		o.Removed = func(int) {}
	}
	return &Sweeper{o: o}, nil
}

// SweepArgs are the arguments of a run, the body of POST /api/v1/system/tasks/maven-sweep/run; every member is optional.
type SweepArgs struct {
	// DryRun counts what the run would remove and changes nothing.
	DryRun bool `json:"dryRun"`
}

// SweepResult is what a run records for the job API. In a dry run the counts of removals are what the run would remove.
type SweepResult struct {
	DryRun bool `json:"dryRun"`
	// Repositories is the number of local repositories with the sweep on.
	Repositories int `json:"repositories"`
	// Superseded is the number of live builds the run found below their version's newest, due or not.
	Superseded int `json:"superseded"`
	// BuildsRemoved and FilesRemoved count the superseded builds the run removed and their files, signatures included.
	BuildsRemoved int `json:"buildsRemoved"`
	FilesRemoved  int `json:"filesRemoved"`
	// Bounded is set when the run stopped at MaxFilesPerRun; the next run continues.
	Bounded bool `json:"bounded"`
	// Held are the repositories the run left: a Bastion's downloads of the window are not known, or the retention changed during the run.
	Held []HeldRepository `json:"held,omitempty"`
	// Paused is set when the deletion pause ended the run (ha-and-helm.md R-HA-025); the run after the pause does the rest.
	Paused bool `json:"paused,omitempty"`
}

// HeldRepository is a repository the run left, with the reason.
type HeldRepository struct {
	Repository string `json:"repository"`
	Reason     string `json:"reason"`
}

// Run is the handler of the kind. It is idempotent, as every handler is: a run that stops halfway leaves the rest to the next one.
func (s *Sweeper) Run(ctx context.Context, run *jobs.Run) error {
	var args SweepArgs
	if len(run.Args) > 0 {
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return errs.E(errs.Invalid, errs.CodeInvalid, "maven-sweep: the arguments are no {\"dryRun\": bool}")
		}
	}
	res, err := s.Sweep(ctx, args)
	if err != nil {
		_ = run.SetResult(res) // what a run that failed did remove is still recorded
		return err
	}
	return run.SetResult(res)
}

// Window is a repository's window of maven.snapshotBuildRetentionDays: days from 1 to rows.MaxSnapshotBuildRetentionDays, the field's
// default for any other value (the schema refuses one when the document is written, so only a document that sets none has one).
func Window(days int) time.Duration {
	if days < 1 || days > rows.MaxSnapshotBuildRetentionDays {
		days = rows.DefaultSnapshotBuildRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// Sweep runs the sweep in every local repository that turned it on. While deletions are paused the run removes nothing and ends
// (ha-and-helm.md R-HA-025). A repository that fails does not keep the others from being swept; the run fails at its end with every error.
func (s *Sweeper) Sweep(ctx context.Context, args SweepArgs) (SweepResult, error) {
	total := SweepResult{DryRun: args.DryRun}
	rm := s.o.Items()
	if rm == nil {
		return total, errs.E(errs.Internal, errs.CodeInternal, "maven-sweep: this replica has not wired the item store")
	}
	var repos []q.MavenSweepRepositoriesRow
	if err := s.o.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		repos, err = qs.MavenSweepRepositories(ctx)
		return err
	}); err != nil {
		return total, err
	}
	total.Repositories = len(repos)
	now := s.o.Now()
	var failed []error
	for _, r := range repos {
		if total.Bounded || total.Paused {
			break
		}
		ref := items.RepoRef{ID: r.ID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: "local", Format: "maven"}
		sr := &sweptRepo{ref: ref, window: Window(int(r.RetentionDays))}
		sr.before = now.Add(-sr.window)
		why, err := s.servedHold(ctx, ref.ID, now, sr.before)
		if err == nil && why != "" {
			total.Held = append(total.Held, HeldRepository{Repository: ref.Name.String(), Reason: why})
			s.o.Log.Info("maven-sweep held the earlier builds of a repository: a Bastion's downloads are not known", "repository", ref.Name.String(), "reason", why)
			continue
		}
		if err == nil {
			err = s.sweepRepo(ctx, rm, sr, args.DryRun, &total)
		}
		if sr.left {
			total.Held = append(total.Held, HeldRepository{Repository: ref.Name.String(), Reason: jobs.RetentionChanged})
			s.o.Log.Info("maven-sweep left a repository: its retention changed during the run", "repository", ref.Name.String())
		}
		if err != nil {
			if ctx.Err() != nil {
				return total, err
			}
			failed = append(failed, fmt.Errorf("repository %s: %w", ref.Name, err))
		}
	}
	if total.Paused {
		s.o.Log.Info("maven-sweep paused: deletions are paused")
	}
	if total.FilesRemoved > 0 {
		s.o.Log.Info("maven-sweep", "dryRun", args.DryRun, "superseded", total.Superseded, "buildsRemoved", total.BuildsRemoved,
			"filesRemoved", total.FilesRemoved, "bounded", total.Bounded)
	}
	return total, errors.Join(failed...)
}

// sweptRepo is a repository of a run with the window the run chose it by.
type sweptRepo struct {
	ref    items.RepoRef
	window time.Duration
	// before is the start of the window: what was superseded and last used before it is due.
	before time.Time
	// left is set when a removal found the retention changed: the run removes nothing more in the repository.
	left bool
}

// unchanged shares the lock of the repository's settings to the end of the transaction and reads the retention in the next statement: whether
// the repository still sweeps, with the run's window. A save that comes later waits for the transaction.
func (r *sweptRepo) unchanged(ctx context.Context, tx meta.Tx, qs *q.Queries) (bool, error) {
	if err := cluster.LockSettings(ctx, tx, []int64{r.ref.ID}, false, "The settings of the repository are being changed"); err != nil {
		return false, err
	}
	days, err := qs.MavenSweepSetting(ctx, r.ref.ID)
	return err == nil && sameWindow(days, r.window), err
}

// sameWindow says whether days, the rows of MavenSweepSetting, still give the window; no row is a repository that does not sweep.
func sameWindow(days []int32, window time.Duration) bool {
	return len(days) == 1 && Window(int(days[0])) == window
}

// sweepRepo walks the snapshot versions of one repository that hold more than one build, in the order of their folder, a batch per
// statement, until the run's budget of files is spent or the repository's retention changed. A version that fails does not keep the next
// one from its turn; the walk fails at its end.
func (s *Sweeper) sweepRepo(ctx context.Context, rm Remover, r *sweptRepo, dry bool, total *SweepResult) error {
	var failed jobs.Failures
	cursor := q.MavenSweepVersionsParams{RepoID: r.ref.ID, MaxRows: int32(s.o.Batch)} //nolint:gosec // G115: a batch of at most a few hundred
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var vs []q.MavenSweepVersionsRow
		if err := s.o.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
			vs, err = qs.MavenSweepVersions(ctx, cursor)
			return err
		}); err != nil {
			return err
		}
		for _, v := range vs {
			err := s.sweepVersion(ctx, rm, r, v, dry, total)
			if err != nil && !failed.Add(ctx, fmt.Errorf("%s:%s:%s: %w", v.GroupID, v.ArtifactID, v.Version, err)) {
				return err
			}
			if total.Bounded || total.Paused || r.left {
				return failed.Err()
			}
			cursor.AfterGroup, cursor.AfterArtifact, cursor.AfterVersion = v.GroupID, v.ArtifactID, v.Version
		}
		if len(vs) < s.o.Batch {
			return failed.Err()
		}
	}
}

// sweepVersion removes the due builds of one snapshot version, the oldest first, in transactions of at most SweepOptions.Builds, until none
// is left, the run's budget is spent, deletions are paused or the repository's retention changed. A dry run counts them all at once.
func (s *Sweeper) sweepVersion(ctx context.Context, rm Remover, r *sweptRepo, v q.MavenSweepVersionsRow, dry bool, total *SweepResult) error {
	for first := true; ; first = false {
		got, more, err := s.sweepBuilds(ctx, rm, r, v, dry, MaxFilesPerRun-total.FilesRemoved)
		if err != nil {
			return err
		}
		if first {
			total.Superseded += got.Superseded
		}
		total.BuildsRemoved += got.BuildsRemoved
		if !dry {
			s.o.Removed(got.BuildsRemoved)
		}
		total.FilesRemoved += got.FilesRemoved
		total.Bounded = total.Bounded || got.Bounded
		total.Paused = got.Paused
		if !more || total.Bounded || total.Paused || r.left {
			return nil
		}
	}
}

// sweepBuilds decides and removes due builds of one snapshot version in one transaction, at most budget files, under the lock of its package
// row that a deploy and a removal take first: a build deployed or removed meanwhile is read with the decision. more says that due builds
// are left for another transaction. A dry run reads without the lock and removes nothing.
func (s *Sweeper) sweepBuilds(ctx context.Context, rm Remover, r *sweptRepo, v q.MavenSweepVersionsRow, dry bool, budget int) (SweepResult, bool, error) {
	var got SweepResult
	var more, left bool
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		got, more, left = SweepResult{}, false, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		if !dry {
			if got.Paused, err = layersweep.Paused(ctx, tx); err != nil || got.Paused {
				return err
			}
			if _, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: r.ref.ID, Name: v.GroupID + ":" + v.ArtifactID}); err != nil {
				return err
			}
		}
		fs, err := qs.MavenSweepFiles(ctx, q.MavenSweepFilesParams{RepoID: r.ref.ID, GroupID: v.GroupID, ArtifactID: v.ArtifactID, Version: v.Version})
		if err != nil {
			return err
		}
		superseded, due := dueBuilds(sweepFiles(fs), r.before)
		got.Superseded = superseded
		if more = !dry && len(due) > s.o.Builds; more {
			due = due[:s.o.Builds]
		}
		var paths []string
		for _, b := range due {
			if budget-len(paths) < len(b.Paths) {
				got.Bounded = true
				break
			}
			paths = append(paths, b.Paths...)
			got.BuildsRemoved++
		}
		got.FilesRemoved = len(paths)
		if dry || len(paths) == 0 {
			return nil
		}
		same, err := r.unchanged(ctx, tx, qs)
		if err != nil {
			return err
		}
		if !same {
			got, left = SweepResult{Superseded: superseded}, true
			return nil
		}
		return rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: r.ref, Paths: paths, Actor: systemRemoval})
	})
	if err != nil {
		return SweepResult{}, false, err
	}
	r.left = left
	return got, more, nil
}

// sweepFiles are the live files of a snapshot version as dueBuilds takes them.
func sweepFiles(fs []q.MavenSweepFilesRow) []sweepFile {
	files := make([]sweepFile, len(fs))
	for i, f := range fs {
		files[i] = sweepFile{Path: f.Path, Number: int(f.BuildNumber), Time: time.UnixMicro(f.BuildUs).UTC(), StoredAt: f.StoredAt}
		if f.DownloadedUs > 0 {
			files[i].Downloaded = time.UnixMicro(f.DownloadedUs).UTC()
		}
	}
	return files
}

// servedHold is the reason the run leaves a repository, "" when its downloads since start are known. A download a Bastion served from its
// cache reaches the main installation only by its reports (R-BAS-140): while a registration that distributes the repository is overdue,
// or lost a download it served since start, a build read there within the window would look unread, so the run removes nothing in that
// repository and a later run sweeps it once the reports go through, as oci-sweep's manifest phase does (R-OCI-018).
func (s *Sweeper) servedHold(ctx context.Context, repoID int64, now, start time.Time) (string, error) {
	var rs []q.BastionServedUnknownRow
	if err := s.o.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.BastionServedUnknown(ctx, q.BastionServedUnknownParams{
			RepoID: repoID, OverdueBefore: stamp(now.Add(-iface.ServedOverdue)), WindowStart: stamp(start),
		})
		return err
	}); err != nil || len(rs) == 0 {
		return "", err
	}
	return heldReason(rs, now, start), nil
}

// heldReason is the reason the run leaves a repository whose rows of BastionServedUnknown are rows, "" for none.
func heldReason(rs []q.BastionServedUnknownRow, now, start time.Time) string {
	es := make([]servedknown.Entry, len(rs))
	for i, r := range rs {
		es[i] = servedknown.Entry{Bastion: r.Bastion, Reported: time.UnixMicro(r.ReportedUs)}
		if r.LostUs != 0 {
			es[i].Lost = time.UnixMicro(r.LostUs)
		}
	}
	why := servedknown.Why(es, now, start)
	if len(why) == 0 {
		return ""
	}
	return "Earlier snapshot builds not removed: " + strings.Join(why, "; ") + ". A download through it within the window is not known " +
		"here; a later run removes them once the Bastion's reports go through."
}

// stamp is a time as the statements take it.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// sweepFile is a live file of a snapshot build with what the sweep decides by; Downloaded is zero for a file never downloaded.
type sweepFile struct {
	Path                       string
	Number                     int
	Time, StoredAt, Downloaded time.Time
}

// dueBuild is a superseded build the sweep removes: its stamp and the paths of its live files.
type dueBuild struct {
	Number int
	Time   time.Time
	Paths  []string
}

// dueBuilds groups the live files of one snapshot version into its builds and returns how many are superseded and which of those are
// due, the oldest first (R-MVN-009). A build is superseded from the first storing of a file of any build above it (a higher number, then
// stamp); it is due when that moment and its last use, the latest storing or download of its files, both lie before before. The newest
// build is never superseded.
func dueBuilds(files []sweepFile, before time.Time) (int, []dueBuild) {
	type build struct {
		dueBuild
		stored, used time.Time
	}
	type stamp struct {
		number int
		time   int64
	}
	var bs []*build
	at := map[stamp]*build{}
	for _, f := range files {
		k := stamp{f.Number, f.Time.UnixMicro()}
		b, ok := at[k]
		if !ok {
			b = &build{dueBuild: dueBuild{Number: f.Number, Time: f.Time}, stored: f.StoredAt}
			at[k] = b
			bs = append(bs, b)
		}
		b.Paths = append(b.Paths, f.Path)
		b.stored = earliest(b.stored, f.StoredAt)
		b.used = latest(b.used, f.StoredAt, f.Downloaded)
	}
	slices.SortFunc(bs, func(a, b *build) int { return cmp.Or(cmp.Compare(b.Number, a.Number), b.Time.Compare(a.Time)) })
	var due []dueBuild
	var superseded time.Time
	for i, b := range bs {
		if i > 0 && latest(superseded, b.used).Before(before) {
			due = append(due, b.dueBuild)
		}
		superseded = earliest(superseded, b.stored)
	}
	slices.Reverse(due)
	return max(len(bs)-1, 0), due
}

// earliest is the earlier of two times, a zero time being none.
func earliest(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

// latest is the latest of the times.
func latest(ts ...time.Time) time.Time {
	var out time.Time
	for _, t := range ts {
		if t.After(out) {
			out = t
		}
	}
	return out
}

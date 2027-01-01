package formathost

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/repository"
)

// The run of a row of the download queue (remote-curation.md R-CUR-011, R-CUR-013; R-REPO-065's run of a probe's background
// download, which it generalizes): one attempt of one version, run through the same gate and engine as a mirror pass. Its requests
// take a background slot within the repository's background share and yield to client fetches (R-REPO-055); they read the upstream's
// circuit without moving it and wait out a rate limit of at most queue.RunLimitWait, while a longer one ends the attempt and the queue
// holds the repository's rows until the upstream's time (R-REPO-054, R-CUR-011, Q-CUR-170); every file goes through the format's gate,
// the vulnerability
// scanning's rule for a miss (R-CUR-014: a download ahead does not ask the delivery rules) and the populate record of
// system:background-download. A person's download of one version and the examination a person's request starts are charged to that
// person's budget key with the ticket the API took (usage-and-limits.md R-LIM-037, R-CUR-015); a probe's is system work counted in
// the remote's ceiling of the probe caller's class its ticket names, and in nothing when it names none (Q-LIM-315); a bulk's and an
// allow's are system work (Q-LIM-19).

// DownloadOptions are what a run needs besides the row: the limits engine that charges it and the byte bound of one download.
type DownloadOptions struct {
	// Limits resumes the row's charge (limits.Engine.Resume); nil charges nobody.
	Limits *limits.Engine
	// MaxBytes is proxy.max_artifact_bytes, the system value of a repository's limits.maxArtifactBytes: one download stores at most
	// the repository's value of it in sum (R-REPO-065).
	MaxBytes int64
	// Now is the clock of the failure's time; nil is the system's.
	Now func() time.Time
}

// RunDownload runs one attempt of a row of the download queue (R-CUR-011) and reports its end for queue.Service.Finish: the plan
// (the row's probe, else the format's VersionProbe through the worker's upstream; the step plan), the content the format names
// (formats.RemoteAdapter.ProbeContent) and each file's fill. A refusal of a single file is counted and the run goes on; any other
// failure ends the attempt with the failure in words (proxy.Describe), with what the attempt saw, the run's trace and its job
// (R-CUR-035). The error is the context's when the run was stopped before it ended (the caller tells a cancellation from a release), and
// one that wraps mirror.ErrShuttingDown when the engine ended the run's fill because the replica drains; the result is then partial, and
// names the turn the run waited for when it was stopped (queue.Result.AwaitedTurn).
func (m *MirrorHost) RunDownload(ctx context.Context, row queue.Row, jobID string, o DownloadOptions) (res queue.Result, err error) {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	ctx = proxy.WithAttemptLog(ctx) // the engine records what the attempt saw of the upstream, for its failure (R-CUR-034)
	res.Outcome = remotecuration.OutcomeSkipped
	var hold proxy.DownloadHold = noHold{}
	fail := func(err error, file string) (queue.Result, error) {
		res.Kept = proxy.AttemptLogOf(ctx).Kept()
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if errors.Is(err, mirror.ErrShuttingDown) {
			return res, err // the replica drains: the run did not fail, another replica's goes on from what this one staged
		}
		if errors.Is(err, errRunOver) {
			res.Outcome = remotecuration.OutcomeSkipped // the repository was changed: a run that starts now has nothing to do either
			return res, nil
		}
		f := proxy.Describe(ctx, err)
		f.File, f.Attempt, f.At, f.Job = file, row.Attempts, now(), jobID
		res.Failed, res.Failure = true, &f
		hold.Fail(f) // the run's download failed with it, whatever its files did (R-OPS-049)
		return res, nil
	}
	repo, st, f, ok, err := m.downloadable(ctx, row)
	if err != nil {
		return fail(err, "")
	}
	if !ok {
		return res, nil
	}
	ticket, err := ticketOf(row)
	if err != nil {
		return fail(err, "")
	}
	charge := o.Limits.Resume(ticket, row.RepoID)
	defer charge.Done()
	fill := fillDownloadAhead
	if row.Origin == remotecuration.OriginProbe {
		fill = fillBackgroundDownload
	}
	u, err := m.downloadUpstream(repo, jobID, charge, fill, &row)
	if err != nil {
		return fail(err, "")
	}
	u.ends = func(r repository.Repository) bool { _, _, runs := m.runs(row, r); return !runs }
	// The run is one download in the top bar's drawer (R-OPS-049): its unit runs between its files while the run lasts, and the sizes
	// the content names are its total.
	hold = m.holdUnit(repo, row, u)
	defer hold.Release()
	turns := &turnWaits{run: ctx, unit: queueUnit(row.ID, jobID), tracker: m.downloads()}
	u.win.OnWait(turns.begin)
	defer func() { res.AwaitedTurn = turns.now(row.Attempts, now(), jobID) }()
	if row.Probe != nil && row.Probe.Index {
		return m.readIndex(ctx, row, repo, u, res, fail)
	}
	// A manifest the format reads to find the content is stored as it is read (an OCI index's platforms): counted as stored here,
	// and as present when the loop below reaches it.
	read := mirror.WithStoredTally(ctx, func(fr mirror.FillResult) { res.Bytes += fr.Bytes })
	p, items, err := m.contentOf(read, row, repo, f, u)
	if err != nil {
		return fail(err, "")
	}
	bound := o.MaxBytes
	if st.Limits.MaxArtifactBytes != nil {
		bound = *st.Limits.MaxArtifactBytes
	}
	for _, it := range items {
		hold.Expect(it.Path, it.Size)
	}
	res.Outcome = remotecuration.OutcomeCompleted
	seen := map[string]bool{}
	notFound := 0
	var kept []string // the files stored or found: what an examination row names (Q-CUR-140)
	for _, it := range items {
		if seen[it.Path] {
			continue
		}
		seen[it.Path] = true
		if res.Files == formats.MaxProbeFiles || (bound > 0 && res.Bytes+it.Size > bound) {
			res.Outcome = remotecuration.OutcomeBounded
			break
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		res.Files++
		proxy.AttemptLogOf(ctx).Begin() // a file's failure is classified by its own exchanges, not the plan's
		var fr filled
		err := u.do(ctx, false, func(c context.Context, pu *passUpstream) (e error) {
			fr, e = m.fillPath(withBackground(c, pu.facts()), pu.repo, pu.pass, formats.Path{Path: it.Path})
			return e
		})
		var refusal *mirror.RefusedError
		switch {
		case errors.As(err, &refusal):
			res.Refused++
			if refusal.Reason == mirror.RefusedNotFound {
				notFound++
			}
			d := proxy.Describe(ctx, err)
			d.File, d.Attempt, d.At, d.Job = it.Path, row.Attempts, now(), jobID
			res.Failure = &d
			hold.Settle(it.Path)
			continue
		case err != nil:
			return fail(err, it.Path)
		case fr.res.Present:
			hold.Settle(it.Path)
			res.Present++
			kept = append(kept, it.Path)
		default:
			res.Stored++
			res.Bytes += fr.res.Bytes
			kept = append(kept, it.Path)
		}
	}
	res.Examination = examinationOf(u.now().repo, row, res.Stored, kept)
	switch {
	case res.Files > 0 && notFound == res.Files:
		res.Failed = true // the upstream has none of the files: no attempt changes that
	case res.Files > 0 && res.Refused == res.Files:
		res.Outcome = remotecuration.OutcomeRefused
	}
	if res.Outcome == remotecuration.OutcomeCompleted && res.Refused == 0 && p.Document.Path != "" {
		if _, err := m.e.MarkBackgroundDownloaded(ctx, row.RepoID, p.Document.Path, p.Digest); err != nil {
			return fail(err, p.Document.Path)
		}
	}
	return res, nil
}

// ticketOf reads whom a charged row's run is charged to; the zero ticket for any other row.
func ticketOf(row queue.Row) (ticket limits.Ticket, err error) {
	if !row.Charged() {
		return ticket, nil
	}
	if err := json.Unmarshal(row.Ticket, &ticket); err != nil {
		return ticket, errs.E(errs.Internal, errs.CodeInternal, "The charge of the download does not read.", errs.WithCause(err))
	}
	return ticket, nil
}

// contentOf reads what the row's version consists of, from the start again where the upstream's URL changed meanwhile.
func (m *MirrorHost) contentOf(ctx context.Context, row queue.Row, repo repository.Repository, f formats.Format, u *backgroundUpstream,
) (p formats.Probe, items []discover.Item, err error) {
	err = u.fromStart(ctx, func() (e error) {
		if p, e = m.planOf(ctx, row, repo, u); e != nil {
			return e
		}
		items, e = f.Remote().ProbeContent(ctx, u, p)
		return mapBackground(e)
	})
	return p, items, err
}

// readIndex is the run of a row that reads the upstream's index of a level (Read the index, formats/debian.md R-DEB-036, Q-CUR-270): the
// format's IndexReader reads and parses the index files through the row's upstream, so the person who started it is charged for them
// as a client's apt update would be. The row counts the level's index files, those parsed anew as stored, the others as present.
func (m *MirrorHost) readIndex(ctx context.Context, row queue.Row, repo repository.Repository, u *backgroundUpstream, res queue.Result,
	fail func(error, string) (queue.Result, error),
) (queue.Result, error) {
	ir := formats.RemoteCapabilities(formats.ID(repo.Format)).Index
	if ir == nil {
		return fail(errs.E(errs.NotImplemented, errs.CodeNotImplemented, "The format "+repo.Format+" holds no index of its upstream to read."), "")
	}
	var files, parsed int
	var bytes int64
	if err := u.fromStart(ctx, func() (e error) {
		files, parsed, bytes, e = ir.ReadIndex(ctx, u, row.Name)
		return e
	}); err != nil {
		return fail(mapBackground(err), "")
	}
	res.Outcome = remotecuration.OutcomeCompleted
	res.Files, res.Stored, res.Present, res.Bytes = files, parsed, files-parsed, bytes
	return res, nil
}

// downloads is the engine's tracker; nil for an engine without one.
func (m *MirrorHost) downloads() proxy.DownloadTracker {
	if e, ok := m.e.(interface{ Downloads() proxy.DownloadTracker }); ok {
		return e.Downloads()
	}
	return nil
}

// holdUnit holds the unit of a run in the engine's tracker (proxy.DownloadTracker.Hold); an engine without one holds nothing.
func (m *MirrorHost) holdUnit(repo repository.Repository, row queue.Row, u *backgroundUpstream) proxy.DownloadHold {
	t := m.downloads()
	if t == nil {
		return noHold{}
	}
	cause := u.now().facts().cause(row.Version)
	return t.Hold(proxy.DownloadStart{
		RepoID: repo.NumericID(), Repo: repo.Name.String(), Format: repo.Format, Name: row.Name, Version: row.Version, Total: -1,
		Cause: *cause, Unit: cause.Unit,
	})
}

// turnWaits is what a run of the queue waits for while it waits for its turn (R-CUR-011): a turn of the remote's own pace, which the run's
// download shows (R-OPS-049), or the background slot a client's fetch took.
type turnWaits struct {
	run     context.Context //nolint:containedctx // the run's: a wait it ends stays what the run waited for
	unit    string
	tracker proxy.DownloadTracker

	mu sync.Mutex
	// open are the waits that last, the newest last: a window sends several requests at once.
	open []*remotecuration.Failure
}

// begin takes a wait of the run's window ([mirror.Window.OnWait]). A wait that the end of the run ended stays what the run waits for.
func (t *turnWaits) begin(ctx context.Context, err error, until time.Time) func() {
	var w *mirror.WaitError
	paced := errors.As(err, &w) && w.Reason == mirror.WaitPace
	if paced {
		err = &proxy.BackgroundWait{Reason: proxy.WaitPace, After: w.After}
	} else if !errors.Is(err, mirror.ErrPreempted) {
		return func() {}
	}
	f := proxy.Describe(ctx, err)
	t.mu.Lock()
	t.open = append(t.open, &f)
	t.mu.Unlock()
	shown := func() {}
	if paced && t.tracker != nil {
		shown = t.tracker.Waits(t.unit, until)
	}
	return func() {
		shown()
		if t.run.Err() == nil {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.open = slices.DeleteFunc(t.open, func(o *remotecuration.Failure) bool { return o == &f })
		}
	}
}

// now is the newest wait the run is in, as the failure of the attempt that ends in it at that time; nil for none.
func (t *turnWaits) now(attempt int, at time.Time, job string) *remotecuration.Failure {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.open) == 0 {
		return nil
	}
	f := *t.open[len(t.open)-1]
	f.Attempt, f.At, f.Job = attempt, at, job
	return &f
}

// noHold is the hold of an engine without a tracker.
type noHold struct{}

func (noHold) Expect(string, int64)        {}
func (noHold) Settle(string)               {}
func (noHold) Fail(remotecuration.Failure) {}
func (noHold) Release()                    {}

// examinationOf is the examination of a run (R-CUR-014, R-CUR-016 "What is examination"): a run that stored a file of a version the
// rules do not deliver at that moment holds the version for examination, named in the format's canonical forms, with the files the
// run stored or found. A run that stored nothing (every file was stored already) and a file of no version (an OCI blob) are none.
func examinationOf(repo repository.Repository, row queue.Row, stored int, files []string) *queue.Examination {
	if stored == 0 || row.Version == "" {
		return nil
	}
	set := repo.Delivery()
	if set.Decide(row.Name, row.Version).Delivered {
		return nil
	}
	name, version := set.Fold(row.Name, row.Version)
	return &queue.Examination{Name: name, Version: version, Files: files}
}

// downloadable reads the row's repository: ok is false for a run that has nothing to do (the outcome skipped): the repository is
// gone, no longer remote, disabled or offline, its format has no remote class, it passes artifacts through and stores none (R-REPO-044,
// Q-REPO-596), or the switch remote.downloadOnProbe of a probe's row was turned off while it waited (R-CUR-013); a row a download
// or a held read queued (queue.Probe.Download, unswitched) runs whatever the switch says.
func (m *MirrorHost) downloadable(ctx context.Context, row queue.Row) (repository.Repository, repository.RemoteSettings, formats.Format, bool, error) {
	repo, err := m.h.o.Repos.ByID(ctx, row.RepoID)
	if errs.KindOf(err) == errs.NotFound {
		return repo, repository.RemoteSettings{}, nil, false, nil
	}
	if err != nil {
		return repo, repository.RemoteSettings{}, nil, false, err
	}
	st, f, runs := m.runs(row, repo)
	return repo, st, f, runs, nil
}

// runs reports whether the repository's settings let the row run; [MirrorHost.downloadable] says which do not.
func (m *MirrorHost) runs(row queue.Row, repo repository.Repository) (repository.RemoteSettings, formats.Format, bool) {
	st, ok := repo.Remote()
	if !ok || repo.Disabled || !st.Cache.StoreArtifacts || (row.Origin == remotecuration.OriginProbe && switchedOff(st, row.Probe != nil && row.Probe.Download)) {
		return st, nil, false
	}
	f, ok := m.h.o.Formats(repo.Format)
	if !ok || f.Remote() == nil || m.Offline(repo) {
		return st, nil, false
	}
	return st, f, true
}

// Offline reports whether the remote engine holds the repository offline (R-REPO-030): a sync starts no run of it (R-CUR-027).
func (m *MirrorHost) Offline(repo repository.Repository) bool {
	off, ok := m.e.(interface{ Offline(proxy.Remote) bool })
	if !ok {
		return false
	}
	rem, err := proxy.NewRemote(repo)
	return err == nil && off.Offline(rem)
}

// planOf is what the run starts from: the probe the row holds (a probe's, R-CUR-013), else the format's VersionProbe through the
// worker's upstream (the step plan, R-CUR-011). A version the upstream does not have is a failure upstream_not_found.
func (m *MirrorHost) planOf(ctx context.Context, row queue.Row, repo repository.Repository, u *backgroundUpstream) (formats.Probe, error) {
	if row.Probe != nil && len(row.Probe.Files) > 0 {
		return probeOf(row), nil
	}
	vp := formats.RemoteCapabilities(formats.ID(repo.Format)).VersionProbe
	if vp == nil {
		return formats.Probe{}, errs.E(errs.NotImplemented, errs.CodeNotImplemented,
			"The format "+repo.Format+" cannot name the files of one version; only a client's request can fetch them.")
	}
	p, ok, err := vp.VersionProbe(ctx, u, row.Name, row.Version)
	if err != nil {
		return formats.Probe{}, mapBackground(err)
	}
	if !ok || len(p.Files) == 0 {
		return formats.Probe{}, errs.E(errs.NotFound, errs.CodeNotFound,
			fmt.Sprintf("The upstream has no version %q of %q.", row.Version, row.Name))
	}
	return p, nil
}

// probeOf is the probe a row holds.
func probeOf(row queue.Row) formats.Probe {
	p := formats.Probe{Name: row.Name, Version: row.Version, Document: formats.Path{Path: row.Probe.Document}}
	for _, f := range row.Probe.Files {
		p.Files = append(p.Files, formats.Path{Path: f})
	}
	if b, err := hex.DecodeString(row.Probe.Digest); err == nil && len(b) == len(p.Digest) {
		copy(p.Digest[:], b)
	}
	return p
}

// downloadUpstream is the upstream of one run: a pass's, with the window of a background run (Host.BackgroundUpstream), whose
// requests carry the row's charge and record their fills for system:background-download with the reason of the work. The row, nil for
// the catalogue's calls of a bulk's expansion, names the downloads of the fills (operations-and-observability.md R-OPS-049).
//
// The hosts besides the upstream's and its extraHosts that the upstream reaches are, for a row, the mirror's hosts of the format, and
// for the expansion (row nil) the hosts the tab Upstream's catalogue reaches (catalogueHosts: those and the catalogue hosts of the
// preset, Docker Hub's API host hub.docker.com and the API of the GitLab preset): the expansion reads the catalogue the tab reads, so
// it reaches what the tab reaches, and the fetch of a row's artifacts reaches no more than before (R-CUR-008, R-CUR-010, Q-CUR-167).
// None of those hosts receives the repository's credential.
func (m *MirrorHost) downloadUpstream(repo repository.Repository, jobID string, charge *limits.Charge, fill filler, row *queue.Row) (*backgroundUpstream, error) {
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	var hostsOf func(*url.URL) []string
	if lister, ok := m.Lister(repo.Format); ok {
		hostsOf = lister.MirrorHosts
	}
	if row == nil {
		hostsOf = func(base *url.URL) []string { return catalogueHosts(m, repo, base) }
	}
	share := proxy.BackgroundShare(rem.Settings.Limits.MaxConcurrentFetches, rem.Settings.Mirror.Concurrency)
	pu, err := m.newPassUpstream(repo, rem, mirror.Pass{JobID: jobID, Ceiling: share}, hostsOf)
	if err != nil {
		return nil, err
	}
	pu.charge, pu.fill, pu.queue = charge, fill, queueCause(row, jobID)
	// A rate limit longer than a few seconds ends the run instead of holding a worker's place through it: the queue holds the
	// repository's rows until the upstream's time (R-CUR-011, Q-CUR-170, Q-CUR-171).
	return newBackground(pu, mirror.NewWindow(nil, nil, share).EndAfter(queue.RunLimitWait)), nil
}

// queueCause is what a row's run hands the engine for the downloads of its fills (R-OPS-049): the row's origin, id and version, the
// principal who started it, its bulk or its request, and the run's unit (queueUnit); zero for no row.
func queueCause(row *queue.Row, jobID string) proxy.DownloadCause {
	if row == nil {
		return proxy.DownloadCause{}
	}
	return proxy.DownloadCause{
		QueueOrigin: row.Origin, QueueRow: row.ID, Version: row.Version, Unit: queueUnit(row.ID, jobID), Principal: row.StartedBy,
	}
}

// queueUnit is the key of the unit of one run of a queue row (R-OPS-049): every file the run fetches, the documents it reads to find
// them among them, is one download; a second attempt is a second.
func queueUnit(rowID, jobID string) string { return "q|" + rowID + "|" + jobID }

// The expansion of a bulk (R-CUR-010): the format's upstream catalogue names a package's versions (Package) and a sub-section's packages
// (Children) through the worker's upstream, never through a second lister (R-CUR-007); the bulk's range, pre-releases and maxVersions
// are applied here by the queue's Picker, its bytes by the queue.

var _ queue.Planner = (*MirrorHost)(nil)

// plannerPage is the page size of the expansion's catalogue calls: a package document is read once per page.
const plannerPage = 1000

// planner reads the repository and its format's catalogue for a bulk's expansion; format is the repository's.
func (m *MirrorHost) planner(ctx context.Context, repoID int64) (cat formats.Catalogue, u *backgroundUpstream, format string, err error) {
	repo, err := m.h.o.Repos.ByID(ctx, repoID)
	if err != nil {
		return nil, nil, "", err
	}
	cat = formats.RemoteCapabilities(formats.ID(repo.Format)).Catalogue
	if cat == nil {
		return nil, nil, "", errs.E(errs.NotImplemented, errs.CodeNotImplemented, "The format "+repo.Format+" has no upstream catalogue to list a package's versions with.")
	}
	u, err = m.downloadUpstream(repo, "", nil, fillDownloadAhead, nil)
	if err != nil {
		return nil, nil, "", err
	}
	return cat, u, repo.Format, nil
}

// Versions implements [queue.Planner] over the format's catalogue (Package): the versions the selection takes, newest first by the
// catalogue's order, each with the size the upstream announces. The selection's range is read in the format's order of the view adapter
// (rangeOrder, Q-CUR-190), the order the catalogue lists the versions in, and its pre-releases are the view adapter's (Q-CUR-304) and
// those the catalogue flags by the upstream's data of a format that declares such a flag, as the catalogue's engine counts them
// (Q-ARCH-1507, Q-ARCH-1508). The call is no person's lookup: a list the format reads only at one is not read, and unlisted says that the catalogue answered without it
// (formats/ollama.md Q-OLL-75).
func (m *MirrorHost) Versions(ctx context.Context, repoID int64, name string, sel queue.Selection) ([]queue.PlannedVersion, bool, error) {
	cat, u, format, err := m.planner(ctx, repoID)
	if err != nil {
		return nil, false, err
	}
	o, ok := rangeOrder(format)
	if !ok && sel.Range.Set() {
		return nil, false, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "The format "+format+" has no order of versions to bound a download by.")
	}
	var out []queue.PlannedVersion
	var unlisted bool
	err = u.fromStart(ctx, func() (e error) {
		out, unlisted, e = plannedVersions(ctx, cat, u, name, queue.Picker{Selection: sel, Order: o}, formats.PrereleaseRuleOf(format))
		return e
	})
	return out, unlisted, err
}

// plannedVersions reads the package's pages from the first one and picks the selection's versions. The catalogue's flag counts as the
// catalogue's engine counts it for a preview (architecture.md Q-ARCH-1508).
func plannedVersions(ctx context.Context, cat formats.Catalogue, u discover.Upstream, name string, pick queue.Picker, rule discover.PrereleaseRule,
) ([]queue.PlannedVersion, bool, error) {
	var out []queue.PlannedVersion
	var cursor discover.Cursor
	for {
		info, err := cat.Package(ctx, u, name, discover.VersionsRequest{Cursor: cursor, Limit: plannerPage})
		if err != nil {
			return nil, false, mapBackground(err)
		}
		if !info.Found {
			return nil, info.Unlisted, nil
		}
		for _, v := range info.Versions {
			take, full := pick.Take(v.Version, rule.Of(v.Version, v.Flagged(discover.FlagPrerelease)))
			if full {
				return out, info.Unlisted, nil
			}
			if take {
				out = append(out, queue.PlannedVersion{Version: v.Version, Size: v.Size})
			}
		}
		if info.Done || len(info.Cursor) == 0 {
			return out, info.Unlisted, nil
		}
		cursor = info.Cursor
	}
}

// rangeOrder is the order a range of the format's versions is read by (Q-CUR-190): the registered format's view adapter and its
// canon (R-CUR-006); ok is false for a format without a view adapter. The API's preview builds the same order.
func rangeOrder(format string) (remotecuration.Order, bool) {
	f, ok := formats.Lookup(format)
	if !ok || f.View() == nil {
		return remotecuration.Order{}, false
	}
	o := remotecuration.Order{View: f.View(), Prerelease: f.View().Prerelease}
	if c := f.Descriptor().VersionCanon; c != nil {
		o.Canon = c
	}
	return o, true
}

// Packages implements [queue.Planner] over the format's catalogue (Children): one page of the packages directly in the level the section
// names (its path joined by "/", each part URL-encoded, as the API spells a level). An upstream that lists no levels answers
// discover.ErrNotOffered.
func (m *MirrorHost) Packages(ctx context.Context, repoID int64, section, cursor string) ([]string, string, bool, error) {
	cat, u, _, err := m.planner(ctx, repoID)
	if err != nil {
		return nil, "", false, err
	}
	level, err := discover.ParseLevel(section)
	if err != nil {
		return nil, "", false, err
	}
	var cur discover.Cursor
	if cursor != "" {
		cur = discover.Cursor(cursor)
	}
	var page discover.LevelPage
	if err := u.fromStart(ctx, func() (e error) {
		page, e = cat.Children(ctx, u, discover.LevelRequest{Level: level, Cursor: cur, Limit: discover.MaxLevelEntries})
		return e
	}); err != nil {
		return nil, "", false, mapBackground(err)
	}
	names := make([]string, 0, len(page.Packages))
	for _, h := range page.Packages {
		names = append(names, h.Name)
	}
	return names, string(page.Cursor), page.Done || len(page.Cursor) == 0, nil
}

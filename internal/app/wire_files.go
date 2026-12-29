package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/rawfiles"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures/job"
)

// The wiring of the files transfer (WP1.5): the item store on the blob store and
// the items tables, the generic layer over it (the files service), the write-only
// buffers of the download statistics and the repository activity, the route
// /files/ and the job that deletes a large subtree. The decision point is not
// wired into the services: a request begins its index at the entry point
// (rawfiles, the items operations of the management API) and hands the generic
// layer the holder, and the item store makes no decision.

// filesComponent owns the buffers of the files transfer. Their loops run until
// Stop; Flush writes what is left after the last request of a shutdown
// (R-ARCH-024 step 6), and Stop runs after it. A flush waits for the batch a
// loop is writing, so a drain loses no statistics and no activity while the
// database answers; what it could not write, Stop logs.
type filesComponent struct {
	stats    *items.Stats
	activity *repository.Activity
	log      *slog.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
}

var (
	_ Component = (*filesComponent)(nil)
	_ Flusher   = (*filesComponent)(nil)
)

func (c *filesComponent) Name() string { return "files" }

// Start runs the flush loops. They live until Stop, not until the context of the
// start-up ends, because the first act of a shutdown ends that context while
// requests are still being served.
func (c *filesComponent) Start(context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	c.cancel = cancel
	c.mu.Unlock()
	c.stats.Start(ctx)
	c.activity.Start(ctx)
	return nil
}

// Stop ends the loops, with a batch one of them is still writing, and logs what
// the buffers still hold: Flush has run before it, and nothing writes it anymore.
func (c *filesComponent) Stop(context.Context) error {
	c.mu.Lock()
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	c.stats.Stop()
	c.activity.Stop()
	if n, downloads := c.stats.Pending(); n > 0 {
		c.log.Warn("download statistics were not written before the stop and are lost", "items", n, "downloads", downloads)
	}
	if n := c.activity.Pending(); n > 0 {
		c.log.Warn("repository activity was not written before the stop and is lost", "repositories", n)
	}
	return nil
}

// Flush writes the pending download statistics and repository activity, and
// waits for a batch that is being written, until ctx ends.
func (c *filesComponent) Flush(ctx context.Context) error { return c.Sync(ctx) }

// Sync is Flush for a running replica: the buffers keep working afterwards
// (App.Flush).
func (c *filesComponent) Sync(ctx context.Context) error {
	return errors.Join(c.stats.Flush(ctx), c.activity.Flush(ctx))
}

// wireFiles is the files area: the item store, then the files service over it.
// The files service names its decision point through the entry points that
// serve it, so the area takes the authz area: a role that serves /files/ without
// a decision point is refused at start-up instead of answering 503 on the route.
func (a *App) wireFiles(ctx context.Context, in infra, ex exposureArea, repo repositoryArea, vr virtualArea, id identityArea, az authzArea, fm formatsArea, vz vulnArea, mw malwareArea, sg signaturesArea, dl downloadLimitsArea) (filesArea, error) {
	if err := requireInputs(AreaFiles, given("exposure ceiling", ex.ceiling), given("repository reader", repo.reader), given("claim routing", vr.routing), given("principal store", id.principals), given("token service", id.tokens),
		given("authorizer", az.engine), given("format hooks", fm.hooks), given("format seam", fm.seam)); err != nil {
		return filesArea{}, err
	}
	log := a.log.With("component", "files")
	stats := items.NewStats(in.db, a.cfg.Storage.Stats.FlushInterval, log)
	if mw.store != nil && a.cfg.Malware.Enabled {
		// Each flush adds its downloads to the scan pressure of their blobs, in its transaction (malware-scanning.md R-MAL-037).
		stats.AfterFlush(mw.demand)
	}
	activity := repository.NewActivity(in.db, 0, log)
	cursors, err := in.ring.Derive(items.CursorKeyInfo, items.CursorKeySize)
	if err != nil {
		return filesArea{}, err
	}
	store, err := items.New(items.Options{
		Runner: in.db, Blobs: in.blobs, Recorder: in.rec, Jobs: in.queue,
		Storage: a.cfg.Storage, RecordDownloads: a.cfg.Audit.RecordDownloads, Activity: activity, Stats: stats, Hooks: fm.hooks, Log: log,
		Units: changeUnits, NoDownload: bastionmain.NoDownload, Cursors: cursors, StoredJournal: storedJournal,
	})
	if err != nil {
		return filesArea{}, err
	}
	fo := files.Options{
		Items: store, Repos: repo.reader, Formats: fm.seam, Enforce: vz.enforcer, Malware: mw.gate, Signatures: sg.gate, Writes: in.sys, Log: log,
		Refusals: a.deliveryRecorder(), Quota: a.quotaService(), SidecarTTL: a.cfg.Storage.Sidecars.PendingTTL,
		DeployByChecksum: a.cfg.Storage.DeployByChecksum, WakeTrust: job.WakeTrust,
		// What a request's examination stored is the deciders' until an allow (remote-curation.md Q-CUR-283).
		Examined: a.examinedReader(),
		Exposure: exposureReader(ex.ceiling),
		// The members of a read through a virtual repository and the names a global claim keeps a remote from (R-REPO-019, R-REPO-023).
		Router: vr.routing,
	}
	svc, err := files.New(fo)
	if err != nil {
		return filesArea{}, err
	}
	// The delete job decides every batch on what the subject that asked holds then (Q-STOR-190, Q-AUTHZ-260); a write whose body
	// arrived authenticates its credential again with the same reader (Q-AUTH-612).
	standing := auth.NewJobStanding(id.principals, id.tokens, func(ctx context.Context, sid string) (string, error) {
		return session.Standing(ctx, in.db, sid)
	})
	store.SetJobGuard(svc.DeleteJobGuard(az.engine, standing))
	// A copy or a move too large for its request plans and decides every batch again on the subject's standing then (R-STOR-019).
	begin := func(ctx context.Context, sub authz.Subject, names ...qname.Repo) (files.Access, error) {
		return edge.Begin(ctx, az.engine, sub, names...)
	}
	a.copyJob.set(svc.CopyJob(begin, standing, copyJobCharge(dl.engine)))
	// A restore too large for its request plans and decides every batch again the same way (R-STOR-023).
	a.restoreJob.set(svc.RestoreJob(begin, standing))
	if gc, ok := a.gc.get(); ok {
		// every collection run purges the expired trash first (storage.md R-STOR-022)
		gc.SetTrashPurge(func(ctx context.Context, dryRun bool) (int, int, error) {
			res, err := store.PurgeExpiredTrash(ctx, dryRun)
			return res.Purged, res.Failed, err
		})
	}
	if err := a.startComponent(ctx, &filesComponent{stats: stats, activity: activity, log: log}); err != nil {
		return filesArea{}, err
	}
	a.itemStore.set(store)
	return filesArea{items: store, service: svc, decider: az.engine, standing: standing}, nil
}

// copyJobCharge charges what a copy's job fetches through a remote to the subject the job carries (storage.md Q-STOR-15190), as the
// management API charges the fetches of a copy that runs in its request; nil without the limits. The context names that subject as the
// caller, as a request's does: the list of the downloads from upstreams, the upstream records and the audit events of the read name who
// asked for the copy (Q-ARCH-26810).
func copyJobCharge(eng *limits.Engine) files.CopyJobCharge {
	if eng == nil {
		return nil
	}
	return func(sub authz.Subject, now authz.Standing, idx *authz.Index) func(context.Context, repository.Repository) (context.Context, func()) {
		who := httplimit.CallerOfJob(sub, now, idx.HoldsAdmin(sub))
		return func(ctx context.Context, repo repository.Repository) (context.Context, func()) {
			return httplimit.BeginRead(caller.WithPrincipal(ctx, jobPrincipal(sub)), eng, who, repo.Name, repo.NumericID())
		}
	}
}

// jobPrincipal is the subject of a job as the caller a request's context carries: who asked and with which credential. What decides a
// request stays with the subject and its index.
func jobPrincipal(sub authz.Subject) caller.Principal {
	if sub.Anonymous {
		return caller.AnonymousPrincipal()
	}
	return caller.Principal{
		Kind: caller.PrincipalKind(sub.Kind), ID: sub.ID, Name: sub.Name, CI: sub.CI,
		Credential: caller.Credential{Method: caller.AuthMethod(sub.AuthMethod), SessionID: sub.SessionID, TokenID: sub.TokenID},
	}
}

// exposureReader reads what the endpoint of a request exposes of a repository, as the dispatcher hands it to a format (edge.ExposureOf).
func exposureReader(ceiling edge.Ceiling) files.ExposureReader {
	return func(ctx context.Context, x *authz.Index, endpoint string, addressed, repo qname.Repo) files.Exposure {
		out := files.Exposure{Endpoint: endpoint, Addressed: addressed}
		view, fingerprint := edge.ExposureOf(ctx, ceiling, x, endpoint, addressed)
		if out.Fingerprint = fingerprint; view != nil {
			out.View = view.ForMember(repo) // a nil view stays a nil interface
		}
		return out
	}
}

// registerFiles mounts /files/ and the content routes on a router. A replica that serves a client
// listener has the files area (requireServing); only the shell profile mounts the
// routes without a service, where they answer 503.
func (a *App) registerFiles(r *httpserver.Router) {
	fa := part[filesArea](a.parts)
	// The replica's side of the signed links decides a handover per blob to a Bastion's forward of a file (storage.md R-STOR-095).
	o := rawfiles.Options{
		Service: fa.service, Decider: fa.decider, Download: a.cfg.Storage.Download, Paging: part[keysArea](a.parts).paging, Links: part[downloadLinksArea](a.parts).links,
		ContentTypes: a.contentTypes(), // the table of content types (R-OPS-034)
	}
	if links := part[identityArea](a.parts).links; links != nil {
		o.LinkUses = links // the downloads of a link, for its publisher, and the mark of a link that opened its file (R-STOR-113)
	}
	if fa.standing != nil {
		o.Credentials = fa.standing // a deploy's credential, authenticated again after its body (Q-AUTH-612)
	}
	if disp := part[formatHostArea](a.parts).disp; disp != nil {
		o.Deploys = disp // a deploy that the repository's format publishes itself (formats/npm.md R-NPM-036)
		o.Reads = disp   // a file's read of a remote or virtual repository whose format's protocol is /files/ (Q-ARCH-1172)
	}
	h := rawfiles.New(o)
	h.Register(r)
	// The UI's content routes below /api/v1/ (R-API-025, Q-UI-106) are of the family api: the router drops them on a
	// role or endpoint that does not serve it. They share the service of /files/, so they sit beside it for now.
	h.Content(int64(a.cfg.UI.Deploy.MaxUploadBytes)).Register(r)
}

// repositoryAPI returns the services of the repository operations of the
// management API.
func (a *App) repositoryAPI() v1.RepositoryServices {
	repo := part[repositoryArea](a.parts)
	return v1.RepositoryServices{
		Service: repo.service, Authz: a.decider(), Reader: a.Repositories(), PublicContent: a.publicContent,
		Credentials: a.credentialChecks(),
	}
}

// registerFilesJobs registers the jobs that delete a large subtree (R-STOR-018), copy or move (R-STOR-019) and restore or empty the
// trash can (R-STOR-023).
// The handler finds the item store through a late value, because the registry is
// built, and frozen, before the files area is wired. The request that queued the job
// decided every item of the subtree; the job decides every batch again, on what the subject
// that asked holds then, through the job guard (items.Store.SetJobGuard, Q-STOR-190).
func (a *App) registerFilesJobs(r *jobs.Registry) {
	r.RegisterKind(items.DeleteJobKind, items.DeleteJobSpec(
		a.itemStore.handler("item store", func(ctx context.Context, store *items.Store, run *jobs.Run) error {
			return store.RunDeleteJob(ctx, run)
		})))
	copyJob := a.copyJob.handler("copy job", a.runCopyJob)
	r.RegisterKind(items.CopyJobKind, items.CopyJobSpec(copyJob))
	r.RegisterKind(items.MoveJobKind, items.CopyJobSpec(copyJob))
	// The restore and the emptying of the trash can (R-STOR-023).
	r.RegisterKind(items.TrashJobKind, items.TrashJobSpec(
		a.restoreJob.handler("restore job", func(ctx context.Context, h jobs.Handler, run *jobs.Run) error { return h(ctx, run) })))
	r.RegisterKind(items.TrashPurgeJobKind, items.TrashJobSpec(
		a.itemStore.handler("item store", func(ctx context.Context, store *items.Store, run *jobs.Run) error {
			return store.RunTrashPurgeJob(ctx, run)
		})))
}

// runCopyJob runs a copy or a move with the process's format host in place: a worker whose host cannot be built fails the attempt with
// the cause and tries again (Q-ARCH-312), where the copy would report the same error as the refusal of a version and end as done.
func (a *App) runCopyJob(ctx context.Context, h jobs.Handler, run *jobs.Run) error {
	if _, err := a.seamHost(); err != nil {
		return err
	}
	return h(ctx, run)
}

// Items returns the item store of the files area, nil on a replica without it. The restore hands it to the remote-cache
// purgers as the storage delete path (fixup.Env.Items, R-BAK-008), and tests read it the same way.
func (a *App) Items() *items.Store { s, _ := a.itemStore.get(); return s }

// changeUnits names the unit of an item a push or a delete of it is part of (operations-and-observability.md R-OPS-056): the format of
// the repository classifies the path and declares its unit, as for a download (formathost.UnitOf); a format this binary does not
// have names none.
func changeUnits(format, path string) items.DownloadUnit {
	f, ok := formats.Lookup(format)
	if !ok {
		return items.DownloadUnit{}
	}
	return formathost.UnitOf(f, path, "")
}

// storedJournal reports that the item store journals the file stored at path in a repository of the format (formats.Descriptor.StoredJournal,
// architecture.md Q-ARCH-1523): every file, or those a format whose files name each other picks (formats.ItemLinker, Q-ARCH-1533).
func storedJournal(format, path string, lead bool) bool {
	f, ok := formats.Lookup(format)
	if !ok || !f.Descriptor().StoredJournal {
		return false
	}
	l := formats.CapabilitiesFor(formats.ID(format)).ItemLinker
	return l == nil || l.JournalsStored(path, lead)
}

// contentTypes is the table of content types of stored files (operations-and-observability.md R-OPS-034): Quader's own part with the
// configuration's content_types.overrides on top. /files/ serves with it and the management API describes a file with it.
func (a *App) contentTypes() *items.ContentTypes {
	return items.NewContentTypes(a.cfg.ContentTypes.Overrides)
}

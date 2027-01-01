package formathost

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A screen's read renews a remote's stale pages of a package (repositories-and-proxy.md R-REPO-027, Q-REPO-625; the owner's answer
// "(b) Ansicht lädt nach" to formats/pypi.md H-3698): when a person's package or version screen reads a package a remote holds, each page
// the format names (formats.ViewRefresher) that the remote stores past its period is filled again in the background, as a background
// request of the remote, and the screen is answered at once with what is stored. The fill's hooks write the new state (a yank, a
// deprecation, the mark of a version the upstream no longer offers); the screen reads it again while the refresh runs (R-UI-213).
//
//	screen ──▶ API: GET the version ──▶ RefreshView ──▶ page stored and past its period? ──yes──▶ one refresh (goroutine)
//	   ▲                                     │                                                   │ Host.BackgroundUpstream
//	   │      answer now, refreshing: true ◀─┘                                                   ▼ the engine's fill, flight lock
//	   └──── reads again in 3 s ◀────────────────────────────────────────── the fill's hooks write the state
//
// Bounds: one refresh of a page at a time on a replica, and none again within refreshPause after it ended, whatever its outcome; a
// replica runs at most refreshMax at once and starts none beyond; a remote that is offline by its mode or the global switch starts none;
// a page another replica fills meanwhile is joined through the engine's flight lock (R-REPO-026). Whether the reader may cause it is the
// caller's question (the populate check of the API, edge.Access.MayPopulateOnView). What a refresh reads counts against the replica's
// memory on a ticket of its own, which ends with it; one without room for its reading ends, as one whose upstream fails (R-ARCH-005 step 4).

const (
	// refreshTimeout bounds one refresh: a page and, for NuGet, the registration pages it stores that hold versions the remote holds.
	refreshTimeout = 60 * time.Second
	// refreshPause is how long a page is not renewed again after its refresh ended: a screen read every 3 s while it refreshes, or a
	// remote whose period is 0, costs a request per page and pause, not one per read.
	refreshPause = 30 * time.Second
	// refreshMax bounds the refreshes in flight on a replica.
	refreshMax = 32
	// refreshKept is how many held pages a replica keeps before it forgets those whose pause ended.
	refreshKept = 1024
)

// pageKey names a stored page of a remote.
type pageKey struct {
	repo          int64
	path, variant string
}

// viewRefresh holds a replica's refreshes. Its functions are the engine's and the host's, a test's fakes.
type viewRefresh struct {
	// caps is the format's ViewRefresher, nil for a format without one; discovery the document its upstream addressing follows
	// (formats.Discoverer), ok false for a format without one.
	caps      func(formats.ID) formats.ViewRefresher
	discovery func(formats.ID) (path, variant string, ok bool)
	// state reads whether the page is stored and current (proxy.Engine.PageState); offline the remote's offline mode or the global switch.
	state   func(ctx context.Context, rem proxy.Remote, path, variant string) (stored, current bool, err error)
	offline func(proxy.Remote) bool
	// upstream is the remote's upstream for background requests (Host.BackgroundUpstream); data the format's bound data port.
	upstream func(ctx context.Context, repoID int64) (discover.Upstream, error)
	data     func(formats.ID) any
	// detach gives a refresh its own ticket of the replica's memory guard in place of the screen's request's ([Options.Detach]); nil in
	// a host without a guard.
	detach func(context.Context) (_ context.Context, end func())
	log    *slog.Logger
	now    func() time.Time

	mu sync.Mutex
	// runs holds a page while its refresh runs (until zero) and for refreshPause after it ended (until set).
	runs map[pageKey]time.Time
	n    int
	wg   sync.WaitGroup
}

// pageStater is what the refresh needs of the remote engine beyond MirrorEngine; *proxy.Engine has it.
type pageStater interface {
	PageState(ctx context.Context, rem proxy.Remote, path, variant string) (stored, current bool, err error)
	Offline(rem proxy.Remote) bool
}

var _ pageStater = (*proxy.Engine)(nil)

// newViewRefresh builds the refreshes of a mirror host; nil for an engine that cannot say a page's state.
func newViewRefresh(m *MirrorHost) *viewRefresh {
	st, ok := m.e.(pageStater)
	if !ok {
		return nil
	}
	return &viewRefresh{
		caps: func(id formats.ID) formats.ViewRefresher { return formats.RemoteCapabilities(id).Refresh },
		discovery: func(id formats.ID) (string, string, bool) {
			d := formats.RemoteCapabilities(id).Discovery
			if d == nil {
				return "", "", false
			}
			p, variant, ok := d.DiscoveryDocument()
			return p.Path, variant, ok
		},
		state:   st.PageState,
		offline: st.Offline,
		upstream: func(ctx context.Context, repoID int64) (discover.Upstream, error) {
			return m.h.BackgroundUpstream(ctx, formats.RepoRef{ID: repoID})
		},
		data:   m.h.FormatData,
		detach: m.h.o.Detach,
		log:    m.h.o.Log,
		now:    time.Now,
		runs:   map[pageKey]time.Time{},
	}
}

// RefreshView starts the refresh of every page of pkg, and with version "" of the package's screen or a version of that version's screen,
// that the remote repository stores past its period (Q-REPO-625) and reports whether
// a refresh of one of them runs on this replica now, started by this call or before. It never waits for the upstream and never fails:
// a page whose state cannot be read is left as it is. The caller has decided that the reader may cause it.
func (m *MirrorHost) RefreshView(ctx context.Context, repo repository.Repository, pkg, version string) bool {
	if m.rf == nil {
		return false
	}
	return m.rf.refresh(ctx, repo, pkg, version)
}

// WaitRefreshes waits until the refreshes started so far have ended. Tests use it; the replica's shutdown does not wait.
func (m *MirrorHost) WaitRefreshes() {
	if m.rf != nil {
		m.rf.wg.Wait()
	}
}

func (v *viewRefresh) refresh(ctx context.Context, repo repository.Repository, pkg, version string) bool {
	if repo.Class != repository.Remote || repo.Disabled {
		return false
	}
	format := formats.ID(repo.Format)
	rf := v.caps(format)
	if rf == nil {
		return false
	}
	pages := rf.ViewPages(pkg, version)
	if len(pages) == 0 {
		return false
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil || v.offline(rem) {
		return false
	}
	stored := func(ctx context.Context, path, variant string) (bool, error) {
		ok, _, err := v.state(ctx, rem, path, variant)
		return ok, err
	}
	// A format whose upstream addressing follows a discovery document resolves it before every other fill: a remote that does not
	// store it renews nothing, so a screen's read never fills it (Q-REPO-626).
	discovered := v.discovered(ctx, format, stored)
	running := false
	for _, pg := range pages {
		k := pageKey{repo: repo.NumericID(), path: pg.Path.Path, variant: pg.Variant}
		if run, held := v.held(k); held {
			running = running || run
			continue
		}
		kept, current, err := v.state(ctx, rem, k.path, k.variant)
		if err != nil {
			v.log.Warn("the state of a remote's page cannot be read; the screen shows it as stored", "repo", repo.Name.String(), "path", k.path, "error", err)
			continue
		}
		if !kept || current || !discovered() {
			continue
		}
		run := formats.PageRefresh{Data: v.data(format), RepoID: k.repo, Package: pkg, Version: version, Page: pg, Stored: stored}
		if v.start(ctx, k, repo.Name.String(), rf, run) {
			running = true
		}
	}
	return running
}

// discovered answers whether the remote stores the discovery document of the format (true for a format without one); it reads the
// state once, when first asked, and a state that cannot be read is no.
func (v *viewRefresh) discovered(ctx context.Context, format formats.ID, stored func(ctx context.Context, path, variant string) (bool, error)) func() bool {
	path, variant, ok := v.discovery(format)
	if !ok {
		return func() bool { return true }
	}
	return sync.OnceValue(func() bool {
		ok, err := stored(ctx, path, variant)
		return err == nil && ok
	})
}

// held reports whether the page is held: its refresh runs (running), or it ended within refreshPause.
func (v *viewRefresh) held(k pageKey) (running, held bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	until, ok := v.runs[k]
	switch {
	case !ok:
		return false, false
	case until.IsZero():
		return true, true
	case v.now().Before(until):
		return false, true
	}
	delete(v.runs, k)
	return false, false
}

// start runs the refresh of the page in a goroutine of its own unless one holds it or the replica runs refreshMax; it reports whether it
// runs (this one or one started meanwhile).
func (v *viewRefresh) start(ctx context.Context, k pageKey, repo string, rf formats.ViewRefresher, run formats.PageRefresh) bool {
	v.mu.Lock()
	if until, ok := v.runs[k]; ok && (until.IsZero() || v.now().Before(until)) {
		v.mu.Unlock()
		return until.IsZero()
	}
	if v.n >= refreshMax {
		v.mu.Unlock()
		return false
	}
	v.prune()
	v.runs[k] = time.Time{}
	v.n++
	v.wg.Add(1)
	v.mu.Unlock()
	// The request's values (its logger) go with it, its end and its memory ticket do not: the screen has its answer before the refresh ends.
	dctx := context.WithoutCancel(ctx)
	panics.Go(v.log, "the refresh of a remote's page a screen read", func() {
		defer v.done(k)
		if v.detach != nil {
			own, end := v.detach(dctx)
			defer end()
			dctx = workmem.WithLast(own) // it reads one document after the other (Q-ARCH-192350)
		}
		c, cancel := context.WithTimeout(dctx, refreshTimeout)
		defer cancel()
		up, err := v.upstream(c, k.repo)
		if err == nil {
			run.Up = up
			err = rf.RefreshPage(c, run)
		}
		if err != nil {
			v.log.Info("a remote's page a screen read could not be renewed; the screen shows it as stored", "repo", repo, "path", k.path, "error", err)
		}
	}, nil)
	return true
}

// prune forgets the pages whose pause ended once the replica holds more than refreshKept of them; v.mu is held.
func (v *viewRefresh) prune() {
	if len(v.runs) < refreshKept {
		return
	}
	now := v.now()
	for k, until := range v.runs {
		if !until.IsZero() && !now.Before(until) {
			delete(v.runs, k)
		}
	}
}

// done ends a page's refresh: the page stays held for refreshPause.
func (v *viewRefresh) done(k pageKey) {
	v.mu.Lock()
	v.runs[k] = v.now().Add(refreshPause)
	v.n--
	v.mu.Unlock()
	v.wg.Done()
}

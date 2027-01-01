package deb

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// The gate of a package file whose index rows are gone (formats/debian.md R-DEB-022, Q-DEB-160). The cache cleanup drops an index's rows
// with its last stored copy (storage.md R-STOR-045, Q-STOR-788), so a client whose package lists are older than the remote's period
// fetches a file no row lists. Before the fill is stored unverified or refused, the gate enqueues the parse of the indexes that could
// list it (the job a client's fetch of an index enqueues, which fetches a release whose document is gone and the index through the
// background path) and asks the rows again once the parse ran, within reparseBound.

// reparseBound bounds how long the gate of a package file waits for the parse it enqueued (Q-DEB-160): the bound the shadowing check
// waits for its fill (Q-REPO-270), a few hundredths of a second for the stub's index and some seconds for an index of tens of thousands
// of packages. A parse that has not ended by then answers as before: verify-if-available stores the file unverified and counts it,
// require refuses it.
const reparseBound = 10 * time.Second

// reparsePoll is the first pause between two questions while the gate waits; each pause doubles up to reparsePollMax.
const (
	reparsePoll    = 50 * time.Millisecond
	reparsePollMax = time.Second
)

// fileScopeOf is what a path says about the indexes that list its file: a binary package file below pool/<component>/<x>/<source>/
// names its component, a .udeb the component's debian-installer section, its name the architecture; a file outside pool/ belongs to a
// flat repository. A file whose name does not have the form names no component, and an architecture where the name ends with one
// (Q-DEB-17210); one below dists/ names none either (Q-DEB-17220), nor do the paths another Quader gives its files,
// pool/<x>/<source>/<file> and members/<member tag>/…. ok is false for a source package's files, which no rule reaches and no Packages
// index lists.
func fileScopeOf(repoID int64, p string) (rows.FileScope, bool) {
	segs := strings.Split(p, "/")
	file := segs[len(segs)-1]
	if !isBinaryPackage(file) {
		return rows.FileScope{}, false
	}
	_, _, arch, ok := fileForm(file)
	if !ok {
		return rows.FileScope{RepoID: repoID, AnyComponent: true, Architecture: archAtEnd(file)}, true
	}
	sc := rows.FileScope{RepoID: repoID, Architecture: arch}
	switch {
	case segs[0] == dirDists, segs[0] == dirMembers, segs[0] == dirPool && len(segs) < 5:
		sc.AnyComponent = true
	case segs[0] == dirPool:
		sc.Component = strings.Join(segs[1:len(segs)-3], "/")
		if fileExt(file) == "udeb" {
			sc.Component += "/debian-installer"
		}
	}
	return sc, true
}

// archAtEnd is the architecture a file name without the form ends with ("hello-1.0-amd64.deb"), "" when it ends with none of Debian's.
func archAtEnd(file string) string {
	name := strings.ToLower(file[:len(file)-len(fileExt(file))-1])
	for _, a := range []string{"all", "amd64", "arm64", "armel", "armhf", "i386", "loong64", "mips64el", "mipsel", "ppc64el", "riscv64", "s390x"} {
		if rest, ok := strings.CutSuffix(name, a); ok && rest != "" && strings.ContainsRune("-_.+~", rune(rest[len(rest)-1])) {
			return a
		}
	}
	return ""
}

// notFoundPeriod is the remote's not-found period (remote.cache.notFoundTtlSeconds, R-REPO-028): how long the gate does not parse a scope
// again whose parse ran to its end (Q-DEB-163), as the remote does not ask the upstream again for a path it answered 404.
func notFoundPeriod(rq *formats.Request) time.Duration {
	st, _ := rq.Repo.Remote()
	return time.Duration(st.Cache.NotFoundTTLSeconds) * time.Second
}

// awaitsParse reports whether the gate waits for the parse of a file's indexes: its policy compares a digest or its delivery rules decide
// it by what the rows name (R-DEB-036), the request may make the remote ask its upstream (mayAsk), as the parse does, and the file is not
// cached. A cached file is served as it is: nothing is verified. An offline remote answers from the rows it has (R-DEB-023).
func awaitsParse(ctx context.Context, h formats.Host, st RemoteStore, rq *formats.Request, p formats.Path) bool {
	s, ok := rq.Repo.Remote()
	verifies := s.Integrity.ChecksumPolicy == checksumVerifyIfAvailable || s.Integrity.ChecksumPolicy == checksumRequire
	if !ok || !verifies && formats.Delivery(rq) == nil || !mayAsk(ctx, h, st, rq, p) {
		return false
	}
	_, cached, err := h.Remote().Cached(ctx, rq, p)
	return err == nil && !cached
}

// mayAsk reports whether the request may make the remote ask its upstream (RemoteFetcher.MayAsk) and the remote is not offline, by its own
// mode or the installation's, as the remote engine decides it (R-REPO-030, R-REPO-031).
func mayAsk(ctx context.Context, h formats.Host, st RemoteStore, rq *formats.Request, p formats.Path) bool {
	s, ok := rq.Repo.Remote()
	return ok && s.Availability.Mode != availabilityOffline && !st.Offline() && h.Remote().MayAsk(ctx, rq, p)
}

// parseIndexesOf enqueues the parse of the indexes that could list the file of the scope and waits until no such parse has yet to run
// or runs (one that failed and waits for its retry is not waited for), or the bound passed. The wait is shared: the gates of every file of
// one scope in the replica r wait on one question loop, which runs to its end for the others when the caller that began it goes.
//
// A scope whose parse ran to its end within the period (the remote's not-found period, Q-DEB-163) is not parsed again: an index that got
// no rows (no key verifies its release, the upstream lacks it) would get none from a parse a moment later either, and each would cost a
// job and a request to the upstream per request of a package file. A parse that waits for its retry has not ended, and is left to its
// backoff. Zero turns the memory off.
func (f *Format) parseIndexesOf(ctx context.Context, r *replica, st RemoteStore, sc rows.FileScope, period time.Duration) {
	bound := f.reparseWait
	if bound <= 0 {
		bound = reparseBound
	}
	component := sc.Component
	if sc.AnyComponent {
		component = "*" // no component is named so
	}
	key := strconv.FormatInt(sc.RepoID, 10) + "\x00" + component + "\x00" + sc.Architecture
	if r.parsed.recent(key, period) {
		return
	}
	done := r.parses.join(observability.LoggerFrom(ctx), key, func() {
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bound)
		defer cancel()
		if awaitParse(wctx, st, sc) {
			r.parsed.mark(key)
		}
	})
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// awaitParse queues the parse of each of the scope's indexes that none runs or waits for, asks where the parses stand until none runs,
// and reports whether they ran to their end. A parse that waits for its retry is left alone: queuing it would move the retry to now
// (the coalescing enqueue, Q-ARCH-384), so an upstream that keeps failing would cost a job per fill instead of one per backoff
// (Q-DEB-163). It reports false when no index lacks its rows, the bound passed, a question failed, or a parse waits for its retry.
func awaitParse(ctx context.Context, st RemoteStore, sc rows.FileScope) bool {
	list, err := st.FileParses(ctx, sc)
	if err != nil || len(list) == 0 {
		return false
	}
	var idle []rows.IndexParse
	for _, p := range list {
		if p.State == rows.ParseEnded {
			idle = append(idle, p)
		}
	}
	switch {
	case len(idle) > 0:
		if st.QueueParses(ctx, sc.RepoID, idle) != nil {
			return false
		}
	case rows.ScopeState(list) == rows.ParseRetries:
		return false
	}
	pause := reparsePoll
	for {
		t := time.NewTimer(pause)
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-t.C:
		}
		list, err := st.FileParses(ctx, sc)
		state := rows.ScopeState(list)
		if err != nil || state != rows.ParseRuns {
			return err == nil && state == rows.ParseEnded
		}
		pause = min(2*pause, reparsePollMax)
	}
}

// parsedScopes remembers when the parse of a scope's indexes ran to its end, per scope of one replica (Q-DEB-163). A scope is marked
// only after FileParses listed an index of it, which it does only for a component and an architecture a stored release lists, so the
// keys are bounded by the releases' scopes and not by the paths clients ask for; an entry older than the period is deleted when it is
// read.
type parsedScopes struct{ at sync.Map }

func (p *parsedScopes) mark(key string) { p.at.Store(key, time.Now()) }

// recent reports whether the scope's parse ended less than period ago.
func (p *parsedScopes) recent(key string, period time.Duration) bool {
	v, ok := p.at.Load(key)
	if !ok {
		return false
	}
	if at, ok := v.(time.Time); ok && time.Since(at) < period {
		return true
	}
	p.at.CompareAndDelete(key, v)
	return false
}

// flights are the waits that run, one per key: a caller that finds one joins it.
type flights struct {
	mu sync.Mutex
	by map[string]chan struct{}
}

// join runs fn in a goroutine of its own, a panic logged and contained, unless a run of the key is going on, and returns the channel
// that closes when that run ends.
func (fl *flights) join(log *slog.Logger, key string, fn func()) <-chan struct{} {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if done, ok := fl.by[key]; ok {
		return done
	}
	if fl.by == nil {
		fl.by = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	fl.by[key] = done
	panics.Go(log, "the wait of a Debian remote's gate for the parse of a package file's indexes", fn, func(error) {
		fl.mu.Lock()
		delete(fl.by, key)
		fl.mu.Unlock()
		close(done)
	})
	return done
}

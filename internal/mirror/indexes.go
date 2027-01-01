package mirror

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The index step of a pass whose format reads its names out of indexes (discover.IndexLister, R-REPO-053, Q-ARCH-1483):
//
//	reader   index 1 ──▶ index 2 ──▶ index 3 ──▶ ... ──▶ the pages of names over all indexes, the fill (the sweep)
//	early          └──▶ packages of index 1 ──▶ of index 2 ──▶ ...┘ stops when the last index is read
//
// The packages of an index that is read are stored while the next one is read, so a mirror of a large archive stores its first package
// after its first index. The early fill is a head start and decides nothing: it writes no pending name, counts only what it stored, and
// leaves every failure, every name that is absent and the count of what the pass found to the sweep, which finds what was stored early
// present and sends no request for it. A pass that stops in the middle leaves the indexes it read, the cursor in the one it was reading
// and the files stored early; its next attempt makes the step again, where an index read already costs a look.
//
// The reader holds a place in the window for each request and none while it parses, so the early fill runs at the window's full width.

// readIndexes runs the index step unless the pass's pages of names have begun.
func (p *pass) readIndexes(ctx context.Context) error {
	l, ok := p.lister.(discover.IndexLister)
	if _, _, engine := parseEngineCursor(p.state.PassCursor); !ok || (len(p.state.PassCursor) > 0 && !engine) {
		return nil
	}
	// A halt ends the read of the index in progress, which keeps what it read; the early files in flight finish as in every halt.
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The step holds what a request handed it after the request ended, while it parses (Q-ARCH-192350); the early fill beside it reads on
	// its own, so what the step holds is not the run's, under which the early fill would pass the free share with it.
	rctx, endStep := workmem.Scope(rctx)
	defer endStep()
	rctx = workmem.WithLast(rctx)
	panics.Go(p.log, "the watch for the halt of a mirror's index step", func() {
		select {
		case <-p.th.haltCh:
			cancel()
		case <-rctx.Done():
		}
	}, nil)
	up := windowedUpstream{Upstream: p.upstream(), p: p}
	began := p.e.o.Clock.Now()
	var ix discover.Indexes
	if err := p.format("the list of a mirror's indexes", func() (e error) { ix, e = l.MirrorIndexes(rctx, up); return e }); err != nil {
		return p.discoveryError(err)
	}
	p.indexNotes = ix.Notes
	early := p.startEarly(ctx, l, up)
	defer early.end()
	for i, x := range ix.List {
		if !p.indexProgress(ctx, i, len(ix.List)) || p.checkStop(ctx) {
			return nil
		}
		var note string
		if err := p.format("the read of a mirror's index", func() (e error) { note, e = l.MirrorReadIndex(rctx, up, x); return e }); err != nil {
			return p.discoveryError(err)
		}
		if note != "" {
			p.indexNotes = append(p.indexNotes, note)
			continue
		}
		early.offer(x)
	}
	workmem.Last(rctx).Release() // the indexes are read; the early fill may go on for long
	early.end()
	if !p.indexProgress(ctx, 0, 0) {
		return nil
	}
	p.log.Info("the indexes of the pass are read", "indexes", len(ix.List), "seconds", int64(p.e.o.Clock.Now().Sub(began).Seconds()))
	return nil
}

// format calls the format's code; a panic of it is an error of the call (R-ARCH-028).
func (p *pass) format(what string, fn func() error) (err error) {
	if perr := panics.Contain(p.log, what, func() { err = fn() }); perr != nil {
		return perr
	}
	return err
}

// indexProgress stores how many indexes of the step are read, 0 of 0 once all are; false when the attempt ended with it.
func (p *pass) indexProgress(ctx context.Context, read, total int) bool {
	if p.isHalted() || ctx.Err() != nil {
		return false
	}
	return p.wrote(p.e.o.Store.IndexProgress(ctx, p.fence, read, total))
}

// notedPage adds the notes of the index step to the format's first page: the pass did not see everything, and the status says why.
func (p *pass) notedPage(page discover.Page) discover.Page {
	if len(p.indexNotes) == 0 {
		return page
	}
	notes := slices.Clone(p.indexNotes)
	if page.Note != "" {
		notes = append(notes, page.Note)
	}
	page.Truncated, page.Note = true, strings.Join(notes, "; ")
	return page
}

// earlyFill stores the packages of the indexes that are read, index by index in the order they were read.
type earlyFill struct {
	p       *pass
	l       discover.IndexLister
	up      discover.Upstream
	wanted  func(name string) bool
	indexes chan discover.Index
	ended   chan struct{}
	over    atomic.Bool
	once    sync.Once
}

// earlyIndexes bounds the read indexes that wait for the early fill; one beyond it is left to the sweep.
const earlyIndexes = 1024

func (p *pass) startEarly(ctx context.Context, l discover.IndexLister, up discover.Upstream) *earlyFill {
	f := &earlyFill{p: p, l: l, up: up, indexes: make(chan discover.Index, earlyIndexes), ended: make(chan struct{}), wanted: func(string) bool { return true }}
	if p.method == discover.MethodNames {
		// The method names takes the exact names of the include patterns, not what the indexes list.
		repo, _ := p.current()
		exact := p.exactIncludes(repo)
		f.wanted = func(name string) bool { return slices.Contains(exact, name) }
	}
	panics.Go(p.log, "the early fill of a mirror pass", func() { f.run(ctx) }, func(error) { close(f.ended) })
	return f
}

// offer gives the early fill an index that is read.
func (f *earlyFill) offer(ix discover.Index) {
	select {
	case f.indexes <- ix:
	default:
	}
}

// end stops the early fill after the files in flight and waits for it.
func (f *earlyFill) end() {
	f.once.Do(func() {
		f.over.Store(true)
		close(f.indexes)
	})
	<-f.ended
}

// stopped reports whether the early fill takes no further file: the last index is read, the attempt halts, or a version bound is set.
// Which versions of a package a bound keeps shows only when every index is read, so the packages of such a mirror wait for the sweep
// (H-4630).
func (f *earlyFill) stopped(ctx context.Context) bool {
	_, rs := f.p.current()
	return f.over.Load() || ctx.Err() != nil || f.p.isHalted() || rs.Mirror.MaxVersionsPerPackage > 0
}

func (f *earlyFill) run(ctx context.Context) {
	type pkg struct {
		ix   discover.Index
		name string
	}
	names := make(chan pkg)
	var wg sync.WaitGroup
	for range f.p.ceiling {
		wg.Add(1)
		panics.Go(f.p.log, "a worker of a mirror pass's early fill", func() {
			for x := range names {
				_ = panics.Contain(f.p.log, "the early fill of a mirrored package", func() { // the sweep fills it
					ctx, end := workmem.Scope(ctx)
					defer end()
					f.fill(workmem.WithLast(ctx), x.ix, x.name)
				})
			}
		}, func(error) { wg.Done() })
	}
	defer wg.Wait()
	defer close(names)
	listing, end := workmem.Scope(ctx) // the reads of names, one after the other
	defer end()
	listing = workmem.WithLast(listing)
	for ix := range f.indexes {
		for after := ""; !f.stopped(ctx); {
			list, err := f.l.MirrorIndexNames(listing, f.up, ix, after, pageSize)
			if err != nil {
				f.p.log.Debug("the names of a read index are left to the sweep", "error", err)
				break
			}
			for _, name := range list {
				after = name
				if f.stopped(ctx) {
					break
				}
				if f.wanted(name) && f.p.admitNow(name) {
					names <- pkg{ix, name}
				}
			}
			if len(list) < pageSize {
				break
			}
		}
	}
}

// fill stores what one index lists of a package. An error is the sweep's to meet and to record.
func (f *earlyFill) fill(ctx context.Context, ix discover.Index, name string) {
	p := f.p
	if f.stopped(ctx) || p.checkStop(ctx) {
		return
	}
	repo, rs := p.current()
	plan, err := f.l.MirrorIndexPlan(ctx, f.up, ix, name)
	if err != nil {
		return
	}
	p.e.markPrereleases(repo.Format, plan.Items)
	var st pkgState
	defer func() {
		if st.items > 0 {
			p.keep(ctx, name, st)
		}
	}()
	for _, item := range SelectItems(plan.Items, rs.Mirror.IncludePrereleases, 0, deliveredOf(repo, name)) {
		if f.stopped(ctx) {
			return
		}
		if ok, err := p.admitsBytes(ctx, item); err != nil || !ok {
			f.over.Store(true) // the sweep meets the bound and ends the pass at it
			return
		}
		var res FillResult
		err := p.call(ctx, func(c context.Context) (e error) {
			now, _ := p.current()
			res, e = p.e.o.Host.Fill(c, now, p.facts(), item)
			return e
		})
		switch {
		case err == nil && !res.Present:
			p.count(&st, res)
		case errors.Is(err, ErrPreempted):
			p.m.preempted()
		case err != nil:
			p.log.Debug("a file is left to the sweep", "name", name, "error", err)
		}
	}
}

// windowedUpstream is the pass's upstream for calls that are not one request each: every request takes its own place in the window
// and is repeated on its own, so a call that parses for minutes holds none meanwhile. A request goes to the upstream of the repository as
// the pass read it last, which has the address the step began with: another one ends the attempt (haltMoved).
type windowedUpstream struct {
	discover.Upstream
	p *pass
}

// request sends one request of the step. What the step was handed before it gives back first, and what the request hands out is the
// step's, not the request's (Q-ARCH-192350).
func (u windowedUpstream) request(ctx context.Context, fn func(context.Context, discover.Upstream) error) error {
	workmem.Last(ctx).Release()
	return u.p.callDiscovery(ctx, func(c context.Context) error {
		return fn(workmem.LastOf(c, ctx), u.p.upstream())
	})
}

var _ discover.Opening = windowedUpstream{}

// RepositoryID is the id of the repository of the pass.
func (u windowedUpstream) RepositoryID() int64 { return u.p.id }

// Get implements [discover.Upstream].
func (u windowedUpstream) Get(ctx context.Context, target *url.URL, accept string, max int64) (res *discover.Response, err error) {
	err = u.request(ctx, func(c context.Context, up discover.Upstream) (e error) {
		res, e = up.Get(c, target, accept, max)
		return e
	})
	return res, err
}

// Document implements [discover.Upstream].
func (u windowedUpstream) Document(ctx context.Context, path, variant string) (doc []byte, found bool, err error) {
	err = u.request(ctx, func(c context.Context, up discover.Upstream) (e error) {
		doc, found, e = up.Document(c, path, variant)
		return e
	})
	return doc, found, err
}

var _ discover.Asked = windowedUpstream{}

// AskedDocument implements [discover.Asked].
func (u windowedUpstream) AskedDocument(ctx context.Context, path, variant string) (doc []byte, found bool, asked time.Time, err error) {
	err = u.request(ctx, func(c context.Context, up discover.Upstream) (e error) {
		doc, found, asked, e = discover.AskDocument(c, up, path, variant)
		return e
	})
	return doc, found, asked, err
}

// Artifact implements [discover.Upstream].
func (u windowedUpstream) Artifact(ctx context.Context, path string, max int64) (body []byte, found bool, err error) {
	err = u.request(ctx, func(c context.Context, up discover.Upstream) (e error) {
		body, found, e = up.Artifact(c, path, max)
		return e
	})
	return body, found, err
}

// Open implements [discover.Opening].
func (u windowedUpstream) Open(ctx context.Context, path string) (a discover.StoredArtifact, found bool, err error) {
	err = u.request(ctx, func(c context.Context, up discover.Upstream) (e error) {
		a, found, e = discover.OpenArtifact(c, up, path, 1<<62)
		return e
	})
	return a, found, err
}

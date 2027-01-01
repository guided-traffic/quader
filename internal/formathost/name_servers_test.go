package formathost

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// unreadNameServer is a format's NameServer whose remote has not read its index for the first `unread` questions; then it answers known,
// served when served is set. fail makes every answer an error.
type unreadNameServer struct {
	unread int32
	served bool
	fail   bool
	asked  atomic.Int32
	// queued counts the questions that may have something queued.
	queued atomic.Int32
}

func (s *unreadNameServer) ServesName(_ context.Context, _ formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	n := s.asked.Add(1)
	if !q.StoredOnly {
		s.queued.Add(1)
	}
	if s.fail {
		return formats.NameAnswer{}, errors.New("the rows do not read")
	}
	if n <= s.unread {
		return formats.NameAnswer{}, nil
	}
	return formats.NameAnswer{Served: s.served, Known: true}, nil
}

// rowServers are the name servers of a format whose names lie in rows, on a replica without the remote engine.
func rowServers(s formats.NameServer, wait time.Duration) nameServers {
	return nameServers{of: func(formats.ID) formats.NameServer { return s }, upstream: newNameIndexes(nil, nil, nil, slog.New(slog.DiscardHandler)), wait: wait}
}

// TestR_REPO_048_TheCheckWaitsForTheFillOfAnUnreadIndex: the shadowing check of a format without a package document asks its NameServer
// again while the fill the format queued runs, and answers with the first settled answer; an unread scope that stays unread past the bound
// is undetermined with Retry-After, and an error is not waited on (R-REPO-048, Q-REPO-270). Milliseconds, no data.
func TestR_REPO_048_TheCheckWaitsForTheFillOfAnUnreadIndex(t *testing.T) {
	x := virtual.Exposure{
		Virtual: repository.Repository{Format: "helm", Class: repository.Virtual},
		Remote:  repository.Repository{Format: "helm", Class: repository.Remote},
	}
	ask := func(t *testing.T, s *unreadNameServer, wait time.Duration) (virtual.ProbeResult, error) {
		t.Helper()
		n := rowServers(s, wait)
		return n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", virtual.Asking{})
	}
	t.Run("an index filled while the check waits decides", func(t *testing.T) {
		for _, served := range []bool{true, false} {
			s := &unreadNameServer{unread: 2, served: served}
			pr, err := ask(t, s, 5*time.Second)
			want := virtual.NotServed
			if served {
				want = virtual.Served
			}
			if err != nil || pr.Outcome != want || s.asked.Load() != 3 {
				t.Errorf("served %v: %+v %v after %d questions, want %v after 3", served, pr, err, s.asked.Load(), want)
			}
		}
	})
	t.Run("an index still unread after the bound is undetermined", func(t *testing.T) {
		s := &unreadNameServer{unread: 1 << 30}
		start := time.Now()
		pr, err := ask(t, s, 120*time.Millisecond)
		if err != nil || pr.Outcome != virtual.Undetermined || pr.RetryAfter != nameServersRetry {
			t.Errorf("%+v %v, want undetermined with Retry-After %s", pr, err, nameServersRetry)
		}
		if took := time.Since(start); took < 120*time.Millisecond || s.asked.Load() < 2 {
			t.Errorf("answered after %s and %d questions, want the bound and more than one", took, s.asked.Load())
		}
	})
	t.Run("a caller's own end takes the place of the bound", func(t *testing.T) {
		for _, c := range []struct {
			wait  time.Duration
			asked func(int32) bool
		}{{0, func(n int32) bool { return n == 1 }}, {3 * time.Second, func(n int32) bool { return n > 1 }}} {
			synctest.Test(t, func(t *testing.T) {
				s, start := &unreadNameServer{unread: 1 << 30}, time.Now()
				n := rowServers(s, time.Hour)
				pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", virtual.Asking{Mode: virtual.AskUntil, Since: start, End: start.Add(c.wait)})
				if err != nil || pr.Outcome != virtual.Undetermined || time.Since(start) != c.wait || !c.asked(s.asked.Load()) {
					t.Errorf("%+v %v after %s and %d questions, want undetermined at the end given, %s", pr, err, time.Since(start), s.asked.Load(), c.wait)
				}
			})
		}
	})
	t.Run("a question of the rows alone asks once, has nothing queued and takes a served name alone", func(t *testing.T) {
		for _, c := range []struct {
			s    *unreadNameServer
			want virtual.ProbeOutcome
		}{
			{&unreadNameServer{served: true}, virtual.Served},
			{&unreadNameServer{}, virtual.Undetermined},
			{&unreadNameServer{unread: 1 << 30}, virtual.Undetermined},
			{&unreadNameServer{fail: true}, virtual.Undetermined},
		} {
			n := rowServers(c.s, time.Hour)
			n.renewals = func(formats.ID) formats.NameRenewer { panic("a renewal was asked for") }
			pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", virtual.Asking{Mode: virtual.AskRows})
			if pr.Outcome != c.want || (err != nil) != c.s.fail || c.s.asked.Load() != 1 || c.s.queued.Load() != 0 {
				t.Errorf("%+v %v after %d questions, %d of which may queue; want %v after one", pr, err, c.s.asked.Load(), c.s.queued.Load(), c.want)
			}
		}
	})
	t.Run("a failing answer is not waited on", func(t *testing.T) {
		s := &unreadNameServer{fail: true}
		if pr, err := ask(t, s, 5*time.Second); err == nil || pr.Outcome != virtual.Undetermined || s.asked.Load() != 1 {
			t.Errorf("%+v %v after %d questions, want the error at once", pr, err, s.asked.Load())
		}
	})
	t.Run("a format without a NameServer is undetermined", func(t *testing.T) {
		n := nameServers{of: func(formats.ID) formats.NameServer { return nil }, wait: 5 * time.Second}
		if pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", virtual.Asking{}); err != nil || pr.Outcome != virtual.Undetermined {
			t.Errorf("%+v %v", pr, err)
		}
	})
}

// dirNameServer is a format whose indexes stand beside its packages: a publish at the path d has to have read the directory d and dirs, and
// the question is open until the remote stored an index of each. lists says which directory's index names the package.
type dirNameServer struct {
	dirs  []string
	lists map[string]bool
	// files are the indexes of a directory in the order they are asked, v2 and v3 unless set.
	files []string
	// between runs once, after the first read of what is stored.
	between func()
	mu      sync.Mutex
	stored  map[string]bool
}

func (s *dirNameServer) ServesName(_ context.Context, _ formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	defer s.readOnce()
	sets := s.sets(q)
	s.mu.Lock()
	defer s.mu.Unlock()
	for d := range s.stored {
		if s.lists[d] {
			return formats.NameAnswer{Served: true, Known: true}, nil
		}
	}
	return formats.AnswerOfSets(sets), nil
}

func (s *dirNameServer) NameIndexes(_ context.Context, _ formats.Host, q formats.NameQuery) ([]formats.IndexSet, error) {
	defer s.readOnce()
	return s.sets(q), nil
}

func (s *dirNameServer) readOnce() {
	if f := s.between; f != nil {
		s.between = nil
		f()
	}
}

// sets are the index sets of a question; the stored index of a directory is its first.
func (s *dirNameServer) sets(q formats.NameQuery) []formats.IndexSet {
	if q.Path == "" || q.Offline {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var sets []formats.IndexSet
	for _, d := range append([]string{q.Path}, s.dirs...) {
		var set formats.IndexSet
		for _, f := range s.files {
			set.Paths = append(set.Paths, formats.Path{Path: d + "/" + f})
		}
		if set.Paths == nil {
			set.Paths = []formats.Path{{Path: d + "/v2"}, {Path: d + "/v3"}}
		}
		if s.stored[d] {
			set.Stored = set.Paths[0].Path
		}
		sets = append(sets, set)
	}
	return sets
}

func (s *dirNameServer) holds(dir string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stored[dir]
}

// list says whether the index of dir lists the name.
func (s *dirNameServer) list(dir string, lists bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lists == nil {
		s.lists = map[string]bool{}
	}
	s.lists[dir] = lists
}

func (s *dirNameServer) store(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stored == nil {
		s.stored = map[string]bool{}
	}
	s.stored[dir] = true
}

// dirUpstream is the remote member's upstream: has answers the probe of a path, Served where a fetch then stores the index; probe runs
// before that answer. refused are the names the member's delivery rules do not deliver.
type dirUpstream struct {
	virtual.Remotes
	s       *dirNameServer
	has     map[string]virtual.ProbeOutcome
	retry   map[string]time.Duration
	refused map[string]bool
	probe   func(ctx context.Context) error
	fetch   error
	// forbids are the paths answered 403, those in once at the first request alone; why is the reason of the other undetermined answers, late
	// unless set; took is how long an answer takes.
	forbids map[string]bool
	once    map[string]bool
	why     map[string]virtual.Why
	took    map[string]time.Duration
	// index is the path of an index the remote stores, "" for none; indexNames are the names it was asked for by.
	index      string
	indexNames []string
	// unseen says that the format's rows do not hold what a fetch stored.
	unseen bool
	// states say how a stored index stands, by its path; one without is current and was confirmed an hour ago. renew answers the renewal of
	// an index of states, nil for one the upstream confirms; renewed are the renewals asked for.
	states  map[string]virtual.IndexState
	renew   func(ctx context.Context, path string) (*virtual.RemoteDoc, error)
	renewed []string
	// askedBy is whom the last fetch or renewal was asked for.
	askedBy authz.AskedBy
	// noPeriod: the remote's period of an index is 0, so none is ever current.
	noPeriod bool

	mu      sync.Mutex
	probed  []virtual.RemoteCall
	fetched []virtual.RemoteCall
	charge  *limits.Charge
}

func (u *dirUpstream) Cached(_ context.Context, c virtual.RemoteCall) (bool, error) {
	if u.refused[c.Package] {
		return false, errs.E(errs.Forbidden, errs.CodeNotAllowedInRepository, "The repository does not deliver this package.")
	}
	return false, nil
}

func (u *dirUpstream) Probe(ctx context.Context, c virtual.RemoteCall) (virtual.ProbeResult, error) {
	u.mu.Lock()
	again := slices.ContainsFunc(u.probed, func(p virtual.RemoteCall) bool { return p.Path == c.Path })
	u.probed = append(u.probed, c)
	u.mu.Unlock()
	if u.probe != nil {
		if err := u.probe(ctx); err != nil {
			return virtual.ProbeResult{}, err
		}
	}
	select {
	case <-time.After(u.took[c.Path]):
	case <-ctx.Done():
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
	}
	r := virtual.ProbeResult{Outcome: u.has[c.Path], RetryAfter: u.retry[c.Path]}
	switch {
	case u.forbids[c.Path] && (!again || !u.once[c.Path]):
		r = virtual.ProbeResult{Outcome: virtual.Undetermined, Refused: true, Why: virtual.WhyFailed}
	case r.Outcome == virtual.Undetermined:
		r.Why = max(u.why[c.Path], virtual.WhyLate)
	}
	return r, nil
}

func (u *dirUpstream) StoredIndex(_ context.Context, _ int64, names []string) (string, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.indexNames = names
	return u.index, u.index != "", nil
}

// IndexStates tells of the indexes of states and of the directories the format's rows hold.
func (u *dirUpstream) IndexStates(_ context.Context, _ repository.Repository, paths []string) (map[string]virtual.IndexState, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := map[string]virtual.IndexState{}
	for _, p := range paths {
		if st, ok := u.states[p]; ok {
			out[p] = st
		} else if u.s != nil && u.s.holds(path.Dir(p)) {
			out[p] = virtual.IndexState{Stored: true, Current: true, Age: time.Hour}
		}
	}
	return out, nil
}

// renewal answers the renewal of a stored index that is due, and says whether the index at p is one.
func (u *dirUpstream) renewal(ctx context.Context, p string) (doc *virtual.RemoteDoc, due bool, err error) {
	u.mu.Lock()
	st, due := u.states[p]
	if due {
		u.renewed = append(u.renewed, p)
	}
	u.mu.Unlock()
	if !due {
		return nil, false, nil
	}
	doc = &virtual.RemoteDoc{}
	if u.renew != nil {
		doc, err = u.renew(ctx, p)
	}
	if err == nil && !doc.Stale {
		u.mu.Lock()
		defer u.mu.Unlock()
		// A period of 0 leaves it due.
		u.states[p] = virtual.IndexState{Stored: st.Stored, Current: !u.noPeriod}
	}
	return doc, true, err
}

func (u *dirUpstream) Metadata(ctx context.Context, c virtual.RemoteCall) (*virtual.RemoteDoc, error) {
	u.mu.Lock()
	u.askedBy = c.AskedBy
	u.mu.Unlock()
	if doc, due, err := u.renewal(ctx, c.Path); due {
		return doc, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fetched, u.charge = append(u.fetched, c), limits.FromContext(ctx)
	if u.fetch != nil {
		return nil, u.fetch
	}
	if !u.unseen {
		u.s.store(path.Dir(c.Path))
	}
	return &virtual.RemoteDoc{}, nil
}

// asked are the files of the directory dir that were asked so far, in order.
func (u *dirUpstream) asked(dir string) []string {
	var out []string
	for _, p := range u.paths() {
		if path.Dir(p) == dir {
			out = append(out, path.Base(p))
		}
	}
	return out
}

// paths are the paths asked so far, in order.
func (u *dirUpstream) paths() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]string, 0, len(u.probed))
	for _, c := range u.probed {
		out = append(out, c.Path)
	}
	return out
}

// dirServers are the name servers over u, which wait 5 s, with a note of their own; offline is the global switch, nil for never.
func dirServers(t *testing.T, u *dirUpstream, offline func() bool) nameServers {
	t.Helper()
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return dirServersOn(u, offline, reg)
}

// dirServersOn are dirServers with their note in reg.
func dirServersOn(u *dirUpstream, offline func() bool, reg *cache.Registry) nameServers {
	n := NewNameServers(nil, u, offline, reg, slog.New(slog.DiscardHandler)).(nameServers)
	n.of, n.indexes = func(formats.ID) formats.NameServer { return u.s }, func(formats.ID) formats.NameIndexer { return u.s }
	n.wait = 5 * time.Second
	return n
}

// dirExposure is a pair of a virtual repository and a remote member whose configuration has the version and the period of a 404.
func dirExposure(t *testing.T, version int64, notFoundSeconds int) virtual.Exposure {
	t.Helper()
	doc := fmt.Sprintf(`{"remote":{"url":"https://upstream.example.org/","cache":{"notFoundTtlSeconds":%d}}}`, notFoundSeconds)
	r, err := repository.Build(7, version, qr("apk-remote"), repository.Remote, "apk", []byte(doc), nil)
	if err != nil {
		t.Fatal(err)
	}
	return virtual.Exposure{Virtual: repository.Repository{Format: "apk", Class: repository.Virtual}, Remote: r}
}

// TestR_REPO_048_AnUnreadDirectoryIsAskedOfTheUpstream: a publish into a directory of which the remote stores no index asks the upstream
// for the directory's indexes in turn; the first that is there is stored by the system, at nobody's charge, and its rows decide; none is
// not served; a doubt, a failed fetch and the end of the wait are undetermined, and a replica without the remote engine asks nobody
// (R-REPO-048). A stored index that the reading finds lost is asked for by the same publish, once. A question without a path asks no
// upstream. The wait is the upstream's alone. Milliseconds on a fake clock, no data.
func TestR_REPO_048_AnUnreadDirectoryIsAskedOfTheUpstream(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	ask := func(ctx context.Context, t *testing.T, u *dirUpstream, path string) (virtual.ProbeResult, error) {
		t.Helper()
		return dirServers(t, u, nil).ServesName(limits.WithCharge(ctx, &limits.Charge{}), virtual.Caller{Publish: path}, dirExposure(t, 1, 600), "mine", virtual.Asking{})
	}
	for name, c := range map[string]struct {
		has             map[string]virtual.ProbeOutcome
		lists           bool
		fetch           error
		want            virtual.ProbeOutcome
		probed, fetched int
	}{
		"the first index lists the name":     {map[string]virtual.ProbeOutcome{"d/v2": served, "d/v3": served}, true, nil, served, 1, 1},
		"the second index is the upstream's": {map[string]virtual.ProbeOutcome{"d/v2": not, "d/v3": served}, false, nil, not, 2, 1},
		"the upstream lacks the directory":   {map[string]virtual.ProbeOutcome{"d/v2": not, "d/v3": not}, false, nil, not, 2, 0},
		"an answer that says nothing":        {map[string]virtual.ProbeOutcome{"d/v2": open, "d/v3": not}, false, nil, open, 1, 0},
		"an index that does not verify":      {map[string]virtual.ProbeOutcome{"d/v2": served}, true, errors.New("no key verifies it"), open, 1, 1},
	} {
		u := &dirUpstream{s: &dirNameServer{lists: map[string]bool{"d": c.lists}}, has: c.has, fetch: c.fetch}
		pr, err := ask(t.Context(), t, u, "d")
		if err != nil || pr.Outcome != c.want || len(u.probed) != c.probed || len(u.fetched) != c.fetched {
			t.Errorf("%s: %+v %v after the probes %v and %d fetches, want %v after %d and %d", name, pr, err, u.paths(), len(u.fetched), c.want, c.probed, c.fetched)
		}
		if pr.Outcome == open && pr.RetryAfter != nameServersRetry {
			t.Errorf("%s: Retry-After %s, want %s", name, pr.RetryAfter, nameServersRetry)
		}
		for _, p := range u.probed {
			if p.Package != "" {
				t.Errorf("%s: the probe of %s names the package %q: its answer would hold for that name alone", name, p.Path, p.Package)
			}
		}
		for _, f := range u.fetched {
			if !f.MayFill || f.Subject.Name != "mirror" || f.Package != "" || u.charge != nil {
				t.Errorf("%s: the fetch %+v is not the system's own", name, f)
			}
		}
	}
	for name, c := range map[string]struct {
		has  virtual.ProbeOutcome
		want virtual.ProbeOutcome
	}{
		"a stored index the reading finds lost is asked for again":     {served, served},
		"a stored index found lost whose upstream gives no answer":     {open, open},
		"a stored index found lost that the upstream no longer offers": {not, not},
	} {
		t.Run(name, func(t *testing.T) {
			s := &dirNameServer{stored: map[string]bool{"d": true}, lists: map[string]bool{"d": true}}
			s.between = func() { s.stored = nil } // the read that marks the loss
			u := &dirUpstream{s: s, has: map[string]virtual.ProbeOutcome{"d/v2": c.has, "d/v3": not}}
			if pr, err := ask(t.Context(), t, u, "d"); err != nil || pr.Outcome != c.want || !slices.Contains(u.paths(), "d/v2") || len(u.probed) > 2 || len(u.fetched) > 1 {
				t.Errorf("%+v %v after the probes %v and %d fetches, want %v after the set was asked once", pr, err, u.paths(), len(u.fetched), c.want)
			}
		})
	}
	t.Run("a question without a path", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}}
		if pr, err := ask(t.Context(), t, u, ""); err != nil || pr.Outcome != not || len(u.probed) != 0 {
			t.Errorf("%+v %v after %v, want the stored rows' answer and no request", pr, err, u.paths())
		}
	})
	t.Run("a replica without the remote engine", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, probe: func(context.Context) error { return errs.UpstreamElsewhere() }}
		if _, err := ask(t.Context(), t, u, "d"); !errs.IsUpstreamElsewhere(err) {
			t.Errorf("%v, want the error that sends the write to a replica that can ask", err)
		}
	})
	t.Run("the reading of what is stored takes none of the upstream's time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s := &dirNameServer{lists: map[string]bool{"d": true}, between: func() { time.Sleep(4 * time.Second) }}
			u := &dirUpstream{s: s, has: map[string]virtual.ProbeOutcome{"d/v2": served}, took: map[string]time.Duration{"d/v2": 3 * time.Second}}
			start := time.Now()
			if pr, err := ask(t.Context(), t, u, "d"); err != nil || pr.Outcome != served || time.Since(start) != 7*time.Second {
				t.Errorf("%+v %v after %s, want %v after 7s", pr, err, time.Since(start), served)
			}
		})
	})
	t.Run("an upstream that does not answer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := &dirUpstream{s: &dirNameServer{}, probe: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }}
			start := time.Now()
			pr, err := ask(t.Context(), t, u, "d")
			if err != nil || pr.Outcome != open || pr.RetryAfter != nameServersRetry || time.Since(start) != 5*time.Second {
				t.Errorf("%+v %v after %s, want undetermined when the wait ends", pr, err, time.Since(start))
			}
		})
	})
}

// TestR_REPO_048_EverySetAFormatNamesIsAskedOnce: a publish whose format names several unread index sets has each asked of the upstream
// once; a set the upstream lacks is remembered for the remote's period of a 404 and its configuration's version, questions that run at the
// same time share a set's requests, and an index that was fetched and that the rows still lack is undetermined without a wait
// (R-REPO-048). Milliseconds on a fake clock, no data.
func TestR_REPO_048_EverySetAFormatNamesIsAskedOnce(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	ask := func(t *testing.T, n nameServers, x virtual.Exposure, name string, want virtual.ProbeOutcome) virtual.ProbeResult {
		t.Helper()
		pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, name, virtual.Asking{})
		if err != nil || pr.Outcome != want {
			t.Errorf("%s: %+v %v, want %v", name, pr, err, want)
		}
		return pr
	}
	// The upstream has the directory a, lacks b, and has the second index of c, which lists the name when lists is set.
	three := func(lists bool) *dirUpstream {
		return &dirUpstream{
			s:   &dirNameServer{dirs: []string{"b", "c"}, lists: map[string]bool{"c": lists}},
			has: map[string]virtual.ProbeOutcome{"a/v2": served, "b/v2": not, "b/v3": not, "c/v2": not, "c/v3": served},
		}
	}
	t.Run("every set is asked and the rows decide", func(t *testing.T) {
		for lists, want := range map[bool]virtual.ProbeOutcome{true: served, false: not} {
			u := three(lists)
			ask(t, dirServers(t, u, nil), dirExposure(t, 1, 600), "mine", want)
			for dir, files := range map[string][]string{"a": {"v2"}, "b": {"v2", "v3"}, "c": {"v2", "v3"}} {
				if got := u.asked(dir); !slices.Equal(got, files) {
					t.Errorf("lists %v: asked of %s: %v, want %v", lists, dir, got, files)
				}
			}
			if len(u.fetched) != 2 {
				t.Errorf("lists %v: %d fetches, want one of a and one of c", lists, len(u.fetched))
			}
		}
	})
	t.Run("the next name asks nothing", func(t *testing.T) {
		u := three(false)
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		ask(t, n, x, "mine", not)
		before := len(u.probed)
		ask(t, n, x, "another", not)
		if len(u.probed) != before || len(u.fetched) != 2 {
			t.Errorf("the second question asked %v and fetched %d, want no request", u.paths()[before:], len(u.fetched)-2)
		}
	})
	t.Run("a set in doubt leaves the name open and the other sets settled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := three(false)
			u.has["a/v2"], u.has["c/v2"] = open, open
			u.retry = map[string]time.Duration{"a/v2": time.Minute, "c/v2": time.Second}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			for range 2 {
				if pr := ask(t, n, x, "mine", open); pr.RetryAfter != time.Minute {
					t.Errorf("Retry-After %s, want the longest, 1m", pr.RetryAfter)
				}
			}
			for dir, want := range map[string]int{"a": 1, "b": 2, "c": 1} {
				if got := u.asked(dir); len(got) != want {
					t.Errorf("asked of %s: %v, want %d requests in both questions", dir, got, want)
				}
			}
		})
	})
	t.Run("an index that was fetched and that the rows lack", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := three(false)
			u.unseen = true
			start := time.Now()
			if pr := ask(t, dirServers(t, u, nil), dirExposure(t, 1, 600), "mine", open); pr.RetryAfter != nameServersRetry {
				t.Errorf("Retry-After %s, want %s", pr.RetryAfter, nameServersRetry)
			}
			if took := time.Since(start); took != 0 || len(u.asked("a")) != 1 {
				t.Errorf("answered after %s and the probes %v of a, want at once after one", took, u.asked("a"))
			}
		})
	})
	t.Run("a set another publish stores between the two reads", func(t *testing.T) {
		u := three(true)
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		u.s.lists["c"] = false
		ask(t, n, x, "mine", not) // b is remembered as absent
		u.s.stored, u.s.lists["c"] = map[string]bool{"a": true}, true
		u.s.between = func() { u.s.store("c") }
		ask(t, n, x, "another", served)
	})
	t.Run("a name the remote does not deliver", func(t *testing.T) {
		u := three(false)
		u.refused = map[string]bool{"kept-away": true}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		ask(t, n, x, "kept-away", not)
		if len(u.probed) != 0 {
			t.Errorf("asked %v, want no request", u.paths())
		}
		ask(t, n, x, "mine", not)
		if len(u.probed) != 5 {
			t.Errorf("the next name asked %v, want every set", u.paths())
		}
	})
	t.Run("two questions at once share a set's requests", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u, answer := three(false), make(chan struct{})
			u.probe = func(context.Context) error { <-answer; return nil }
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 0)
			var wg sync.WaitGroup
			for _, name := range []string{"mine", "another"} {
				wg.Go(func() { ask(t, n, x, name, not) })
			}
			synctest.Wait()
			close(answer)
			wg.Wait()
			if len(u.probed) != 5 || len(u.fetched) != 2 {
				t.Errorf("asked %v and fetched %d, want each index once and two fetches", u.paths(), len(u.fetched))
			}
		})
	})
	t.Run("the note ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := three(false)
			n := dirServers(t, u, nil)
			for i, c := range []struct {
				after   time.Duration
				version int64
				period  int
				asked   int
			}{
				{0, 1, 600, 1},
				{599 * time.Second, 1, 600, 1},
				{time.Second, 1, 600, 2}, // its period is over
				{0, 2, 0, 3},             // another configuration, which keeps no note
				{0, 2, 0, 4},
			} {
				time.Sleep(c.after)
				ask(t, n, dirExposure(t, c.version, c.period), "mine", not)
				if got := len(u.asked("b")); got != 2*c.asked {
					t.Errorf("question %d: b was asked %d times, want %d", i+1, got/2, c.asked)
				}
			}
		})
	})
	t.Run("a remote that goes offline meanwhile", func(t *testing.T) {
		var offline atomic.Bool
		u := three(false)
		u.probe = func(context.Context) error { offline.Store(true); return nil }
		n, x := dirServers(t, u, offline.Load), dirExposure(t, 1, 600)
		ask(t, n, x, "mine", not)
		offline.Store(false)
		u.probe = nil
		ask(t, n, x, "another", not)
		if got := u.asked("b"); len(got) != 4 {
			t.Errorf("asked of b: %v, want it asked again: an answer while offline is no absence", got)
		}
	})
}

// folderNames is a dirNameServer asked with whole paths: the directory of a question is the path's, and "" and a path of no package file
// name none.
type folderNames struct{ *dirNameServer }

func (f folderNames) in(q formats.NameQuery) (formats.NameQuery, bool) {
	if q.Offline || path.Ext(q.Path) != ".apk" {
		return q, false
	}
	q.Path = path.Dir(q.Path)
	return q, true
}

func (f folderNames) NameIndexes(ctx context.Context, h formats.Host, q formats.NameQuery) ([]formats.IndexSet, error) {
	if q, ok := f.in(q); ok {
		return f.dirNameServer.NameIndexes(ctx, h, q)
	}
	return nil, nil
}

func (f folderNames) ServesName(_ context.Context, _ formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	in, ok := f.in(q)
	a := formats.AnswerOfSets(f.sets(in))
	f.mu.Lock()
	defer f.mu.Unlock()
	for d := range f.stored {
		if f.lists[d+"/"+q.Name] {
			return formats.NameAnswer{Served: true, Known: true}, nil
		}
	}
	a.Known = q.Offline || q.Path == "" || ok && a.Known
	return a, nil
}

// stuckNames is folderNames whose rows are not read before the time ends.
type stuckNames struct{ folderNames }

func (stuckNames) ServesName(ctx context.Context, _ formats.Host, _ formats.NameQuery) (formats.NameAnswer, error) {
	<-ctx.Done()
	return formats.NameAnswer{}, ctx.Err()
}

// TestR_REPO_048_AConfigurationChangeHasTheDirectoriesOfHeldNamesRead: a configuration change has each index set the first files of the
// held names need asked of the upstream once for the pair, at most as many as it may, and the rows then decide each name; a set that is not
// settled leaves the names that need it open, late where the set was waited for or is held in doubt; a name the reading does not reach in
// time is late for such a set alone, and else unread; a time that has passed, an offline
// remote, a name without a package file and a name the member does not deliver ask nothing (Q-REPO-8360). Milliseconds on a fake clock, no
// data.
func TestR_REPO_048_AConfigurationChangeHasTheDirectoriesOfHeldNamesRead(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	late, unread := virtual.HeldAnswer{Outcome: open, Why: virtual.WhyLate}, virtual.HeldAnswer{Outcome: open, Unread: true}
	// The upstream has a and c, lacks b; a lists a-7, c lists b-3. Every publish has to have read c as well.
	upstream := func() *dirUpstream {
		return &dirUpstream{
			s:   &dirNameServer{dirs: []string{"c"}, lists: map[string]bool{"a/a-7": true, "c/b-3": true}},
			has: map[string]virtual.ProbeOutcome{"a/v2": served, "b/v2": not, "b/v3": not, "c/v2": served},
		}
	}
	names := func(paths ...string) []virtual.HeldName {
		var out []virtual.HeldName
		for _, p := range paths {
			out = append(out, virtual.HeldName{Name: path.Base(p), Path: p + "-1.0-r0.apk"})
		}
		return out
	}
	servers := func(t *testing.T, u *dirUpstream, offline func() bool) nameServers {
		n := dirServers(t, u, offline)
		n.of = func(formats.ID) formats.NameServer { return folderNames{u.s} }
		n.indexes = func(formats.ID) formats.NameIndexer { return folderNames{u.s} }
		return n
	}
	// ask asks for the names with 10 s and at most most sets, and holds the sets wanted, the requests made and the answers.
	ask := func(t *testing.T, n nameServers, u *dirUpstream, x virtual.Exposure, held []virtual.HeldName, most int, wait time.Duration, sets, probes int, want ...virtual.HeldAnswer) {
		t.Helper()
		before := len(u.paths())
		q := n.Held(t.Context(), virtual.Caller{}, x, held)
		if q.Sets() != sets || len(u.paths()) != before {
			t.Errorf("%d sets wanted and %d requests before the asking, want %d and none", q.Sets(), len(u.paths())-before, sets)
		}
		if got := q.Ask(t.Context(), most, time.Now().Add(wait)); !slices.Equal(got, want) {
			t.Errorf("%v, want %v", got, want)
		}
		if got := u.paths()[before:]; len(got) != probes {
			t.Errorf("asked %v, want %d requests", got, probes)
		}
	}
	of := func(o virtual.ProbeOutcome) virtual.HeldAnswer { return virtual.HeldAnswer{Outcome: o} }
	run := func(name string, f func(t *testing.T)) {
		t.Run(name, func(t *testing.T) { synctest.Test(t, f) })
	}

	run("forty names in two directories", func(t *testing.T) {
		u, paths, want := upstream(), []string{}, []virtual.HeldAnswer{}
		for i := range 20 {
			paths = append(paths, fmt.Sprintf("a/a-%d", i), fmt.Sprintf("b/b-%d", i))
			a, b := of(not), of(not)
			if i == 7 {
				a = of(served)
			}
			if i == 3 {
				b = of(served)
			}
			want = append(want, a, b)
		}
		ask(t, servers(t, u, nil), u, dirExposure(t, 1, 0), names(paths...), 50, 10*time.Second, 3, 4, want...)
		if len(u.fetched) != 2 || u.charge != nil || u.fetched[0].Subject.Name != "mirror" {
			t.Errorf("the fetches %+v, want the system's own, of a and of c", u.fetched)
		}
	})
	run("a directory that is not settled", func(t *testing.T) {
		u := upstream()
		u.has["a/v2"] = open
		n, x := servers(t, u, nil), dirExposure(t, 1, 600)
		ask(t, n, u, x, names("a/a-1", "b/b-1", "b/b-3"), 50, 10*time.Second, 3, 4, late, of(not), of(served))
		ask(t, n, u, x, names("a/a-1", "b/b-1"), 50, 10*time.Second, 0, 0, late, of(not)) // held in doubt
	})
	run("a directory the upstream refuses", func(t *testing.T) {
		failed, u := virtual.HeldAnswer{Outcome: open, Why: virtual.WhyFailed}, upstream()
		u.s.dirs, u.forbids = nil, map[string]bool{"a/v2": true, "a/v3": true}
		n, x := servers(t, u, nil), dirExposure(t, 1, 600)
		ask(t, n, u, x, names("a/a-1", "b/b-1"), 50, 10*time.Second, 2, 4, failed, of(not)) // no index was read, none is stored
		ask(t, n, u, x, names("a/a-1", "b/b-1"), 50, 10*time.Second, 0, 0, failed, of(not)) // the hold keeps the reason
		time.Sleep(nameServersRetry)
		u.index = "c/v2"
		ask(t, n, u, x, names("a/a-1"), 50, 10*time.Second, 1, 4, of(not))
	})
	run("a directory whose proof is out", func(t *testing.T) {
		u := upstream()
		u.s.dirs, u.forbids, u.index = nil, map[string]bool{"a/v2": true, "a/v3": true}, "c/v2"
		u.took = map[string]time.Duration{"c/v2": 2 * time.Second}
		n, x := servers(t, u, nil), dirExposure(t, 1, 600)
		first := make(chan []virtual.HeldAnswer)
		go func() {
			first <- n.Held(t.Context(), virtual.Caller{}, x, names("a/a-1")).Ask(t.Context(), 50, time.Now().Add(10*time.Second))
		}()
		time.Sleep(time.Second)
		ask(t, n, u, x, names("a/a-1"), 50, 10*time.Second, 1, 3, of(not)) // the proofs of both, and no index of a before them
		if got := <-first; !slices.Equal(got, []virtual.HeldAnswer{of(not)}) {
			t.Errorf("the change that asked first got %v", got)
		}
	})
	run("one directory late and one refused", func(t *testing.T) {
		u := upstream()
		u.s.dirs, u.has["b/v2"], u.why = []string{"a", "b"}, open, map[string]virtual.Why{"a/v2": virtual.WhyFailed}
		u.has["a/v2"] = open
		ask(t, servers(t, u, nil), u, dirExposure(t, 1, 600), names("a/a-1"), 50, 10*time.Second, 2, 2, virtual.HeldAnswer{Outcome: open, Why: virtual.WhyFailed})
	})
	run("a directory without an answer until the end", func(t *testing.T) {
		u := upstream()
		u.has["a/v2"], u.s.stored = open, map[string]bool{"c": true}
		u.probe = func(ctx context.Context) error {
			if ps := u.paths(); ps[len(ps)-1] != "a/v2" {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		n, x, start := servers(t, u, nil), dirExposure(t, 1, 600), time.Now()
		ask(t, n, u, x, names("b/b-1", "a/a-1"), 1, 10*time.Second, 2, 2, of(not), of(open))
		ask(t, n, u, x, names("b/b-1", "a/a-1"), 1, 10*time.Second, 1, 1, of(not), late)
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("answered after %s, want within the 10 s", took)
		}
	})
	run("fewer sets than the names need", func(t *testing.T) {
		u := upstream()
		u.s.dirs = nil
		ask(t, servers(t, u, nil), u, dirExposure(t, 1, 600), names("a/a-1", "b/b-1", "c/c-1"), 1, 10*time.Second, 3, 1, of(not), of(open), of(open))
	})
	run("a time that has passed", func(t *testing.T) {
		u := upstream()
		n, x := servers(t, u, nil), dirExposure(t, 1, 600)
		ask(t, n, u, x, names("a/a-1"), 50, 0, 2, 0, unread)
		ask(t, n, u, x, names("a/a-1"), 50, 10*time.Second, 2, 2, of(not)) // nothing was held
	})
	run("a reading the time does not reach the end of", func(t *testing.T) {
		u := upstream()
		u.has["a/v2"] = open
		n, x := servers(t, u, nil), dirExposure(t, 1, 600)
		n.of = func(formats.ID) formats.NameServer { return stuckNames{folderNames{u.s}} }
		ask(t, n, u, x, names("a/a-1", "b/b-1", "b/b-3"), 50, 10*time.Second, 3, 4, late, unread, unread)
	})
	run("an offline remote", func(t *testing.T) {
		u := upstream()
		ask(t, servers(t, u, func() bool { return true }), u, dirExposure(t, 1, 600), append(names("a/a-1"), virtual.HeldName{Name: "none"}), 50, 10*time.Second, 0, 0, of(not), of(not))
	})
	run("a name without a package file", func(t *testing.T) {
		u := upstream()
		u.s.stored = map[string]bool{"a": true, "c": true}
		held := []virtual.HeldName{{Name: "none"}, {Name: "a-1", Path: "a/APKINDEX.tar.gz"}, {Name: "a-7"}}
		ask(t, servers(t, u, nil), u, dirExposure(t, 1, 600), held, 50, 10*time.Second, 0, 0, of(open), of(open), of(served))
	})
	run("a name the member does not deliver", func(t *testing.T) {
		u := upstream()
		u.refused, u.s.stored = map[string]bool{"b-3": true}, map[string]bool{"c": false}
		u.s.dirs = nil
		x := dirExposure(t, 1, 600)
		ruled, err := repository.WithRules(x.Remote, remotecuration.OnlyAllowed, nil, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		x.Remote = ruled
		ask(t, servers(t, u, nil), u, x, names("b/b-3", "a/a-1"), 50, 10*time.Second, 1, 1, of(not), of(not))
	})
	run("a replica that contacts no upstream", func(t *testing.T) {
		u := upstream()
		u.s.dirs, u.s.stored = nil, map[string]bool{"b": true}
		u.probe = func(context.Context) error { return errs.UpstreamElsewhere() }
		ask(t, servers(t, u, nil), u, dirExposure(t, 1, 600), names("a/a-1", "b/b-1"), 50, 10*time.Second, 1, 1, of(open), of(not))
	})
}

// offlineSeen is a format's NameServer that records whether the question named the remote offline.
type offlineSeen struct{ offline []bool }

func (s *offlineSeen) ServesName(_ context.Context, _ formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	s.offline = append(s.offline, q.Offline)
	return formats.NameAnswer{Known: true}, nil
}

// TestR_REPO_048_TheQuestionSaysWhetherTheRemoteIsOffline: the question to a format's NameServer names the remote offline in its own
// offline mode and while the global switch is on, and online otherwise, as the remote engine decides it (R-REPO-048 step 3, R-REPO-030,
// R-REPO-031, Q-ARCH-1470). Microseconds, no data.
func TestR_REPO_048_TheQuestionSaysWhetherTheRemoteIsOffline(t *testing.T) {
	remote := func(mode string) repository.Repository {
		doc := `{"remote":{"url":"https://upstream.example.org/","availability":{"mode":"` + mode + `"}}}`
		repo, err := repository.Build(7, 1, qr("cran-remote"), repository.Remote, "cran", []byte(doc), nil)
		if err != nil {
			t.Fatal(err)
		}
		return repo
	}
	global := false
	s := &offlineSeen{}
	n := rowServers(s, time.Second)
	n.globalOffline = func() bool { return global }
	virt := repository.Repository{Format: "cran", Class: repository.Virtual}
	for _, c := range []struct {
		mode   string
		global bool
	}{{repository.AvailabilityOnline, false}, {repository.AvailabilityOffline, false}, {repository.AvailabilityOnline, true}} {
		global = c.global
		if _, err := n.ServesName(t.Context(), virtual.Caller{}, virtual.Exposure{Virtual: virt, Remote: remote(c.mode)}, "acmehello", virtual.Asking{}); err != nil {
			t.Fatal(err)
		}
	}
	if want := []bool{false, true, true}; !slices.Equal(s.offline, want) {
		t.Errorf("offline %v, want %v (online, its own mode, the global switch)", s.offline, want)
	}
}

// querySeen is a format's NameServer that records the questions it is asked.
type querySeen struct{ asked []formats.NameQuery }

func (s *querySeen) ServesName(_ context.Context, _ formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	s.asked = append(s.asked, q)
	return formats.NameAnswer{Known: true}, nil
}

// TestR_REPO_048_TheQuestionCarriesTheRemotesSettingsAndUpstream: the question to a format's NameServer carries the remote's own member of
// its format and its upstream's address, from which a format reads the directories the remote names, and neither for a remote that has
// none (R-REPO-048, ADR-946). Microseconds, no data.
func TestR_REPO_048_TheQuestionCarriesTheRemotesSettingsAndUpstream(t *testing.T) {
	const upstream, settings = "https://upstream.example.org/", `{"directories":["v3.25/main/x86_64"]}`
	configured, err := repository.Build(7, 1, qr("apk-remote"), repository.Remote, "apk", []byte(`{"remote":{"url":"`+upstream+`"},"apk":`+settings+`}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		remote             repository.Repository
		settings, upstream string
	}{
		"a remote with settings":      {configured, settings, upstream},
		"a repository without either": {repository.Repository{Format: "apk", Class: repository.Remote}, "", ""},
	} {
		s := &querySeen{}
		n := rowServers(s, time.Second)
		virt := repository.Repository{Format: "apk", Class: repository.Virtual, Config: []byte(`{"apk":{"of":"the virtual repository"}}`)}
		if _, err := n.ServesName(t.Context(), virtual.Caller{}, virtual.Exposure{Virtual: virt, Remote: c.remote}, "mine", virtual.Asking{}); err != nil {
			t.Fatal(err)
		}
		if len(s.asked) != 1 || string(s.asked[0].RemoteSettings) != c.settings || s.asked[0].Upstream != c.upstream {
			t.Errorf("%s: the questions %+v, want one with the settings %q and the upstream %q", what, s.asked, c.settings, c.upstream)
		}
	}
}

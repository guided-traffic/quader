package deb

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/observability"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// reparsePort is the twin with a parse the test drives, of one index: QueueParses counts its calls and, with listed set, lists the files'
// rows after the delay, as the job deb-remote-parse would; FileParses reports the index's parse as running until then, or forever with
// stuck. The first fails parses fail after the delay and wait for their retry, listing nothing, until retryDue runs the retry.
type reparsePort struct {
	twinPort
	delay  time.Duration
	stuck  bool
	fails  int
	listed []rows.Entry
	calls  atomic.Int32
	runs   atomic.Int32
	mu     sync.Mutex
	state  rows.ParseState
	scopes []rows.FileScope
}

func (p *reparsePort) FileParses(_ context.Context, sc rows.FileScope) ([]rows.IndexParse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scopes = append(p.scopes, sc)
	return []rows.IndexParse{{Dir: "dists/stable", Path: "main/binary-amd64/Packages", State: p.state}}, nil
}

func (p *reparsePort) QueueParses(context.Context, int64, []rows.IndexParse) error {
	p.calls.Add(1)
	p.run()
	return nil
}

// retryDue is the backoff of a parse that waits for its retry passing: the worker runs the retry.
func (p *reparsePort) retryDue() { p.run() }

func (p *reparsePort) run() {
	n := int(p.runs.Add(1))
	p.mu.Lock()
	p.state = rows.ParseRuns
	p.mu.Unlock()
	if p.stuck {
		return
	}
	time.AfterFunc(p.delay, func() {
		end := rows.ParseRetries
		if n > p.fails {
			for _, e := range p.listed {
				p.twinStore.listed(e)
			}
			end = rows.ParseEnded
		}
		p.mu.Lock()
		p.state = end
		p.mu.Unlock()
	})
}

// TestR_DEB_022_AFileWhoseIndexRowsAreGoneWaitsForTheParseOfItsIndexes: a package file no parsed row lists, as after the cache cleanup took
// its index's rows (storage.md Q-STOR-788), queues the parse of the indexes that could list it before the gate answers (Q-DEB-160): the
// rows the parse writes are the digest the fill is verified against; several fills of one scope wait on one parse; a parse that does not
// end within the bound answers as before, no digest; a scope whose parse ended without the file's row is not parsed again within the
// remote's not-found period (Q-DEB-163), nor one whose parse ended with it, but one whose parse failed and waits for its retry is neither
// waited for, queued again, nor remembered; a file whose policy compares nothing and a view of the cache queue nothing. Unit tier against the twin, no
// data, about 1.5 s (the bound is lowered to 100 ms).
func TestR_DEB_022_AFileWhoseIndexRowsAreGoneWaitsForTheParseOfItsIndexes(t *testing.T) {
	ctx := context.Background()
	const file = "pool/main/h/hello/hello_1.0_amd64.deb"
	entry := func(p string, b byte) rows.Entry {
		return rows.Entry{Path: p, SHA256: [32]byte{b}, Size: 10, Package: "hello", Version: "1.0"}
	}
	gateFor := func(t *testing.T, port *reparsePort, policy string, notFoundTTL int) (*Format, *formattest.Host) {
		t.Helper()
		f := New()
		f.reparseWait = 100 * time.Millisecond
		h := formattest.NewHost(f, formattest.HostOptions{
			Class: formats.Remote, RemoteURL: "https://deb.example/debian/", Remote: &formattest.MemRemote{}, Resolver: noShadow{},
			Document: map[string]any{
				"integrity": map[string]any{"checksumPolicy": policy}, "cache": map[string]any{"notFoundTtlSeconds": notFoundTTL},
			},
			Data: port,
		})
		return f, h
	}
	gate := func(t *testing.T, port *reparsePort, policy string) (*Format, *formattest.Host) {
		t.Helper()
		return gateFor(t, port, policy, 60)
	}
	ask := func(t *testing.T, f *Format, h *formattest.Host, p string, view bool) formats.Digests {
		t.Helper()
		rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.CacheView = view
		d, _, err := f.Remote().(formats.FactsGate).BeforeArtifactWith(ctx, h, rq, formats.Path{Path: p}, formats.ServeFacts{})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}

	t.Run("R-DEB-022 the parse's rows are the digest", func(t *testing.T) {
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 20 * time.Millisecond, listed: []rows.Entry{entry(file, 7)}}
		f, h := gate(t, port, checksumRequire)
		if d := ask(t, f, h, file, false); len(d.SHA256) != 32 || d.SHA256[0] != 7 {
			t.Fatalf("digests %+v; want the parsed row's", d)
		}
		if want := (rows.FileScope{RepoID: h.Ref().ID, Component: "main", Architecture: "amd64"}); port.scopes[0] != want {
			t.Errorf("scope %+v, want %+v", port.scopes[0], want)
		}
	})
	t.Run("R-DEB-022 several fills of one scope wait on one parse", func(t *testing.T) {
		files := []string{file, "pool/main/w/world/world_2.0_amd64.deb", "pool/main/a/again/again_3_amd64.deb"}
		var listed []rows.Entry
		for i, p := range files {
			listed = append(listed, entry(p, byte(i+1)))
		}
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 30 * time.Millisecond, listed: listed}
		f, h := gate(t, port, checksumVerifyIfAvailable)
		var wg sync.WaitGroup
		got := make([]formats.Digests, len(files))
		for i, p := range files {
			wg.Go(func() { got[i] = ask(t, f, h, p, false) })
		}
		wg.Wait()
		for i, d := range got {
			if len(d.SHA256) != 32 || d.SHA256[0] != byte(i+1) {
				t.Errorf("%s: digests %+v", files[i], d)
			}
		}
		if n := port.calls.Load(); n != 1 {
			t.Errorf("QueueParses ran %d times, want once", n)
		}
	})
	t.Run("R-DEB-022 a parse that does not end within the bound answers as before", func(t *testing.T) {
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, stuck: true}
		f, h := gate(t, port, checksumRequire)
		start := time.Now()
		if d := ask(t, f, h, file, false); d.SHA256 != nil {
			t.Fatalf("digests %+v; want none", d)
		}
		if took := time.Since(start); took < 100*time.Millisecond || took > 2*time.Second {
			t.Errorf("the gate answered after %v; want the bound of 100 ms", took)
		}
	})
	t.Run("R-DEB-022 a scope whose parse ended without the file's row is parsed again only after the not-found period", func(t *testing.T) {
		// The parse ends and lists nothing, as for a release no key verifies or an index the upstream lacks (Q-DEB-163).
		for _, c := range []struct {
			notFoundTTL int
			want        int32
		}{{60, 1}, {0, 3}} {
			port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond}
			f, h := gateFor(t, port, checksumRequire, c.notFoundTTL)
			for _, p := range []string{file, file, "pool/main/w/world/world_2.0_amd64.deb"} {
				if d := ask(t, f, h, p, false); d.SHA256 != nil {
					t.Fatalf("%s: digests %+v; want none", p, d)
				}
			}
			if n := port.calls.Load(); n != c.want {
				t.Errorf("not-found period %d s: QueueParses ran %d times for three fills of one scope, want %d", c.notFoundTTL, n, c.want)
			}
		}
		// Another scope is parsed whatever the first one's memory says.
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond}
		f, h := gate(t, port, checksumRequire)
		ask(t, f, h, file, false)
		ask(t, f, h, "pool/main/h/hello/hello_1.0_arm64.deb", false)
		if n := port.calls.Load(); n != 2 {
			t.Errorf("QueueParses ran %d times for two scopes, want 2", n)
		}
	})
	t.Run("R-DEB-022 a parse that waits for its retry is neither waited for, queued again, nor remembered", func(t *testing.T) {
		// The first parse fails, as for an upstream that answered 503 once, and waits for its retry (Q-DEB-161, Q-DEB-163).
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond, fails: 1, listed: []rows.Entry{entry(file, 7)}}
		f, h := gate(t, port, checksumRequire)
		f.reparseWait = 5 * time.Second
		start := time.Now()
		for range 2 {
			if d := ask(t, f, h, file, false); d.SHA256 != nil {
				t.Fatalf("digests %+v while the parse waits for its retry; want none", d)
			}
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("the gate answered after %v; a parse that waits for its retry is not waited for", took)
		}
		if n := port.calls.Load(); n != 1 {
			t.Fatalf("QueueParses ran %d times, want once: the second fill leaves the retry to its backoff", n)
		}
		// The backoff passes and the retry runs: the next fill of the scope waits for it, as the scope was not remembered. The retry
		// takes long enough that the fill meets it running on a loaded runner too: a fill that came after its end would find the row
		// and wait for nothing, so the scope would not be remembered (chain 51's unit job met that with the 10 ms of the first parse).
		port.delay = 500 * time.Millisecond
		port.retryDue()
		if d := ask(t, f, h, file, false); len(d.SHA256) != 32 || d.SHA256[0] != 7 {
			t.Fatalf("digests %+v after the retry; want the parsed row's", d)
		}
		// The retry ran to its end, so the scope is remembered: another file of it asks nothing.
		asked := len(port.scopes)
		ask(t, f, h, "pool/main/w/world/world_2.0_amd64.deb", false)
		if n := port.calls.Load(); n != 1 || len(port.scopes) != asked {
			t.Errorf("QueueParses ran %d times, the parses were asked for %d times more; want once and none", n, len(port.scopes)-asked)
		}
	})
	t.Run("R-DEB-022 the memory of the parses is the replica's", func(t *testing.T) {
		// One process, two installations whose repositories have the same id (1), as the integration tests build them one after
		// another: the second replica's gate parses although the first one remembers the scope (Q-DEB-163).
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond}
		f, first := gate(t, port, checksumRequire)
		second := formattest.NewHost(f, formattest.HostOptions{
			Class: formats.Remote, RemoteURL: "https://deb.example/debian/", Remote: &formattest.MemRemote{}, Resolver: noShadow{},
			Document: map[string]any{
				"integrity": map[string]any{"checksumPolicy": checksumRequire}, "cache": map[string]any{"notFoundTtlSeconds": 60},
			},
			Data: port,
		})
		if first.Ref().ID != second.Ref().ID {
			t.Fatalf("repository ids %d and %d; the case needs one id", first.Ref().ID, second.Ref().ID)
		}
		ask(t, f, first, file, false)
		ask(t, f, first, file, false)
		ask(t, f, second, file, false)
		if n := port.calls.Load(); n != 2 {
			t.Errorf("QueueParses ran %d times for one scope of two replicas, want once each", n)
		}
	})
	t.Run("R-DEB-022 nothing to compare and a view of the cache queue nothing", func(t *testing.T) {
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, stuck: true}
		f, h := gate(t, port, "pass-through")
		ask(t, f, h, file, false)
		f, h = gate(t, port, checksumRequire)
		ask(t, f, h, file, true)
		ask(t, f, h, "pool/main/h/hello/hello_1.0.dsc", false)
		if n := port.calls.Load(); n != 0 {
			t.Errorf("QueueParses ran %d times, want never", n)
		}
	})
}

// TestR_DEB_022_ARequestThatMayNotAskTheUpstreamQueuesNoParse: the gate of a package file no row lists queues the parse of its indexes and
// waits for it only when the request may make the remote ask its upstream (Q-DEB-160); one that may not is answered at once, without a
// digest, whether the policy or the delivery rules need the rows, and so is one of an offline remote, offline by its own mode or the
// installation's, which waits for no parse (R-DEB-023). An unverified fill is counted for a request that fills the file, and
// not for one that may not nor for a read of the stored file. Unit tier against the twin, no data, about 0.3 s.
func TestR_DEB_022_ARequestThatMayNotAskTheUpstreamQueuesNoParse(t *testing.T) {
	ctx := context.Background()
	const file = "pool/main/h/hello/hello_1.0_amd64.deb"
	block := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "other", Effect: rc.Block}}}
	unverified := func(m *observability.Metrics) (n float64) {
		fams, err := m.Registry().Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fams {
			if f.GetName() == "quader_deb_unverified_fills_total" {
				for _, s := range f.GetMetric() {
					n += s.GetCounter().GetValue()
				}
			}
		}
		return n
	}
	for _, c := range []struct {
		name, policy string
		rules        *formattest.DeliveryRules
		mayNot       bool
		stored       bool // the gate is handed the facts read with the stored file
		mode         string
		offline      bool // the installation asks no upstream
		queued       int32
		counted      float64
	}{
		{name: "it may", policy: checksumVerifyIfAvailable, queued: 1, counted: 1},
		{name: "it may not", policy: checksumVerifyIfAvailable, mayNot: true},
		{name: "it may, under require", policy: checksumRequire, queued: 1},
		{name: "it may not, under require", policy: checksumRequire, mayNot: true},
		{name: "it may, under delivery rules", policy: "pass-through", rules: block, queued: 1},
		{name: "it may not, under delivery rules", policy: "pass-through", rules: block, mayNot: true},
		{name: "the file is stored", policy: checksumVerifyIfAvailable, stored: true},
		{name: "the remote is online", policy: checksumVerifyIfAvailable, mode: "online", queued: 1, counted: 1},
		{name: "the remote is offline", policy: checksumVerifyIfAvailable, mode: "offline"},
		{name: "the remote is offline, under require", policy: checksumRequire, mode: "offline"},
		{name: "the remote is offline, under delivery rules", policy: "pass-through", rules: block, mode: "offline"},
		{name: "the installation is offline", policy: checksumVerifyIfAvailable, offline: true},
	} {
		t.Run("R-DEB-022 "+c.name, func(t *testing.T) {
			port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond}
			port.offline = c.offline
			f := New()
			h := formattest.NewHost(f, formattest.HostOptions{
				Class: formats.Remote, RemoteURL: "https://deb.example/debian/", Remote: &formattest.MemRemote{MayNotFill: c.mayNot},
				Resolver: noShadow{}, Delivery: c.rules, Data: port,
				Document: map[string]any{"integrity": map[string]any{"checksumPolicy": c.policy}, "availability": map[string]any{"mode": cmp.Or(c.mode, "online")}},
			})
			met := observability.NewMetrics("web")
			f.replicaOf(h).met = newMetrics(met)
			rq, err := h.NewRequest(ctx, http.MethodGet, file, nil)
			if err != nil {
				t.Fatal(err)
			}
			if c.rules != nil && formats.Delivery(rq) == nil {
				t.Fatal("the remote has no delivery rules; the case needs them")
			}
			p := formats.Path{Path: file}
			var have formats.ServeFacts
			if c.stored {
				have.Key = f.ServeFactsKey(rq.RepoRef(), p)
			}
			d, _, err := f.Remote().(formats.FactsGate).BeforeArtifactWith(ctx, h, rq, p, have)
			if err != nil || d.SHA256 != nil {
				t.Fatalf("digests %+v, %v; want none", d, err)
			}
			if n := port.calls.Load(); n != c.queued {
				t.Errorf("QueueParses ran %d times, want %d", n, c.queued)
			}
			if asked := len(port.scopes); c.queued == 0 && asked != 0 {
				t.Errorf("the gate asked %d times where the parses stand, want never", asked)
			}
			if n := unverified(met); n != c.counted {
				t.Errorf("%v unverified fills counted, want %v", n, c.counted)
			}
		})
	}
}

// queuePort is the twin with the queue of deb-remote-parse on a clock the test sets, against an upstream that keeps failing. An index has
// at most one job. QueueParses creates the job of an index that has none, which the worker takes at once and whose attempt fails, so it
// waits for its retry 2^attempt s later; for a job that waits for its retry it moves the retry to now, as the coalescing enqueue does
// (Q-ARCH-384), and counts the move. FileParses first runs, as the worker would, every job whose retry is due on the clock.
type queuePort struct {
	twinPort
	mu     sync.Mutex
	now    time.Time
	dirs   []string
	jobs   map[string]*queuedParse
	queued []string
	moves  int
}

type queuedParse struct {
	attempt int
	runAt   time.Time
}

func (p *queuePort) fail(j *queuedParse) {
	j.attempt++
	j.runAt = p.now.Add(time.Duration(1<<j.attempt) * time.Second)
}

func (p *queuePort) FileParses(context.Context, rows.FileScope) ([]rows.IndexParse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []rows.IndexParse
	for _, dir := range p.dirs {
		st := rows.ParseEnded
		if j := p.jobs[dir]; j != nil && j.attempt < 5 {
			if !j.runAt.After(p.now) {
				p.fail(j)
			}
			if j.attempt < 5 {
				st = rows.ParseRetries
			}
		}
		out = append(out, rows.IndexParse{Dir: dir, Path: "main/binary-amd64/Packages", State: st})
	}
	return out, nil
}

func (p *queuePort) QueueParses(_ context.Context, _ int64, list []rows.IndexParse) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, ip := range list {
		p.queued = append(p.queued, ip.Dir)
		switch j := p.jobs[ip.Dir]; {
		case j == nil || j.attempt >= 5:
			j = &queuedParse{}
			p.jobs[ip.Dir] = j
			p.fail(j)
		case j.runAt.After(p.now):
			j.runAt = p.now
			p.moves++
		}
	}
	return nil
}

// TestR_DEB_022_AFillLeavesAParseThatWaitsForItsRetryToItsBackoff: while the upstream keeps failing, five fills of a package file of one
// scope queue its index's parse once and move its retry never; the retry runs on its backoff, not per fill; an index of the scope that
// has no parse yet is queued beside a retry that waits, and the retry keeps its run time (Q-DEB-163). Unit tier against the twin, a
// clock the test sets, no data, about 0.1 s (two polls of the gate's first 50 ms).
func TestR_DEB_022_AFillLeavesAParseThatWaitsForItsRetryToItsBackoff(t *testing.T) {
	ctx := context.Background()
	const file = "pool/main/h/hello/hello_1.0_amd64.deb"
	port := &queuePort{
		twinPort: twinPort{twinStore: newTwin()}, now: time.Unix(1_800_000_000, 0), dirs: []string{"dists/stable"},
		jobs: map[string]*queuedParse{},
	}
	f := New()
	h := formattest.NewHost(f, formattest.HostOptions{
		Class: formats.Remote, RemoteURL: "https://deb.example/debian/", Remote: &formattest.MemRemote{}, Resolver: noShadow{},
		Document: map[string]any{
			"integrity": map[string]any{"checksumPolicy": checksumRequire}, "cache": map[string]any{"notFoundTtlSeconds": 3600},
		},
		Data: port,
	})
	fill := func() {
		t.Helper()
		rq, err := h.NewRequest(ctx, http.MethodGet, file, nil)
		if err != nil {
			t.Fatal(err)
		}
		d, _, err := f.Remote().(formats.FactsGate).BeforeArtifactWith(ctx, h, rq, formats.Path{Path: file}, formats.ServeFacts{})
		if err != nil || d.SHA256 != nil {
			t.Fatalf("digests %+v, %v; want none from an upstream that fails", d, err)
		}
	}
	stable := func() queuedParse {
		port.mu.Lock()
		defer port.mu.Unlock()
		return *port.jobs["dists/stable"]
	}

	for range 5 {
		fill()
	}
	first := stable()
	if len(port.queued) != 1 || port.moves != 0 || first.attempt != 1 {
		t.Fatalf("five fills: queued %v, %d moves, %d attempts; want the parse queued once, its retry never moved, one attempt",
			port.queued, port.moves, first.attempt)
	}

	// The backoff passes: the worker runs the retry, which fails again; the fill queues nothing.
	port.mu.Lock()
	port.now = first.runAt
	port.mu.Unlock()
	fill()
	second := stable()
	if len(port.queued) != 1 || port.moves != 0 || second.attempt != 2 {
		t.Fatalf("after the backoff: queued %v, %d moves, %d attempts; want the retry run by its backoff and nothing queued",
			port.queued, port.moves, second.attempt)
	}

	// A second release directory of the scope has an index without a parse: the fill queues that one and leaves the retry alone.
	port.mu.Lock()
	port.dirs = append(port.dirs, "dists/stable-updates")
	port.mu.Unlock()
	fill()
	if want := []string{"dists/stable", "dists/stable-updates"}; !slices.Equal(port.queued, want) || port.moves != 0 || stable() != second {
		t.Fatalf("a new index beside a retry: queued %v, %d moves, retry %+v; want %v queued, no move, the retry %+v",
			port.queued, port.moves, stable(), want, second)
	}
}

// TestR_DEB_022_APackageFilesPathNamesTheIndexesThatListIt: the component and the architecture a pool path names, the debian-installer
// section of a .udeb, a flat repository's file, the files of another Quader, whose paths name no component, and those that name no
// binary package (Q-DEB-160). Unit, microseconds.
func TestR_DEB_022_APackageFilesPathNamesTheIndexesThatListIt(t *testing.T) {
	for p, want := range map[string]rows.FileScope{
		"pool/main/h/hello/hello_1.0_amd64.deb":                     {RepoID: 3, Component: "main", Architecture: "amd64"},
		"pool/contrib/t/tool/tool_2:1.0_all.deb":                    {RepoID: 3, AnyComponent: true, Architecture: "all"},
		"pool/contrib/t/tool/tool_1.0_all.deb":                      {RepoID: 3, Component: "contrib", Architecture: "all"},
		"pool/updates/main/o/ssl/ssl_3.0_arm64.deb":                 {RepoID: 3, Component: "updates/main", Architecture: "arm64"},
		"pool/main/d/di/di-utils_1.2_amd64.udeb":                    {RepoID: 3, Component: "main/debian-installer", Architecture: "amd64"},
		"pool/main/h/hello/hello-dbgsym_1.0_amd64.ddeb":             {RepoID: 3, Component: "main", Architecture: "amd64"},
		"hello_1.0_amd64.deb":                                       {RepoID: 3, Architecture: "amd64"},
		"binary/hello_1.0_i386.deb":                                 {RepoID: 3, Architecture: "i386"},
		"pool/h/hello/hello_1.0_amd64.deb":                          {RepoID: 3, AnyComponent: true, Architecture: "amd64"},
		"pool/main/h/hello/hello_1.0.dsc":                           {},
		"pool/main/h/hello/hello_1.0.orig.tar.gz":                   {},
		"pool/main/h/hello/hello.deb":                               {RepoID: 3, AnyComponent: true},
		"pool/main/hello-1.0-amd64.deb":                             {RepoID: 3, AnyComponent: true, Architecture: "amd64"},
		"binary/Hello_1.0-ALL.deb":                                  {RepoID: 3, AnyComponent: true, Architecture: "all"},
		"binary/install.deb":                                        {RepoID: 3, AnyComponent: true},
		"dists/edge/pool/stable/amd64/a_1.0_amd64.deb":              {RepoID: 3, AnyComponent: true, Architecture: "amd64"},
		"members/0123456789abcdef/pool/h/hello/hello_1.0_amd64.deb": {RepoID: 3, AnyComponent: true, Architecture: "amd64"},
	} {
		got, ok := fileScopeOf(3, p)
		if ok != (want != rows.FileScope{}) || got != want {
			t.Errorf("%s: %+v, %v; want %+v", p, got, ok, want)
		}
	}
}

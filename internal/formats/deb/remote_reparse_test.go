package deb

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// reparsePort is the twin with a parse the test drives: ParseForFile counts its calls and, with parse set, lists the files' rows after
// the delay, as the job deb-remote-parse would; FileParseState reports the parse as running until then, or forever with stuck. The first
// fails parses fail after the delay and wait for their retry, listing nothing; a later ParseForFile moves the retry to now, as the
// coalescing enqueue does.
type reparsePort struct {
	twinPort
	delay  time.Duration
	stuck  bool
	fails  int
	listed []rows.Entry
	calls  atomic.Int32
	mu     sync.Mutex
	state  rows.ParseState
	scopes []rows.FileScope
}

func (p *reparsePort) ParseForFile(_ context.Context, sc rows.FileScope) (bool, error) {
	n := int(p.calls.Add(1))
	p.mu.Lock()
	p.state = rows.ParseRuns
	p.scopes = append(p.scopes, sc)
	p.mu.Unlock()
	if !p.stuck {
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
	return true, nil
}

func (p *reparsePort) FileParseState(context.Context, rows.FileScope) (rows.ParseState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state, nil
}

// TestR_DEB_022_AFileWhoseIndexRowsAreGoneWaitsForTheParseOfItsIndexes: a package file no parsed row lists, as after the cache cleanup took
// its index's rows (storage.md Q-STOR-788), queues the parse of the indexes that could list it before the gate answers (Q-DEB-160): the
// rows the parse writes are the digest the fill is verified against; several fills of one scope wait on one parse; a parse that does not
// end within the bound answers as before, no digest; a scope whose parse ended without the file's row is not parsed again within the
// remote's not-found period (Q-DEB-163), nor one whose parse ended with it, but one whose parse failed and waits for its retry is neither
// waited for nor remembered; a file whose policy compares nothing and a view of the cache queue nothing. Unit tier against the twin, no
// data, about 0.6 s (the bound is lowered to 100 ms).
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
			t.Errorf("ParseForFile ran %d times, want once", n)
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
				t.Errorf("not-found period %d s: ParseForFile ran %d times for three fills of one scope, want %d", c.notFoundTTL, n, c.want)
			}
		}
		// Another scope is parsed whatever the first one's memory says.
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond}
		f, h := gate(t, port, checksumRequire)
		ask(t, f, h, file, false)
		ask(t, f, h, "pool/main/h/hello/hello_1.0_arm64.deb", false)
		if n := port.calls.Load(); n != 2 {
			t.Errorf("ParseForFile ran %d times for two scopes, want 2", n)
		}
	})
	t.Run("R-DEB-022 a parse that waits for its retry is neither waited for nor remembered", func(t *testing.T) {
		// The first parse fails, as for an upstream that answered 503 once, and waits for its retry (Q-DEB-161, Q-DEB-163).
		port := &reparsePort{twinPort: twinPort{twinStore: newTwin()}, delay: 10 * time.Millisecond, fails: 1, listed: []rows.Entry{entry(file, 7)}}
		f, h := gate(t, port, checksumRequire)
		f.reparseWait = 5 * time.Second
		start := time.Now()
		if d := ask(t, f, h, file, false); d.SHA256 != nil {
			t.Fatalf("digests %+v after the failed parse; want none", d)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("the gate answered after %v; a parse that waits for its retry is not waited for", took)
		}
		// The next fill of the scope queues the retry and waits for it: the scope was not remembered.
		if d := ask(t, f, h, file, false); len(d.SHA256) != 32 || d.SHA256[0] != 7 {
			t.Fatalf("digests %+v after the retry; want the parsed row's", d)
		}
		// The retry ran to its end, so the scope is remembered: another file of it queues nothing.
		ask(t, f, h, "pool/main/w/world/world_2.0_amd64.deb", false)
		if n := port.calls.Load(); n != 2 {
			t.Errorf("ParseForFile ran %d times, want twice: the failed parse and its retry", n)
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
			t.Errorf("ParseForFile ran %d times for one scope of two replicas, want once each", n)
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
			t.Errorf("ParseForFile ran %d times, want never", n)
		}
	})
}

// TestR_DEB_022_APackageFilesPathNamesTheIndexesThatListIt: the component and the architecture a pool path names, the debian-installer
// section of a .udeb, a flat repository's file, and the files that name no binary package (Q-DEB-160). Unit, microseconds.
func TestR_DEB_022_APackageFilesPathNamesTheIndexesThatListIt(t *testing.T) {
	for p, want := range map[string]rows.FileScope{
		"pool/main/h/hello/hello_1.0_amd64.deb":         {RepoID: 3, Component: "main", Architecture: "amd64"},
		"pool/contrib/t/tool/tool_2:1.0_all.deb":        {},
		"pool/contrib/t/tool/tool_1.0_all.deb":          {RepoID: 3, Component: "contrib", Architecture: "all"},
		"pool/updates/main/o/ssl/ssl_3.0_arm64.deb":     {RepoID: 3, Component: "updates/main", Architecture: "arm64"},
		"pool/main/d/di/di-utils_1.2_amd64.udeb":        {RepoID: 3, Component: "main/debian-installer", Architecture: "amd64"},
		"pool/main/h/hello/hello-dbgsym_1.0_amd64.ddeb": {RepoID: 3, Component: "main", Architecture: "amd64"},
		"hello_1.0_amd64.deb":                           {RepoID: 3, Architecture: "amd64"},
		"binary/hello_1.0_i386.deb":                     {RepoID: 3, Architecture: "i386"},
		"pool/main/hello_1.0_amd64.deb":                 {},
		"pool/main/h/hello/hello_1.0.dsc":               {},
		"pool/main/h/hello/hello_1.0.orig.tar.gz":       {},
		"pool/main/h/hello/hello.deb":                   {},
	} {
		got, ok := fileScopeOf(3, p)
		if ok != (want != rows.FileScope{}) || got != want {
			t.Errorf("%s: %+v, %v; want %+v", p, got, ok, want)
		}
	}
}

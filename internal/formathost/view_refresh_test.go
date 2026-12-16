package formathost

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/pypi"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// pageUpstream is the remote's background upstream of a refresh: it notes every document read through it and answers each as the
// upstream does not have it, so a format reads nothing beyond its page. hold, when set, keeps every read until it is closed.
type pageUpstream struct {
	mu   sync.Mutex
	read []string
	hold chan struct{}
}

var _ discover.Upstream = (*pageUpstream)(nil)

func (u *pageUpstream) Base() *url.URL            { return &url.URL{Scheme: "https", Host: "upstream.test"} }
func (u *pageUpstream) Settings() json.RawMessage { return nil }
func (u *pageUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("a refresh sends no GET of its own")
}

func (u *pageUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, errors.New("a refresh fills no artifact")
}

func (u *pageUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	u.mu.Lock()
	u.read = append(u.read, path+"#"+variant)
	hold := u.hold
	u.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	return nil, false, nil
}

func (u *pageUpstream) reads() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.read)
}

// refreshFixture is a replica's refreshes over a page store the test sets: a page is stored and current, stored and past its period, or
// not stored.
type refreshFixture struct {
	v       *viewRefresh
	up      *pageUpstream
	mu      sync.Mutex
	stale   map[string]bool // path#variant -> past its period; absent: not stored
	offline bool
	now     time.Time
}

func newRefreshFixture(rf formats.ViewRefresher, data any) *refreshFixture {
	fx := &refreshFixture{up: &pageUpstream{}, stale: map[string]bool{}, now: time.Unix(1_800_000_000, 0)}
	fx.v = &viewRefresh{
		caps: func(formats.ID) formats.ViewRefresher { return rf },
		state: func(_ context.Context, _ proxy.Remote, path, variant string) (bool, bool, error) {
			fx.mu.Lock()
			defer fx.mu.Unlock()
			stale, stored := fx.stale[path+"#"+variant]
			return stored, !stale, nil
		},
		offline:  func(proxy.Remote) bool { return fx.offline },
		upstream: func(context.Context, int64) (discover.Upstream, error) { return fx.up, nil },
		data:     func(formats.ID) any { return data },
		log:      slog.New(slog.DiscardHandler),
		now: func() time.Time {
			fx.mu.Lock()
			defer fx.mu.Unlock()
			return fx.now
		},
		runs: map[pageKey]time.Time{},
	}
	return fx
}

func (fx *refreshFixture) set(stale bool, pages ...string) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	for _, p := range pages {
		fx.stale[p] = stale
	}
}

func (fx *refreshFixture) pass(d time.Duration) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.now = fx.now.Add(d)
}

func refreshRepo(t *testing.T, class repository.Class, format string) repository.Repository {
	t.Helper()
	doc := `{}`
	if class == repository.Remote {
		doc = `{"remote":{"url":"https://upstream.test/","availability":{"mode":"online"}}}`
	}
	r, err := repository.Build(7, 1, qr(format+"-remote"), class, format, []byte(doc), nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// refreshFormat is one format's case: the package a screen reads, the pages its remote stores of it (path#variant, as the format names
// them) and its data port.
type refreshFormat struct {
	name   string
	format string
	rf     formats.ViewRefresher
	pkg    string
	pages  []string
	data   func() any
}

func refreshFormats() []refreshFormat {
	return []refreshFormat{
		{name: "PyPI: the project's page", format: "pypi", rf: pypiRefresher(), pkg: "six", pages: []string{"simple/six#"}},
		{name: "npm: the package's full document", format: "npm", rf: npmRefresher(), pkg: "@acme/ui", pages: []string{"@acme/ui#full"}},
		{
			name: "NuGet: the registration index and the version list", format: "nuget", rf: nugetRefresher(), pkg: "acme.widgets",
			pages: []string{nuget.RegistrationIndexPath("acme.widgets") + "#doc", "acme.widgets/index.json#doc"},
			// The registration is read as nuget-remote-describe reads it: only for an ID the remote holds a version of.
			data: func() any {
				st := nugettest.New()
				st.Seed(rows.VersionInput{RepoID: 7, VersionID: 1, LowerID: "acme.widgets", DeclaredID: "Acme.Widgets", OriginalVersion: "1.0.0", LowerVersion: "1.0.0", FullVersion: "1.0.0"})
				return st
			},
		},
	}
}

func pypiRefresher() formats.ViewRefresher  { return pypi.New().Remote().(formats.ViewRefresher) }
func npmRefresher() formats.ViewRefresher   { return npm.New().Remote().(formats.ViewRefresher) }
func nugetRefresher() formats.ViewRefresher { return nuget.New().Remote().(formats.ViewRefresher) }

// R-REPO-027, Q-REPO-625 (the owner's "(b) Ansicht lädt nach" for formats/pypi.md H-3698): a screen's read of a package a remote holds
// renews each page the format names that the remote stores past its period, once, through the remote's upstream for background requests,
// and answers at once; a page within its period, or one the remote does not store, is read from nobody. One row per format.
func TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever(t *testing.T) {
	for _, c := range refreshFormats() {
		t.Run(c.name, func(t *testing.T) {
			var data any
			if c.data != nil {
				data = c.data()
			}
			if got := c.rf.ViewPages(c.pkg); len(got) != len(c.pages) {
				t.Fatalf("ViewPages(%s) = %v, want %d pages", c.pkg, got, len(c.pages))
			}
			repo := refreshRepo(t, repository.Remote, c.format)

			fresh := newRefreshFixture(c.rf, data)
			fresh.set(false, c.pages...)
			if fresh.v.refresh(t.Context(), repo, c.pkg) {
				t.Error("a page within its period started a refresh")
			}
			fresh.v.wg.Wait()
			if r := fresh.up.reads(); len(r) != 0 {
				t.Errorf("a page within its period was read through the upstream: %v", r)
			}

			stale := newRefreshFixture(c.rf, data)
			stale.set(true, c.pages...)
			if !stale.v.refresh(t.Context(), repo, c.pkg) {
				t.Error("a page past its period started no refresh")
			}
			stale.v.wg.Wait()
			got := stale.up.reads()
			slices.Sort(got)
			want := slices.Sorted(slices.Values(c.pages))
			if !slices.Equal(got, want) {
				t.Errorf("the refresh read %v through the upstream, want each page once: %v", got, want)
			}

			unstored := newRefreshFixture(c.rf, data)
			if unstored.v.refresh(t.Context(), repo, c.pkg) {
				t.Error("a page the remote does not store started a refresh")
			}
		})
	}
}

// R-REPO-027, Q-REPO-625: the bounds of a screen's refresh. A burst of reads of the same stale page starts one refresh, and every read
// while it runs says so; after it ended the page is not renewed again within the pause; a remote that is offline, a local repository and
// a format without the interface start none.
func TestR_REPO_027_AScreensRefreshIsBounded(t *testing.T) {
	const page = "simple/six#"
	repo := refreshRepo(t, repository.Remote, "pypi")

	t.Run("a burst of reads starts one refresh, and each says it runs", func(t *testing.T) {
		fx := newRefreshFixture(pypiRefresher(), nil)
		fx.set(true, page)
		fx.up.hold = make(chan struct{})
		var wg sync.WaitGroup
		running := make([]bool, 20)
		for i := range running {
			wg.Go(func() { running[i] = fx.v.refresh(t.Context(), repo, "six") })
		}
		wg.Wait()
		close(fx.up.hold)
		fx.v.wg.Wait()
		if r := fx.up.reads(); len(r) != 1 {
			t.Errorf("20 reads of a stale page read it %d times through the upstream, want once: %v", len(r), r)
		}
		for i, r := range running {
			if !r {
				t.Errorf("read %d of the burst did not say that the page is renewed", i)
			}
		}
	})

	t.Run("a page is not renewed again within the pause, and is after it", func(t *testing.T) {
		fx := newRefreshFixture(pypiRefresher(), nil)
		fx.set(true, page) // the upstream did not answer: the page is still past its period
		fx.v.refresh(t.Context(), repo, "six")
		fx.v.wg.Wait()
		if fx.v.refresh(t.Context(), repo, "six") {
			t.Error("a read right after the refresh ended says one runs")
		}
		fx.pass(refreshPause - time.Second)
		fx.v.refresh(t.Context(), repo, "six")
		fx.v.wg.Wait()
		if r := fx.up.reads(); len(r) != 1 {
			t.Errorf("within the pause the page was read %d times, want once: %v", len(r), r)
		}
		fx.pass(time.Second)
		if !fx.v.refresh(t.Context(), repo, "six") {
			t.Error("after the pause a read of the stale page started no refresh")
		}
		fx.v.wg.Wait()
		if r := fx.up.reads(); len(r) != 2 {
			t.Errorf("after the pause the page was read %d times in all, want twice: %v", len(r), r)
		}
	})

	t.Run("an offline remote, a local repository and a format without pages start none", func(t *testing.T) {
		fx := newRefreshFixture(pypiRefresher(), nil)
		fx.set(true, page)
		fx.offline = true
		if fx.v.refresh(t.Context(), repo, "six") {
			t.Error("an offline remote started a refresh")
		}
		fx.offline = false
		if fx.v.refresh(t.Context(), refreshRepo(t, repository.Local, "pypi"), "six") {
			t.Error("a local repository started a refresh")
		}
		none := newRefreshFixture(nil, nil)
		none.set(true, page)
		if none.v.refresh(t.Context(), repo, "six") {
			t.Error("a format without the interface started a refresh")
		}
		fx.v.wg.Wait()
		if r := fx.up.reads(); len(r) != 0 {
			t.Errorf("the upstream was read: %v", r)
		}
	})
}

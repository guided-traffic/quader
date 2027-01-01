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
	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	gomod "github.com/guided-traffic/quader/internal/formats/go"
	"github.com/guided-traffic/quader/internal/formats/helm"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/formats/maven"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/formats/pypi"
	"github.com/guided-traffic/quader/internal/formats/terraform"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// pageUpstream is the remote's background upstream of a refresh: it notes every document read through it and answers each with its
// body in docs, else as the upstream does not have it. hold, when set, keeps every read until it is closed.
type pageUpstream struct {
	mu   sync.Mutex
	read []string
	docs map[string][]byte // path#variant -> body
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
	doc, found := u.docs[path+"#"+variant]
	u.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	return doc, found, nil
}

func (u *pageUpstream) reads() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.read)
}

// refreshFixture is a replica's refreshes over a page store the test sets: a page is stored and current, stored and past its period, or
// not stored. The discovery document of a format that has one is stored and current.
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
		caps:      func(formats.ID) formats.ViewRefresher { return rf },
		discovery: func(formats.ID) (string, string, bool) { return discoveryOf(rf) },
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
	if path, variant, ok := discoveryOf(rf); ok {
		fx.stale[path+"#"+variant] = false
	}
	return fx
}

// discoveryOf names the discovery document of a format's remote adapter, as formats.RemoteCapabilities reads it off.
func discoveryOf(rf formats.ViewRefresher) (path, variant string, ok bool) {
	d, is := rf.(formats.Discoverer)
	if !is {
		return "", "", false
	}
	p, variant, ok := d.DiscoveryDocument()
	return p.Path, variant, ok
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

// refreshFormat is one format's case: the package and the version a screen reads, the pages its remote stores of the package (path#variant,
// as the format names them), those of the version, and its data port.
type refreshFormat struct {
	name         string
	format       string
	rf           formats.ViewRefresher
	pkg, version string
	pages        []string
	versionPages []string
	data         func() any
}

const hfCommit = "0123456789abcdef0123456789abcdef01234567"

func refreshFormats() []refreshFormat {
	return []refreshFormat{
		{name: "PyPI: the project's page", format: "pypi", rf: pypiRefresher(), pkg: "six", version: "1.16.0", pages: []string{"simple/six#"}},
		{name: "npm: the package's full document", format: "npm", rf: npmRefresher(), pkg: "@acme/ui", version: "1.0.0", pages: []string{"@acme/ui#full"}},
		{
			name: "NuGet: the registration index, the version list and a v2 upstream's first page", format: "nuget", rf: nugetRefresher(),
			pkg: "acme.widgets", version: "1.0.0",
			pages: []string{nuget.RegistrationIndexPath("acme.widgets") + "#doc", "acme.widgets/index.json#doc", nuget.V2PagePath("acme.widgets", 0) + "#doc"},
			// The registration is read as nuget-remote-describe reads it: only for an ID the remote holds a version of.
			data: func() any {
				st := nugettest.New()
				st.Seed(rows.VersionInput{RepoID: 7, VersionID: 1, LowerID: "acme.widgets", DeclaredID: "Acme.Widgets", OriginalVersion: "1.0.0", LowerVersion: "1.0.0", FullVersion: "1.0.0"})
				return st
			},
		},
		{
			name: "Ansible: the collection's document and version list, and the version's document", format: "ansible",
			rf: ansible.New().Remote().(formats.ViewRefresher), pkg: "acme.tools", version: "1.0.0",
			pages:        []string{"collections/acme/tools/collection.json#doc", "collections/acme/tools/versions.json#offset=0"},
			versionPages: []string{"collections/acme/tools/1.0.0.json#doc"},
		},
		{
			name: "Go: the module's list and the version's .info", format: "go", rf: gomod.New().Remote().(formats.ViewRefresher),
			pkg: "example.com/acme/mod", version: "v1.2.0",
			pages: []string{"example.com/acme/mod/@v/list#"}, versionPages: []string{"example.com/acme/mod/@v/v1.2.0.info#"},
		},
		{
			name: "Helm: the repository's index", format: "helm", rf: helm.New().Remote().(formats.ViewRefresher), pkg: "nginx",
			version: "1.0.0", pages: []string{"index.yaml#"},
		},
		{
			name: "Hugging Face: the model info and the refs, and the info at the commit", format: "huggingface",
			rf: huggingface.New().Remote().(formats.ViewRefresher), pkg: "acme/tiny", version: hfCommit,
			pages:        []string{huggingface.InfoPath("acme/tiny") + "#", huggingface.RefsPath("acme/tiny") + "#"},
			versionPages: []string{huggingface.RevisionInfoPath("acme/tiny", hfCommit) + "#"},
		},
		{
			name: "Maven: the artifact's maven-metadata.xml", format: "maven", rf: maven.New().Remote().(formats.ViewRefresher),
			pkg: "org.acme:widget", version: "1.0", pages: []string{"org/acme/widget/maven-metadata.xml#"},
		},
		{
			name: "OCI: the tags list and the tag's manifest", format: "oci", rf: oci.New().Remote().(formats.ViewRefresher),
			pkg: "acme/app", version: "1.0", pages: []string{"acme/app/_taglist#"}, versionPages: []string{"acme/app/_tags/1.0#"},
		},
		{
			name: "Ollama: the tag's manifest", format: "ollama", rf: ollama.New().Remote().(formats.ViewRefresher),
			pkg: "acme/tiny", version: "latest", versionPages: []string{"acme/tiny/_tags/latest#"},
		},
		{
			name: "Terraform: the module's version list and the version's download answer", format: "terraform",
			rf: terraform.Format{}.Remote().(formats.ViewRefresher), pkg: "acme/vpc/aws", version: "1.0.0",
			pages: []string{"modules/acme/vpc/aws/versions#"}, versionPages: []string{"modules/acme/vpc/aws/1.0.0/location#"},
		},
		{
			// Three lower-case segments as a module's, but its first is a hostname: what the package is reads off that, not module-first.
			name: "Terraform: a provider's version list, by the hostname of its address", format: "terraform",
			rf: terraform.Format{}.Remote().(formats.ViewRefresher), pkg: "registry.terraform.io/hashicorp/aws", version: "5.0.0",
			pages: []string{"mirror/registry.terraform.io/hashicorp/aws/versions#"},
		},
	}
}

func pypiRefresher() formats.ViewRefresher  { return pypi.New().Remote().(formats.ViewRefresher) }
func npmRefresher() formats.ViewRefresher   { return npm.New().Remote().(formats.ViewRefresher) }
func nugetRefresher() formats.ViewRefresher { return nuget.New().Remote().(formats.ViewRefresher) }

// pageKeys are pages as path#variant.
func pageKeys(pages []formats.PageRef) []string {
	out := make([]string, 0, len(pages))
	for _, p := range pages {
		out = append(out, p.Path.Path+"#"+p.Variant)
	}
	slices.Sort(out)
	return out
}

// R-REPO-027, Q-REPO-625, Q-REPO-627 (the owner's "(b) Ansicht lädt nach" for formats/pypi.md H-3698): a screen's read of a package a
// remote holds renews each page the format names that the remote stores past its period, once, through the remote's upstream for
// background requests, and answers at once; a version's screen adds that version's pages; a page within its period, or one the remote
// does not store, is read from nobody. One row per format with a remote class whose screens show an upstream's state.
func TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever(t *testing.T) {
	for _, c := range refreshFormats() {
		t.Run(c.name, func(t *testing.T) {
			var data any
			if c.data != nil {
				data = c.data()
			}
			all := slices.Sorted(slices.Values(slices.Concat(c.pages, c.versionPages)))
			if got, want := pageKeys(c.rf.ViewPages(c.pkg, "")), slices.Sorted(slices.Values(c.pages)); !slices.Equal(got, want) {
				t.Fatalf("ViewPages(%s) of the package's screen = %v, want %v", c.pkg, got, want)
			}
			if got := pageKeys(c.rf.ViewPages(c.pkg, c.version)); !slices.Equal(got, all) {
				t.Fatalf("ViewPages(%s, %s) of the version's screen = %v, want %v", c.pkg, c.version, got, all)
			}
			repo := refreshRepo(t, repository.Remote, c.format)

			fresh := newRefreshFixture(c.rf, data)
			fresh.set(false, all...)
			if fresh.v.refresh(t.Context(), repo, c.pkg, c.version) {
				t.Error("a page within its period started a refresh")
			}
			fresh.v.wg.Wait()
			if r := fresh.up.reads(); len(r) != 0 {
				t.Errorf("a page within its period was read through the upstream: %v", r)
			}

			stale := newRefreshFixture(c.rf, data)
			stale.set(true, all...)
			if !stale.v.refresh(t.Context(), repo, c.pkg, c.version) {
				t.Error("a page past its period started no refresh")
			}
			stale.v.wg.Wait()
			got := stale.up.reads()
			slices.Sort(got)
			if !slices.Equal(got, all) {
				t.Errorf("the refresh read %v through the upstream, want each page once: %v", got, all)
			}

			unstored := newRefreshFixture(c.rf, data)
			if unstored.v.refresh(t.Context(), repo, c.pkg, c.version) {
				t.Error("a page the remote does not store started a refresh")
			}
			unstored.v.wg.Wait()
			if r := unstored.up.reads(); len(r) != 0 {
				t.Errorf("a page the remote does not store was read through the upstream: %v", r)
			}
		})
	}
}

// R-REPO-027, Q-REPO-626, Q-NUGET-215: a screen's renewal of NuGet's registration index reads the registration pages the index does not
// inline that hold a version the remote holds only where the remote stores them; one that cleanup removed is skipped, not fetched, so a
// screen's read fills nothing the remote does not store.
func TestR_REPO_027_ANuGetRenewalReadsOnlyTheRegistrationPagesTheRemoteStores(t *testing.T) {
	i := slices.IndexFunc(refreshFormats(), func(c refreshFormat) bool { return c.format == "nuget" })
	c := refreshFormats()[i]
	index := nuget.RegistrationIndexPath("acme.widgets") + "#doc"
	page := nuget.RegistrationPagePath("acme.widgets", "1.0.0", "1.0.0") + "#doc"
	repo := refreshRepo(t, repository.Remote, c.format)
	for _, tc := range []struct {
		name   string
		stored bool
		want   []string
	}{
		{name: "a page cleanup removed is not fetched", want: []string{index}},
		{name: "a page the remote stores is renewed", stored: true, want: []string{index, page}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newRefreshFixture(c.rf, c.data())
			fx.set(true, index)
			if tc.stored {
				fx.set(true, page)
			}
			// The index does not inline the page that holds 1.0.0, the version the remote holds.
			fx.up.docs = map[string][]byte{index: []byte(`{"items":[{"@id":"https://feed.test/reg/acme.widgets/page/1.0.0/1.0.0.json","lower":"1.0.0","upper":"1.0.0"}]}`)}
			if !fx.v.refresh(t.Context(), repo, c.pkg, "") {
				t.Fatal("a stale registration index started no refresh")
			}
			fx.v.wg.Wait()
			got := fx.up.reads()
			if !slices.Equal(got, tc.want) {
				t.Errorf("the refresh read %v through the upstream, want %v", got, tc.want)
			}
		})
	}
}

// R-REPO-027, Q-REPO-626: a format whose upstream addressing follows a discovery document resolves it before every other fill; a remote
// that does not store it renews nothing on a screen's read, so the read never fills it.
func TestR_REPO_027_ARemoteThatDoesNotStoreItsDiscoveryDocumentRenewsNothing(t *testing.T) {
	n := 0
	for _, c := range refreshFormats() {
		path, variant, ok := discoveryOf(c.rf)
		if !ok {
			continue
		}
		n++
		t.Run(c.name, func(t *testing.T) {
			var data any
			if c.data != nil {
				data = c.data()
			}
			fx := newRefreshFixture(c.rf, data)
			fx.set(true, slices.Concat(c.pages, c.versionPages)...)
			delete(fx.stale, path+"#"+variant)
			if fx.v.refresh(t.Context(), refreshRepo(t, repository.Remote, c.format), c.pkg, c.version) {
				t.Error("a remote without its discovery document started a refresh")
			}
			fx.v.wg.Wait()
			if r := fx.up.reads(); len(r) != 0 {
				t.Errorf("the upstream was read: %v", r)
			}
		})
	}
	if n != 4 {
		t.Errorf("%d rows of formats with a discovery document, want 4 (Ansible, NuGet, Terraform's module and provider)", n)
	}
}

// R-REPO-027, Q-REPO-627: a name that is no package a remote of the format holds names no page: the Hugging Face remote serves models
// and datasets, no Space or Kernel (formats/huggingface.md R-HF-002, R-HF-040), and a Terraform provider without a hostname is a local
// repository's.
func TestR_REPO_027_ANameNoRemoteHoldsNamesNoPage(t *testing.T) {
	for _, c := range []struct {
		name, pkg string
		rf        formats.ViewRefresher
	}{
		{name: "a Hugging Face Kernel", pkg: "kernels/acme/flash", rf: huggingface.New().Remote().(formats.ViewRefresher)},
		{name: "a Hugging Face Space", pkg: "spaces/acme", rf: huggingface.New().Remote().(formats.ViewRefresher)},
		{name: "a Terraform provider of a local repository", pkg: "hashicorp/aws", rf: terraform.Format{}.Remote().(formats.ViewRefresher)},
	} {
		if got := c.rf.ViewPages(c.pkg, ""); len(got) != 0 {
			t.Errorf("%s (%s) names %v, want none", c.name, c.pkg, pageKeys(got))
		}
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
			wg.Go(func() { running[i] = fx.v.refresh(t.Context(), repo, "six", "") })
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
		fx.v.refresh(t.Context(), repo, "six", "")
		fx.v.wg.Wait()
		if fx.v.refresh(t.Context(), repo, "six", "") {
			t.Error("a read right after the refresh ended says one runs")
		}
		fx.pass(refreshPause - time.Second)
		fx.v.refresh(t.Context(), repo, "six", "")
		fx.v.wg.Wait()
		if r := fx.up.reads(); len(r) != 1 {
			t.Errorf("within the pause the page was read %d times, want once: %v", len(r), r)
		}
		fx.pass(time.Second)
		if !fx.v.refresh(t.Context(), repo, "six", "") {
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
		if fx.v.refresh(t.Context(), repo, "six", "") {
			t.Error("an offline remote started a refresh")
		}
		fx.offline = false
		if fx.v.refresh(t.Context(), refreshRepo(t, repository.Local, "pypi"), "six", "") {
			t.Error("a local repository started a refresh")
		}
		none := newRefreshFixture(nil, nil)
		none.set(true, page)
		if none.v.refresh(t.Context(), repo, "six", "") {
			t.Error("a format without the interface started a refresh")
		}
		fx.v.wg.Wait()
		if r := fx.up.reads(); len(r) != 0 {
			t.Errorf("the upstream was read: %v", r)
		}
	})
}

// holdingRefresher is a format whose page is renewed by page; it names PyPI's page of the package.
type holdingRefresher struct {
	formats.ViewRefresher
	page func(context.Context) error
}

func (h holdingRefresher) RefreshPage(ctx context.Context, _ formats.PageRefresh) error {
	return h.page(ctx)
}

// statingEngine is a remote engine that says a page's state.
type statingEngine struct{ getEngine }

func (*statingEngine) PageState(context.Context, proxy.Remote, string, string) (stored, current bool, err error) {
	return false, false, nil
}
func (*statingEngine) Offline(proxy.Remote) bool { return false }

// TestR_ARCH_005_AScreensRenewalIsChargedWhileItReads (step 4, Q-REPO-625): what the renewal of a page reads counts against the replica's
// memory on a ticket of its own, not on the one of the screen's request, which may have ended; of documents read one after the other one
// counts at a time; the end of the renewal gives everything back. Without room the renewal ends, the page rests for the pause, and the
// screen is answered as before. Unit tier, milliseconds; a charge is a number.
func TestR_ARCH_005_AScreensRenewalIsChargedWhileItReads(t *testing.T) {
	const n, page = 10, "simple/six#"
	repo := refreshRepo(t, repository.Remote, "pypi")
	fixture := func(guard *formattest.WorkLedger, read func(context.Context) error) *refreshFixture {
		fx := newRefreshFixture(holdingRefresher{ViewRefresher: pypiRefresher(), page: read}, nil)
		fx.set(true, page)
		fx.v.detach = func(ctx context.Context) (context.Context, func()) { return workmem.Gather(guard.In(ctx)) }
		return fx
	}
	t.Run("on its own ticket, one document at a time, until it ends", func(t *testing.T) {
		var request, guard formattest.WorkLedger
		var held []int64
		fx := fixture(&guard, func(ctx context.Context) error {
			for range 2 {
				if err := workmem.Take(ctx, func(ctx context.Context) error { return workmem.Hold(ctx, n) }); err != nil {
					return err
				}
				held = append(held, guard.Held)
			}
			err := workmem.Hold(ctx, 1) // what its reader leaves charged
			held = append(held, guard.Held)
			return err
		})
		if !fx.v.refresh(request.In(t.Context()), repo, "six", "") {
			t.Fatal("a stale page started no refresh")
		}
		fx.v.wg.Wait()
		if want := []int64{n, n, n + 1}; !slices.Equal(held, want) {
			t.Errorf("the replica's memory counts %v while the renewal reads, want %v", held, want)
		}
		if request.Charged != 0 || guard.Held != 0 {
			t.Errorf("the screen's request was charged %d and %d stay charged after the renewal, want none", request.Charged, guard.Held)
		}
	})
	t.Run("the ticket is the one the host is given", func(t *testing.T) {
		h := newTestHost(t, &recordingDecider{})
		asked := false
		h.o.Detach = func(ctx context.Context) (context.Context, func()) { asked = true; return ctx, func() {} }
		m, err := NewMirrorHost(h, &statingEngine{})
		if err != nil {
			t.Fatal(err)
		}
		if _, end := m.rf.detach(t.Context()); !asked {
			end()
			t.Error("the renewals of a mirror host do not ask the host's Detach")
		}
	})
	t.Run("without room it ends and the page rests", func(t *testing.T) {
		guard, runs := formattest.WorkLedger{Refuse: true}, 0
		fx := fixture(&guard, func(ctx context.Context) error { runs++; return workmem.Hold(ctx, n) })
		if !fx.v.refresh(t.Context(), repo, "six", "") {
			t.Fatal("a stale page started no refresh")
		}
		fx.v.wg.Wait()
		if fx.v.refresh(t.Context(), repo, "six", "") {
			t.Error("a read right after the refused renewal says one runs")
		}
		fx.v.wg.Wait()
		if runs != 1 || guard.Refused != 1 || guard.Held != 0 {
			t.Errorf("%d renewals, %d charges refused, %d held; want one renewal, refused once, and nothing held", runs, guard.Refused, guard.Held)
		}
	})
}

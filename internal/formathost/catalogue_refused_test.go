package formathost

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// perusedEngine is an upstream that answers every document with one status and header, over a repository that stored nothing.
type perusedEngine struct {
	getEngine
	status int
	header http.Header
}

func (*perusedEngine) EnsureCurrent(context.Context, proxy.Request, time.Time) (*proxy.Document, proxy.Currency, error) {
	return nil, 0, errs.NotFoundBecause("not stored")
}

func (e *perusedEngine) Peruse(context.Context, proxy.Request, proxy.Get, proxy.DocumentResolver) (*proxy.GetResult, error) {
	return &proxy.GetResult{Status: e.status, Header: e.header}, nil
}

// TestR_REPO_029_TheCatalogueMarksARefusedPath: a document the upstream answers with 403 and no Retry-After reaches the catalogue marked
// as a refusal of its path, as one the engine fetched does; a 401 and a 403 with Retry-After are refusals without the mark. Unit tier,
// microseconds.
func TestR_REPO_029_TheCatalogueMarksARefusedPath(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		header http.Header
		marked bool
	}{
		{"403", http.StatusForbidden, http.Header{}, true},
		{"403 with Retry-After", http.StatusForbidden, http.Header{"Retry-After": {"5"}}, false},
		{"401", http.StatusUnauthorized, http.Header{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			eng := &perusedEngine{status: c.status, header: c.header}
			pk, err := packages.NewStore(nopRunner{})
			if err != nil {
				t.Fatal(err)
			}
			h, err := New(Options{
				Runner: nopRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk, Engine: eng,
				Repos: byIDReader{repo: backgroundTestRepo(t, "16", "4")},
				Deps:  Deps{Formats: func(string) (formats.Format, bool) { return testformat.New(), true }},
			})
			if err != nil {
				t.Fatal(err)
			}
			m, err := NewMirrorHost(h, eng)
			if err != nil {
				t.Fatal(err)
			}
			u, err := m.CatalogueUpstream(t.Context(), 7, CatalogueLend{})
			if err != nil {
				t.Fatal(err)
			}
			_, found, err := u.Document(t.Context(), "acme/index", "")
			if found || !errors.Is(err, discover.ErrDocumentRefused) || errs.IsUpstreamForbidden(err) != c.marked {
				t.Errorf("found %t, %v: marked %t, want %t", found, err, errs.IsUpstreamForbidden(err), c.marked)
			}
		})
	}
}

// folderEngine is an upstream over the paths of a channel: it has the documents of has, refuses the paths of refused with 403 and has
// nothing else. stored are the documents the repository holds, within their period or, those of stale, past it with a renewal that failed.
type folderEngine struct {
	getEngine
	has, stored    map[string]string
	refused, stale map[string]bool
	// invalid are the stored documents an invalidation covers within their period.
	invalid map[string]bool
	// gone says that the upstream deleted what the repository holds, deleted names such a document.
	gone    bool
	deleted map[string]bool
	// control is what the upstream answers for a stored document, 0 for what has and refused say; header goes with it.
	control int
	header  http.Header
	// plain leaves the stored documents without the upstream's validators.
	plain bool
	// fails are the paths answered with a result of their own.
	fails map[string]*proxy.GetResult
	// sent counts the unstored reads, requested are their paths, asked are those of a stored document, and filled the calls that may store.
	sent      int
	requested []string
	asked     []proxy.Get
	paths     []string
	filled    int
	// fetched are the paths a call that may store asked the upstream for.
	fetched []string
}

// storedAt is the Last-Modified of every stored document.
var storedAt = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func (e *folderEngine) EnsureCurrent(_ context.Context, rq proxy.Request, _ time.Time) (*proxy.Document, proxy.Currency, error) {
	if rq.Remote.Repo.Disabled {
		return nil, 0, errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")
	}
	body, ok := e.stored[rq.Path]
	stale := e.stale[rq.Path]
	if rq.Mode != proxy.CacheView {
		e.filled++
	}
	if !ok && rq.Mode == proxy.Normal {
		e.fetched = append(e.fetched, rq.Path)
		if e.refused[rq.Path] {
			return nil, 0, errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The upstream refused.", errs.WithCause(errs.ErrUpstreamForbidden))
		}
		body, ok = e.has[rq.Path]
	}
	if !ok {
		return nil, 0, errs.NotFoundBecause("not stored")
	}
	d := &proxy.Document{
		Size: int64(len(body)), Outdated: stale || e.invalid[rq.Path], Stale: stale, Status: proxy.CacheStatus{Hit: true, Stale: stale},
		Bytes: func(context.Context) ([]byte, error) { return []byte(body), nil },
	}
	if !e.plain {
		d.ETag, d.LastModified = etagOf(rq.Path), storedAt
	}
	if e.gone || e.deleted[rq.Path] {
		d.GoneAt = time.Unix(1, 0)
	}
	return d, proxy.Current, nil
}

func etagOf(path string) string { return `"` + path + `"` }

func (e *folderEngine) Peruse(ctx context.Context, rq proxy.Request, g proxy.Get, _ proxy.DocumentResolver) (*proxy.GetResult, error) {
	e.sent++
	e.requested = append(e.requested, rq.Path)
	// As the engine does: a path the format does not ask its upstream for ends here, in the format's own answer.
	if _, err := rq.Adapter.UpstreamRequest(ctx, proxy.UpstreamBase{URL: &url.URL{Scheme: "https", Host: "folders.example.org", Path: "/"}}, rq.Path, rq.Variant); err != nil {
		return nil, err
	}
	if res := e.fails[rq.Path]; res != nil {
		return res, nil
	}
	if _, ok := e.stored[rq.Path]; ok {
		e.asked, e.paths = append(e.asked, g), append(e.paths, rq.Path)
		if e.control != 0 {
			return &proxy.GetResult{Status: e.control, Header: e.header}, nil
		}
	}
	res := &proxy.GetResult{Status: http.StatusNotFound, Header: http.Header{}}
	if body, ok := e.has[rq.Path]; ok {
		res.Status, res.Body = http.StatusOK, []byte(body)
	}
	if e.refused[rq.Path] {
		res.Status = http.StatusForbidden
	}
	return res, nil
}

// remoteOver is a remote repository of f with the settings doc over the engine.
func remoteOver(t *testing.T, f formats.Format, doc string, eng *folderEngine) (*Host, *MirrorHost) {
	t.Helper()
	repo, err := repository.Build(7, 1, qr("folders-remote"), repository.Remote, string(f.Descriptor().ID), []byte(doc), nil)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := packages.NewStore(nopRunner{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Options{
		Runner: nopRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk, Engine: eng, Repos: byIDReader{repo: repo},
		Deps: Deps{Formats: func(string) (formats.Format, bool) { return f, true }, Bindings: NewBindings()},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMirrorHost(h, eng)
	if err != nil {
		t.Fatal(err)
	}
	return h, m
}

// TestR_CONDA_016_ARefusedSubdirIsSkippedBesideAReadOne: a subdir whose every index the upstream refuses is skipped by the search, the
// lookup and a download's plan while they read another subdir; a stored copy past its period alone is no such reading; without one the refusal
// is the answer, never an empty result. Unit tier, documents of under 200 bytes.
func TestR_CONDA_016_ARefusedSubdirIsSkippedBesideAReadOne(t *testing.T) {
	const index = `{"info":{"subdir":"noarch"},"packages":{},"packages.conda":{"acme-1-0.conda":{"name":"acme","version":"1","build":"0","build_number":0}}}`
	noarch, win := "noarch/"+conda.FileRepodata, "win-64/"
	all := func(subdirs ...string) map[string]bool {
		out := map[string]bool{}
		for _, s := range subdirs {
			for _, f := range []string{conda.FileShardIndex, conda.FileRepodataZst, conda.FileRepodata} {
				out[s+f] = true
			}
		}
		return out
	}
	everything := all("noarch/", "linux-64/", "linux-aarch64/", "linux-ppc64le/", "osx-64/", "osx-arm64/", win)
	doc := map[string]string{noarch: index}
	for _, c := range []struct {
		name          string
		eng           folderEngine
		found, denied bool
	}{
		{"refused beside a read one", folderEngine{has: doc, refused: all(win)}, true, false},
		{"refused before the read one", folderEngine{has: map[string]string{win + conda.FileRepodata: index}, refused: all("noarch/")}, true, false},
		{"refused beside a stored one within its period", folderEngine{stored: doc, refused: all(win)}, true, false},
		{"refused beside a stored one past its period the upstream no longer has", folderEngine{stored: doc, stale: map[string]bool{noarch: true}, refused: all(win)}, false, true},
		{"refused beside a stored one the upstream deleted", folderEngine{stored: doc, gone: true, refused: all(win)}, false, true},
		{"every subdir refused", folderEngine{refused: everything}, false, true},
		{"some refused, the rest missing", folderEngine{refused: all(win)}, false, true},
		{"every subdir missing", folderEngine{}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := conda.New()
			h, m := remoteOver(t, f, `{"remote":{"url":"https://channel.example.org/acme/","mode":"proxy"}}`, &c.eng)
			u, err := m.CatalogueUpstream(t.Context(), 7, CatalogueLend{})
			if err != nil {
				t.Fatal(err)
			}
			run, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
			if err != nil {
				t.Fatal(err)
			}
			cat := f.Remote().(formats.Catalogue)
			hits, err := cat.Search(t.Context(), u, discover.SearchQuery{Text: "acme"})
			if c.name == "every subdir refused" && c.eng.sent != 21 {
				t.Errorf("the search cost %d requests, want 21: three forms of seven subdirs", c.eng.sent)
			}
			found := slices.ContainsFunc(hits.Hits, func(h discover.Hit) bool { return h.Name == "acme" })
			if found != c.found || errs.IsUpstreamForbidden(err) != c.denied || !c.denied && err != nil {
				t.Errorf("search: found %t, %v", found, err)
			}
			p, err := cat.Package(t.Context(), u, "acme", discover.VersionsRequest{})
			if p.Found != c.found || errs.IsUpstreamForbidden(err) != c.denied || !c.denied && err != nil {
				t.Errorf("lookup: found %t, %v", p.Found, err)
			}
			_, planned, err := cat.VersionProbe(t.Context(), run, "acme", "1")
			if planned != c.found || errs.IsUpstreamForbidden(err) != c.denied || !c.denied && err != nil {
				t.Errorf("a download's plan: found %t, %v", planned, err)
			}
		})
	}
}

// apkRows are the rows of every stored index of an Alpine remote: one package.
type apkRows struct{ apk.Store }

func (apkRows) RemoteSearch(context.Context, int64, []string, []string, string, int) ([]string, error) {
	return []string{"acme"}, nil
}

func (apkRows) RemoteNameEntries(_ context.Context, _ int64, name string, _ []string) ([]rows.RemoteEntry, error) {
	if name != "acme" {
		return nil, nil
	}
	return []rows.RemoteEntry{{Name: "acme", Version: "1-r0"}}, nil
}

func (apkRows) RemoteNames(context.Context, int64, []string, string, int) ([]string, error) {
	return []string{"acme"}, nil
}

func (apkRows) RemoteDirs(context.Context, int64) ([]string, error) { return nil, nil }

// apkData is the host a format binds its rows from.
type apkData struct{ formats.Host }

func (apkData) FormatData(formats.ID) any { return apkRows{} }

// TestR_CONDA_016_TheCatalogueAsksOnceForAStaleCopyBesideARefusedFolder (R-APK-017 too): where the upstream refuses a folder and every other
// one is a stored copy past its period, the search and the lookup ask the upstream once for the smallest of the copies, with its
// validators and within the catalogue's budget, and store nothing. 200 and 304 skip the refused folder and show the stored copy; 403, 404
// and 410 leave the refusal; every other error is the answer. Unit tier, documents of under 300 bytes.
func TestR_CONDA_016_TheCatalogueAsksOnceForAStaleCopyBesideARefusedFolder(t *testing.T) {
	const (
		index  = `{"info":{"subdir":"noarch"},"packages":{},"packages.conda":{"acme-1-0.conda":{"name":"acme","version":"1","build":"0","build_number":0}}}`
		larger = `{"info":{"subdir":"linux-64"},"packages":{},"packages.conda":{"other-1-0.conda":{"name":"other","version":"1","build":"0","build_number":0}}}`
	)
	spent := errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, "The budget is spent.")
	type folders struct {
		format       func() formats.Format
		settings     string
		small, large string // the stored copies
		stored       map[string]string
		refused      map[string]bool
	}
	sets := map[string]folders{
		"conda": {
			format:   func() formats.Format { return conda.New() },
			settings: `{"remote":{"url":"https://channel.example.org/acme/","mode":"proxy"}}`,
			small:    "noarch/" + conda.FileRepodata, large: "linux-64/" + conda.FileRepodata,
			stored:  map[string]string{"noarch/" + conda.FileRepodata: index, "linux-64/" + conda.FileRepodata: larger},
			refused: map[string]bool{"win-64/" + conda.FileShardIndex: true, "win-64/" + conda.FileRepodataZst: true, "win-64/" + conda.FileRepodata: true},
		},
		"apk": {
			format: func() formats.Format {
				f := apk.New()
				f.Bind(apkData{}, nil, nil)
				return f
			},
			settings: `{"remote":{"url":"https://apk.example.org/","mode":"proxy"},"apk":{"mirror":{"directories":["v3/main/x86_64","v3/community/x86_64","v3/testing/x86_64"]}}}`,
			small:    "v3/community/x86_64/" + apk.IndexV2, large: "v3/main/x86_64/" + apk.IndexV2,
			stored: map[string]string{"v3/community/x86_64/" + apk.IndexV2: "small", "v3/main/x86_64/" + apk.IndexV2: "larger"},
			refused: map[string]bool{
				"v3/testing/x86_64/" + apk.IndexV2: true, "v3/testing/x86_64/" + apk.IndexV3: true, "v3/testing/x86_64/" + apk.IndexOpenWrt: true,
			},
		},
	}
	for _, c := range []struct {
		name    string
		control int
		header  http.Header
		change  func(e *folderEngine, f folders)
		// spent says that the budget ends at the control request.
		spent bool
		// asks is whether the control request leaves, found the package, denied the refusal as the answer; neither is another error.
		asks, found, denied bool
	}{
		{name: "304", control: http.StatusNotModified, asks: true, found: true},
		{name: "200", control: http.StatusOK, asks: true, found: true},
		{name: "200 for a copy without validators", control: http.StatusOK, change: func(e *folderEngine, _ folders) { e.plain = true }, asks: true, found: true},
		{name: "403", control: http.StatusForbidden, asks: true, denied: true},
		{name: "404", control: http.StatusNotFound, asks: true, denied: true},
		{name: "410", control: http.StatusGone, asks: true, denied: true},
		{name: "500", control: http.StatusInternalServerError, asks: true},
		{name: "401", control: http.StatusUnauthorized, asks: true},
		{name: "403 with Retry-After", control: http.StatusForbidden, header: http.Header{"Retry-After": {"5"}}, asks: true},
		{name: "the budget is spent", control: http.StatusNotModified, spent: true},
		{name: "a copy within its period", control: http.StatusForbidden, change: func(e *folderEngine, f folders) { delete(e.stale, f.large) }, found: true},
		{name: "a folder answered now", control: http.StatusForbidden, change: func(e *folderEngine, f folders) {
			delete(e.stored, f.large)
			e.has = map[string]string{f.large: f.stored[f.large]}
		}, found: true},
		{name: "invalidated copies, 304", control: http.StatusNotModified, change: func(e *folderEngine, _ folders) { e.stale, e.invalid = nil, e.stale }, asks: true, found: true},
		{name: "invalidated copies, 403", control: http.StatusForbidden, change: func(e *folderEngine, _ folders) { e.stale, e.invalid = nil, e.stale }, asks: true, denied: true},
		{name: "nothing refused", control: http.StatusForbidden, change: func(e *folderEngine, _ folders) { e.refused = nil }, found: true},
		{name: "copies the upstream deleted", control: http.StatusNotModified, change: func(e *folderEngine, _ folders) { e.gone = true }, denied: true},
		{name: "no stored copy", control: http.StatusNotModified, change: func(e *folderEngine, _ folders) { e.stored = nil }, denied: true},
	} {
		for format, set := range sets {
			for _, call := range []string{"search", "lookup"} {
				t.Run(c.name+"/"+format+"/"+call, func(t *testing.T) {
					read := func(budget int) (eng *folderEngine, found bool, paid int, err error) {
						eng = &folderEngine{
							stored: maps.Clone(set.stored), stale: map[string]bool{set.small: true, set.large: true}, refused: set.refused,
							control: c.control, header: c.header,
						}
						if eng.header == nil {
							eng.header = http.Header{}
						}
						if c.change != nil {
							c.change(eng, set)
						}
						f := set.format()
						_, m := remoteOver(t, f, set.settings, eng)
						u, err := m.CatalogueUpstream(t.Context(), 7, CatalogueLend{Spend: func(context.Context) error {
							if paid++; budget > 0 && paid > budget {
								return spent
							}
							return nil
						}})
						if err != nil {
							t.Fatal(err)
						}
						cat := f.Remote().(formats.Catalogue)
						if call == "lookup" {
							p, err := cat.Package(t.Context(), u, "acme", discover.VersionsRequest{})
							return eng, p.Found, paid, err
						}
						p, err := cat.Search(t.Context(), u, discover.SearchQuery{Text: "acme"})
						return eng, slices.ContainsFunc(p.Hits, func(h discover.Hit) bool { return h.Name == "acme" }), paid, err
					}
					eng, found, paid, err := read(0)
					if c.spent {
						if !slices.Equal(eng.paths, []string{set.small}) {
							t.Errorf("within the budget it asked for the stored %v, want %s", eng.paths, set.small)
						}
						if eng, found, _, err = read(paid - 1); !errors.Is(err, spent) {
							t.Errorf("the budget ended at the last request: %v", err)
						}
					}
					if found != c.found || errs.IsUpstreamForbidden(err) != c.denied || (err == nil) != c.found {
						t.Errorf("found %t, %v", found, err)
					}
					if !c.spent && eng.sent != paid || eng.filled != 0 {
						t.Errorf("%d requests, %d paid, %d calls that may store", eng.sent, paid, eng.filled)
					}
					var want []string
					if c.asks {
						want = []string{set.small}
					}
					if !slices.Equal(eng.paths, want) {
						t.Fatalf("asked for the stored %v, want %v", eng.paths, want)
					}
					if c.asks {
						etag, modified := etagOf(set.small), storedAt.Format(http.TimeFormat)
						if eng.plain {
							etag, modified = "", ""
						}
						if g := eng.asked[0]; g.IfNoneMatch != etag || g.IfModifiedSince != modified || !g.StatusOnly {
							t.Errorf("If-None-Match %q, If-Modified-Since %q, status only %t", g.IfNoneMatch, g.IfModifiedSince, g.StatusOnly)
						}
					}
				})
			}
		}
	}
}

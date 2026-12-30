package catalogue

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// fakeUpstream counts what a format sends through the lent upstream and spends the budget per request, as formathost's does.
type fakeUpstream struct {
	spend     func(context.Context) error
	mu        sync.Mutex
	gets      int
	artifacts int
	err       error
}

func (u *fakeUpstream) Base() *url.URL            { return &url.URL{Scheme: "https", Host: "registry.example"} }
func (u *fakeUpstream) Settings() json.RawMessage { return nil }

func (u *fakeUpstream) Get(ctx context.Context, _ *url.URL, _ string, _ int64) (*discover.Response, error) {
	if err := u.spend(ctx); err != nil {
		return nil, err
	}
	u.mu.Lock()
	u.gets++
	u.mu.Unlock()
	if u.err != nil {
		return nil, u.err
	}
	return &discover.Response{Status: 200}, nil
}

func (u *fakeUpstream) Document(ctx context.Context, _, _ string) ([]byte, bool, error) {
	_, err := u.Get(ctx, nil, "", 0)
	return []byte("{}"), err == nil, err
}

func (u *fakeUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	u.mu.Lock()
	u.artifacts++
	u.mu.Unlock()
	return nil, false, errors.New("the catalogue stores nothing")
}

// fakeLender lends one fakeUpstream per call, all counting into the same totals.
type fakeLender struct {
	mu   sync.Mutex
	lent []*fakeUpstream
	err  error
}

func (l *fakeLender) Lend(_ context.Context, _ Target, o Lend) (discover.Upstream, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	u := &fakeUpstream{spend: o.Spend, err: l.err}
	l.lent = append(l.lent, u)
	return u, nil
}

func (l *fakeLender) totals() (gets, artifacts int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, u := range l.lent {
		gets += u.gets
		artifacts += u.artifacts
	}
	return gets, artifacts
}

// fakeCatalogue answers through the upstream: a search reads one document, a package reads one, and the search fails by shape on demand.
type fakeCatalogue struct {
	shape bool
	// hint is the hint of the shape failure.
	hint discover.SearchHint
}

func (fakeCatalogue) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{Search: discover.SearchUpstream, Levels: []string{"namespace"}, Sizes: "unknown"}, nil
}

func (c *fakeCatalogue) Search(ctx context.Context, u discover.Upstream, _ discover.SearchQuery) (discover.SearchPage, error) {
	if c.shape {
		return discover.SearchPage{}, &discover.UnavailableError{Reason: "The search did not answer as expected.", Hint: c.hint, Shape: true}
	}
	if _, err := u.Get(ctx, u.Base(), "", 0); err != nil {
		return discover.SearchPage{}, err
	}
	return discover.SearchPage{Hits: []discover.Hit{{Name: "a", Description: strings.Repeat("x", 2000)}}, Total: 1, Done: true}, nil
}

func (fakeCatalogue) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{Done: true}, nil
}

func (fakeCatalogue) Package(ctx context.Context, u discover.Upstream, name string, _ discover.VersionsRequest) (discover.PackageInfo, error) {
	if _, _, err := u.Document(ctx, name, ""); err != nil {
		return discover.PackageInfo{}, err
	}
	switch name {
	case "absent":
		return discover.PackageInfo{}, nil
	case "partial":
		// The part of a list a stopped read gathered (Q-CUR-299).
		return discover.PackageInfo{Found: true, Name: name, Versions: []discover.VersionFacts{{Version: "1.0.0"}}, Total: 1, Done: true, Partial: true}, nil
	}
	if name == "library/nginx" {
		// Docker Hub's tag list names an index's attestation manifests among the images' platforms.
		return discover.PackageInfo{Found: true, Name: name, Done: true, Versions: []discover.VersionFacts{
			{Version: "1.27", Platforms: []string{"linux/amd64", attestationPlatform, "linux/arm64/v8", attestationPlatform}},
			{Version: "1.26", Platforms: []string{"linux/amd64"}},
		}}, nil
	}
	return discover.PackageInfo{Found: true, Name: name, Versions: []discover.VersionFacts{{Version: "1.0.0"}}, Done: true}, nil
}

// TestR_CUR_009_AnAttestationIsNoPlatformOfAVersion holds that the catalogue's answer names an image's platforms without its attestation
// manifests ("unknown/unknown"), whichever format's catalogue named them.
func TestR_CUR_009_AnAttestationIsNoPlatformOfAVersion(t *testing.T) {
	e := newEngine(t, &fakeCatalogue{}, &fakeLender{}, defaults(), time.Now)
	p, err := e.Package(context.Background(), Target{RepoID: 7, Repo: "it/oci-remote", Format: "npm", Upstream: "https://registry.example/"}, "library/nginx", discover.VersionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	got := [][]string{p.Versions[0].Platforms, p.Versions[1].Platforms}
	if want := [][]string{{"linux/amd64", "linux/arm64/v8"}, {"linux/amd64"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("platforms %v, want %v", got, want)
	}
}

// indexCatalogue answers from rows Quader holds of the upstream, as Debian's parsed indexes (R-DEB-036): no request reaches the network.
// parsed is the package the index holds once the remote parsed it; reads counts the answers it read from its rows.
type indexCatalogue struct {
	mu     sync.Mutex
	parsed string
	reads  int
}

func (c *indexCatalogue) read() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	return c.parsed
}

func (c *indexCatalogue) parse(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.parsed = name
}

func (c *indexCatalogue) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

func (*indexCatalogue) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{Search: discover.SearchIndex, Levels: []string{"suite"}, Sizes: "known"}, nil
}

func (c *indexCatalogue) Search(_ context.Context, _ discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	if p := c.read(); p != "" && strings.Contains(p, q.Text) {
		return discover.SearchPage{Hits: []discover.Hit{{Name: p}}, Total: -1, Done: true}, nil
	}
	return discover.SearchPage{Total: -1, Done: true}, nil
}

func (c *indexCatalogue) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	if p := c.read(); p != "" {
		return discover.LevelPage{Packages: []discover.Hit{{Name: p}}, Total: -1, Done: true}, nil
	}
	return discover.LevelPage{Total: -1, Done: true}, nil
}

func (c *indexCatalogue) Package(_ context.Context, _ discover.Upstream, name string, _ discover.VersionsRequest) (discover.PackageInfo, error) {
	if c.read() != name {
		return discover.PackageInfo{}, nil
	}
	return discover.PackageInfo{Found: true, Name: name, Versions: []discover.VersionFacts{{Version: "1.0-1"}}, Done: true}, nil
}

func newEngine(t *testing.T, cat discover.Catalogue, l *fakeLender, st Settings, now func() time.Time) *Engine {
	t.Helper()
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return cat, true },
		Lender:     l, Settings: func() Settings { return st }, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func defaults() Settings {
	return Settings{
		RequestsPerMinute: 120, RequestsPerMinutePerPerson: 30, CacheBytes: 32 << 20, CacheTTL: 300 * time.Second,
		MaxDocumentBytes: 64 << 20, Timeout: 20 * time.Second,
	}
}

func code(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// TestR_CUR_008_TheCatalogueEngine holds the engine to R-CUR-008: nothing is stored, an identical call within the period sends nothing,
// the budgets refuse with 429, an answer above the bound is 502, a host the upstream refuses stays refused, and an answer that is not of
// the expected shape turns the capability off for the period. A fake format and a fake upstream in process; milliseconds, no data.
func TestR_CUR_008_TheCatalogueEngine(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	tgt := Target{RepoID: 7, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"}

	t.Run("R-CUR-008 a call stores nothing and a second identical call within the period sends nothing", func(t *testing.T) {
		l := &fakeLender{}
		e := newEngine(t, &fakeCatalogue{}, l, defaults(), func() time.Time { return t0 })
		for range 2 {
			p, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "left"})
			if err != nil || len(p.Hits) != 1 {
				t.Fatalf("%v %v", p, err)
			}
			if n := len([]rune(p.Hits[0].Description)); n != discover.MaxTextRunes {
				t.Fatalf("the description is %d runes, the bound is %d", n, discover.MaxTextRunes)
			}
		}
		if gets, artifacts := l.totals(); gets != 1 || artifacts != 0 {
			t.Fatalf("two identical searches sent %d requests and %d artifact reads, want 1 and 0", gets, artifacts)
		}
	})
	t.Run("R-CUR-008 the cache's period ends and 0s keeps nothing", func(t *testing.T) {
		now := t0
		l := &fakeLender{}
		e := newEngine(t, &fakeCatalogue{}, l, defaults(), func() time.Time { return now })
		_, _ = e.Package(ctx, tgt, "left-pad", discover.VersionsRequest{})
		now = now.Add(301 * time.Second)
		_, _ = e.Package(ctx, tgt, "left-pad", discover.VersionsRequest{})
		st := defaults()
		st.CacheTTL = 0
		e2 := newEngine(t, &fakeCatalogue{}, l, st, func() time.Time { return t0 })
		_, _ = e2.Package(ctx, tgt, "left-pad", discover.VersionsRequest{})
		_, _ = e2.Package(ctx, tgt, "left-pad", discover.VersionsRequest{})
		if gets, _ := l.totals(); gets != 4 {
			t.Fatalf("requests = %d, want 4", gets)
		}
	})
	t.Run("R-CUR-008 the 121st upstream request of a repository within a minute answers 429 with Retry-After", func(t *testing.T) {
		now := t0
		l := &fakeLender{}
		st := defaults()
		st.RequestsPerMinutePerPerson, st.CacheTTL = 100000, 0
		e := newEngine(t, &fakeCatalogue{}, l, st, func() time.Time { return now })
		for i := range 120 {
			if _, err := e.Package(ctx, tgt, "left-pad", discover.VersionsRequest{}); err != nil {
				t.Fatalf("request %d: %v", i+1, err)
			}
		}
		_, err := e.Package(ctx, tgt, "left-pad", discover.VersionsRequest{})
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeCatalogueBudgetExhausted || e.RetryAfter <= 0 {
			t.Fatalf("the 121st request: %v", err)
		}
		now = now.Add(time.Minute)
		if _, err := e.Package(ctx, tgt, "left-pad", discover.VersionsRequest{}); err != nil {
			t.Fatalf("after the window: %v", err)
		}
	})
	t.Run("R-CUR-008 one person's budget is spent across repositories, another person keeps theirs", func(t *testing.T) {
		l := &fakeLender{}
		st := defaults()
		st.RequestsPerMinutePerPerson, st.CacheTTL = 2, 0
		e := newEngine(t, &fakeCatalogue{}, l, st, func() time.Time { return t0 })
		a := tgt
		a.Person = "alice"
		b := a
		b.RepoID = 8
		_, _ = e.Package(ctx, a, "x", discover.VersionsRequest{})
		_, _ = e.Package(ctx, b, "x", discover.VersionsRequest{})
		if _, err := e.Package(ctx, a, "x", discover.VersionsRequest{}); code(err) != errs.CodeCatalogueBudgetExhausted {
			t.Fatalf("alice's third request: %v", err)
		}
		bob := a
		bob.Person = "bob"
		if _, err := e.Package(ctx, bob, "x", discover.VersionsRequest{}); err != nil {
			t.Fatalf("bob's request: %v", err)
		}
	})
	t.Run("R-CUR-008 an answer above a bound answers 502 catalogue_answer_too_large with the bound that was crossed", func(t *testing.T) {
		const formats, setting = "The upstream item is larger than the limit of it/main: 4194304 bytes.", "A document of the upstream is larger than proxy.catalogue.max_document_bytes (67108864 bytes)."
		ownBound := errs.WithBound(errs.BoundUpstreamDocumentBytes, 4<<20, 4<<20+1)
		for name, c := range map[string]struct {
			err    error
			detail string
			bound  int64
		}{
			"the format's own bound":             {errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, formats, ownBound), formats, 4 << 20},
			"a bound under another code":         {errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, formats, errs.WithCause(errs.E(errs.TooLarge, errs.CodeTooLarge, "x", ownBound))), formats, 4 << 20},
			"a refusal without a bound's mark":   {errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, formats), formats, 0},
			"the catalogue's own bound, as said": {errs.E(errs.UpstreamFailed, errs.CodeCatalogueAnswerTooLarge, setting), setting, 0},
		} {
			e := newEngine(t, &fakeCatalogue{}, &fakeLender{err: c.err}, defaults(), func() time.Time { return t0 })
			_, err := e.Package(ctx, tgt, "big", discover.VersionsRequest{})
			ee, _ := errs.As(err)
			if code(err) != errs.CodeCatalogueAnswerTooLarge || ee.Kind != errs.UpstreamFailed || ee.Detail != c.detail {
				t.Errorf("%s: %v, want %s with %q", name, err, errs.CodeCatalogueAnswerTooLarge, c.detail)
			}
			if b, ok := errs.BoundOf(err); ok != (c.bound > 0) || b.Limit != c.bound {
				t.Errorf("%s: the answer carries the bound %+v, want a limit of %d", name, b, c.bound)
			}
		}
	})
	t.Run("R-CUR-008 a host the upstream refuses stays refused as foreign_host_denied", func(t *testing.T) {
		l := &fakeLender{err: errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied, "elsewhere.example")}
		e := newEngine(t, &fakeCatalogue{}, l, defaults(), func() time.Time { return t0 })
		if _, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "x"}); code(err) != errs.CodeForeignHostDenied {
			t.Fatalf("%v", err)
		}
	})
	t.Run("R-CUR-008 a shape failure of the search turns it off for the period, and it comes back after", func(t *testing.T) {
		now := t0
		l := &fakeLender{}
		cat := &fakeCatalogue{shape: true, hint: discover.SearchHintDockerHubUnavailable}
		e := newEngine(t, cat, l, defaults(), func() time.Time { return now })
		if _, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "x"}); code(err) != errs.CodeCatalogueNotOffered {
			t.Fatalf("the shape failure: %v", err)
		}
		if _, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "x"}); code(err) != errs.CodeCatalogueNotOffered || !strings.Contains(err.Error(), "did not answer as expected") {
			t.Fatalf("a search within the period answers %v, want catalogue_not_offered with the format's reason", err)
		}
		caps, err := e.Caps(ctx, tgt)
		if err != nil || caps.Search != discover.SearchNone || caps.SearchHint != discover.SearchHintDockerHubUnavailable {
			t.Fatalf("caps within the period: %+v %v", caps, err)
		}
		cat.shape = false
		now = now.Add(301 * time.Second)
		if caps, _ := e.Caps(ctx, tgt); caps.Search != discover.SearchUpstream {
			t.Fatalf("caps after the period: %+v", caps)
		}
	})
	t.Run("R-CUR-007 a search turned off without a hint of the format's names the hint noSearch", func(t *testing.T) {
		e := newEngine(t, &fakeCatalogue{shape: true}, &fakeLender{}, defaults(), func() time.Time { return t0 })
		if _, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "x"}); code(err) != errs.CodeCatalogueNotOffered {
			t.Fatalf("the shape failure: %v", err)
		}
		if caps, err := e.Caps(ctx, tgt); err != nil || caps.SearchHint != discover.SearchHintNoSearch {
			t.Fatalf("caps within the period: %+v %v", caps, err)
		}
	})
	t.Run("R-CUR-009 a package the upstream does not have answers 404 catalogue_not_found", func(t *testing.T) {
		e := newEngine(t, &fakeCatalogue{}, &fakeLender{}, defaults(), func() time.Time { return t0 })
		if _, err := e.Package(ctx, tgt, "absent", discover.VersionsRequest{}); code(err) != errs.CodeCatalogueNotFound {
			t.Fatalf("%v", err)
		}
	})
	t.Run("R-CUR-008 a not-found the upstream answered is kept for the period", func(t *testing.T) {
		l := &fakeLender{}
		e := newEngine(t, &fakeCatalogue{}, l, defaults(), func() time.Time { return t0 })
		for range 2 {
			if _, err := e.Package(ctx, tgt, "absent", discover.VersionsRequest{}); code(err) != errs.CodeCatalogueNotFound {
				t.Fatalf("%v", err)
			}
		}
		if gets, _ := l.totals(); gets != 1 {
			t.Fatalf("two lookups of a package the upstream does not have sent %d requests, want 1", gets)
		}
	})
	t.Run("R-CUR-008 R-DEB-036 a format that answers from its index finds what the index's parse added within the period", func(t *testing.T) {
		l := &fakeLender{}
		cat := &indexCatalogue{}
		e := newEngine(t, cat, l, defaults(), func() time.Time { return t0 })
		deb := tgt
		deb.Format = "debian"
		root := discover.LevelRequest{}
		if _, err := e.Package(ctx, deb, "hello", discover.VersionsRequest{}); code(err) != errs.CodeCatalogueNotFound {
			t.Fatalf("the lookup before the parse: %v", err)
		}
		if p, err := e.Search(ctx, deb, discover.SearchQuery{Text: "hello"}); err != nil || len(p.Hits) != 0 {
			t.Fatalf("the search before the parse: %+v %v", p, err)
		}
		if p, err := e.Children(ctx, deb, root); err != nil || len(p.Packages) != 0 {
			t.Fatalf("the level before the parse: %+v %v", p, err)
		}
		cat.parse("hello")
		if p, err := e.Package(ctx, deb, "hello", discover.VersionsRequest{}); err != nil || !p.Found {
			t.Fatalf("the lookup after the parse, within the period: %+v %v", p, err)
		}
		if p, err := e.Search(ctx, deb, discover.SearchQuery{Text: "hello"}); err != nil || len(p.Hits) != 1 {
			t.Fatalf("the search after the parse, within the period: %+v %v", p, err)
		}
		if p, err := e.Children(ctx, deb, root); err != nil || len(p.Packages) != 1 {
			t.Fatalf("the level after the parse, within the period: %+v %v", p, err)
		}
		reads := cat.count()
		_, _ = e.Package(ctx, deb, "hello", discover.VersionsRequest{})
		_, _ = e.Search(ctx, deb, discover.SearchQuery{Text: "hello"})
		_, _ = e.Children(ctx, deb, root)
		if n := cat.count(); n != reads {
			t.Fatalf("the pages that found something read the rows again (%d reads, want %d): they are kept for the period", n, reads)
		}
		if gets, artifacts := l.totals(); gets != 0 || artifacts != 0 {
			t.Fatalf("a catalogue of the index sent %d requests and %d artifact reads, want none", gets, artifacts)
		}
	})
	t.Run("R-CUR-007 a search's text is 1 to 128 characters", func(t *testing.T) {
		e := newEngine(t, &fakeCatalogue{}, &fakeLender{}, defaults(), func() time.Time { return t0 })
		for _, q := range []string{"  ", strings.Repeat("a", 129)} {
			if _, err := e.Search(ctx, tgt, discover.SearchQuery{Text: q}); code(err) != errs.CodeValidation {
				t.Errorf("%q: %v", q, err)
			}
		}
	})
}

// unknownCatalogue answers a level as a format that tells an unknown level from an empty one: one request, then the page it holds.
type unknownCatalogue struct {
	fakeCatalogue
	page discover.LevelPage
}

func (c *unknownCatalogue) Children(ctx context.Context, u discover.Upstream, _ discover.LevelRequest) (discover.LevelPage, error) {
	if _, err := u.Get(ctx, u.Base(), "", 0); err != nil {
		return discover.LevelPage{}, err
	}
	p := c.page
	if p.Unknown != nil {
		unknown := *p.Unknown
		p.Unknown = &unknown
	}
	return p, nil
}

// TestR_CUR_007_AnUnknownLevelIsKeptAndAPageWithEntriesIsKnown: a level the format says the upstream does not have is kept for the
// period like any page an asked upstream answered, and handed out as a copy; a page that lists something is known whatever the format
// set (Q-CUR-165). A fake format and a fake upstream in process; milliseconds, no data.
func TestR_CUR_007_AnUnknownLevelIsKeptAndAPageWithEntriesIsKnown(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	tgt := Target{RepoID: 7, Repo: "it/oci-remote", Format: "oci", Upstream: "https://registry-1.docker.io/"}
	rq := discover.LevelRequest{Level: discover.LevelRef{Path: []string{"guided-traffic"}}}

	t.Run("R-CUR-007 an unknown level is kept for the period and copied", func(t *testing.T) {
		l := &fakeLender{}
		cat := &unknownCatalogue{page: discover.LevelPage{Done: true, Unknown: &discover.UnknownLevel{
			Rule: discover.NameRuleLowercaseDigits, Forbidden: "-", Suggestion: "guidedtraffic",
		}}}
		e := newEngine(t, cat, l, defaults(), func() time.Time { return t0 })
		first, err := e.Children(ctx, tgt, rq)
		if err != nil || first.Unknown == nil || first.Unknown.Suggestion != "guidedtraffic" {
			t.Fatalf("%+v %v", first, err)
		}
		first.Unknown.Suggestion = "changed by a caller"
		second, err := e.Children(ctx, tgt, rq)
		if err != nil || second.Unknown == nil || second.Unknown.Suggestion != "guidedtraffic" {
			t.Fatalf("the cached page is %+v %v", second.Unknown, err)
		}
		if gets, _ := l.totals(); gets != 1 {
			t.Fatalf("two identical calls sent %d requests, want 1", gets)
		}
	})
	t.Run("R-CUR-007 a page that lists something is known", func(t *testing.T) {
		cat := &unknownCatalogue{page: discover.LevelPage{Packages: []discover.Hit{{Name: "a/b"}}, Done: true, Unknown: &discover.UnknownLevel{}}}
		e := newEngine(t, cat, &fakeLender{}, defaults(), func() time.Time { return t0 })
		if p, err := e.Children(ctx, tgt, rq); err != nil || p.Unknown != nil {
			t.Fatalf("%+v %v", p, err)
		}
	})
}

// TestR_CUR_007_APageWithAnUnreadLevelIsNotKept: a page that names a level whose index Quader has not read is asked again on the next
// call, so the level shows as read once Read the index ended, while a page without one is kept; the unread levels a page names are its
// own, also when the limit cuts it (Q-CUR-272). A fake format and a fake upstream in process; milliseconds, no data.
func TestR_CUR_007_APageWithAnUnreadLevelIsNotKept(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	tgt := Target{RepoID: 7, Repo: "it/deb-remote", Format: "deb", Upstream: "https://deb.debian.org/debian/"}
	rq := discover.LevelRequest{Level: discover.LevelRef{Path: []string{"trixie"}}}
	for name, c := range map[string]struct {
		page discover.LevelPage
		gets int
	}{
		"with an unread level":    {discover.LevelPage{Levels: []string{"contrib", "main"}, Unread: []string{"contrib"}, Done: true}, 2},
		"without an unread level": {discover.LevelPage{Levels: []string{"main"}, Done: true}, 1},
	} {
		t.Run("R-CUR-007 a page "+name, func(t *testing.T) {
			l := &fakeLender{}
			e := newEngine(t, &unknownCatalogue{page: c.page}, l, defaults(), func() time.Time { return t0 })
			for range 2 {
				if _, err := e.Children(ctx, tgt, rq); err != nil {
					t.Fatal(err)
				}
			}
			if gets, _ := l.totals(); gets != c.gets {
				t.Fatalf("two identical calls sent %d requests, want %d", gets, c.gets)
			}
		})
	}
	t.Run("R-CUR-007 a cut page names the unread of its own levels", func(t *testing.T) {
		cat := &unknownCatalogue{page: discover.LevelPage{Levels: []string{"contrib", "main", "non-free"}, Unread: []string{"contrib", "non-free"}}}
		e := newEngine(t, cat, &fakeLender{}, defaults(), func() time.Time { return t0 })
		p, err := e.Children(ctx, tgt, discover.LevelRequest{Level: rq.Level, Limit: 2})
		if err != nil || !reflect.DeepEqual(p.Unread, []string{"contrib"}) {
			t.Fatalf("%+v %v", p, err)
		}
	})
}

// TestR_CUR_008_APartOfAListIsNeverCachedAndStandsForNoWholeList: a lookup answered from the part of a list a stopped read gathered is
// not kept in the page cache, so the next call reads on, and a call that needs the list whole (a bulk's count, the check of an allow)
// answers 429 catalogue_budget_exhausted with a Retry-After instead of the part (Q-CUR-299). A fake format in process; microseconds, no
// data.
func TestR_CUR_008_APartOfAListIsNeverCachedAndStandsForNoWholeList(t *testing.T) {
	ctx := context.Background()
	l := &fakeLender{}
	e := newEngine(t, &fakeCatalogue{}, l, defaults(), time.Now)
	tgt := Target{RepoID: 7, Repo: "it/oci-remote", Format: "oci", Upstream: "https://registry.example/"}
	for range 2 {
		if p, err := e.Package(ctx, tgt, "partial", discover.VersionsRequest{}); err != nil || !p.Partial || p.Total != 1 {
			t.Fatalf("the lookup: %+v %v, want the part", p, err)
		}
	}
	if len(l.lent) != 2 {
		t.Errorf("two lookups were lent %d upstreams, want two: a part is never cached", len(l.lent))
	}
	_, err := e.Versions(ctx, Target{RepoID: 7, Repo: "it/oci-remote", Format: "oci", Upstream: "https://registry.example/", Explicit: true},
		"partial", discover.VersionsRequest{Limit: 1})
	ee, ok := errs.As(err)
	if !ok || ee.Code != errs.CodeCatalogueBudgetExhausted || ee.RetryAfter <= 0 {
		t.Errorf("the versions of a part: %v, want 429 catalogue_budget_exhausted with a Retry-After", err)
	}
}

// TestR_CUR_007_AFormatWithoutACatalogueIsNotApplicable: every call on a repository whose format has no catalogue is 422 not_applicable, and
// no upstream is lent for it (Q-ARCH-1530); catalogue_not_offered stays for what an upstream does not answer.
func TestR_CUR_007_AFormatWithoutACatalogueIsNotApplicable(t *testing.T) {
	l := &fakeLender{}
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return nil, false },
		Lender:     l, Settings: defaults, Now: time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, tgt := context.Background(), Target{RepoID: 7, Repo: "it/files", Format: "generic", Upstream: "https://files.example/"}
	calls := map[string]func() error{
		"search":  func() error { _, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "x"}); return err },
		"level":   func() error { _, err := e.Children(ctx, tgt, discover.LevelRequest{}); return err },
		"package": func() error { _, err := e.Package(ctx, tgt, "x", discover.VersionsRequest{}); return err },
		"readme":  func() error { _, err := e.Readme(ctx, tgt, "x", ""); return err },
	}
	for name, call := range calls {
		if ee, ok := errs.As(call()); !ok || ee.Code != errs.CodeNotApplicable || ee.Status() != 422 {
			t.Errorf("%s: %v, want 422 not_applicable", name, call())
		}
	}
	if len(l.lent) != 0 {
		t.Errorf("%d upstreams were lent, want none", len(l.lent))
	}
}

// preCatalogue answers a package of five versions: a pre-release the catalogue flags as its number says, one it does not, a release it
// flags by the upstream's data (Open VSX's preRelease), the same with another flag, and a release.
type preCatalogue struct{ fakeCatalogue }

func (preCatalogue) Package(context.Context, discover.Upstream, string, discover.VersionsRequest) (discover.PackageInfo, error) {
	return discover.PackageInfo{Found: true, Name: "acme", Done: true, Versions: []discover.VersionFacts{
		{Version: "3.0.0-rc.1", Flags: []string{"prerelease"}},
		{Version: "2.0.0-beta.1", Flags: []string{"deprecated"}},
		{Version: "1.5.1", Flags: []string{"prerelease"}},
		{Version: "1.4.0", Flags: []string{"prerelease", "deprecated"}},
		{Version: "1.0.0"},
	}}, nil
}

// TestR_CUR_007_TheEngineFlagsAPreReleaseByTheFormatsRule holds that the catalogue's answer flags a version by the format's one rule of a
// pre-release (Q-ARCH-1426, Q-ARCH-1508), whichever catalogue answered: every version the number calls one, without a second flag where
// the catalogue set one, and a flag the catalogue set by the upstream's data only for a format that declares such a flag; an engine
// without the rule flags none. A fake catalogue in process; microseconds, no data.
func TestR_CUR_007_TheEngineFlagsAPreReleaseByTheFormatsRule(t *testing.T) {
	target := Target{RepoID: 7, Repo: "it/maven-remote", Format: "maven", Upstream: "https://registry.example/"}
	flags := func(o Options) [][]string {
		t.Helper()
		o.Catalogues = func(string) (discover.Catalogue, bool) { return &preCatalogue{}, true }
		o.Lender, o.Settings, o.Now = &fakeLender{}, defaults, time.Now
		e, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		p, err := e.Package(context.Background(), target, "acme", discover.VersionsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		out := make([][]string, 0, len(p.Versions))
		for _, v := range p.Versions {
			out = append(out, v.Flags)
		}
		return out
	}
	var asked []string
	rule := func(declared bool) func(string) discover.PrereleaseRule {
		return func(format string) discover.PrereleaseRule {
			asked = append(asked, format)
			return discover.PrereleaseRule{Declared: declared, Number: func(v string) bool { return strings.Contains(v, "-") }}
		}
	}
	got := flags(Options{Prerelease: rule(false)})
	if want := [][]string{{"prerelease"}, {"deprecated", "prerelease"}, nil, {"deprecated"}, nil}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a format without the declaration: flags %v, want %v", got, want)
	}
	if len(asked) == 0 || asked[0] != "maven" {
		t.Fatalf("the rule was asked for %v, want the target's format", asked)
	}
	got = flags(Options{Prerelease: rule(true)})
	if want := [][]string{{"prerelease"}, {"deprecated", "prerelease"}, {"prerelease"}, {"prerelease", "deprecated"}, nil}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a format that declares the flag: flags %v, want %v", got, want)
	}
	got = flags(Options{})
	if want := [][]string{nil, {"deprecated"}, nil, {"deprecated"}, nil}; !reflect.DeepEqual(got, want) {
		t.Fatalf("without the rule: flags %v, want %v", got, want)
	}
}

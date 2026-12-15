package catalogue

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_008_TheSearchGuardKeepsABlockedTermFromTheUpstream: a search of the upstream catalogue whose text, or any word of it, the
// search guard keeps away (a blocking rule, an exclude pattern; repository.Routing.Protects) is not sent: it answers an empty page with
// the note and the upstream receives nothing; a search the guard passes reaches the upstream once (R-CUR-002, R-CUR-008). A fake format
// and a fake upstream in process; milliseconds, no data.
func TestR_CUR_008_TheSearchGuardKeepsABlockedTermFromTheUpstream(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	tgt := Target{RepoID: 7, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"}
	l := &fakeLender{}
	var asked []string
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return &fakeCatalogue{}, true },
		Lender:     l, Settings: defaults, Now: func() time.Time { return t0 },
		Withheld: func(_ context.Context, repoID int64, term string) (bool, error) {
			asked = append(asked, term)
			return repoID == 7 && term == "@acme/secret", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"@acme/secret", "lib @acme/secret"} {
		p, err := e.Search(ctx, tgt, discover.SearchQuery{Text: text})
		if err != nil || len(p.Hits) != 0 || !p.Guarded || !p.Done {
			t.Errorf("%q: %+v %v, want an empty page with the guard's note", text, p, err)
		}
	}
	if gets, _ := l.totals(); gets != 0 {
		t.Fatalf("a withheld search sent %d requests to the upstream", gets)
	}
	if p, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "left pad"}); err != nil || len(p.Hits) != 1 {
		t.Fatalf("a search the guard passes: %+v %v", p, err)
	}
	if gets, _ := l.totals(); gets != 1 {
		t.Fatalf("a passed search sent %d requests, want 1", gets)
	}
	want := []string{"@acme/secret", "lib @acme/secret", "lib", "@acme/secret", "left pad", "left", "pad"}
	if len(asked) != len(want) {
		t.Fatalf("the guard was asked %q, want %q", asked, want)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Fatalf("the guard was asked %q, want %q", asked, want)
		}
	}
}

// levelCatalogue lists a level by one request to the upstream, as Docker Hub's namespaces and npm's scopes are listed, and names a level
// it could not read unknown, as a format that takes a failed probe for a level the upstream does not have would.
type levelCatalogue struct{ fakeCatalogue }

func (levelCatalogue) Children(ctx context.Context, u discover.Upstream, rq discover.LevelRequest) (discover.LevelPage, error) {
	if _, err := u.Get(ctx, u.Base(), "", 0); err != nil {
		return discover.LevelPage{Unknown: &discover.UnknownLevel{}}, err
	}
	return discover.LevelPage{Packages: []discover.Hit{{Name: rq.Level.Path[0] + "/app"}}, Total: 1, Done: true}, nil
}

// guardedEngine is an engine whose search guard withholds the terms of protected and records every term it is asked.
func guardedEngine(t *testing.T, cat discover.Catalogue, l *fakeLender, protected ...string) (*Engine, *[]string) {
	t.Helper()
	var asked []string
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return cat, true },
		Lender:     l, Settings: defaults, Now: time.Now,
		Withheld: func(_ context.Context, _ int64, term string) (bool, error) {
			asked = append(asked, term)
			return slices.Contains(protected, term), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e, &asked
}

// TestR_CUR_008_ALevelTheGuardWithholdsIsListedFromWhatTheRepositoryHolds: the listing of a level asks the search guard about the level
// and every level above it before anything leaves (Q-CUR-278); a withheld level reaches no upstream, answers what the repository holds
// (nothing, or the rows of an index it parsed) with the note and never as unknown, and a search inside it is withheld as well. A download
// ahead's preview is not held back (R-CUR-010), and a level the guard passes is listed by the upstream. A fake format and a fake upstream
// in process; milliseconds, no data.
func TestR_CUR_008_ALevelTheGuardWithholdsIsListedFromWhatTheRepositoryHolds(t *testing.T) {
	ctx := context.Background()
	tgt := Target{RepoID: 7, Repo: "it/oci-remote", Format: "oci", Upstream: "https://registry.example/"}
	acme := discover.LevelRequest{Level: discover.LevelRef{Path: []string{"acme"}}}

	l := &fakeLender{}
	e, asked := guardedEngine(t, &levelCatalogue{}, l, "acme")
	for _, rq := range []discover.LevelRequest{acme, {Level: discover.LevelRef{Path: []string{"acme/team"}}}} {
		p, err := e.Children(ctx, tgt, rq)
		if err != nil || len(p.Packages)+len(p.Levels) != 0 || !p.Guarded || p.Unknown != nil || !p.Done {
			t.Errorf("%v: %+v %v, want an empty page with the note", rq.Level.Path, p, err)
		}
	}
	if gets, _ := l.totals(); gets != 0 {
		t.Fatalf("a withheld level sent %d requests to the upstream", gets)
	}
	if want := []string{"acme", "acme"}; !slices.Equal(*asked, want) {
		t.Errorf("the guard was asked %q, want %q", *asked, want)
	}
	if p, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "app", Level: acme.Level}); err != nil || !p.Guarded {
		t.Errorf("a search inside a withheld level: %+v %v", p, err)
	}
	if p, err := e.Children(ctx, tgt, discover.LevelRequest{Level: discover.LevelRef{Path: []string{"other"}}}); err != nil || len(p.Packages) != 1 || p.Guarded {
		t.Errorf("a level the guard passes: %+v %v", p, err)
	}
	ahead := tgt
	ahead.Explicit = true
	if p, err := e.Children(ctx, ahead, acme); err != nil || len(p.Packages) != 1 || p.Guarded {
		t.Errorf("a download ahead's preview of a withheld level: %+v %v", p, err)
	}
	if gets, _ := l.totals(); gets != 2 {
		t.Errorf("the passed level and the download ahead sent %d requests, want 2", gets)
	}

	idx := &indexCatalogue{parsed: "acme/app"}
	l = &fakeLender{}
	e, _ = guardedEngine(t, idx, l, "acme")
	if p, err := e.Children(ctx, tgt, acme); err != nil || len(p.Packages) != 1 || !p.Guarded {
		t.Errorf("a withheld level of an index the repository holds: %+v %v, want its row with the note", p, err)
	}
	if gets, _ := l.totals(); gets != 0 || idx.count() != 1 {
		t.Errorf("%d requests and %d reads of the index, want none and one", gets, idx.count())
	}
}

// TestR_CUR_029_ASiteSearchCarriesNoTextWhereTheGuardCanProtectATerm: the sites' searches keep their parameter for the field's text
// only where nothing in the configuration can protect a term from the upstream (Q-CUR-279); where a block, an exclude pattern or a
// global claim could, and where that cannot be read, a link opens the site's search without the text. A fake format in process;
// microseconds, no data.
func TestR_CUR_029_ASiteSearchCarriesNoTextWhereTheGuardCanProtectATerm(t *testing.T) {
	ctx := context.Background()
	tg := Target{RepoID: 9, Repo: "it/go-remote", Format: "go", Upstream: "https://proxy.golang.org/"}
	site := discover.SiteSearch{Kind: discover.SitePackages, URL: "https://pkg.go.dev/search", Query: "q"}
	cat := &guideCatalogue{caps: discover.CatalogueCaps{Search: discover.SearchNone, Sizes: "unknown", Sites: []discover.SiteSearch{site}}}
	for _, tc := range []struct {
		guarded bool
		err     error
		query   string
	}{{false, nil, "q"}, {true, nil, ""}, {false, errors.New("the snapshot is not loaded"), ""}} {
		e, err := New(Options{
			Catalogues: func(string) (discover.Catalogue, bool) { return cat, true },
			Lender:     &fakeLender{}, Settings: defaults, Now: time.Now,
			Guarded: func(_ context.Context, repoID int64) (bool, error) { return repoID == 9 && tc.guarded, tc.err },
		})
		if err != nil {
			t.Fatal(err)
		}
		caps, err := e.Caps(ctx, tg)
		if err != nil || len(caps.Sites) != 1 || caps.Sites[0].Query != tc.query || caps.Sites[0].URL != site.URL {
			t.Errorf("guarded %v, error %v: sites %+v, %v; want the parameter %q", tc.guarded, tc.err, caps.Sites, err, tc.query)
		}
	}
	if cat.caps.Sites[0].Query != "q" {
		t.Error("the format's own sites were changed")
	}
}

// heldLender lends upstreams that answer a document the repository holds from its stored copy, without a request to the network, and
// record every name a request to the network would carry.
type heldLender struct {
	mu   sync.Mutex
	held map[string]bool
	sent []string
}

func (l *heldLender) Lend(_ context.Context, _ Target, o Lend) (discover.Upstream, error) {
	return &heldUpstream{l: l, spend: o.Spend}, nil
}

func (l *heldLender) sentNames() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.sent)
}

type heldUpstream struct {
	fakeUpstream
	l     *heldLender
	spend func(context.Context) error
}

func (u *heldUpstream) Document(ctx context.Context, name, _ string) ([]byte, bool, error) {
	if u.l.held[name] {
		return []byte("{}"), true, nil
	}
	if err := u.spend(ctx); err != nil {
		return nil, false, err
	}
	u.l.mu.Lock()
	defer u.l.mu.Unlock()
	u.l.sent = append(u.l.sent, name)
	return []byte("{}"), name != "absent", nil
}

// TestR_CUR_008_ALookupOfANameTheGuardWithholdsIsAnsweredFromWhatTheRepositoryHolds: a lookup by exact name asks the search guard about
// the name and every namespace it lies in (Q-CUR-280); a withheld name reaches no upstream, a package the repository holds is answered
// from its stored document and one it does not hold is no package, both Guarded, so the answer never says the upstream lacks it; its
// README is the stored one too. An explicit act (the check of an ask, a download ahead's preview) and a name the guard passes are asked
// of the upstream. A fake format and a fake upstream in process; milliseconds, no data.
func TestR_CUR_008_ALookupOfANameTheGuardWithholdsIsAnsweredFromWhatTheRepositoryHolds(t *testing.T) {
	ctx := context.Background()
	tgt := Target{RepoID: 7, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"}
	l := &heldLender{held: map[string]bool{"@acme/held": true}}
	var asked []string
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return &fakeCatalogue{}, true },
		Lender:     l, Settings: defaults, Now: time.Now,
		Withheld: func(_ context.Context, _ int64, term string) (bool, error) {
			asked = append(asked, term)
			return term == "@acme" || term == "secret-tool", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		found bool
	}{{"@acme/secret", false}, {"@acme/held", true}, {"secret-tool", false}} {
		p, err := e.Package(ctx, tgt, c.name, discover.VersionsRequest{})
		if err != nil || !p.Guarded || p.Found != c.found || p.Name != c.name {
			t.Errorf("R-CUR-008 the lookup of %s: %+v %v, want Guarded with found %v", c.name, p, err, c.found)
		}
	}
	if sent := l.sentNames(); len(sent) != 0 {
		t.Fatalf("R-CUR-008 withheld lookups sent %q to the upstream", sent)
	}
	if want := []string{"@acme", "@acme", "secret-tool"}; !slices.Equal(asked, want) {
		t.Errorf("R-CUR-008 the guard was asked %q, want %q (the namespace first, then nothing more once it withholds)", asked, want)
	}
	if p, err := e.Package(ctx, tgt, "left-pad", discover.VersionsRequest{}); err != nil || p.Guarded || !p.Found {
		t.Errorf("R-CUR-008 a lookup the guard passes: %+v %v", p, err)
	}
	explicit := tgt
	explicit.Explicit = true
	if p, err := e.Versions(ctx, explicit, "@acme/secret", discover.VersionsRequest{Limit: 1}); err != nil || !p.Found {
		t.Errorf("R-CUR-008 an explicit act's lookup of a withheld name: %+v %v, want it asked of the upstream", p, err)
	}
	if sent := l.sentNames(); !slices.Equal(sent, []string{"left-pad", "@acme/secret"}) {
		t.Errorf("R-CUR-008 the upstream received %q, want the passed name and the explicit act's", sent)
	}
	if _, err := e.Versions(ctx, tgt, "@acme/secret", discover.VersionsRequest{Limit: 1}); code(err) != errs.CodeCatalogueNotFound {
		t.Errorf("R-CUR-008 a withheld name's versions outside an explicit act: %v, want catalogue_not_found", err)
	}
	doc, _ := guardedEngine(t, &documented{}, &fakeLender{}, "asked")
	if r, err := doc.Readme(ctx, tgt, "asked", "1.0.0"); err != nil || r.Found || r.Version != "1.0.0" {
		t.Errorf("R-CUR-028 the README of a withheld name the repository does not hold: %+v %v, want none", r, err)
	}
}

// TestR_CUR_015_AnAskIsGuardedAsALookup: the guard of an ask asks about the name and every namespace it lies in, as a lookup does
// (Q-CUR-280, Q-CUR-282), and sends nothing to the upstream. A fake format and a fake upstream in process; microseconds, no data.
func TestR_CUR_015_AnAskIsGuardedAsALookup(t *testing.T) {
	ctx := context.Background()
	l := &fakeLender{}
	e, asked := guardedEngine(t, &fakeCatalogue{}, l, "@acme")
	if away, err := e.Withholds(ctx, 7, " @acme/secret "); err != nil || !away {
		t.Errorf("a name in a protected scope: %v %v, want withheld", away, err)
	}
	if away, err := e.Withholds(ctx, 7, "left-pad"); err != nil || away {
		t.Errorf("a name nothing protects: %v %v, want passed", away, err)
	}
	if want := []string{"@acme", "left-pad"}; !slices.Equal(*asked, want) {
		t.Errorf("the guard was asked %q, want %q", *asked, want)
	}
	if gets, _ := l.totals(); gets != 0 {
		t.Errorf("the guard sent %d requests to the upstream", gets)
	}
}

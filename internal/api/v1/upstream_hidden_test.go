package v1

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// countingLender counts the upstreams the engine borrows: one per call that would reach the upstream.
type countingLender struct{ lent int }

func (l *countingLender) Lend(context.Context, catalogue.Target, catalogue.Lend) (discover.Upstream, error) {
	l.lent++
	return nil, nil
}

// everyPackage is an upstream that has every package, at one version, without a request of its own.
type everyPackage struct{}

func (everyPackage) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{Search: discover.SearchUpstream, Sizes: "unknown"}, nil
}

func (everyPackage) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{Done: true}, nil
}

func (everyPackage) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{Done: true}, nil
}

func (everyPackage) Package(_ context.Context, _ discover.Upstream, name string, _ discover.VersionsRequest) (discover.PackageInfo, error) {
	return discover.PackageInfo{Found: true, Name: name, Description: "upstream text", Versions: []discover.VersionFacts{{Version: "1.0.0"}}, Done: true}, nil
}

// TestR_CUR_009_ALookupHidesFromAReaderWhatTheSearchHides: in mode onlyAllowed a caller who may not set rules looks a package the rules do
// not deliver up and is answered its name, its decision and the note notAllowed, with no version and no word of the upstream's, without
// the upstream being asked (Q-CUR-280), as the search and the levels leave such a hit out; a delivered package is looked up, and whoever
// may set rules is answered every package with its versions. A fake format and engine in process; microseconds, no data.
func TestR_CUR_009_ALookupHidesFromAReaderWhatTheSearchHides(t *testing.T) {
	ctx := context.Background()
	base := repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "npm-remote"}, Class: repository.Remote, Format: "npm"}
	repo, err := repository.WithRules(base, rc.OnlyAllowed, []rules.Rule{{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow}},
		repository.DeliveryCanon(nil, "npm"))
	if err != nil {
		t.Fatal(err)
	}
	l := &countingLender{}
	eng, err := catalogue.New(catalogue.Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return everyPackage{}, true },
		Lender:     l,
		Settings:   func() catalogue.Settings { return catalogue.Settings{Timeout: time.Second} },
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	s.o.UpstreamCatalogue = UpstreamCatalogueServices{Engine: eng}
	call := func(manager bool) catalogueCall {
		return catalogueCall{ctx: ctx, repo: repo, reads: everyName, rules: repo.Delivery(), manager: manager, t: catalogue.Target{RepoID: 7, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"}}
	}

	out, err := s.upstreamPackage(call(false), " internal-tool ", discover.VersionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if vs, _ := out["versions"].([]map[string]any); out["name"] != "internal-tool" || out["note"] != noteNotAllowed || len(vs) != 0 || out["description"] != "" || out["readme"] != false {
		t.Errorf("R-CUR-009 a reader's lookup of a package not allowed = %v, want its name, no version and the note notAllowed", out)
	}
	if d, ok := out["delivery"].(map[string]any); ok && d["delivered"] != false {
		t.Errorf("R-CUR-009 the hidden package's delivery = %v", d)
	}
	if l.lent != 0 {
		t.Fatalf("R-CUR-009 a reader's lookup of a hidden package asked the upstream %d times", l.lent)
	}
	if _, hide := call(false).hidden("internal-tool"); !hide {
		t.Error("R-CUR-009 the search's and the levels' rule does not hide what the lookup hides")
	}

	out, err = s.upstreamPackage(call(false), "left-pad", discover.VersionsRequest{})
	if vs, _ := out["versions"].([]map[string]any); err != nil || len(vs) != 1 || out["note"] != nil {
		t.Errorf("R-CUR-009 a reader's lookup of a delivered package = %v %v, want its version", out, err)
	}
	out, err = s.upstreamPackage(call(true), "internal-tool", discover.VersionsRequest{})
	if vs, _ := out["versions"].([]map[string]any); err != nil || len(vs) != 1 || out["note"] != nil || out["description"] != "upstream text" {
		t.Errorf("R-CUR-009 a decider's lookup of a package not allowed = %v %v, want its versions", out, err)
	}
	if l.lent != 2 {
		t.Errorf("R-CUR-009 the delivered package and the decider's lookup asked the upstream %d times, want 2", l.lent)
	}
}

// storedAs is an upstream that stores every package under another name, as a Galaxy stores the role geerlingguy.docker as role/10923.
type storedAs struct{ everyPackage }

func (storedAs) Package(_ context.Context, _ discover.Upstream, name string, _ discover.VersionsRequest) (discover.PackageInfo, error) {
	return discover.PackageInfo{Found: true, Name: "role/10923", DisplayName: name, Description: "upstream text", Versions: []discover.VersionFacts{{Version: "8.0.1"}}, Done: true}, nil
}

// TestR_CUR_009_ALookupHidesWhatTheRulesDoNotDeliverUnderTheNameTheAnswerStores: a name typed as a person knows the package
// (geerlingguy.docker) that the rules deliver, whose upstream answers it under the name the repository stores (role/10923, Q-CUR-293),
// is decided again under that name: a reader in mode onlyAllowed is answered the hidden package under the name typed, with no version and
// no word of the answer, when the rules do not deliver the stored name, and the package with its display name when they deliver both
// (Q-ANS-169).
// A fake format and engine in process; microseconds, no data.
func TestR_CUR_009_ALookupHidesWhatTheRulesDoNotDeliverUnderTheNameTheAnswerStores(t *testing.T) {
	ctx := context.Background()
	base := repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "galaxy"}, Class: repository.Remote, Format: "npm"}
	eng, err := catalogue.New(catalogue.Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return storedAs{}, true },
		Lender:     &countingLender{},
		Settings:   func() catalogue.Settings { return catalogue.Settings{Timeout: time.Second} },
	})
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(t *testing.T, allowed ...string) map[string]any {
		t.Helper()
		var set []rules.Rule
		for _, n := range allowed {
			set = append(set, rules.Rule{Kind: rc.KindPackage, Name: n, Effect: rc.Allow})
		}
		repo, err := repository.WithRules(base, rc.OnlyAllowed, set, repository.DeliveryCanon(nil, "npm"))
		if err != nil {
			t.Fatal(err)
		}
		s := &Server{}
		s.o.UpstreamCatalogue = UpstreamCatalogueServices{Engine: eng}
		c := catalogueCall{ctx: ctx, repo: repo, reads: everyName, rules: repo.Delivery(), t: catalogue.Target{RepoID: 7, Repo: "it/galaxy", Format: "npm", Upstream: "https://registry.example/"}}
		out, err := s.upstreamPackage(c, "geerlingguy.docker", discover.VersionsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := lookup(t, "geerlingguy.docker")
	if vs, _ := out["versions"].([]map[string]any); out["name"] != "geerlingguy.docker" || out["note"] != noteNotAllowed || len(vs) != 0 || out["displayName"] != nil {
		t.Errorf("R-CUR-009 the stored name not delivered = %v, want the typed name hidden", out)
	}
	out = lookup(t, "geerlingguy.docker", "role/10923")
	if vs, _ := out["versions"].([]map[string]any); out["name"] != "role/10923" || out["displayName"] != "geerlingguy.docker" || len(vs) != 1 {
		t.Errorf("R-CUR-009 the stored name delivered = %v, want role/10923 named geerlingguy.docker with its version", out)
	}
}

// TestR_CUR_009_ALookupWithoutTheRulesAnswers503: an operation of the catalogue whose repository's delivery rules cannot be read answers 503
// before anything is decided or asked, so no package is shown as delivered that the rules hold back (Q-CUR-110). Unit, the decision point
// of queueSource, microseconds, no data.
func TestR_CUR_009_ALookupWithoutTheRulesAnswers503(t *testing.T) {
	s := queueServer(t, &memQueue{})
	repo, err := repository.Build(1, 1, queueRemotes[0].Key, repository.Remote, "npm", []byte(`{"remote":{"url":"https://registry.example/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, acc, err := s.downloadAccess(httpcaller.WithPrincipal(t.Context(), queueCaller(t, "mia", false)), repo.Name)
	if err != nil {
		t.Fatal(err)
	}
	s.o.UpstreamCatalogue.Decider = unreadableRules{}
	_, err = s.catalogueCallOf(ctx, acc, repo.Name, repo)
	if e, ok := errs.As(err); !ok || e.Status() != http.StatusServiceUnavailable || e.RetryAfter == 0 {
		t.Errorf("a lookup without the rules: %v, want 503 with a retry hint", err)
	}
	s.o.UpstreamCatalogue.Decider = deliversOnly{}
	if c, err := s.catalogueCallOf(ctx, acc, repo.Name, repo); err != nil || c.rules.Package("left-pad").Delivered {
		t.Errorf("a lookup with the rules: %v, want the call on them", err)
	}
}

// TestR_CUR_009_TheCatalogueTellsOnlyTheNamesTheCallerReads: whoever reads some names of a remote found every name of its upstream in the
// search, the levels, the lookup and the verdicts (SR-009). A name the caller does not read is left out of the pages without a word, also
// for a manager, and withheld counts what the rules hold back alone; its lookup, its verdicts and its README answer as a name the upstream
// does not have, and the upstream is not asked; the name the upstream stores a package under is decided as well. Unit, the decision point
// of queueSource, a fake format and engine, milliseconds.
func TestR_CUR_009_TheCatalogueTellsOnlyTheNamesTheCallerReads(t *testing.T) {
	s := queueServer(t, &memQueue{})
	base := repository.Repository{ID: "1", Name: queueRemotes[0].Key, Class: repository.Remote, Format: "npm"}
	repo, err := repository.WithRules(base, rc.OnlyAllowed, []rules.Rule{{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow}}, repository.DeliveryCanon(nil, "npm"))
	if err != nil {
		t.Fatal(err)
	}
	var cat discover.Catalogue = everyPackage{}
	l := &countingLender{}
	eng, err := catalogue.New(catalogue.Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return cat, true }, Lender: l,
		Settings: func() catalogue.Settings { return catalogue.Settings{Timeout: time.Second} },
	})
	if err != nil {
		t.Fatal(err)
	}
	s.o.UpstreamCatalogue = UpstreamCatalogueServices{Engine: eng}
	hits := []discover.Hit{{Name: "left-pad"}, {Name: "secret-lib"}, {Name: "left-held"}}
	for _, tc := range []struct {
		name     string
		caller   httpcaller.Principal
		manager  bool
		pages    string
		withheld int
		total    any
	}{
		{"a reader of every name", queueCaller(t, "mia", false), false, "left-pad", 2, 3},
		{"a reader of some names", queueCaller(t, "pia", true), false, "left-pad", 1, nil},
		{"a manager whose token reads some names", queueCaller(t, "lead", true), true, "left-pad left-held", 0, nil},
	} {
		t.Run("R-CUR-009 "+tc.name, func(t *testing.T) {
			ctx := httpcaller.WithPrincipal(t.Context(), tc.caller)
			ctx, acc, err := s.downloadAccess(ctx, repo.Name)
			if err != nil {
				t.Fatal(err)
			}
			reads, err := readsOf(ctx, acc, repo.Name, "npm")
			if err != nil {
				t.Fatal(err)
			}
			c := catalogueCall{
				ctx: ctx, key: repo.Name, acc: acc, repo: repo, manager: tc.manager, reads: reads, rules: repo.Delivery(),
				t: catalogue.Target{RepoID: 1, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"},
			}
			rows, withheld, err := s.hitRows(c, hits)
			names := make([]string, len(rows))
			for i, r := range rows {
				names[i], _ = r["name"].(string)
			}
			if err != nil || strings.Join(names, " ") != tc.pages || withheld != tc.withheld || toldTotal(c, 3) != tc.total {
				t.Errorf("the page %v, withheld %d, total %v, %v; want %q, %d, %v", names, withheld, toldTotal(c, 3), err, tc.pages, tc.withheld, tc.total)
			}
			if tc.total != nil {
				return // the reader of every name is told what the rules let it, which the tests above hold
			}
			asked := l.lent
			const missing = "The upstream of it/npm-remote does not have a package named secret-lib."
			_, err = s.upstreamPackage(c, "secret-lib", discover.VersionsRequest{})
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeCatalogueNotFound || e.Detail != missing {
				t.Errorf("the lookup: %v, want 404 catalogue_not_found as for a name the upstream does not have", err)
			}
			_, err = s.verdicts(c, "secret-lib", []string{"1.0.0"})
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeCatalogueNotFound || e.Detail != missing {
				t.Errorf("the verdicts: %v, want the lookup's 404", err)
			}
			if _, err = s.verdicts(c, "left-held", []string{"1.0.0"}); (err == nil) != tc.manager {
				t.Errorf("the verdicts of a package held back by a rule: %v, want them %v", err, tc.manager)
			}
			for name, want := range map[string]bool{"left-pad": true, "secret-lib": false, " secret-lib ": false, "left-held": tc.manager} {
				if err := s.readmeShown(c, name); (err == nil) != want {
					t.Errorf("the README of %q: %v, want it %v", name, err, want)
				}
			}
			if l.lent != asked {
				t.Errorf("the upstream was asked %d times for names the caller does not read", l.lent-asked)
			}
			cat = storedAs{}
			defer func() { cat = everyPackage{} }()
			_, err = s.upstreamPackage(c, "left-pad", discover.VersionsRequest{})
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeCatalogueNotFound || strings.Contains(e.Detail, "role/") {
				t.Errorf("a name stored under one the caller does not read: %v, want 404 under the name typed", err)
			}
		})
	}
}

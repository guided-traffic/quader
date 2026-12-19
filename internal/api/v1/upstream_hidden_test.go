package v1

import (
	"context"
	"testing"
	"time"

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

// setDecider decides on the repository's own rule set, as repository.Decider does on the snapshot.
type setDecider struct{ set *rules.Set }

func (d setDecider) Decide(_ context.Context, _, name, version string) rc.Decision {
	return d.set.Decide(name, version)
}

func (d setDecider) Package(_ context.Context, _, name string) rc.Decision {
	return d.set.Package(name)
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
	s.o.UpstreamCatalogue = UpstreamCatalogueServices{Engine: eng, Decider: setDecider{repo.Delivery()}}
	call := func(manager bool) catalogueCall {
		return catalogueCall{ctx: ctx, repo: repo, manager: manager, t: catalogue.Target{RepoID: 7, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"}}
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
	if _, hide := s.hidden(call(false), "internal-tool"); !hide {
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
		s.o.UpstreamCatalogue = UpstreamCatalogueServices{Engine: eng, Decider: setDecider{repo.Delivery()}}
		c := catalogueCall{ctx: ctx, repo: repo, t: catalogue.Target{RepoID: 7, Repo: "it/galaxy", Format: "npm", Upstream: "https://registry.example/"}}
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

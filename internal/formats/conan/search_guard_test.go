package conan

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// guardedPlan plans a virtual repository's remote member and keeps the names below acme- and boost- away from it, as claims on acme-* and
// boost-* do: the plan of such a name leaves the member out, and the guard of a typed word holds the stems acme and boost as well.
type guardedPlan struct{ proceedResolver }

func (guardedPlan) Plan(_ context.Context, _ *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	out := &formats.VirtualPlan{Admitted: true}
	if !strings.HasPrefix(info.RoutingName, "acme-") && !strings.HasPrefix(info.RoutingName, "boost-") {
		out.Members = []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}
	}
	return out, nil
}

func (guardedPlan) KeepsAway(_ context.Context, _ *formats.Request, _ formats.RepoRef, term string) (bool, error) {
	return strings.HasPrefix(term+"-", "acme-") || strings.HasPrefix(term+"-", "boost-"), nil
}

// stemmed is the kit's resolver of a remote with the stem of a blocked prefix kept away as well, as the production host's keeps it.
type stemmed struct{ formattest.Resolver }

func (r stemmed) KeepsAway(ctx context.Context, rq *formats.Request, m formats.RepoRef, term string) (bool, error) {
	away, err := r.Resolver.KeepsAway(ctx, rq, m, term)
	return away || rq.Repo.Delivery().Blocks(term+"-"), err
}

// TestR_CONAN_019_APatternOfAProtectedNameStaysHere: a pattern over several names that spells one a rule blocks or a claim protects asks
// no upstream, on the remote and through a virtual repository, and answers what the remote holds, marked partial. A pattern of one name, a version range among them, is
// judged exactly: the name beside a blocked or claimed prefix still asks, a name below it does not. Unit, no payload.
func TestR_CONAN_019_APatternOfAProtectedNameStaysHere(t *testing.T) {
	blocked := func(o *formattest.HostOptions) {
		o.Class, o.RemoteURL, o.Resolver = formats.Remote, kitUpstream, stemmed{}
		o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{
			{Kind: rc.KindSection, Pattern: "acme-*", Effect: rc.Block}, {Kind: rc.KindSection, Pattern: "boost-*", Effect: rc.Block},
		}}
	}
	virtual := func(o *formattest.HostOptions) {
		o.Class, o.Members, o.Resolver = formats.Virtual, []repository.Repository{vrepo(vRemote)}, guardedPlan{}
	}
	for _, c := range []struct {
		pattern string
		asks    bool
	}{
		{"acme-*", false},
		{"acme-secret", false},
		{"ACME-Secret", false},
		{"*acme-secret*", false},
		{"acme-secret/*", false},
		{"boost-secret/1.0", false},
		{"boost*", false},
		{"boost-*", false},
		{"boost/*", true},
		{"boost/1.86.0", true},
		{"boost", true},
		{"BOOST", true},
		{"zlib*", true},
		{"*", true},
	} {
		for name, edit := range map[string]func(*formattest.HostOptions){"remote": blocked, "virtual": virtual} {
			up := &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{Body: []byte(`{"results":[]}`)}, nil
			}}
			o := hostOptions()
			o.Remote = up
			edit(&o)
			res := read(t, formattest.NewHost(New(), o), pathSearch+"?q="+c.pattern)
			if asked := slices.Contains(up.Asked(), "query "+pathSearch); res.Code != http.StatusOK || res.Body.String() != `{"results":[]}` || asked != c.asks {
				t.Errorf("%s, %s: %d %s, asked the upstream: %v", name, c.pattern, res.Code, res.Body, asked)
			}
			if partial := res.Header().Get("Cache-Status") == cacheStatusPartial; partial == c.asks && strings.Contains(c.pattern, "*") && !strings.Contains(c.pattern, "/") {
				t.Errorf("%s, %s: marked partial: %v", name, c.pattern, partial)
			}
		}
	}
}

// TestR_CONAN_021_AHitIsJudgedByItsExactName: a virtual repository's search lists a recipe beside a claimed prefix of a remote member and
// leaves out the ones below it. Unit, no payload.
func TestR_CONAN_021_AHitIsJudgedByItsExactName(t *testing.T) {
	o := hostOptions()
	o.Class, o.Members, o.Resolver = formats.Virtual, []repository.Repository{vrepo(vRemote)}, guardedPlan{}
	o.Remote = &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		return &formats.QueryResult{Body: []byte(`{"results":["boost/1.85.0","boost/1.86.0","boost-secret/1.0"]}`)}, nil
	}}
	if res := read(t, formattest.NewHost(New(), o), pathSearch+"?q=*"); res.Body.String() != `{"results":["boost/1.85.0","boost/1.86.0"]}` {
		t.Errorf("%d %s", res.Code, res.Body)
	}
}

// TestR_REPO_005_TheSearchOfAVirtualRepositoryFollowsItsPatterns: the search of a virtual repository lists no recipe its own exclude
// pattern refuses or its include list leaves out, a local member's as little as a remote one's. Unit, two rows and a short answer.
func TestR_REPO_005_TheSearchOfAVirtualRepositoryFollowsItsPatterns(t *testing.T) {
	o := hostOptions()
	o.Class, o.Members = formats.Virtual, []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
	o.Resolver = formattest.Claimed{Prefix: "none-", Planned: []formats.PlannedMember{
		{Member: vLocal, Tier: formats.TierLocal}, {Member: vRemote, Tier: formats.TierRemote, Position: 1, MayFill: true},
	}}
	o.Remote = &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		return &formats.QueryResult{Body: []byte(`{"results":["corp-far/1.0","zlib/1.3"]}`)}, nil
	}}
	h := formattest.NewHost(New(), o)
	for i, name := range []string{"corp-near", "fmt"} {
		if err := heldRecipe(h, vLocal, int64(i), name, "1.0"); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		include, exclude []string
		want             string
	}{
		{nil, nil, `{"results":["corp-far/1.0","corp-near/1.0","fmt/1.0","zlib/1.3"]}`},
		{nil, []string{"corp-*"}, `{"results":["fmt/1.0","zlib/1.3"]}`},
		{[]string{"corp-*"}, nil, `{"results":["corp-far/1.0","corp-near/1.0"]}`},
	} {
		h.SetPatterns(t, c.include, c.exclude)
		if res := read(t, h, pathSearch+"?q=*"); res.Body.String() != c.want {
			t.Errorf("include %q, exclude %q: %d %s, want %s", c.include, c.exclude, res.Code, res.Body, c.want)
		}
	}
}

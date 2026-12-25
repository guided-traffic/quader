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

// guardedPlan plans a virtual repository's remote member and keeps the names below acme- away from it, as a claim on acme-* does.
type guardedPlan struct{ proceedResolver }

func (guardedPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}}, nil
}

func (guardedPlan) KeepsAway(_ context.Context, _ *formats.Request, _ formats.RepoRef, term string) (bool, error) {
	return strings.HasPrefix(term, "acme-"), nil
}

// TestR_CONAN_019_APatternOfAProtectedNameStaysHere: a pattern over several names that spells one a rule blocks or a claim protects asks
// no upstream, on the remote and through a virtual repository, and answers what the remote holds, marked partial; the version range of a
// name beside a blocked prefix still asks, since a pattern of one name is judged exactly. Unit, no payload.
func TestR_CONAN_019_APatternOfAProtectedNameStaysHere(t *testing.T) {
	blocked := func(o *formattest.HostOptions) {
		o.Class, o.RemoteURL = formats.Remote, kitUpstream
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
		{"boost/*", true},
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
			if partial := res.Header().Get("Cache-Status") == cacheStatusPartial; partial == c.asks && !strings.Contains(c.pattern, "/") {
				t.Errorf("%s, %s: marked partial: %v", name, c.pattern, partial)
			}
		}
	}
}

package v1

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// namesDecider answers the questions shadowNames asks; every other form, a decision or an audit, panics.
type namesDecider struct {
	authz.Decider
	owns       string              // the project the caller is an Owner of
	writes     bool                // the caller holds repositories:write-config
	reads      string              // the package the caller reads, in every repository that is known
	unknown    map[qname.Repo]bool // repositories the index lacks: nothing is read there
	begin, get error               // what Begin and Know fail with
	owned      map[string]int      // how often each project's Owner was asked about
}

func (d *namesDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return authz.BuildIndex(&authz.Snapshot{}, nil, nil), d.begin
}

func (d *namesDecider) Know(_ context.Context, idx *authz.Index, _ authz.Subject, key qname.Repo) (*authz.Index, error) {
	if d.get == nil {
		delete(d.unknown, key)
	}
	return idx, d.get
}

func (d *namesDecider) OwnsOn(_ *authz.Index, _ authz.Subject, project string) bool {
	d.owned[project]++
	return project == d.owns
}

func (d *namesDecider) HoldsOn(_ *authz.Index, _ authz.Subject, permission string) bool {
	return d.writes && permission == "repositories:write-config"
}

func (d *namesDecider) MemberUsableOn(_ context.Context, _ *authz.Index, _ authz.Subject, member qname.Repo, c authz.Coordinate) (read, fill bool) {
	return d.reads != "" && c.Package == d.reads && c.Repository == member && c.Actions[0] == authz.Read && !d.unknown[member], false
}

// TestR_REPO_048_WhoIsToldAShadowedName is the audience of a name in the refusal of a change that shadows (Q-REPO-15350): an Owner of the
// project of the repository that holds it, a holder of repositories:write-config, as a provisioning choice narrowed to projects in those
// alone, and who reads the package there. A question that fails withholds the name, and a repository the request's index lacks is learnt
// before that is final. Unit tier, milliseconds.
func TestR_REPO_048_WhoIsToldAShadowedName(t *testing.T) {
	here, there := qname.Repo{Project: "web", Key: "npm-local"}, qname.Repo{Project: "shop", Key: "npm-local"}
	user := httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u", Name: "alice"}
	narrowed := provisioningPrincipal(claims.Provisioning{Projects: []string{"web"}}, true)
	down := errors.New("unavailable")
	for name, c := range map[string]struct {
		caller      httpcaller.Principal
		dec         *namesDecider // nil: no decision point is wired
		here, there bool
	}{
		"an Owner, in its project":                       {user, &namesDecider{owns: "web"}, true, false},
		"a holder of repositories:write-config":          {user, &namesDecider{writes: true}, true, true},
		"a provisioning choice of every project":         {provisioningPrincipal(claims.Provisioning{All: true}, true), &namesDecider{writes: true}, true, true},
		"a provisioning choice narrowed to the project":  {narrowed, &namesDecider{writes: true}, true, false},
		"that choice, which reads the package elsewhere": {narrowed, &namesDecider{writes: true, reads: "acme-a"}, true, true},
		"a reader of the package":                        {user, &namesDecider{reads: "acme-a"}, true, true},
		"a reader of another package":                    {user, &namesDecider{reads: "acme-b"}, false, false},
		"a holder of manage who reads nothing":           {user, &namesDecider{}, false, false},
		"an index that cannot be had":                    {user, &namesDecider{owns: "web", writes: true, reads: "acme-a", begin: down}, false, false},
		"no decision point":                              {user, nil, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := &Server{}
			if c.dec != nil {
				c.dec.owned = map[string]int{}
				s.o.Repositories.Authz = c.dec
			}
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", nil)
			r = r.WithContext(httpcaller.WithPrincipal(r.Context(), c.caller))
			by := s.repositoryCaller(r)
			for range 2 {
				if got := by.Told(r.Context(), here, "acme-a"); got != c.here {
					t.Errorf("told of the repository of the project: %v, want %v", got, c.here)
				}
				if got := by.Told(r.Context(), there, "acme-a"); got != c.there {
					t.Errorf("told of the repository of another project: %v, want %v", got, c.there)
				}
			}
			if c.dec != nil && c.dec.begin == nil && (c.dec.owned["web"] != 1 || c.dec.owned["shop"] != 1) {
				t.Errorf("the projects were asked about %v times, want once each", c.dec.owned)
			}
			by.Learn(r.Context(), []qname.Repo{here}) // without a holder there is nothing to learn
		})
	}

	t.Run("a repository the request's index lacks", func(t *testing.T) {
		for _, fails := range []error{nil, down} {
			dec := &namesDecider{reads: "acme-a", unknown: map[qname.Repo]bool{here: true}, get: fails, owned: map[string]int{}}
			s := &Server{}
			s.o.Repositories.Authz = dec
			by := s.repositoryCaller(httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", nil))
			if by.Told(t.Context(), here, "acme-a") {
				t.Error("told of a repository the index lacks")
			}
			by.Learn(t.Context(), []qname.Repo{here})
			if got := by.Told(t.Context(), here, "acme-a"); got != (fails == nil) {
				t.Errorf("told after the learning that failed with %v: %v", fails, got)
			}
		}
	})
}

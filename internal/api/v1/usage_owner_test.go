package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/store"
	"github.com/guided-traffic/quader/internal/limits/usage"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// askedRepos counts the repositories asked for by name.
type askedRepos struct {
	fakeReader
	asked int
}

func (a *askedRepos) ByName(ctx context.Context, name qname.Repo) (repository.Repository, error) {
	a.asked++
	return a.fakeReader.ByName(ctx, name)
}

// emptyRunner runs a transaction that is not PostgreSQL's: the usage reader reads no rows in it.
type emptyRunner struct{}

func (emptyRunner) InTx(_ context.Context, fn func(tx meta.Tx) error) error { return fn(nil) }

// oneUser is a principal store of one user.
type oneUser struct{ id, name string }

func (o oneUser) ByID(context.Context, string) (principal.Principal, error) {
	return principal.Principal{ID: o.id, Name: o.name}, nil
}

func (o oneUser) ByName(_ context.Context, _ principal.Kind, name string) (principal.Principal, error) {
	if name != o.name {
		return principal.Principal{}, errs.E(errs.NotFound, errs.CodeNotFound, "no such principal")
	}
	return principal.Principal{ID: o.id, Name: o.name}, nil
}

func (o oneUser) Groups(context.Context, string) ([]principal.GroupRef, error) { return nil, nil }

// ownerOfWeb is a server whose caller owns the project web and holds no capability.
func ownerOfWeb(l LimitsServices) *Server {
	s := &Server{}
	l.Store, l.Engine = &store.Store{}, &limits.Engine{}
	s.o.Limits, s.o.Access = l, projectCaller{owns: map[string]bool{"web": true}}
	return s
}

// R-LIM-033: an Owner who names a place outside its project gets one 403, whether the place exists or not, and nothing is looked up;
// a repository its own project lacks is 404, and a place of another form 422. Unit with fakes, milliseconds, no data.
func TestR_LIM_033_APlaceOutsideTheOwnersProjectAnswersTheSameWhetherItExists(t *testing.T) {
	repos := &askedRepos{fakeReader: fakeReader{map[string]repository.Repository{"existing": {ID: "7"}}}}
	projects := 0
	s := ownerOfWeb(LimitsServices{Repos: repos, Projects: func(_ context.Context, key string) (string, error) {
		projects++
		if key != "shop" {
			return "", errs.E(errs.NotFound, errs.CodeNotFound, "No project has this key.")
		}
		return "p-shop", nil
	}})
	ask := func(place string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ListLimitBlocks(w, httptest.NewRequest(http.MethodGet, "/api/v1/limits/blocks", nil), gen.ListLimitBlocksParams{Place: &place})
		return w
	}
	var first any
	for _, place := range []string{"repository:shop/missing", "repository:shop/existing", "project:shop", "project:missing"} {
		m := problem(t, ask(place), 403, errs.CodeForbidden)
		if first == nil {
			first = m["detail"]
		}
		if m["detail"] != first {
			t.Errorf("%s answers %q, the first place %q", place, m["detail"], first)
		}
	}
	if repos.asked+projects != 0 {
		t.Errorf("%d repositories and %d projects were looked up for a caller who may not name them", repos.asked, projects)
	}
	problem(t, ask("repository:web/missing"), 404, errs.CodeRepositoryNotFound)
	for _, place := range []string{"web", "repository:web", "bastion:edge"} {
		problem(t, ask(place), 422, errs.CodeValidation)
	}
}

// R-LIM-034: an Owner without usage:read opens the detail of a subject its project's usage list can show and of itself; a subject the
// project never saw answers the 404 of a name nobody holds, for a user, a CI issuer and a kind alike. Unit with fakes and a usage store
// without rows, milliseconds, no data.
func TestR_LIM_034_AnOwnersDetailOfASubjectTheProjectNeverSawIsTheOneOfAnUnknownName(t *testing.T) {
	const alice = "0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e11"
	l := LimitsServices{Repos: fakeReader{}, Principals: oneUser{alice, "alice"}, CI: oneIssuer{"gitlab-main", "i-1"}, Usage: usage.Reader{Runner: emptyRunner{}}}
	s := ownerOfWeb(l)
	var first any
	for _, c := range [][2]string{
		{"user", "alice"}, {"user", "nobody"}, {"ci", "gitlab-main:1"}, {"ci", "gitlab-none:1"}, {"certificate", "CN=scanner"}, {"nokind", "x"},
	} {
		w := httptest.NewRecorder()
		s.GetProjectUsageSubject(w, httptest.NewRequest(http.MethodGet, "/", nil), "web", c[0], c[1], gen.GetProjectUsageSubjectParams{})
		m := problem(t, w, 404, errs.CodeNotFound)
		if first == nil {
			first = m["detail"]
		}
		if m["detail"] != first {
			t.Errorf("%s/%s answers %q, the first %q", c[0], c[1], m["detail"], first)
		}
	}
	self := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: alice, Kind: httpcaller.KindUser, Name: "alice"})
	if err := s.ownerOpensSubject(self, l, "web", limits.Subject{Kind: limits.KindUser, Ref: alice}); err != nil {
		t.Errorf("an Owner without usage does not open its own detail: %v", err)
	}
}

// R-LIM-035: the explanation of a CI project names its repository's path, so an Owner explains one only where its project's usage shows
// it, as a user and a technical token. Unit with a usage store without rows, microseconds.
func TestR_LIM_035_AnOwnerExplainsNoCIProjectItsProjectNeverSaw(t *testing.T) {
	l := LimitsServices{Repos: fakeReader{}, Usage: usage.Reader{Runner: emptyRunner{}}}
	for _, k := range []limits.SubjectKind{limits.KindUser, limits.KindTechnicalToken, limits.KindCI} {
		wantRefusal(t, (&Server{}).ownerSeesSubject(context.Background(), l, "web", limits.Subject{Kind: k, Ref: "x"}), 404, errs.CodeNotFound)
	}
	if err := (&Server{}).ownerSeesSubject(context.Background(), l, "web", limits.Subject{Kind: limits.KindAnonymous, Ref: "198.51.100.7"}); err != nil {
		t.Errorf("an address: %v", err)
	}
}

// R-LIM-031: how many rules of the installation name a profile and who wrote it are for a holder of limits:read; an Owner's answer has
// them null and keeps the figures. Unit, microseconds.
func TestR_LIM_031_AProfilesUseAndAuthorsAreForAReaderOfTheLimits(t *testing.T) {
	l := LimitsServices{Principals: oneUser{"u-1", "ada"}}
	p := limits.Profile{Key: "partners", Name: "Partners", CreatedBy: "u-1", UpdatedBy: "u-1"}
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: "u-2", Kind: httpcaller.KindUser, Name: "bo"})
	owner := (&Server{}).profileRep(ctx, l, p, [2]int64{3, 1}, false)
	reader := (&Server{}).profileRep(ctx, l, p, [2]int64{3, 1}, true)
	for _, k := range []string{"usedBy", "createdBy", "updatedBy"} {
		if v, has := owner[k]; !has || v != nil {
			t.Errorf("an Owner reads %s = %v (present: %t), want null", k, v, has)
		}
		if reader[k] == nil {
			t.Errorf("a reader of the limits reads no %s", k)
		}
	}
	if owner["name"] != "Partners" || owner["figures"] == nil {
		t.Errorf("an Owner's profile lacks what it picks it by: %v", owner)
	}
}

// R-LIM-034: in the list of some repositories or of one place a block marks a subject only at a place its usage there was counted at;
// the instance's list counts every block; the latest end is shown. Unit, microseconds.
func TestR_LIM_034_ABlockElsewhereDoesNotMarkARowOfAProjectsList(t *testing.T) {
	soon, late := time.Unix(1000, 0), time.Unix(2000, 0)
	blocks := map[string]time.Time{"repository:1": soon, "instance": soon.Add(time.Second), "repository:9": late}
	project := usage.Scope{Repos: []int64{1}}
	for name, c := range map[string]struct {
		places []string
		scope  usage.Scope
		want   time.Time
	}{
		"a block of another project":               {[]string{"repository:2"}, project, time.Time{}},
		"a subject without usage of the last day":  {nil, project, time.Time{}},
		"the later of the blocks at its places":    {[]string{"repository:1", "instance"}, project, soon.Add(time.Second)},
		"one place of the installation, elsewhere": {[]string{"repository:2"}, usage.Scope{Place: usage.PlaceInstallation}, time.Time{}},
		"every block in the instance's list":       {[]string{"repository:1"}, usage.Scope{}, late},
	} {
		if got := blockedUntil(blocks, c.places, c.scope); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

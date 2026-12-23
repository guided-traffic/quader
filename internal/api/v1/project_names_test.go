package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/quota"
)

// countingProjects is fakeProjects that counts the reads of one project.
type countingProjects struct {
	fakeProjects
	gets *int
}

func (c countingProjects) Get(ctx context.Context, key string) (project.Project, error) {
	*c.gets++
	return c.fakeProjects.Get(ctx, key)
}

// TestR_AUTHZ_035_NoProjectKeyIsToldWhileNothingIsPublic: while no level opens anything to a caller without a credential, the reads
// of a project and of its storage quota answer it the same 401 for a stored and for a missing key, before the project is read.
func TestR_AUTHZ_035_NoProjectKeyIsToldWhileNothingIsPublic(t *testing.T) {
	gets := 0
	s := newSetup(t, func(o *Options) {
		o.Access = projectCaller{anonymous: true}
		o.Authz.Projects = countingProjects{fakeProjects{all: []project.Project{{ID: "id-web", Key: "web", Visibility: "private"}}}, &gets}
		o.Repositories.PublicContent = func(context.Context) bool { return false }
		o.Quota = &quota.Service{}
	}, nil)
	for _, suffix := range []string{"", "/storage-quota"} {
		t.Run("R-AUTHZ-035 GET /projects/{key}"+suffix, func(t *testing.T) {
			answer := func(key string) map[string]any {
				path := "/api/v1/projects/" + key + suffix
				w := s.get(path)
				var doc map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil || w.Code != 401 {
					t.Errorf("%s: %d %s, want 401 (%v)", path, w.Code, w.Body, err)
				}
				// What names the request itself differs between any two requests.
				for _, own := range []string{"instance", "requestId", "traceId"} {
					delete(doc, own)
				}
				return doc
			}
			if stored, missing := fmtJSON(t, answer("web")), fmtJSON(t, answer("nope")); stored != missing {
				t.Errorf("a stored key answers %s, a missing one %s", stored, missing)
			}
		})
	}
	if gets != 0 {
		t.Errorf("the project was read %d times for a caller without a credential, want none", gets)
	}
}

// countingMarkers is the markers' database of a project no pipeline marked; it counts the reads.
type countingMarkers struct{ reads *int }

func (c countingMarkers) Read(context.Context, func(q.DBTX) error) error {
	*c.reads++
	return nil
}

// TestR_AUTHZ_026_AProjectNamesItsPeopleByWhoAsks: the list and the read of a project name its Owners, its creator and its last editor
// to an internal caller at the main installation's own door, to a member and to a holder of projects:read; for any other caller
// who sees the project the three are null, never an empty list or text, which mean "no Owner" and "no longer exists". The marker of
// a pipeline is read only for a member and a holder of projects:read (Q-AUTHZ-470).
func TestR_AUTHZ_026_AProjectNamesItsPeopleByWhoAsks(t *testing.T) {
	open := project.Project{
		ID: "id-web", Key: "web", DisplayName: "Web", Visibility: "public", Version: 1, CreatedBy: "user:root", UpdatedBy: "user:olga",
		Members: []project.Member{
			{Project: "web", Principal: project.PrincipalRef{Kind: project.KindGroup, Name: "web-leads"}, Role: authz.ProjectRoleOwner},
			{Project: "web", Principal: project.PrincipalRef{Kind: project.KindUser, Name: "olga"}, Role: authz.ProjectRoleOwner},
		},
	}
	member := projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleReader}}
	reader := projectCaller{caps: map[string]bool{"projects:read": true}}
	for _, c := range []struct {
		name                       string
		caller                     projectCaller
		anonymous, external, proxy bool
		names, marker              bool
	}{
		{name: "a caller without a credential", caller: projectCaller{anonymous: true}, anonymous: true},
		{name: "an external user who is no member", external: true},
		{name: "an internal user through a Bastion who is no member", proxy: true},
		{name: "an internal user who is no member", names: true},
		{name: "a member", caller: member, names: true, marker: true},
		{name: "an external member", caller: member, external: true, names: true, marker: true},
		{name: "a member through a Bastion", caller: member, proxy: true, names: true, marker: true},
		{name: "an external holder of projects:read, who lists the members", caller: reader, external: true, names: true, marker: true},
	} {
		t.Run("R-AUTHZ-026 "+c.name, func(t *testing.T) {
			markers := 0
			authn := authed
			if c.external {
				authn = externalUser
			}
			if c.anonymous {
				authn = nil
			}
			s := newSetup(t, func(o *Options) {
				o.Access = c.caller
				o.Authz.Projects = fakeProjects{all: []project.Project{open}}
				o.API.Config = apiConfigForTest()
				o.Repositories.PublicContent = func(context.Context) bool { return true }
				o.Managed = managed.NewReader(countingMarkers{&markers})
			}, authn)
			get := func(path string) []byte {
				r := httptest.NewRequest("GET", path, nil)
				if c.proxy {
					r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{Bastion: "partners", BastionID: "b-1"}))
				}
				w := httptest.NewRecorder()
				s.handler.ServeHTTP(w, r)
				if w.Code != 200 {
					t.Fatalf("%s: %d %s", path, w.Code, w.Body)
				}
				return w.Body.Bytes()
			}
			var doc map[string]any
			var page struct {
				Items []map[string]any `json:"items"`
			}
			if err := json.Unmarshal(get("/api/v1/projects/web"), &doc); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(get("/api/v1/projects"), &page); err != nil || len(page.Items) != 1 {
				t.Fatalf("list: %v, %d items", err, len(page.Items))
			}
			want := `null null null`
			if c.names {
				want = `["group:web-leads","user:olga"] "user:root" "user:olga"`
			}
			for where, p := range map[string]map[string]any{"read": doc, "list": page.Items[0]} {
				for _, field := range []string{"owners", "createdBy", "updatedBy"} {
					if _, present := p[field]; !present {
						t.Errorf("%s: %s is absent, want it null where it is withheld", where, field)
					}
				}
				if got := fmtJSON(t, p["owners"]) + " " + fmtJSON(t, p["createdBy"]) + " " + fmtJSON(t, p["updatedBy"]); got != want {
					t.Errorf("%s: owners, createdBy, updatedBy = %s, want %s", where, got, want)
				}
			}
			if (markers == 1) != c.marker || markers > 1 {
				t.Errorf("the pipeline's marker was read %d times, want it read: %v", markers, c.marker)
			}
		})
	}
}

// externalUser authenticates a user who is marked external.
func externalUser(*http.Request) (httpcaller.Principal, error) {
	p, err := authed(nil)
	p.External = true
	return p, err
}

// TestR_AUTHZ_026_AProjectWithoutAnOwnerSaysSo: a caller who is told the Owners reads an empty list for a project that has none.
func TestR_AUTHZ_026_AProjectWithoutAnOwnerSaysSo(t *testing.T) {
	p := toProject(project.Project{Key: "web"}, authz.ProjectRoleNone, projectReads{internal: true})
	if p.Owners == nil || *p.Owners == nil || len(*p.Owners) != 0 || p.CreatedBy == nil || *p.CreatedBy != "" {
		t.Errorf("owners %v, createdBy %v; want an empty list and an empty text", p.Owners, p.CreatedBy)
	}
}

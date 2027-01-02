package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/visibility"
)

// refusals is a decision point that keeps the refused changes handed to it.
type refusals struct {
	authz.Decider
	got []audit.RefusedChange
}

func (*refusals) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return authz.BuildIndex(&authz.Snapshot{}, nil, nil), nil
}

func (d *refusals) RecordRefused(_ context.Context, _ *authz.Index, _ authz.Subject, c audit.RefusedChange) {
	d.got = append(d.got, c)
}

// restrictedProjects refuses every level as one the installation restricts.
type restrictedProjects struct{ fakeProjects }

func (restrictedProjects) CreateIn(context.Context, meta.Tx, authz.Subject, project.Input, *int64) (project.Project, error) {
	return project.Project{}, visibility.LevelRestricted("public", "/visibility")
}

func (restrictedProjects) SetVisibility(context.Context, authz.Subject, string, int64, string, bool) (project.Project, []project.Lowered, int64, error) {
	return project.Project{}, nil, 0, visibility.LevelRestricted("public", "/level")
}

// restrictedLinks refuses to hand out a link as the store does while the level public is restricted.
type restrictedLinks struct{ linkRows }

func (restrictedLinks) Sealed(context.Context, int64, string, bool) (string, bool, error) {
	return "", false, filelinks.PublicRestricted()
}

// TestR_AUTHZ_029_AHandlersRefusalIsHandedToTheDecisionPoint: what a handler or a project's service refuses for a right the caller lacks
// is handed over once, with the object of the change the caller is told of and the capability it lacks: a move names its source and never
// the target, a create for a project outside a provisioning choice names nothing. A target answered as one that does not
// exist is no refusal. Unit tier, milliseconds, no data.
func TestR_AUTHZ_029_AHandlersRefusalIsHandedToTheDecisionPoint(t *testing.T) {
	const web, libs = "/api/v1/projects/web", "/api/v1/projects/web/repositories/npm-libs"
	owner := projectCaller{
		members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner, "mobile": authz.ProjectRoleDeveloper}, owns: map[string]bool{"web": true},
	}
	holder := func(caps ...string) projectCaller {
		c := projectCaller{caps: map[string]bool{}}
		for _, p := range caps {
			c.caps[p] = true
		}
		return c
	}
	pipeline := provisioningPrincipal(claims.Provisioning{Projects: []string{"web"}}, true)
	source := audit.OfRepository(qname.Repo{Project: "web", Key: "npm-libs"})
	change := func(permission string, of ...audit.Changed) []audit.RefusedChange {
		return []audit.RefusedChange{{Of: of, Permission: permission}}
	}
	for name, c := range map[string]struct {
		access             projectCaller
		as                 *httpcaller.Principal // nil: a user
		opts               func(*Options)
		method, path, body string
		status             int
		want               []audit.RefusedChange
	}{
		"a move into a project where the caller is below Owner": {
			access: owner, method: "POST", path: libs + "/move", body: `{"project":"mobile"}`,
			status: 403, want: change("repositories:write-config", source),
		},
		"a move into a project the caller is no member of": {
			access: owner, method: "POST", path: libs + "/move", body: `{"project":"docs"}`, status: 404,
		},
		"a move out of a provisioning choice": {
			access: holder("repositories:write-config"), as: &pipeline, method: "POST", path: libs + "/move", body: `{"project":"mobile"}`,
			status: 403, want: change("repositories:write-config", source),
		},
		"a create outside a provisioning choice": {
			access: holder("projects:write"), as: &pipeline, method: "POST", path: "/api/v1/projects", body: `{"key":"shop"}`,
			status: 403, want: change("projects:write"),
		},
		"a create with a restricted level": {
			access: holder("projects:write"), method: "POST", path: "/api/v1/projects", body: `{"key":"shop","visibility":"public"}`,
			status: 403, want: change("security-settings:write", audit.OfProject("shop")),
		},
		"a restricted level of a project": {
			access: holder("projects:write"), method: "PUT", path: web + "/visibility", body: `{"level":"public"}`,
			status: 403, want: change("security-settings:write", audit.OfProject("web")),
		},
		"a pipeline's choice by who is no Owner": {
			access: holder("ci:write"), opts: func(o *Options) { o.CI.Mappings = struct{ ci.Mappings }{} },
			method: "PUT", path: web + "/ci/provisioning/gitlab/infra", body: `{"name":"infra","priority":1,"match":{"claim":"project_id","equals":"1"},"grants":{}}`,
			status: 403, want: change("role:owner", audit.OfProject("web")),
		},
	} {
		t.Run("R-AUTHZ-029 "+name, func(t *testing.T) {
			d := &refusals{}
			authn := authed
			if c.as != nil {
				authn = func(*http.Request) (httpcaller.Principal, error) { return *c.as, nil }
			}
			s := newSetup(t, func(o *Options) {
				o.Access = c.access
				if c.opts != nil {
					c.opts(o)
				}
				o.API.Config, o.API.Store = apiConfigForTest(), memTxStore{}
				o.API.Config.MaxRequestBodyBytes = config.MiB
				o.Authz.Projects = restrictedProjects{sampleProjects()}
				o.Repositories.Service, o.Repositories.Authz = &repository.Service{}, d
			}, authn)
			w := s.do(c.method, c.path, c.body, map[string]string{"If-Match": `"3"`})
			if w.Code != c.status {
				t.Fatalf("%d %s, want %d", w.Code, w.Body, c.status)
			}
			if !reflect.DeepEqual(d.got, c.want) {
				t.Errorf("recorded %+v, want %+v", d.got, c.want)
			}
			if strings.Contains(w.Body.String(), "refused change") {
				t.Errorf("the answer holds the cause: %s", w.Body)
			}
		})
	}
}

// TestR_AUTHZ_029_ALinkRefusedForTheLevelPublicNamesItsFile: the reveal of a link while the level public is restricted is handed over once,
// with the file and never the link. Unit tier, no body.
func TestR_AUTHZ_029_ALinkRefusedForTheLevelPublicNamesItsFile(t *testing.T) {
	s, d := New(Options{}), &refusals{}
	linkOptions(t, linkAlice)(&s.o)
	s.o.FileLinks, s.o.Repositories.Authz = filelinks.New(filelinks.Options{Store: restrictedLinks{}, Ring: plainRing{}}), d
	var id openapi_types.UUID
	if err := id.UnmarshalText([]byte(linkID)); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	w := httptest.NewRecorder()
	s.RevealFileLink(w, r.WithContext(httpcaller.WithPrincipal(r.Context(), httpcaller.Principal{
		Kind: httpcaller.KindUser, ID: linkAlice, Name: "alice",
		Credential: httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e99"},
	})), "it", "files-local", id)
	problem(t, w, http.StatusForbidden, errs.CodeVisibilityLevelRestricted)
	want := []audit.RefusedChange{{Of: []audit.Changed{audit.OfFile(qname.Repo{Project: "it", Key: "files-local"}, linkFile)}, Permission: "security-settings:write"}}
	if !reflect.DeepEqual(d.got, want) {
		t.Errorf("recorded %+v, want %+v", d.got, want)
	}
}

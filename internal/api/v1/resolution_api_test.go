package v1

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// fakeExplainer records what the operation hands the engine.
type fakeExplainer struct {
	caller virtual.Caller
	repo   repository.Repository
	d      virtual.Descriptor
	out    virtual.Explanation
	plan   *virtual.Plan
	err    error
	// released is what ReleasedName answers, nil for a caller who could not remove the claim; name is the one it was asked about.
	released *virtual.ReleasedName
	name     string
}

func (f *fakeExplainer) ReleasedName(_ context.Context, c virtual.Caller, local repository.Repository, name string) (virtual.ReleasedName, bool, error) {
	f.caller, f.repo, f.name = c, local, name
	if f.released == nil {
		return virtual.ReleasedName{}, false, f.err
	}
	return *f.released, true, f.err
}

func (f *fakeExplainer) Explain(_ context.Context, c virtual.Caller, v repository.Repository, d virtual.Descriptor) (virtual.Explanation, error) {
	f.caller, f.repo, f.d = c, v, d
	if f.out.Repository == "" {
		return virtual.Explanation{Repository: v.Name.Key, Descriptor: d.Explained(), Members: []virtual.MemberDecision{}}, f.err
	}
	return f.out, f.err
}

// Plan answers plan, or a plan of every member of the repository, and records the descriptor.
func (f *fakeExplainer) Plan(_ context.Context, c virtual.Caller, v repository.Repository, d virtual.Descriptor) (*virtual.Plan, error) {
	f.caller, f.repo, f.d = c, v, d
	if f.plan != nil {
		return f.plan, f.err
	}
	p := &virtual.Plan{Virtual: v, Descriptor: d, Admitted: true}
	for _, m := range v.Members() {
		p.Members = append(p.Members, virtual.Member{Repo: m})
	}
	return p, f.err
}

// fakeReader serves repositories by key.
type fakeReader struct {
	repos map[string]repository.Repository
}

func (r fakeReader) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	key := name.Key
	v, ok := r.repos[key]
	if !ok {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no repository has the key "+key)
	}
	return v, nil
}

func (r fakeReader) ByID(context.Context, int64) (repository.Repository, error) {
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
}

func (r fakeReader) List(context.Context) ([]repository.Repository, error) { return nil, nil }

func (r fakeReader) ListProject(context.Context, string) ([]repository.Repository, error) {
	return nil, nil
}

func resolutionSetup(t *testing.T, val *apitest.Validator, acc Access, ex *fakeExplainer, repos ...repository.Repository) setup {
	t.Helper()
	byKey := map[string]repository.Repository{}
	for _, r := range repos {
		byKey[r.Name.Key] = r
	}
	s := newSetup(t, func(o *Options) {
		o.Access = acc
		o.API.Config = apiConfigForTest()
		o.Repositories = RepositoryServices{Reader: fakeReader{byKey}, Authz: cacheDecider{}}
		if ex != nil {
			o.Resolution = ex
		}
	}, authed)
	s.handler = val.Handler(t, s.handler)
	return s
}

func resolutionURL(key, path string) string {
	return "/api/v1/projects/it/repositories/" + key + "/resolution?path=" + url.QueryEscape(path)
}

func TestResolutionAPI(t *testing.T) {
	val := newValidator(t)
	virtualRepo := repository.Repository{ID: "4", Name: qr("all"), Class: repository.Virtual, Format: "generic", Lifecycle: repository.Active}

	t.Run("R-REPO-019 the operation declares read on the virtual repository of the path", func(t *testing.T) {
		acc := &actionAccess{}
		ex := &fakeExplainer{out: virtual.Explanation{
			Repository: "all", Descriptor: virtual.ExplainedPath{Path: "a/b.txt", Kind: "artifact"},
			Members: []virtual.MemberDecision{{Key: "local", Class: "local", Decision: "hit"}},
		}}
		s := resolutionSetup(t, val, acc, ex, virtualRepo)
		w := s.do("GET", resolutionURL("all", "a/b.txt"), "", nil)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		c := acc.coordinate
		if c.Repository != qr("all") || len(c.Actions) != 1 || c.Actions[0] != authz.Read {
			t.Fatalf("coordinate = %+v", c)
		}
		var got virtual.Explanation
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Repository != "all" || len(got.Members) != 1 || got.Members[0].Decision != "hit" {
			t.Fatalf("body = %s (%v)", w.Body, err)
		}
	})

	t.Run("R-REPO-019 the engine gets the descriptor of the path and the repository from the snapshot", func(t *testing.T) {
		ex := &fakeExplainer{}
		s := resolutionSetup(t, val, &actionAccess{}, ex, virtualRepo)
		if w := s.do("GET", resolutionURL("all", "docs/readme.txt"), "", nil); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if ex.repo.Name != qr("all") || ex.d.Path != "docs/readme.txt" || ex.d.Format != "generic" || ex.d.Kind == "" {
			t.Fatalf("repo %q descriptor %+v", ex.repo.Name, ex.d)
		}
	})

	t.Run("R-REPO-019 the engine gets the stored path a client's path addresses, and a search is refused as naming nothing stored", func(t *testing.T) {
		nugetAll := repository.Repository{ID: "5", Name: qr("nuget-all"), Class: repository.Virtual, Format: "nuget", Lifecycle: repository.Active}
		ex := &fakeExplainer{}
		s := resolutionSetup(t, val, &actionAccess{}, ex, nugetAll)
		if w := s.do("GET", resolutionURL("nuget-all", "v3/flatcontainer/Acme.Widgets/1.2.3/acme.widgets.1.2.3.nupkg"), "", nil); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if ex.d.Path != "acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg" || ex.d.Package != "acme.widgets" || ex.d.Version != "1.2.3" {
			t.Fatalf("descriptor %+v", ex.d)
		}
		problem(t, s.do("GET", resolutionURL("nuget-all", "v3/search"), "", nil), 422, "not_applicable")
	})

	t.Run("R-REPO-019 the answer names the stored path it read, with its package and version", func(t *testing.T) {
		nugetAll := repository.Repository{ID: "5", Name: qr("nuget-all"), Class: repository.Virtual, Format: "nuget", Lifecycle: repository.Active}
		npmAll := repository.Repository{ID: "6", Name: qr("npm-all"), Class: repository.Virtual, Format: "npm", Lifecycle: repository.Active}
		s := resolutionSetup(t, val, &actionAccess{}, &fakeExplainer{}, nugetAll, npmAll)
		for _, c := range []struct {
			key, path string
			want      virtual.ExplainedPath
		}{
			{
				"nuget-all", "v3/flatcontainer/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg",
				virtual.ExplainedPath{Path: "acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg", Kind: "artifact", Package: "acme.widgets", Version: "1.2.3"},
			},
			{"npm-all", "lodash/1.2.0", virtual.ExplainedPath{Path: "lodash", Kind: "metadata", Package: "lodash"}},
		} {
			w := s.do("GET", resolutionURL(c.key, c.path), "", nil)
			var got virtual.Explanation
			if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil || got.Descriptor != c.want {
				t.Fatalf("%s: %d %s (%v), want the descriptor %+v", c.path, w.Code, w.Body, err, c.want)
			}
		}
		problem(t, s.do("GET", resolutionURL("npm-all", "-/external/ext-tarballs/widget-1.0.0.tgz"), "", nil), 422, "not_applicable")
	})

	t.Run("R-REPO-019 a repository that is not virtual answers 422 not_applicable", func(t *testing.T) {
		local := repository.Repository{ID: "1", Name: qr("files"), Class: repository.Local, Format: "generic", Lifecycle: repository.Active}
		s := resolutionSetup(t, val, &actionAccess{}, &fakeExplainer{}, local)
		problem(t, s.do("GET", resolutionURL("files", "x"), "", nil), 422, "not_applicable")
	})

	t.Run("R-REPO-019 a missing path is 422 and an invalid one 400", func(t *testing.T) {
		s := resolutionSetup(t, val, &actionAccess{}, &fakeExplainer{}, virtualRepo)
		if w := s.do("GET", "/api/v1/projects/it/repositories/all/resolution", "", nil); w.Code != 422 {
			t.Fatalf("no path: %d %s", w.Code, w.Body)
		}
		problem(t, s.do("GET", resolutionURL("all", "a/../b"), "", nil), 400, "invalid_path")
	})

	t.Run("R-REPO-019 an unknown repository is 404 and a replica without the engine is 503", func(t *testing.T) {
		s := resolutionSetup(t, val, &actionAccess{}, &fakeExplainer{}, virtualRepo)
		problem(t, s.do("GET", resolutionURL("ghost", "x"), "", nil), 404, "repository_not_found")
		s = resolutionSetup(t, val, &actionAccess{}, nil, virtualRepo)
		problem(t, s.do("GET", resolutionURL("all", "x"), "", nil), 503, "unavailable")
	})

	t.Run("R-REPO-019 the refusal of the engine reaches the caller", func(t *testing.T) {
		s := resolutionSetup(t, val, &actionAccess{}, &fakeExplainer{err: errs.E(errs.Unavailable, errs.CodeUnavailable, "later")}, virtualRepo)
		problem(t, s.do("GET", resolutionURL("all", "x"), "", nil), 503, "unavailable")
	})

	t.Run("R-API-002 R-REPO-019 the answers were validated against the document", func(t *testing.T) {
		if missing := val.Uncovered("getRepositoryResolution"); len(missing) > 0 {
			t.Fatalf("not reached: %v", missing)
		}
	})
}

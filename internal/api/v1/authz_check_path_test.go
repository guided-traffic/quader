package v1

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// registeredSeam classifies a path by the registered format of its repository, as the format host's seam does; the other questions of
// the seam are not asked by a check.
type registeredSeam struct{ files.Formats }

func (registeredSeam) Classify(repo repository.Repository, p repository.Cleaned) files.PathClass {
	f, ok := formats.Lookup(repo.Format)
	if !ok {
		return files.PathClass{}
	}
	info := f.Classify(p)
	return files.PathClass{Package: info.Package, Version: info.Version}
}

// noItems stands in for the item store, which a check does not read.
type noItems struct{ files.Items }

// TestR_AUTHZ_023_ACheckThatNamesAPathIsDecidedOnThePackageOfThePath: a check that names a canonical path takes the package the
// repository's format gives the path; one that names a package as well is refused unless that package, normalized by the format's
// name rule, is the path's; a path that is not canonical, and a named package in a format without package names, is refused; a
// repository the snapshot does not hold is left to the decision point. A refused check answers false whatever the decision point
// said (Q-AUTHZ-252). Microseconds, no data.
func TestR_AUTHZ_023_ACheckThatNamesAPathIsDecidedOnThePackageOfThePath(t *testing.T) {
	repos := fakeReader{map[string]repository.Repository{
		"npm-path":   {Name: qname.Repo{Project: "it", Key: "npm-path"}, Class: repository.Local, Format: "npm"},
		"nuget-path": {Name: qname.Repo{Project: "it", Key: "nuget-path"}, Class: repository.Local, Format: "nuget"},
		"files":      {Name: qname.Repo{Project: "it", Key: "files"}, Class: repository.Local, Format: "generic"},
	}}
	svc, err := files.New(files.Options{Items: noItems{}, Repos: repos, Formats: registeredSeam{}})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{o: Options{Files: svc}}
	for _, c := range []struct {
		name, repo, pkg, path string
		wantPkg               string
		refused               bool
	}{
		{"a path alone takes its package", "npm-path", "", "open-pkg/-/open-pkg-1.0.0.tgz", "open-pkg", false},
		{"a scoped package's path", "npm-path", "", "@acme/ui/-/ui-2.0.0.tgz", "@acme/ui", false},
		{"the package of its path", "npm-path", "open-pkg", "open-pkg/-/open-pkg-1.0.0.tgz", "open-pkg", false},
		{"another package than its path's", "npm-path", "secret-pkg", "open-pkg/-/open-pkg-1.0.0.tgz", "secret-pkg", true},
		{"a path that is not canonical", "npm-path", "open-pkg", "open-pkg/%2e%2e/secret-pkg", "open-pkg", true},
		{"a path alone that is not canonical", "npm-path", "", "open-pkg/-/../-/open-pkg-1.0.0.tgz", "", true},
		{"a NuGet ID in another case is the path's package", "nuget-path", "Acme.Widgets", "acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg", "Acme.Widgets", false},
		{"a package of a format without package names", "files", "x", "x/app.zip", "x", true},
		{"a path of a format without package names", "files", "", "x/app.zip", "", false},
		{"a repository the snapshot does not hold", "ghost", "open-pkg", "secret-pkg/-/secret-pkg-1.0.0.tgz", "open-pkg", false},
	} {
		t.Run("R-AUTHZ-023 "+c.name, func(t *testing.T) {
			it, refused := s.checkedPath(t.Context(), authz.CheckItem{
				Repository: qname.Repo{Project: "it", Key: c.repo}, Package: c.pkg, Path: c.path, Action: authz.Read,
			})
			if refused != c.refused || it.Package != c.wantPkg {
				t.Fatalf("checkedPath = package %q, refused %v; want %q, %v", it.Package, refused, c.wantPkg, c.refused)
			}
		})
	}
	t.Run("R-AUTHZ-024 an explanation takes the package and the version of its path", func(t *testing.T) {
		path := "@acme/ui/-/ui-2.0.0.tgz"
		eq, err := s.explainQuery(httptest.NewRequest("POST", "/api/v1/authz/explain", nil), gen.PermissionExplainRequest{
			Repository: "it/npm-path", Path: &path, Actions: []gen.PermissionExplainRequestActions{"read"},
		})
		if err != nil || eq.Path != path || eq.PathPackage != "@acme/ui" || eq.PathVersion != "2.0.0" {
			t.Fatalf("%+v %v", eq, err)
		}
	})
	t.Run("R-AUTHZ-023 a refused check is false whatever its grant says", func(t *testing.T) {
		got := checkAnswers([]bool{true, true, false, false}, []bool{false, true, false, true})
		if fmt.Sprint(got) != "[{true} {false} {false} {false}]" {
			t.Fatalf("%v", got)
		}
	})
}

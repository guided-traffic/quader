package rawfiles

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	rulestore "github.com/guided-traffic/quader/internal/remotecuration/rules/store"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// memberSeam reads "<package>/<version>.bin", and answers a serve check of its own for the version 3.0.0.
type memberSeam struct{ files.Formats }

func (memberSeam) Classify(_ repository.Repository, p repository.Cleaned) files.PathClass {
	name, file, _ := strings.Cut(p.Path, "/")
	return files.PathClass{Package: name, Version: strings.TrimSuffix(file, ".bin")}
}

func (memberSeam) ServeCheck(_ context.Context, repo repository.Repository, it items.Item) error {
	if strings.HasSuffix(it.Path, "3.0.0.bin") {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The upstream of "+repo.Name.String()+" sent another file.")
	}
	return nil
}

func (memberSeam) ServeFactsKey(repository.Repository, string) servefacts.Key {
	return servefacts.Key{}
}
func (memberSeam) ChecksumSidecars(repository.Repository) bool                { return true }
func (memberSeam) ImageManifest(repository.Repository, string) (string, bool) { return "", false }

func (s memberSeam) DeliverySubject(repo repository.Repository, path, pkg string, _ servefacts.Facts) servefacts.Subject {
	return servefacts.Subject{Package: pkg, Version: s.Classify(repo, repository.Cleaned{Path: path}).Version, Known: true, Read: true}
}

// memberTree holds every file of the package ui in the remote member alone.
type memberTree struct{ store }

func (memberTree) Live(_ context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	if ref.Name.Key != "secret-member" {
		return items.Item{}, false, nil
	}
	kind := items.KindFile
	if path == "ui" {
		kind = items.KindFolder
	} else if !strings.HasSuffix(path, ".bin") {
		return items.Item{}, false, nil
	}
	return items.Item{ID: 3, Repository: ref.Name, Path: path, Kind: kind, SHA512: make([]byte, 64)}, true, nil
}

func (memberTree) Children(_ context.Context, ref items.RepoRef, _ items.ChildrenQuery, _ items.Visibility) (items.ChildrenPage, error) {
	return items.ChildrenPage{Items: []items.Child{{Path: "2.0.0.bin", Abs: "ui/2.0.0.bin", Kind: items.KindFile}}}, nil
}

type repoMap map[string]repository.Repository

func (m repoMap) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	r, ok := m[name.Key]
	if !ok {
		return r, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no repository")
	}
	return r, nil
}

func (repoMap) ByID(context.Context, int64) (repository.Repository, error) {
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no repository")
}

func (repoMap) List(context.Context) ([]repository.Repository, error) { return nil, nil }

func (repoMap) ListProject(context.Context, string) ([]repository.Repository, error) { return nil, nil }

// TestR_EP_018_TheFilesAddressNamesNoMemberOnAnEndpointWithRules: through an endpoint with exposure rules a virtual repository's files
// address words a member's refusal and failure as its own and lists a merged folder without the members' names; the refusal is recorded
// for the member that made it. On any other endpoint the member is named as before. Unit tier, a store of no bytes, milliseconds.
func TestR_EP_018_TheFilesAddressNamesNoMemberOnAnEndpointWithRules(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "filesfmt", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "filesfmt",
		ProtocolBasePath: qname.FilesProtocol, PatternSubject: catalog.SubjectPath,
	}})
	build := func(id, key string, class repository.Class) repository.Repository {
		return repository.Repository{ID: id, Name: qr(key), Class: class, Format: "filesfmt", Lifecycle: repository.Active, HideExistence: "inherit"}
	}
	member, err := repository.WithRules(build("1", "secret-member", repository.Remote), rc.AllExceptBlocked,
		[]rules.Rule{{Kind: rc.KindVersion, Name: "ui", Version: "1.0.0", Effect: rc.Block}}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	all := repository.Assemble(build("9", "all", repository.Virtual), []repository.Repository{member}, nil, 0)

	ask := func(t *testing.T, exposure, path, accept string) (got answer, recorded []string) {
		t.Helper()
		svc, err := files.New(files.Options{
			Items: &memberTree{}, Repos: repoMap{"secret-member": member, "all": all}, Formats: memberSeam{}, Catalog: reg,
			Refusals: rulestore.NewRecorder(rulestore.RecorderOptions{
				Refusals: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "refusals"}, []string{"repo", "reason", "kind"}),
				Label:    func(repo string) string { recorded = append(recorded, repo); return repo },
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		ep, err := httpserver.NewEndpoint(config.ResolvedEndpoint{Name: "customers", Exposure: exposure, Surface: []string{"files"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		router := httpserver.NewClientRouter()
		New(Options{Service: svc, Decider: &levelDecider{lister: true}, Paging: edgetest.Paging(config.API{})}).Register(router)
		req := httptest.NewRequest(http.MethodGet, "/files/it/all/"+path, nil)
		req.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		httpserver.Chain{Router: router, Endpoint: ep}.Handler().ServeHTTP(rec, req)
		return answer{status: rec.Code, header: rec.Header(), body: rec.Body.String()}, recorded
	}
	names := func(a answer) bool {
		return strings.Contains(a.body, "secret-member") || slices.ContainsFunc(slices.Collect(maps.Values(a.header)), func(v []string) bool {
			return strings.Contains(strings.Join(v, "\n"), "secret-member")
		})
	}

	for _, c := range []struct {
		name, path, accept string
		status             int
		code               string
		recorded           []string // the repositories a refusal by delivery rules is recorded for
	}{
		{"a member's refusal by its delivery rules", "ui/1.0.0.bin", "", http.StatusForbidden, errs.CodeNotAllowedInRepository, []string{"it/secret-member"}},
		{"a member's failure", "ui/3.0.0.bin", "", http.StatusBadGateway, errs.CodeUpstreamIntegrityMismatch, nil},
		{"a file a member serves", "ui/2.0.0.bin", "", http.StatusOK, "", nil},
		{"a merged folder as JSON", "ui/", "application/json", http.StatusOK, "", nil},
		{"a merged folder as HTML", "ui/", "text/html", http.StatusOK, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, exposure := range []string{config.ExposureRules, config.ExposureAll} {
				got, recorded := ask(t, exposure, c.path, c.accept)
				var problem struct{ Code, Detail string }
				_ = json.Unmarshal([]byte(got.body), &problem)
				if got.status != c.status || problem.Code != c.code || !slices.Equal(recorded, c.recorded) {
					t.Fatalf("exposure %s: %d %q, recorded for %v; want %d %q, %v", exposure, got.status, problem.Code, recorded, c.status, c.code, c.recorded)
				}
				if named, want := names(got), exposure == config.ExposureAll; named != want {
					t.Errorf("exposure %s: a member named is %v, want %v: %s %v", exposure, named, want, got.body, got.header)
				}
				if c.code != "" && exposure == config.ExposureRules && !strings.HasPrefix(problem.Detail, "it/all could not answer the request: ") {
					t.Errorf("the text is %q, want the addressed repository's", problem.Detail)
				}
			}
		})
	}
}

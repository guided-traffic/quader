package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// granting is a format whose archive route declares the download grant the way the Terraform format's file routes will (R-EP-021),
// beside a download answer that does not, and whose object route declares the upload grant as Hugging Face's LFS objects do (R-HF-028).
type granting struct{ formats.Base }

func (granting) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "granting", Classes: []formats.Class{formats.Local}, Layout: "granting",
			ProtocolBasePath: "/api/granting/{project}/{key}/", PatternSubject: formats.SubjectPath,
		},
		ContractVersion: formats.ContractVersion,
	}
}

func (granting) Routes() []formats.Route {
	h := func(_ context.Context, _ *formats.Request, w http.ResponseWriter) error {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	return []formats.Route{
		{
			Name: "granting.archive.get", Method: http.MethodGet, Template: "/{name}/archive.tar.gz", Examples: []string{"a/archive.tar.gz"},
			Action: formats.ActionRead, Kind: formats.Download, Handler: h, DownloadGrant: true,
		},
		{
			Name: "granting.download.get", Method: http.MethodGet, Template: "/{name}/download", Examples: []string{"a/download"},
			Action: formats.ActionRead, Kind: formats.Computed, Handler: h,
		},
		{
			Name: "granting.object.put", Method: http.MethodPut, Template: "/{name}/object", Examples: []string{"a/object"},
			Action: formats.ActionDeploy, Kind: formats.Upload, Handler: h, UploadGrant: true,
		},
	}
}

func (g granting) Match(m, p string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(g.Routes(), m, p)
}

func (granting) Classify(formats.Path) formats.PathInfo {
	return formats.PathInfo{Kind: formats.Content}
}

func (granting) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// Signatures declares none: a format of this test (signatures.md R-SIG-022).
func (granting) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures("a format of this test", "a format of this test")
}

// TestR_EP_021_TheDispatcherNamesTheRoutesThatTakeADownloadGrant is the seam of R-EP-021: the authentication stage, which runs before
// the dispatcher, learns from the dispatcher whether a request reaches a route that declares the download grant, and the answer is the
// route the dispatcher then serves. HEAD is served by the GET route; a route without the declaration, another method, a path the
// dispatcher refuses before the match, another format's route and a path outside the format prefixes are no such route.
func TestR_EP_021_TheDispatcherNamesTheRoutesThatTakeADownloadGrant(t *testing.T) {
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("local"): {ID: "1", Name: qr("local"), Class: repository.Local, Format: "granting"},
	}}
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{granting{}, galaxy{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	var asked []bool
	chain := httpserver.Chain{Router: router, Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
		asked = append(asked, d.DownloadGrantRoute(r))
		return caller.AnonymousPrincipal(), nil
	})}.Handler()
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/granting/it/local/a/archive.tar.gz", true},
		{"HEAD", "/api/granting/it/local/a/archive.tar.gz", true},
		{"GET", "/api/granting/it/local/a/download", false},
		{"POST", "/api/granting/it/local/a/archive.tar.gz", false},
		{"GET", "/api/granting/it/local//a/archive.tar.gz", false},
		{"GET", "/api/granting/it/local/x/%2e%2e/a/archive.tar.gz", false},
		{"GET", "/api/galaxy/it/local/v3/a", false},
		{"GET", "/files/local/a/archive.tar.gz", false},
		{"GET", "/api/v1/tokens", false},
	} {
		asked = nil
		chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path+"?qdr_sig=x", nil))
		if len(asked) != 1 || asked[0] != c.want {
			t.Errorf("%s %s: DownloadGrantRoute %v, want %v", c.method, c.path, asked, c.want)
		}
	}
}

// TestR_HF_028_TheDispatcherNamesTheRoutesThatTakeAnUploadGrant: the authentication stage learns from the dispatcher whether a request
// reaches a route that declares the upload grant (ADR-486), from the same match as the download grant's; a route of the download grant,
// another method, a path the dispatcher refuses, another format's route and a path below /v2/ are no such route. Unit tier,
// milliseconds, no data.
func TestR_HF_028_TheDispatcherNamesTheRoutesThatTakeAnUploadGrant(t *testing.T) {
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("local"): {ID: "1", Name: qr("local"), Class: repository.Local, Format: "granting"},
	}}
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{granting{}, galaxy{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	var asked []bool
	chain := httpserver.Chain{Router: router, Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
		asked = append(asked, d.UploadGrantRoute(r))
		return caller.AnonymousPrincipal(), nil
	})}.Handler()
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"PUT", "/api/granting/it/local/a/object", true},
		{"GET", "/api/granting/it/local/a/object", false},
		{"GET", "/api/granting/it/local/a/archive.tar.gz", false},
		{"PUT", "/api/granting/it/local//a/object", false},
		{"PUT", "/api/galaxy/it/local/v3/a", false},
		{"PUT", "/v2/it/local/a/object", false},
	} {
		asked = nil
		chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path+"?qdr_sig=x", nil))
		if len(asked) != 1 || asked[0] != c.want {
			t.Errorf("%s %s: UploadGrantRoute %v, want %v", c.method, c.path, asked, c.want)
		}
	}
}

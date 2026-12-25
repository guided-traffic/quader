package formathost

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Every URL a format returns to a client carries the project: two repositories with the same
// key in different projects get different links, and the project is never part of the key's
// escaping (R-REPO-001, R-ARCH-007).
func TestR_REPO_001_LinksCarryTheProjectOfTheRepository(t *testing.T) {
	web := linkBuilder{base: "https://quader.example.com", template: "/api/npm/{project}/{key}/", key: qname.Repo{Project: "web", Key: "npm-all"}}
	ops := linkBuilder{base: "https://quader.example.com", template: "/api/npm/{project}/{key}/", key: qname.Repo{Project: "ops", Key: "npm-all"}}
	var _ formats.LinkBuilder = web
	for _, tc := range []struct {
		name      string
		got, want string
	}{
		{"repository of web", web.Repository(), "https://quader.example.com/api/npm/web/npm-all/"},
		{"repository of ops", ops.Repository(), "https://quader.example.com/api/npm/ops/npm-all/"},
		{"path", web.Path("@acme/ui/-/ui-1.0.0.tgz"), "https://quader.example.com/api/npm/web/npm-all/@acme/ui/-/ui-1.0.0.tgz"},
		{"the cache view", web.Registry(qname.Repo{Project: "web", Key: "npm-remote" + qname.CacheSuffix}), "https://quader.example.com/api/npm/web/npm-remote~cache/"},
		{"a raw file", web.File(qname.Repo{Project: "web", Key: "generic-local"}, "a b/c"), "https://quader.example.com/files/web/generic-local/a%20b/c"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, tc.got, tc.want)
		}
	}
}

// A screen of the web interface is linked on its origin below /ui/, which on a further endpoint is not the response base URL
// (R-EP-005, Q-EP-13).
func TestR_EP_005_APageIsLinkedOnTheWebInterfacesOrigin(t *testing.T) {
	l := linkBuilder{base: "https://packages.example.com", ui: "https://quader.example.com", template: "/api/nuget/{project}/{key}/"}
	if got, want := l.Page("projects/web/packages/nuget/acme@1.0.0"), "https://quader.example.com/ui/projects/web/packages/nuget/acme@1.0.0"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	// An endpoint whose ui_base_url is empty names no page (Q-EP-112): Page is "", and the caller leaves the link out.
	l.noPages = true
	if got := l.Page("projects/web/packages/nuget/acme@1.0.0"); got != "" {
		t.Errorf("without page links: %s", got)
	}
}

// The repository a client names as a registry is found on every endpoint's address and on the request's own, and nowhere else: a
// format compares it with the repository of the request (endpoints.md Q-EP-3280).
func TestR_EP_003_TheRepositoryARegistrysAddressNames(t *testing.T) {
	l := linkBuilder{
		base: "https://quader.example.com", template: "/api/cargo/{project}/{key}/",
		origins: func(o string) bool { return o == "https://packages.example.com:8443" },
	}
	crates := qname.Repo{Project: "web", Key: "crates"}
	for registry, want := range map[string]qname.Repo{
		"https://quader.example.com/api/cargo/web/crates/":        crates,
		"https://Quader.example.com/api/cargo/web/crates":         crates,
		"https://packages.example.com:8443/api/cargo/web/crates/": crates,
		"https://packages.example.com:8443/api/cargo/web/other/":  {Project: "web", Key: "other"},
		"https://packages.example.com/api/cargo/web/crates/":      {},
		"http://quader.example.com/api/cargo/web/crates/":         {},
		"https://index.example.org/api/cargo/web/crates/":         {},
		"https://quader.example.com/api/npm/web/crates/":          {},
		"https://quader.example.com/api/cargo/web/crates/x/":      {},
		"https://quader.example.com/api/cargo/web/crates/?q=1":    {},
		"/api/cargo/web/crates/":                                  {},
	} {
		if got, ok := l.RepositoryAt(registry); ok != !want.IsZero() || ok && got != want {
			t.Errorf("%s: %v %v, want %v", registry, got, ok, want)
		}
	}
	l.origins = nil
	if _, ok := l.RepositoryAt("https://packages.example.com:8443/api/cargo/web/crates/"); ok {
		t.Error("a host without endpoints knows another address than the request's")
	}
}

// The link builder renders the base path of the format: the registry root's /v2/ one for the format that declares it (Q-OCI-4).
func TestR_ARCH_007_LinksFollowTheBasePathOfTheFormat(t *testing.T) {
	l := linkBuilder{base: "https://quader.example.com", template: "/v2/{project}/{key}/", key: qname.Repo{Project: "web", Key: "docker"}}
	for got, want := range map[string]string{
		l.Repository():                "https://quader.example.com/v2/web/docker/",
		l.Path("app/blobs/uploads/x"): "https://quader.example.com/v2/web/docker/app/blobs/uploads/x",
		l.File(l.key, "app/_tags/1"):  "https://quader.example.com/files/web/docker/app/_tags/1",
	} {
		if got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

// On a host whose root is bound to one repository the registry has no project and key in its path and the image name is the bare
// name; on the shared host the repository is part of the name (R-EP-006, R-OCI-029, ADR-161).
func TestLinksOnABoundHostOmitTheRepository(t *testing.T) {
	key := qname.Repo{Project: "web", Key: "docker"}
	shared := linkBuilder{base: "https://quader.example.com", template: "/v2/{project}/{key}/", key: key}
	bound := shared
	bound.bound, bound.boundBase = true, "/v2/"
	for got, want := range map[string]string{
		shared.Registry(key):         "https://quader.example.com/v2/web/docker/",
		shared.ClientName("app"):     "web/docker/app",
		bound.Registry(key):          "https://quader.example.com/v2/",
		bound.ClientName("team/app"): "team/app",
	} {
		if got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

// On a host bound to a repository of a format without the registry root, the format's routes answer only below the protocol base path
// with the project and the key (a declared bound path aside, catalog.Facts.BoundPaths), so its links keep both (R-EP-006, R-TF-002).
func TestLinksOnABoundHostKeepTheRepositoryOfAFormatWithoutTheRegistryRoot(t *testing.T) {
	key := qname.Repo{Project: "infra", Key: "tf-local"}
	rq := &formats.Request{
		Request:  httptest.NewRequest(http.MethodGet, "/.well-known/terraform.json", nil),
		Repo:     &repository.Repository{Name: key},
		Endpoint: formats.EndpointFacts{Bound: true, BoundRepo: key},
	}
	l := newLinks(rq, "/api/terraform/{project}/{key}/", "")
	if got, want := l.Repository(), "/api/terraform/infra/tf-local/"; got != want {
		t.Errorf("Repository: %s, want %s", got, want)
	}
	if got := newLinks(rq, "/v2/{project}/{key}/", "/v2/").Repository(); got != "/v2/" {
		t.Errorf("Repository of the registry root on its bound host: %s, want /v2/", got)
	}
}

// A format that declares BoundRegistry serves its routes "v2/…" at the root of its bound host (R-EP-022): its links there name
// "/v2/<name>/…" without the project and the key, which a client of the host (Ollama) sends its next request to with the registry token
// that only /v2/ takes; by path they keep both.
func TestR_EP_022_LinksOfABoundRegistryFormatOnItsHostAreItsV2(t *testing.T) {
	key := qname.Repo{Project: "team", Key: "models"}
	h := &Host{o: Options{Deps: Deps{Formats: func(id string) (formats.Format, bool) {
		return testformat.Registry{}, id == string(testformat.RegistryID)
	}}}}
	for _, tc := range []struct {
		bound bool
		want  string
	}{
		{true, "/v2/ns/m/blobs/uploads/x"},
		{false, "/api/testreg/team/models/v2/ns/m/blobs/uploads/x"},
	} {
		rq := &formats.Request{
			Request:  httptest.NewRequest(http.MethodPost, "/v2/ns/m/blobs/uploads/", nil),
			Repo:     &repository.Repository{Name: key, Format: string(testformat.RegistryID)},
			Endpoint: formats.EndpointFacts{Bound: tc.bound},
		}
		if got := h.Links(rq).Path("v2/ns/m/blobs/uploads/x"); got != tc.want {
			t.Errorf("bound %v: %s, want %s", tc.bound, got, tc.want)
		}
	}
}

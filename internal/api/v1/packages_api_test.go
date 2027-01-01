package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_API_029_WithoutTheReadModelEveryOperationAnswers503: a replica that cannot
// decide what a caller may read answers the package operations 503, never an empty
// list.
func TestR_API_029_WithoutTheReadModelEveryOperationAnswers503(t *testing.T) {
	s := newSetup(t, nil, authed)
	for _, path := range []string{
		"/api/v1/packages",
		"/api/v1/packages/lookup?format=npm&name=%40team-a%2Fui",
		"/api/v1/packages/" + view.ID("npm", "left-pad"),
		"/api/v1/packages/" + view.ID("npm", "left-pad") + "/versions",
		"/api/v1/packages/" + view.ID("npm", "left-pad") + "/versions/1.0.0",
		"/api/v1/packages/" + view.ID("npm", "left-pad") + "/versions/1.0.0/readme",
		"/api/v1/projects/it/repositories/npm-local/client-setup?client=npm",
	} {
		w := s.get(path)
		var p errs.Problem
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != 503 || p.Code != errs.CodeUnavailable {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
}

type packagesReader struct {
	repos map[string]repository.Repository
}

func (f packagesReader) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	key := name.Key
	if r, ok := f.repos[key]; ok {
		return r, nil
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeNotFound, "no such repository")
}

func (f packagesReader) List(context.Context) ([]repository.Repository, error) {
	var out []repository.Repository
	for _, r := range f.repos {
		out = append(out, r)
	}
	return out, nil
}

// packagesDecider answers the questions the client setup asks: nothing is readable by an
// anonymous caller, and the caller may deploy where deploy is true.
type packagesDecider struct {
	authz.Decider
	deploy bool
	// public are the repositories an anonymous reader may read ("it/oci-local"); every other is private.
	public []string
	// reads are the repositories a signed-in caller may read by the decision of a list ("it/npm-all").
	reads []string
}

func (packagesDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (f packagesDecider) CheckOn(_ *authz.Index, _ authz.Subject, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i := range items {
		out[i] = f.deploy
	}
	return out, nil
}

func (f packagesDecider) ReadableOn(_ context.Context, _ *authz.Index, s authz.Subject, keys []qname.Repo) ([]qname.Repo, error) {
	var out []qname.Repo
	for _, k := range keys {
		if s.Anonymous && slices.Contains(f.public, k.String()) || !s.Anonymous && slices.Contains(f.reads, k.String()) {
			out = append(out, k)
		}
	}
	return out, nil
}

type packagesScoper struct{}

func (packagesScoper) ReadScopeOn(context.Context, *authz.Index, authz.Subject, qname.Repo, []qname.Repo) (authz.ReadScope, error) {
	return nil, nil
}

func setupServer(t *testing.T, baseURL string, deploy bool) http.Handler {
	t.Helper()
	return setupServerAs(t, baseURL, deploy, authed)
}

// setupServerAs is setupServer for a caller authn produces; nil is anonymous.
func setupServerAs(t *testing.T, baseURL string, deploy bool, authn func(*http.Request) (httpcaller.Principal, error)) http.Handler {
	t.Helper()
	return setupServerWith(t, baseURL, deploy, authn, nil)
}

// setupServerWith is setupServerAs with a change to the services before the server is built.
func setupServerWith(t *testing.T, baseURL string, deploy bool, authn func(*http.Request) (httpcaller.Principal, error), change func(*PackageServices)) http.Handler {
	t.Helper()
	router := setupRouter(t, deploy, func(o *Options) {
		if change != nil {
			change(&o.Packages)
		}
	})
	res, err := httpserver.NewResolver(nil, baseURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	chain := httpserver.Chain{Router: router, Resolver: res, Authenticate: httpcaller.Stage(authn), Replica: "r", ReplicaHeader: httpserver.ReplicaAuthenticated}
	return chain.Handler()
}

// setupServerOn is the same server behind the chain of an endpoint, for a caller who may deploy.
func setupServerOn(t *testing.T, ep *httpserver.Endpoint, authn func(*http.Request) (httpcaller.Principal, error), change func(*Options)) http.Handler {
	t.Helper()
	res, err := httpserver.NewResolver(nil, ep.BaseURL(), nil, httpserver.ForEndpoint(ep))
	if err != nil {
		t.Fatal(err)
	}
	chain := httpserver.Chain{Router: setupRouter(t, true, change), Endpoint: ep, Resolver: res, Authenticate: httpcaller.Stage(authn)}
	return chain.Handler()
}

// setupRouter registers the API over the repositories the client setup is asked for.
func setupRouter(t *testing.T, deploy bool, change func(*Options)) *httpserver.Router {
	t.Helper()
	guides, err := readme.New(readme.Options{MaxSourceBytes: 256 << 10})
	if err != nil {
		t.Fatal(err)
	}
	doc := testDocument(t)
	local := repository.Repository{Name: qr("npm-local"), Class: repository.Local, Format: "npm"}
	remote := repository.Repository{Name: qr("npm-remote"), Class: repository.Remote, Format: "npm"}
	repos := packagesReader{repos: map[string]repository.Repository{
		"npm-local":   local,
		"npm-remote":  remote,
		"files":       {Name: qr("files"), Class: repository.Local, Format: "generic"},
		"nuget-local": {Name: qr("nuget-local"), Class: repository.Local, Format: "nuget"},
		"oci-local":   {Name: qr("oci-local"), Class: repository.Local, Format: "oci"},
		"npm-all": repository.Assemble(repository.Repository{Name: qr("npm-all"), Class: repository.Virtual, Format: "npm"},
			[]repository.Repository{local, remote}, &local, 0),
		"npm-readonly": repository.Assemble(repository.Repository{Name: qr("npm-readonly"), Class: repository.Virtual, Format: "npm"},
			[]repository.Repository{remote}, nil, 0),
	}}
	services := PackageServices{
		View: &view.Service{}, Decider: packagesDecider{deploy: deploy}, Scoper: packagesScoper{}, Reader: repos, Guides: guides,
		TokenEnvVar: "MY_TOKEN", TokenTTL: 36 * 3600 * 1e9,
	}
	o := Options{
		Document: doc, Identity: Identity{Replica: "r", Role: "web"}, Ready: func() bool { return true },
		Access: allowAll{}, Replicas: fakeReplicas{}, Facts: fakeFacts{},
		Packages: services,
	}
	change(&o)
	router := httpserver.NewClientRouter()
	New(o).Register(router)
	return router
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

func TestR_API_030_ClientSetupAnswer(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	w := get(h, "/api/v1/projects/it/repositories/npm-local/client-setup?client=pnpm&credentials=env&package=a(b)&version=1.0.0")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var out gen.ClientSetup
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.RegistryUrl != "https://quader.example.com/api/npm/it/npm-local/" || out.EndpointPath != "//quader.example.com/api/npm/it/npm-local/" ||
		out.Username == nil || *out.Username != "alice" || out.PublishTarget == nil || *out.PublishTarget != "it/npm-local" || out.TokenTtlSeconds != 36*3600 {
		t.Fatalf("%+v", out)
	}
	got := map[string]string{}
	for _, s := range out.Snippets {
		got[s.Id] = s.Content
	}
	if got["pnpm.install"] != "pnpm add 'a(b)@1.0.0'\n" {
		t.Errorf("install %q", got["pnpm.install"])
	}
	if got["pnpm.configure.npmrc"] != "registry=https://quader.example.com/api/npm/it/npm-local/\n//quader.example.com/api/npm/it/npm-local/:_authToken=${MY_TOKEN}\n" {
		t.Errorf("npmrc %q", got["pnpm.configure.npmrc"])
	}
	if strings.Contains(w.Body.String(), "QUADER_TOKEN") {
		t.Error("the reference of the template survived")
	}
}

// TestR_GENERIC_016_TheClientSetupOfCurl: the curl snippets of a generic repository
// in every credential mode; the publish snippet only for a caller who may deploy.
func TestR_GENERIC_016_TheClientSetupOfCurl(t *testing.T) {
	function := func(header string) string {
		return "quader_curl() {\n  curl --silent --show-error --config - \"$@\" <<EOF\n" + header + "EOF\n}\n"
	}
	const (
		install  = "quader_curl --fail --location --output <name> \"https://quader.example.com/files/it/files/<path>\"\n"
		checksum = "printf '%s  %s\\n' <sha256> <name> | sha256sum -c -\n"
		publish  = "quader_curl --fail --upload-file <file> \"https://quader.example.com/files/it/files/<path>\"\n"
	)
	for _, c := range []struct {
		credentials string
		deploy      bool
		want        map[string]string
	}{
		{"env", true, map[string]string{
			"curl.configure.function": function("header = \"Authorization: Bearer ${MY_TOKEN}\"\n"), "curl.install": install,
			"curl.install.checksum": checksum, "curl.publish": publish,
		}},
		{"placeholder", true, map[string]string{
			"curl.configure.function": function("header = \"Authorization: Bearer {{token}}\"\n"), "curl.install": install,
			"curl.install.checksum": checksum, "curl.publish": publish,
		}},
		{"none", true, map[string]string{
			"curl.configure.function": function(""), "curl.install": install, "curl.install.checksum": checksum, "curl.publish": publish,
		}},
		{"env", false, map[string]string{
			"curl.configure.function": function("header = \"Authorization: Bearer ${MY_TOKEN}\"\n"), "curl.install": install,
			"curl.install.checksum": checksum,
		}},
	} {
		w := get(setupServer(t, "https://quader.example.com", c.deploy), "/api/v1/projects/it/repositories/files/client-setup?client=curl&credentials="+c.credentials)
		var out gen.ClientSetup
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("%s: %d %s", c.credentials, w.Code, w.Body.String())
		}
		got := map[string]string{}
		for _, sn := range out.Snippets {
			got[sn.Id] = sn.Content
			if sn.Language != gen.ClientSnippetLanguageShell || sn.FileName != nil {
				t.Errorf("%s: %+v", sn.Id, sn)
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s, deploy %v:\n%q\nwant\n%q", c.credentials, c.deploy, got, c.want)
		}
		if out.RegistryUrl != "https://quader.example.com/files/it/files/" || out.Format != "generic" {
			t.Errorf("%+v", out)
		}
	}
}

func TestR_API_030_PublishTargetFollowsTheDeployRight(t *testing.T) {
	for deploy, want := range map[bool]bool{true: true, false: false} {
		w := get(setupServer(t, "https://quader.example.com", deploy), "/api/v1/projects/it/repositories/npm-local/client-setup?client=npm")
		var out gen.ClientSetup
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if (out.PublishTarget != nil) != want {
			t.Errorf("deploy=%v: %v", deploy, out.PublishTarget)
		}
	}
	// A remote repository takes no publish.
	w := get(setupServer(t, "https://quader.example.com", true), "/api/v1/projects/it/repositories/npm-remote/client-setup?client=npm")
	var out gen.ClientSetup
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || out.PublishTarget != nil {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

// TestR_API_030_AddressesNeverComeFromTheHostOfTheRequest: without a configured base
// URL the answer is 503 and not an address built from the request.
func TestR_API_030_AddressesNeverComeFromTheHostOfTheRequest(t *testing.T) {
	h := setupServer(t, "", true)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/projects/it/repositories/npm-local/client-setup?client=npm", nil)
	req.Host = "evil.example"
	h.ServeHTTP(w, req)
	if w.Code != 503 || strings.Contains(w.Body.String(), "evil.example") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestR_API_030_ClientSetupRefusesWhatItCannotAnswer(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	for q, repo := range map[string]string{
		"client=bun":                                     "npm-local",
		"client=npm&credentials=token":                   "npm-local",
		"client=npm&package=qdr_pat_abcdefgh":            "npm-local",
		"client=npm&scope=qdr_sat_abcdefgh":              "npm-local",
		"client=npm&version=qdr_cit_x&package=x":         "npm-local",
		"client=npm&package=hf_qdrpatabcdefgh":           "npm-local",
		"client=npm&package=" + url.QueryEscape("a\nb"):  "npm-local",
		"client=npm&package=" + strings.Repeat("x", 257): "npm-local",
		"client=npm&scope=%40a%2Fb":                      "npm-local",
		// Q-NPM-50: a package or version a client would read as an option, and a package
		// that is no npm name.
		"client=npm&package=" + url.QueryEscape("--registry=https://evil.example"): "npm-local",
		"client=npm&package=-g":                               "npm-local",
		"client=npm&package=x&version=--ignore-scripts=false": "npm-local",
		"client=npm&package=" + url.QueryEscape("a/b"):        "npm-local",
		"client=npm&package=" + url.QueryEscape("@scope"):     "npm-local",
		"client=npm&package=" + url.QueryEscape("a%2fb"):      "npm-local",
		"client=npm":            "files", // the generic format offers curl only
		"client=curl&package=x": "files", // and has no package names
		// Q-API-235: a format without a scoped variant refuses a scope instead of ignoring it.
		"client=curl&scope=acme":   "files",
		"client=docker&scope=acme": "oci-local",
	} {
		w := get(h, "/api/v1/projects/it/repositories/"+repo+"/client-setup?"+q)
		if w.Code != 422 {
			t.Errorf("%s: %d %s", q, w.Code, w.Body.String())
		}
		if strings.Contains(q, "scope=acme") && !strings.Contains(w.Body.String(), `parameter \"scope\" is not offered`) {
			t.Errorf("%s: the detail does not name scope: %s", q, w.Body.String())
		}
	}
	if w := get(h, "/api/v1/projects/it/repositories/ghost/client-setup?client=npm"); w.Code != 404 {
		t.Errorf("a missing repository: %d", w.Code)
	}
}

func TestR_API_029_TaggedAnswers(t *testing.T) {
	answer := func(v any, ifNoneMatch string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/x", nil)
		if ifNoneMatch != "" {
			r.Header.Set("If-None-Match", ifNoneMatch)
		}
		w := httptest.NewRecorder()
		writeTagged(w, r, v)
		return w
	}
	a := answer(map[string]int{"n": 1}, "")
	tag := a.Header().Get("ETag")
	if a.Code != 200 || len(tag) < 4 || tag[0] != '"' || strings.HasPrefix(tag, "W/") {
		t.Fatalf("%d %q", a.Code, tag)
	}
	if b := answer(map[string]int{"n": 1}, tag); b.Code != 304 || b.Body.Len() != 0 || b.Header().Get("ETag") != tag {
		t.Fatalf("%d", b.Code)
	}
	if c := answer(map[string]int{"n": 2}, tag); c.Code != 200 || c.Header().Get("ETag") == tag {
		t.Fatalf("a changed answer keeps its tag: %d %q", c.Code, c.Header().Get("ETag"))
	}
}

func TestR_API_029_DownloadURLs(t *testing.T) {
	for _, tc := range []struct{ format, repo, path, want string }{
		{"npm", "it/npm-local", "@team-a/ui/-/ui-1.4.0.tgz", "https://t.example/api/npm/it/npm-local/@team-a/ui/-/ui-1.4.0.tgz"},
		{"npm", "it/npm-local", "left-pad/-/left-pad-1.0.0.tgz", "https://t.example/api/npm/it/npm-local/left-pad/-/left-pad-1.0.0.tgz"},
		{"npm", "it/npm-local", "a b/-/a%b.tgz", "https://t.example/api/npm/it/npm-local/a%20b/-/a%25b.tgz"},
		{"generic", "it/files", "tools/widget 2.3/w.bin", "https://t.example/files/it/files/tools/widget%202.3/w.bin"},
		// A model's file is downloaded at its resolve route, not its stored path (formats/huggingface.md R-HF-005, ADR-543); a Bastion's
		// catalogue takes the path as the file's contentUrl (bastion.md Q-BAS-398).
		{
			"huggingface", "it/hf", "models/acme/tiny/" + strings.Repeat("a", 40) + "/sub dir/model.gguf",
			"https://t.example/api/huggingface/it/hf/acme/tiny/resolve/" + strings.Repeat("a", 40) + "/sub%20dir/model.gguf",
		},
		{"huggingface", "it/hf", "api/models/acme/tiny", "https://t.example/api/huggingface/it/hf/api/models/acme/tiny"},
	} {
		if got := derefStr(downloadURL(oneBase("https://t.example"), tc.format, mustRepo(t, tc.repo), tc.path)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestR_API_029_FilterParsing(t *testing.T) {
	spec := ListSpec{Filters: []string{"format", "project", "repository", "q", "namePrefix", "keyword", "createdFrom", "createdTo"}, Sorts: []string{"name", "createdAt", "-updatedAt"}}
	parse := func(query string) (ListQuery, error) {
		return ParseList(httptest.NewRequest("GET", "/api/v1/packages?"+query, nil), spec, edgetest.Paging(apiCfg()))
	}
	lq, err := parse("format=npm&format=nuget&repository=it/aa,it/bb,bare&q=x&createdFrom=2026-10-01T00:00:00Z&sort=-updatedAt")
	if err != nil {
		t.Fatal(err)
	}
	f, err := packageFilter(lq)
	if err != nil || len(f.Formats) != 2 || !f.HasRepositories || len(f.Repositories) != 2 || f.Repositories[1] != (qname.Repo{Project: "it", Key: "bb"}) || f.Q != "x" || f.CreatedFrom == nil || f.CreatedTo != nil {
		t.Fatalf("%+v %v", f, err)
	}
	if lq.Sort != "updatedAt" || !lq.Desc {
		t.Fatalf("sort %q desc %v", lq.Sort, lq.Desc)
	}
	lq, _ = parse("project=team-a")
	if f, _ := packageFilter(lq); f.Project != "team-a" || f.HasRepositories {
		t.Fatalf("the project filter is kept apart from the repository filter: %+v", f)
	}
	lq, _ = parse("")
	if f, _ := packageFilter(lq); f.HasRepositories {
		t.Fatal("no repository filter is a filter that names nothing")
	}
	lq, _ = parse("repository=")
	if f, _ := packageFilter(lq); !f.HasRepositories || len(f.Repositories) != 0 {
		t.Fatal("an empty repository filter lists nothing")
	}
	lq, _ = parse("createdTo=yesterday")
	if _, err := packageFilter(lq); err == nil {
		t.Fatal("a date that is none")
	}
	for _, bad := range []string{"sort=downloads", "colour=red"} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// TestR_API_030_NpmPublishSnippets: the npm templates deliver the publish snippets of
// R-UI-017 for every client, for a local repository and for a virtual one with a
// deployment target; the snippets address the repository the caller chose, whose
// credential the configure snippet binds (Q-API-180). Without the deploy right, for a
// virtual repository without a target and for a remote one there are none.
func TestR_API_030_NpmPublishSnippets(t *testing.T) {
	const local, all = "https://quader.example.com/api/npm/it/npm-local/", "https://quader.example.com/api/npm/it/npm-all/"
	publish := func(deploy bool, repo, client string) (map[string]gen.ClientSnippet, gen.ClientSetup) {
		t.Helper()
		w := get(setupServer(t, "https://quader.example.com", deploy), "/api/v1/projects/it/repositories/"+repo+"/client-setup?client="+client+"&credentials=env")
		var out gen.ClientSetup
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("%s %s: %d %s", repo, client, w.Code, w.Body.String())
		}
		got := map[string]gen.ClientSnippet{}
		for _, sn := range out.Snippets {
			if sn.Tab == gen.ClientSnippetTabPublish {
				got[sn.Id] = sn
			}
		}
		return got, out
	}
	for _, c := range []struct {
		repo, url, client, id, content string
		lang                           gen.ClientSnippetLanguage
		file                           string
	}{
		{"npm-local", local, "npm", "npm.publish", "npm publish --registry " + local + "\n", gen.ClientSnippetLanguageShell, ""},
		{"npm-local", local, "pnpm", "pnpm.publish", "pnpm publish --registry " + local + "\n", gen.ClientSnippetLanguageShell, ""},
		{"npm-local", local, "yarn-classic", "yarn-classic.publish", "yarn publish --registry " + local + "\n", gen.ClientSnippetLanguageShell, ""},
		{"npm-local", local, "yarn", "yarn.publish", "npmPublishRegistry: \"" + local + "\"\n", gen.ClientSnippetLanguageYaml, ".yarnrc.yml"},
		{"npm-all", all, "npm", "npm.publish", "npm publish --registry " + all + "\n", gen.ClientSnippetLanguageShell, ""},
		{"npm-all", all, "yarn", "yarn.publish", "npmPublishRegistry: \"" + all + "\"\n", gen.ClientSnippetLanguageYaml, ".yarnrc.yml"},
	} {
		got, out := publish(true, c.repo, c.client)
		sn, ok := got[c.id]
		if !ok || len(got) != 1 {
			t.Errorf("%s %s: publish snippets %v", c.repo, c.client, got)
			continue
		}
		if sn.Content != c.content || sn.Language != c.lang || (sn.FileName == nil) != (c.file == "") || (c.file != "" && *sn.FileName != c.file) {
			t.Errorf("%s: %+v, want %q", c.id, sn, c.content)
		}
		if out.PublishTarget == nil || *out.PublishTarget != "it/npm-local" {
			t.Errorf("%s: publishTarget %v", c.repo, out.PublishTarget)
		}
	}
	for _, c := range []struct {
		deploy bool
		repo   string
	}{{false, "npm-local"}, {false, "npm-all"}, {true, "npm-readonly"}, {true, "npm-remote"}} {
		if got, out := publish(c.deploy, c.repo, "npm"); len(got) != 0 || out.PublishTarget != nil {
			t.Errorf("%s deploy=%v: %v %v", c.repo, c.deploy, got, out.PublishTarget)
		}
	}
}

func (f packagesReader) ListProject(_ context.Context, project string) ([]repository.Repository, error) {
	var out []repository.Repository
	for _, r := range f.repos {
		if r.Name.Project == project {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b repository.Repository) int { return strings.Compare(a.Name.Key, b.Name.Key) })
	return out, nil
}

func (f packagesReader) ByID(context.Context, int64) (repository.Repository, error) {
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no repository")
}

func mustRepo(t *testing.T, text string) qname.Repo {
	t.Helper()
	n, err := qname.ParseRepo(text)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestR_HF_018_ACardsRelativeImageIsItsStoredFileOrItsAlternativeText: a README with a base (a model card) links a relative image to the
// content route of the stored file of the same commit, puts the alternative text in the place of one the commit has not stored, and of a
// path that leaves the commit or starts at the root, and its tag changes with the stored files it names. Unit tier, microseconds, a card
// of a few hundred bytes.
func TestR_HF_018_ACardsRelativeImageIsItsStoredFileOrItsAlternativeText(t *testing.T) {
	rd, err := readme.New(readme.Options{MaxSourceBytes: 1 << 16})
	if err != nil {
		t.Fatal(err)
	}
	stored := view.File{Repo: mustRepo(t, "ml/hub"), Path: "models/t/m/abc/images/arch.png"}
	card := view.Readme{
		Source: "![The architecture](./images/arch.png) ![The loss](plots/loss.png) ![Up](../def/images/arch.png) " +
			"![Root](/images/arch.png) [the section](#usage)",
		Linked: map[string]view.File{"images/arch.png": stored},
	}
	var got gen.PackageReadme
	if err := json.Unmarshal(renderReadme(rd, card), &got); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<img src="/api/v1/projects/ml/repositories/hub/content/models/t/m/abc/images/arch.png" alt="The architecture"`,
		"The loss", "Up", "Root", `<a href="#usage">the section</a>`,
	} {
		if !strings.Contains(got.Html, want) {
			t.Errorf("missing %q in %q", want, got.Html)
		}
	}
	if strings.Count(got.Html, "<img") != 1 || strings.Contains(got.Html, "plots/") || strings.Contains(got.Html, "def/") {
		t.Errorf("an image the commit has not stored kept a source: %q", got.Html)
	}
	none := card
	none.Linked = map[string]view.File{}
	if readmeTag(rd, card) == readmeTag(rd, none) {
		t.Error("the tag does not change with the stored files the card names")
	}
}

func TestR_UI_111_AVersionNamesTheRepositoriesThatServeIt(t *testing.T) {
	// A disabled repository answers every client request 404, and a virtual repository leaves a disabled member out (R-REPO-019),
	// so the version page offers no command or download through either (Q-UI-965): the answer says which repositories serve the
	// version, from the snapshot.
	local := repository.Repository{Name: qname.Repo{Project: "it", Key: "npm-local"}, Class: repository.Local, Lifecycle: repository.Active, Disabled: true}
	remote := repository.Repository{Name: qname.Repo{Project: "it", Key: "npmjs"}, Class: repository.Remote, Lifecycle: repository.Active}
	other := repository.Repository{Name: qname.Repo{Project: "it", Key: "npm-other"}, Class: repository.Local, Lifecycle: repository.Active}
	// npm reaches the version through its disabled member alone; npm-all through npmjs as well; npm-outer through npm-all nested.
	onlyLocal := repository.Assemble(repository.Repository{Name: qname.Repo{Project: "it", Key: "npm"}, Class: repository.Virtual, Lifecycle: repository.Active},
		[]repository.Repository{local, other}, nil, 0)
	both := repository.Assemble(repository.Repository{Name: qname.Repo{Project: "it", Key: "npm-all"}, Class: repository.Virtual, Lifecycle: repository.Active},
		[]repository.Repository{local, remote}, nil, 0)
	outer := repository.Assemble(repository.Repository{Name: qname.Repo{Project: "it", Key: "npm-outer"}, Class: repository.Virtual, Lifecycle: repository.Active},
		[]repository.Repository{both}, nil, 0)
	gone := qname.Repo{Project: "it", Key: "npm-gone"}
	d := view.VersionDetail{
		Format: "npm", Name: "@team-a/ui", Version: "1.4.0",
		Repositories: []view.RepositoryEntry{
			{Repo: local.Name, Class: "local"},
			{Repo: remote.Name, Class: "remote"},
			{Repo: onlyLocal.Name, Class: "virtual"},
			{Repo: both.Name, Class: "virtual"},
			{Repo: outer.Name, Class: "virtual"},
			{Repo: gone, Class: "local"},
		},
	}
	reader := packagesReader{repos: map[string]repository.Repository{
		"npm-local": local, "npmjs": remote, "npm-other": other, "npm": onlyLocal, "npm-all": both, "npm-outer": outer,
	}}
	out := versionOf(oneBase("https://quader.example.com"), d)
	if err := addAvailable(context.Background(), reader, d, &out); err != nil {
		t.Fatal(err)
	}
	var got []bool
	for _, r := range out.Repositories {
		got = append(got, r.Available)
	}
	if want := []bool{false, true, false, true, true, true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("available = %v, want %v", got, want)
	}
}

// TestR_API_085_ACopyOfAnUpstreamsVersionSaysSo: the entry of a repository that holds a copy of an upstream's version carries
// upstreamCopy in a format whose published versions are fixed, where the copy's marks take manage; another format's entry, and that of a
// version of the repository's own, carry nothing (Q-REPO-233980). Microseconds.
func TestR_API_085_ACopyOfAnUpstreamsVersionSaysSo(t *testing.T) {
	for _, c := range []struct {
		format string
		copied bool
		want   bool
	}{{"npm", true, true}, {"npm", false, false}, {"helm", true, false}} {
		out := versionOf(oneBase("https://quader.example.com"), view.VersionDetail{
			Format: c.format, Name: "left-pad", Version: "1.0.0",
			Repositories: []view.RepositoryEntry{{Repo: qname.Repo{Project: "it", Key: "local"}, Class: "local", UpstreamCopy: c.copied}},
		})
		if got := out.Repositories[0].UpstreamCopy; (got != nil) != c.want || got != nil && !*got {
			t.Errorf("%s, a copy %t: upstreamCopy %v, want it there: %t", c.format, c.copied, got, c.want)
		}
	}
}

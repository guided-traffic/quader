package gomod

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GO_012_TheSettingNamesTheDatabaseAsGOSUMDBDoes: go.checksumDatabase is read as the go command reads GOSUMDB: a known name with
// its key and URL, a key with a URL, and anything else no database (R-GO-012).
func TestR_GO_012_TheSettingNamesTheDatabaseAsGOSUMDBDoes(t *testing.T) {
	for _, c := range []struct {
		in, name, base string
		ok, invalid    bool
	}{
		{in: ""},
		{in: "sum.golang.org", name: "sum.golang.org", base: "https://sum.golang.org/", ok: true},
		{in: "sum.golang.org https://sum.example.com/mirror", name: "sum.golang.org", base: "https://sum.example.com/mirror/", ok: true},
		{in: knownKeys("sum.golang.org")[1] + " http://127.0.0.1:8080", name: "sum.golang.org", base: "http://127.0.0.1:8080/", ok: true},
		{in: "sum.example.com", invalid: true},
		{in: "sum.golang.org ftp://sum.example.com/", invalid: true},
		{in: "sum.golang.org https://sum.example.com/ extra", invalid: true},
	} {
		db, ok, err := databaseOf(settings{Database: c.in})
		if ok != c.ok || (err != nil) != c.invalid || (ok && (db.Name != c.name || db.Base.String() != c.base)) {
			t.Errorf("%q: %+v %v %v", c.in, db, ok, err)
		}
	}
	if s := (settings{Private: "git.example.com/acme,*.corp.example"}); !s.private("git.example.com/acme/lib") || !s.private("go.corp.example/x") ||
		s.private("git.example.com/other") {
		t.Error("the private paths do not match as GONOSUMDB does")
	}
}

// TestR_GO_014_TheRelayAnswersOnlyWhatTheRemoteMayAsk: supported is 200 for a caller whose query of the database's head goes through
// and 403 go_sumdb_not_relayed, never kept, for one who may not fill (the query answers ErrOffline) and for another database, since
// the go command reads 404 there as leave to ask the database itself (Q-GO-44); a private module's lookup and another database's
// lookup are 404 with no query, and a lookup is passed through (R-GO-014).
func TestR_GO_014_TheRelayAnswersOnlyWhatTheRemoteMayAsk(t *testing.T) {
	l := newFakeLog(t)
	l.hold("git.example.com/acme/lib", "v1.0.0", "h1:zip", "h1:mod")
	serve := func(t *testing.T, offline bool, p string) (*formattest.Response, *formattest.MemRemote) {
		t.Helper()
		up := &formattest.MemRemote{Queries: l.query}
		if offline {
			up.Queries = func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return nil, formats.ErrOffline
			}
		}
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
		o.Document = map[string]any{
			"go":        map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/", "privatePaths": "git.example.com/private"},
			"integrity": map[string]any{"checksumPolicy": repository.ChecksumVerifyIfAvailable},
		}
		res, err := formattest.NewHost(New(), o).Serve(t.Context(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return res, up
	}
	db := "sumdb/" + l.name + "/"
	for _, c := range []struct {
		name    string
		path    string
		offline bool
		status  int
		asked   []string
	}{
		{name: "supported, to a caller who may fill", path: db + "supported", status: http.StatusOK, asked: []string{"query " + db + "latest"}},
		{name: "supported, to a caller who may not", path: db + "supported", offline: true, status: http.StatusForbidden, asked: []string{"query " + db + "latest"}},
		{name: "a lookup", path: db + "lookup/git.example.com/acme/lib@v1.0.0", status: http.StatusOK, asked: []string{"query " + db + "lookup/git.example.com/acme/lib@v1.0.0"}},
		{name: "a private module's lookup", path: db + "lookup/git.example.com/private/x@v1.0.0", status: http.StatusNotFound},
		{name: "another database", path: "sumdb/sum.golang.org/supported", status: http.StatusForbidden},
		{name: "another database's lookup", path: "sumdb/sum.golang.org/lookup/golang.org/x/text@v0.3.0", status: http.StatusNotFound},
		{name: "a path the database has not", path: db + "config", status: http.StatusNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, up := serve(t, c.offline, c.path)
			if res.Code != c.status {
				t.Errorf("status %d %q, want %d", res.Code, res.Body, c.status)
			}
			if c.status == http.StatusForbidden && (!strings.HasPrefix(res.Body.String(), errs.CodeGoSumDBNotRelayed+": ") ||
				res.Header().Get("Cache-Control") != "no-store") {
				t.Errorf("a refused supported: %q, Cache-Control %q", res.Body, res.Header().Get("Cache-Control"))
			}
			if got := up.Asked(); !slices.Equal(got, c.asked) {
				t.Errorf("the remote asked %q, want %q", got, c.asked)
			}
		})
	}
}

// TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersAsOnAnyEndpoint: on an endpoint with exposure rules that serves the remote, the relay
// answers `supported`, `latest` and the tiles as on the default endpoint, since they name no module and the decision point decides them
// on the repository (formats/go.md R-GO-014, endpoints.md Q-EP-118): `supported` stays 200, and 403 for a database the remote does not
// relay, never the 404 that would send the go command to the database itself (Q-GO-44). A lookup is decided on its module: an exposed
// one is relayed, a hidden one answers 404 without a query. An endpoint whose only rule is disabled serves nothing of the repository,
// the relay's paths included, as a missing repository. Milliseconds; two lookup lines and two tiles of the test database.
func TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersAsOnAnyEndpoint(t *testing.T) {
	l := newFakeLog(t)
	l.hold("git.example.com/acme/lib", "v1.0.0", "h1:zip", "h1:mod")
	l.hold("git.example.com/acme/tool", "v1.0.0", "h1:zip2", "h1:mod2")
	db := "sumdb/" + l.name + "/"
	lookup := db + "lookup/git.example.com/acme/lib@v1.0.0"
	host := func(t *testing.T, enabled bool) (*formattest.Host, *formattest.MemRemote) {
		t.Helper()
		up := &formattest.MemRemote{Queries: l.query}
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
		o.Document = map[string]any{"go": map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"}}
		h := formattest.NewHost(New(), o)
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true},
			authz.ExposureRuleInput{Name: "lib", Enabled: enabled, Packages: authz.PatternLists{Include: []string{"git.example.com/acme/lib"}}})
		return h, up
	}
	serve := func(t *testing.T, h *formattest.Host, p string, status int) *formattest.Response {
		t.Helper()
		res, err := h.Serve(t.Context(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Code != status {
			t.Errorf("%s = %d %q, want %d", p, res.Code, res.Body, status)
		}
		return res
	}
	t.Run("an endpoint that serves the remote", func(t *testing.T) {
		h, up := host(t, true)
		// The lookup comes first: the test database holds a record once it is looked up, so the tiles below exist.
		for _, p := range []string{lookup, db + "supported", db + "latest", db + "tile/8/0/000.p/1", db + "tile/8/data/000.p/1"} {
			serve(t, h, p, http.StatusOK)
		}
		serve(t, h, db+"lookup/git.example.com/acme/tool@v1.0.0", http.StatusNotFound)
		if res := serve(t, h, "sumdb/sum.golang.org/supported", http.StatusForbidden); !strings.HasPrefix(res.Body.String(), errs.CodeGoSumDBNotRelayed+": ") {
			t.Errorf("another database's supported: %q", res.Body)
		}
		want := []string{"query " + lookup, "query " + db + "latest", "query " + db + "latest", "query " + db + "tile/8/0/000.p/1", "query " + db + "tile/8/data/000.p/1"}
		if got := up.Asked(); !slices.Equal(got, want) {
			t.Errorf("the remote was asked %q, want %q", got, want)
		}
	})
	t.Run("an endpoint whose only rule is disabled", func(t *testing.T) {
		h, up := host(t, false)
		for _, p := range []string{db + "supported", db + "latest", db + "tile/8/0/000.p/1", lookup} {
			serve(t, h, p, http.StatusNotFound)
		}
		if got := up.Asked(); len(got) != 0 {
			t.Errorf("the remote was asked %q", got)
		}
	})
}

// TestR_GO_014_ACallerWhoMayReadSomeModulesIsRelayedTheDatabase: a caller whose grant names modules, decided as the decision point
// matches a grant (authorization.md Q-AUTHZ-460: a path without a module the format's catalog entry declares, RepositoryPaths, matches as
// the repository, every other path by its module), reads `supported` with 200, and `latest` and the tiles, so the go command checks
// modules through the repository rather than ask the database itself (Q-GO-44); a lookup of another module answers 404 without a query.
// The test holds the relay's targets to the format's own declaration. Milliseconds; two lookup lines and two tiles of the test database.
func TestR_GO_014_ACallerWhoMayReadSomeModulesIsRelayedTheDatabase(t *testing.T) {
	l := newFakeLog(t)
	l.hold("git.example.com/acme/lib", "v1.0.0", "h1:zip", "h1:mod")
	l.hold("git.example.com/acme/tool", "v1.0.0", "h1:zip2", "h1:mod2")
	db := "sumdb/" + l.name + "/"
	lookup := db + "lookup/git.example.com/acme/lib@v1.0.0"
	ofRepository := formats.CatalogEntry(New()).Exposure.RepositoryPaths
	up := &formattest.MemRemote{Queries: l.query}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Document = map[string]any{"go": map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"}}
	o.Allow = func(t formats.Target) error {
		if t.Package == "git.example.com/acme/lib" || t.Package == "" && ofRepository(t.Path) {
			return nil
		}
		return authz.NotFound()
	}
	h := formattest.NewHost(New(), o)
	serve := func(p string, status int) {
		t.Helper()
		res, err := h.Serve(t.Context(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Code != status {
			t.Errorf("%s = %d %q, want %d", p, res.Code, res.Body, status)
		}
	}
	// The lookup comes first: the test database holds a record once it is looked up, so the tiles below exist.
	for _, p := range []string{lookup, db + "supported", db + "latest", db + "tile/8/0/000.p/1", db + "tile/8/data/000.p/1"} {
		serve(p, http.StatusOK)
	}
	serve(db+"lookup/git.example.com/acme/tool@v1.0.0", http.StatusNotFound)
	want := []string{"query " + lookup, "query " + db + "latest", "query " + db + "latest", "query " + db + "tile/8/0/000.p/1", "query " + db + "tile/8/data/000.p/1"}
	if got := up.Asked(); !slices.Equal(got, want) {
		t.Errorf("the remote was asked %q, want %q", got, want)
	}
}

// TestR_GO_014_AModuleBesideAProtectedPrefixIsLookedUp: through a virtual repository with a claim of git.example.com/acme/x-* the checksum
// database is asked for the module git.example.com/acme/x and for none below the prefix, which answers 404 as a private module does.
// Unit, two lookup lines.
func TestR_GO_014_AModuleBesideAProtectedPrefixIsLookedUp(t *testing.T) {
	l := newFakeLog(t)
	lookup := "sumdb/" + l.name + "/lookup/git.example.com/acme/"
	for module, want := range map[string]int{"x": http.StatusOK, "x-core": http.StatusNotFound} {
		l.hold("git.example.com/acme/"+module, "v1.0.0", "h1:zip", "h1:mod")
		up := &formattest.MemRemote{Queries: l.query}
		o := hostOptions()
		o.Class, o.RepoKey, o.RepoID, o.Remote = formats.Virtual, "go-all", 10, up
		o.Resolver = formattest.Claimed{Prefix: "git.example.com/acme/x-", Planned: []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}}
		o.Members = []repository.Repository{{
			ID: strconv.FormatInt(vRemote.ID, 10), Name: vRemote.Name, Class: vRemote.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
			Config: []byte(`{"go":{"checksumDatabase":"` + l.vkey + ` https://` + l.name + `/"}}`),
		}}
		res, err := formattest.NewHost(New(), o).Serve(t.Context(), http.MethodGet, lookup+module+"@v1.0.0", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if asked := len(up.Asked()) > 0; res.Code != want || asked != (want == http.StatusOK) {
			t.Errorf("%s: %d after the queries %q, want %d", module, res.Code, up.Asked(), want)
		}
	}
}

// TestR_GO_014_AModuleTheRulesRefuseIsNoQuery: a branch's .info of a module the delivery rules block and a lookup of a version they refuse
// answer their 403 and ask neither the upstream nor the checksum database; a version beside it is looked up. Unit, one lookup line.
func TestR_GO_014_AModuleTheRulesRefuseIsNoQuery(t *testing.T) {
	l := newFakeLog(t)
	l.hold("git.example.com/acme/lib", "v1.0.0", "h1:zip", "h1:mod")
	lookup := "sumdb/" + l.name + "/lookup/git.example.com/acme/"
	for _, c := range []struct {
		path   string
		status int
		asked  []string
	}{
		{"git.example.com/acme/secret/@v/main.info", http.StatusForbidden, nil},
		{lookup + "secret@v1.0.0", http.StatusForbidden, nil},
		{lookup + "lib@v1.1.0", http.StatusForbidden, nil},
		{lookup + "lib@v1.0.0", http.StatusOK, []string{"query " + lookup + "lib@v1.0.0"}},
	} {
		up := &formattest.MemRemote{Queries: l.query}
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
		o.Document = map[string]any{"go": map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"}}
		o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{
			{Kind: rc.KindPackage, Name: "git.example.com/acme/secret", Effect: rc.Block},
			{Kind: rc.KindVersion, Name: "git.example.com/acme/lib", Version: "v1.1.0", Effect: rc.Block},
		}}
		res, err := formattest.NewHost(New(), o).Serve(t.Context(), http.MethodGet, c.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Code != c.status || c.status == http.StatusForbidden && !strings.Contains(res.Body.String(), "is not allowed in") {
			t.Errorf("%s: %d %q, want %d", c.path, res.Code, res.Body, c.status)
		}
		if got := up.Asked(); !slices.Equal(got, c.asked) {
			t.Errorf("%s asked %q, want %q", c.path, got, c.asked)
		}
	}
}

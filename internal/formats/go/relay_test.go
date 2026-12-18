package gomod

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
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
		{in: knownKey("sum.golang.org") + " http://127.0.0.1:8080", name: "sum.golang.org", base: "http://127.0.0.1:8080/", ok: true},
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

// TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersOnlyLookups states what the relay does on an endpoint with exposure rules today
// (formats/go.md H-4187): supported and latest name no module, and the decision point hides a path without a package of a format with
// package names from every rule (R-EP-013), so they answer the 404 of a missing resource before the remote is asked, where the default
// endpoint relays them; a lookup names its module and is relayed where a rule exposes the module. Milliseconds; one lookup line of the
// test database.
func TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersOnlyLookups(t *testing.T) {
	l := newFakeLog(t)
	l.hold("git.example.com/acme/lib", "v1.0.0", "h1:zip", "h1:mod")
	up := &formattest.MemRemote{Queries: l.query}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Document = map[string]any{"go": map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"}}
	h := formattest.NewHost(New(), o)
	db := "sumdb/" + l.name + "/"
	lookup := db + "lookup/git.example.com/acme/lib@v1.0.0"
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
	for _, p := range []string{db + "supported", db + "latest", lookup} {
		serve(p, http.StatusOK) // the default endpoint relays them
	}
	asked := len(up.Asked())
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true},
		authz.ExposureRuleInput{Name: "lib", Enabled: true, Packages: authz.PatternLists{Include: []string{"git.example.com/acme/lib"}}})
	for _, p := range []string{db + "supported", db + "latest"} {
		serve(p, http.StatusNotFound)
	}
	serve(lookup, http.StatusOK)
	if got, want := up.Asked()[asked:], []string{"query " + lookup}; !slices.Equal(got, want) {
		t.Errorf("on the endpoint with rules the remote was asked %q, want %q", got, want)
	}
}

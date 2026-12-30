package gomod

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/sumdb/note"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GO_012_TheSettingNamesTheDatabaseAsGOSUMDBDoes: go.checksumDatabase is read as the go command reads GOSUMDB: a known name with
// its key and URL, a key with a URL, and anything else no database (R-GO-012). Its identity is the known name, at whatever URL, or the
// whole key, so two keys of one name are two databases, and a sentence names each by its name (Q-GO-23370).
func TestR_GO_012_TheSettingNamesTheDatabaseAsGOSUMDBDoes(t *testing.T) {
	known, first, second := knownKeys("sum.golang.org")[1], sumKey(t, "sum.example.com"), sumKey(t, "sum.example.com")
	for _, c := range []struct {
		in, id, name, base string
		ok, invalid        bool
	}{
		{in: ""},
		{in: "sum.golang.org", id: "sum.golang.org", name: "sum.golang.org", base: "https://sum.golang.org/", ok: true},
		{in: "sum.golang.org https://sum.example.com/mirror", id: "sum.golang.org", name: "sum.golang.org", base: "https://sum.example.com/mirror/", ok: true},
		{in: known + " http://127.0.0.1:8080", id: known, name: "sum.golang.org", base: "http://127.0.0.1:8080/", ok: true},
		{in: first, id: first, name: "sum.example.com", base: "https://sum.example.com/", ok: true},
		{in: second + " https://sum.example.com/", id: second, name: "sum.example.com", base: "https://sum.example.com/", ok: true},
		{in: "sum.example.com", invalid: true},
		{in: "sum.golang.org ftp://sum.example.com/", invalid: true},
		{in: "sum.golang.org https://sum.example.com/ extra", invalid: true},
	} {
		db, ok, err := databaseOf(settings{Database: c.in})
		if ok != c.ok || (err != nil) != c.invalid || (ok && (db.ID != c.id || db.Name != c.name || databaseName(db.ID) != c.name || db.Base.String() != c.base)) {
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

// TestR_GO_014_AnIncludeListMakesNoModulePrivate: a lookup of a module the virtual repository's include list does not name is relayed: the
// list says what the repository delivers, and a 404 would call a public module private (R-CUR-002). Unit, one lookup line.
func TestR_GO_014_AnIncludeListMakesNoModulePrivate(t *testing.T) {
	l := newFakeLog(t)
	l.hold("git.example.com/acme/lib", "v1.0.0", "h1:zip", "h1:mod")
	o := hostOptions()
	o.Class, o.RepoKey, o.RepoID, o.Remote = formats.Virtual, "go-all", 10, &formattest.MemRemote{Queries: l.query}
	o.Resolver = formattest.Claimed{Prefix: "none-", Planned: []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}}
	o.Members = []repository.Repository{{
		ID: strconv.FormatInt(vRemote.ID, 10), Name: vRemote.Name, Class: vRemote.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		Config: []byte(`{"go":{"checksumDatabase":"` + l.vkey + ` https://` + l.name + `/"}}`),
	}}
	h := formattest.NewHost(New(), o)
	h.SetPatterns(t, []string{"golang.org/*"}, nil)
	res, err := h.Serve(t.Context(), http.MethodGet, "sumdb/"+l.name+"/lookup/git.example.com/acme/lib@v1.0.0", nil, false)
	if err != nil || res.Code != http.StatusOK {
		t.Errorf("%v %d %s, want the database's line", err, res.Code, res.Body)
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

// TestR_GO_014_ARelayCountsARecordOfItsOwnDatabaseAlone: a virtual repository's relay sends a lookup of a module its local member holds
// only where the held version's verified record is of the database a remote member relays under the asked name: the known name, whatever
// URL it is read at, or the same key. A record of a database of the same name under another key, one that holds the name alone and one of
// other hashes keep the module private, as two relaying members of one name and two keys do; the database is then not asked
// (Q-GO-23370). Unit, one version row; milliseconds.
func TestR_GO_014_ARelayCountsARecordOfItsOwnDatabaseAlone(t *testing.T) {
	const known, own = "sum.golang.org", "sum.kit.test"
	key, other := sumKey(t, own), sumKey(t, own)
	for _, c := range []struct {
		name      string
		sumdb     string   // the database's name in the request
		databases []string // go.checksumDatabase of the remote members
		record    string   // the database of the record
		zipHash   string   // the record's, "" for the version's
		relayed   bool
	}{
		{name: "the known name", sumdb: known, databases: []string{known}, record: known, relayed: true},
		{name: "the known name read at a mirror", sumdb: known, databases: []string{known + " https://sum.example.com/"}, record: known, relayed: true},
		{name: "the same key", sumdb: own, databases: []string{key + " https://sum.kit.test/"}, record: key, relayed: true},
		{name: "another key of the name", sumdb: own, databases: []string{key}, record: other},
		{name: "the name alone, relayed by a key", sumdb: own, databases: []string{key}, record: own},
		{name: "a key of the known name, relayed by the name", sumdb: known, databases: []string{known}, record: knownKeys(known)[1]},
		{name: "the relayed database, other hashes", sumdb: own, databases: []string{key}, record: key, zipHash: "h1:other"},
		{name: "two members of one key", sumdb: own, databases: []string{key, key + " https://sum.example.com/"}, record: key, relayed: true},
		{name: "two members of one name and two keys", sumdb: own, databases: []string{key, other}, record: key},
	} {
		t.Run(c.name, func(t *testing.T) {
			up := &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{Body: []byte("record")}, nil
			}}
			o := hostOptions()
			o.Class, o.RepoKey, o.RepoID, o.Remote = formats.Virtual, "go-all", 10, up
			planned, members := []formats.PlannedMember{{Member: vLocal, Tier: formats.TierLocal}}, []formats.RepoRef{vLocal, vRemote, vMirror}[:1+len(c.databases)]
			for i, m := range members {
				config := []byte(`{}`)
				if i > 0 {
					config = []byte(`{"go":{"checksumDatabase":"` + c.databases[i-1] + `"}}`)
					planned = append(planned, formats.PlannedMember{Member: m, Tier: formats.TierRemote, MayFill: true})
				}
				o.Members = append(o.Members, repository.Repository{
					ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1, Config: config,
				})
			}
			o.Resolver = formattest.Claimed{Prefix: "git.example.com/claimed/", Planned: planned}
			h := formattest.NewHost(New(), o)
			tw := twinOf(h)
			if err := holdRows(h, "v1.0.0"); err != nil {
				t.Fatal(err)
			}
			held := rows.Version{RepoID: vLocal.ID, Module: mergeModule, Folded: mergeModule, Version: "v1.0.0", ZipHash: "h1:zip", ModHash: "h1:mod"}
			r := rows.SumRecord{State: rows.SumVerified, ZipHash: held.ZipHash, ModHash: held.ModHash, Database: c.record}
			if c.zipHash != "" {
				r.ZipHash = c.zipHash
			}
			if err := errors.Join(tw.PutVersion(t.Context(), nil, held), tw.PutSumRecord(t.Context(), nil, vLocal.ID, mergeModule, "v1.0.0", r)); err != nil {
				t.Fatal(err)
			}
			want, asked := http.StatusNotFound, 0
			if c.relayed {
				want, asked = http.StatusOK, 1
			}
			res, err := h.Serve(t.Context(), http.MethodGet, "sumdb/"+c.sumdb+"/lookup/"+mergeModule+"@v1.0.0", nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if res.Code != want || len(up.Asked()) != asked {
				t.Errorf("the lookup answers %d %q after the queries %q, want %d after %d", res.Code, res.Body, up.Asked(), want, asked)
			}
		})
	}
}

// sumKey is a new verifier key of a database's name.
func sumKey(t *testing.T, name string) string {
	t.Helper()
	_, vkey, err := note.GenerateKey(rand.Reader, name)
	if err != nil {
		t.Fatal(err)
	}
	return vkey
}

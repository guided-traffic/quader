//go:build integration

package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The symbol server (R-NUGET-021) and the symbol proxy (R-NUGET-022) against the stack. The symbol package is the one a .NET 10 SDK
// built for the unit tests (internal/formats/nuget/symbols/testdata, 8 KB with its package): the key and the checksum below are the
// ones its assembly's CodeView and PDB checksum entries lead a debugger to, which the unit test of the parser reads from the assembly.
const (
	symKey      = "acme.symbols.pdb/b5a2f77ed5ce4919a0f1bf1dd94f925cffffffff/acme.symbols.pdb"
	symChecksum = "SHA256:7EF7A2B5CED519E9E0F1BF1DD94F925CB26D3B6035005047E03902814DFE9D87"
	// otherChecksum names no file anywhere.
	otherChecksum = "SHA256:0000000000000000000000000000000000000000000000000000000000000000"
)

// symbolTestdata reads a file of the parser's test data.
func symbolTestdata(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "nuget", "symbols", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// pdbIn takes the .pdb out of a symbol package.
func pdbIn(t testing.TB, snupkg []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(snupkg), int64(len(snupkg)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".pdb") {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatal("no .pdb in the symbol package")
	return nil
}

// assemblyOf is an assembly that names these PDBs, as a build's names its own.
func assemblyOf(t testing.TB, pdbs ...[]byte) string {
	t.Helper()
	indexes := make([]string, len(pdbs))
	for i, pdb := range pdbs {
		id, err := symbols.Identify(context.Background(), bytes.NewReader(pdb), int64(len(pdb)))
		if err != nil {
			t.Fatal(err)
		}
		indexes[i] = id.Index
	}
	return string(nugettest.Assembly(indexes...))
}

// TestR_NUGET_021_ADebuggerGetsThePdbOfAnIndexedSymbolPackageByItsKey: after the push of a package and its symbol package a key
// answers 404 until a worker indexed the package, then 200 with the PDB's bytes as an octet stream that names SymbolChecksum in Vary,
// whatever the key's case. The checksum the assembly names picks it, another answers 404; an anonymous caller is challenged as on a
// download. The extracted PDB is a generated item of the version, and the hard delete of the version takes it and its key, as a folder
// delete through /files/ does (R-STOR-018), which refuses the PDB's folder alone.
func TestR_NUGET_021_ADebuggerGetsThePdbOfAnIndexedSymbolPackageByItsKey(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	nup, sym := symbolTestdata(t, "Acme.Symbols.1.0.0.nupkg"), symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg")
	pdb := pdbIn(t, sym)
	for _, repo := range []string{"nuget-local", "nuget-hard"} {
		e.mustPush(a, repo, e.tokDev, nup)
		if ans := e.pushSymbols(a, repo, e.tokDev, sym); ans.Status != 201 {
			t.Fatalf("%s: %d %s", repo, ans.Status, ans.Body)
		}
	}
	get := func(repo, key, token string, hdr ...string) testenv.Answer {
		return e.st.Do(a, "GET", "/api/nuget/it/"+repo+"/v3/symbols/"+key, token, nil, hdr...)
	}
	if ans := get("nuget-local", symKey, e.tokReader); ans.Status != 404 {
		t.Fatalf("before the indexing: %d %s", ans.Status, ans.Body)
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the indexing jobs", 60*time.Second, func() bool { return e.indexJobs("succeeded") == 2 })
	if got := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-symbol-index' AND result->>'state' = 'indexed_now' AND (result->>'files')::int = 1`); got != 2 {
		t.Errorf("%d jobs recorded one indexed file", got)
	}
	for name, c := range map[string]struct {
		key    string
		hdr    []string
		status int
	}{
		"no checksum":             {symKey, nil, 200},
		"the assembly's checksum": {symKey, []string{"SymbolChecksum", symChecksum}, 200},
		"another checksum":        {symKey, []string{"SymbolChecksum", otherChecksum}, 404},
		"an upper-case key":       {strings.ToUpper(symKey), nil, 200},
		"a compressed probe":      {strings.ReplaceAll(symKey, ".pdb", ".pd_"), nil, 404},
	} {
		ans := get("nuget-local", c.key, e.tokReader, c.hdr...)
		if ans.Status != c.status || ans.Header.Get("Vary") != "SymbolChecksum" {
			t.Errorf("%s: %d, Vary %q: %s", name, ans.Status, ans.Header.Get("Vary"), ans.Body)
			continue
		}
		if c.status == 200 && (!bytes.Equal(ans.Body, pdb) || ans.Header.Get("Content-Type") != "application/octet-stream") {
			t.Errorf("%s: %d bytes of %s, want the PDB of the symbol package", name, len(ans.Body), ans.Header.Get("Content-Type"))
		}
	}
	if ans := get("nuget-local", symKey, ""); ans.Status != 401 || ans.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
		t.Errorf("anonymous: %d %q", ans.Status, ans.Header.Get("WWW-Authenticate"))
	}
	if got := e.st.Text(`SELECT (generated AND version_id IS NOT NULL)::text FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = 'nuget-local' AND i.path = 'acme.symbols/1.0.0/.symbols/lib/net10.0/Acme.Symbols.pdb'`); got != "true" {
		t.Errorf("the extracted PDB is no generated item of its version: %q", got)
	}
	// R-NUGET-007: the removal of the version takes its PDB and its key.
	if ans := e.send(a, "DELETE", "nuget-hard", "acme.symbols/1.0.0", e.tokDev); ans.Status != 204 {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	if ans := get("nuget-hard", symKey, e.tokReader); ans.Status != 404 {
		t.Errorf("the key of a deleted version: %d", ans.Status)
	}
	if got := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'nuget-hard' AND i.path LIKE 'acme.symbols/%' AND i.trashed_at IS NULL`); got != 0 {
		t.Errorf("%d items of the deleted version stay", got)
	}
	// R-STOR-018: a folder delete through /files/ takes the PDB with its version, whose .nupkg goes in the same delete; the PDB's folder
	// alone, which leaves the version, is refused (ADR-484).
	files := func(path string) testenv.Answer {
		return e.st.Do(a, "DELETE", "/files/it/nuget-local/"+path, e.tokDev, nil)
	}
	if ans := files("acme.symbols/1.0.0/.symbols"); ans.Status != 409 || !strings.Contains(string(ans.Body), "generated_item") {
		t.Errorf("the PDB's folder alone: %d %s", ans.Status, ans.Body)
	}
	if ans := files("acme.symbols/1.0.0"); ans.Status != 204 {
		t.Fatalf("the version's folder: %d %s", ans.Status, ans.Body)
	}
	if got := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = 'nuget-local' AND i.path LIKE 'acme.symbols/1.0.0/%' AND i.trashed_at IS NULL`); got != 0 {
		t.Errorf("%d live items of the version's folder stay", got)
	}
	if ans := get("nuget-local", symKey, e.tokReader); ans.Status != 404 {
		t.Errorf("the key of a version in the trash can: %d", ans.Status)
	}
}

// TestR_NUGET_021_ALaterSymbolPackageNeitherReplacesNorHidesAFile: a package pushed later, at a higher version, holds a PDB of the same file
// name and GUID. Without a checksum and with the first one's, the file of the symbol package pushed first answers; the later one answers
// its own checksum. In the other repository 101 older files of another package hold the key with another checksum: a request that names the
// genuine file's still gets it, because the checksum is asked before the 100 rows of one lookup are counted.
func TestR_NUGET_021_ALaterSymbolPackageNeitherReplacesNorHidesAFile(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	nup, sym := symbolTestdata(t, "Acme.Symbols.1.0.0.nupkg"), symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg")
	first := pdbIn(t, sym)
	later := bytes.Clone(first)
	later[len(later)-1] ^= 0xff // another file with the same PDB ID, so of the same key

	// The older files of another package, before the genuine one: 101 symbol packages of one version, written by SQL.
	e.mustPush(a, "nuget-hard", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Other", version: "9.0.0"}))
	e.st.Exec(`WITH v AS (
			SELECT i.repo_id, i.version_id, i.blob_sha256, i.size FROM items i JOIN repositories r ON r.id = i.repo_id
			 WHERE r.key = 'nuget-hard' AND i.path = 'acme.other/9.0.0/acme.other.9.0.0.nupkg'
		), it AS (
			INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, generated, version_id)
			SELECT repo_id, 'acme.other/9.0.0/.symbols/' || n, 'acme.other/9.0.0/.symbols', 'file', blob_sha256, size, true, version_id
			  FROM v, generate_series(1, 101) n
			RETURNING id, repo_id, version_id
		), sp AS (
			INSERT INTO nuget_symbol_package (version_id, item_id, indexed_at) SELECT version_id, id, now() FROM it
			RETURNING item_id
		)
		INSERT INTO nuget_symbol_file (repository_id, symbol_key, package_item_id, item_id, pdb_kind, checksum)
		SELECT it.repo_id, $1, it.id, it.id, 'portable', decode(repeat('00', 32), 'hex') FROM it JOIN sp ON sp.item_id = it.id`, symKey)

	for _, repo := range []string{"nuget-local", "nuget-hard"} {
		e.mustPush(a, repo, e.tokDev, nup)
		if ans := e.pushSymbols(a, repo, e.tokDev, sym); ans.Status != 201 {
			t.Fatalf("%s: %d %s", repo, ans.Status, ans.Body)
		}
	}
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Other", version: "9.0.0", entries: map[string]string{
		"lib/net10.0/Acme.Symbols.dll": assemblyOf(t, later),
	}}))
	other := snupkg(t, "Acme.Other", "9.0.0", "", map[string]string{"lib/net10.0/Acme.Symbols.pdb": string(later)})
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, other); ans.Status != 201 {
		t.Fatalf("the later package: %d %s", ans.Status, ans.Body)
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the indexing jobs", 60*time.Second, func() bool { return e.indexJobs("succeeded") == 3 })
	laterChecksum := "SHA256:" + e.st.Text(`SELECT encode(sf.checksum, 'hex') FROM nuget_symbol_file sf JOIN items i ON i.id = sf.item_id
		JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'nuget-local' AND i.path LIKE 'acme.other/%'`)

	for _, c := range []struct {
		name, repo string
		hdr        []string
		want       []byte
	}{
		{"no checksum", "nuget-local", nil, first},
		{"the first one's checksum", "nuget-local", []string{"SymbolChecksum", symChecksum}, first},
		{"the later one's checksum", "nuget-local", []string{"SymbolChecksum", laterChecksum}, later},
		{"behind 101 older files of another checksum", "nuget-hard", []string{"SymbolChecksum", symChecksum}, first},
	} {
		ans := e.st.Do(a, "GET", "/api/nuget/it/"+c.repo+"/v3/symbols/"+symKey, e.tokReader, nil, c.hdr...)
		if ans.Status != 200 || !bytes.Equal(ans.Body, c.want) {
			t.Errorf("%s: %d, %d bytes, which are the first package's: %v", c.name, ans.Status, len(ans.Body), bytes.Equal(ans.Body, first))
		}
	}
}

// TestR_NUGET_021_APdbNoAssemblyOfItsPackageNamesIsNotIndexed: a symbol package whose PDB no assembly of its version's .nupkg names is
// stored and serves nothing: it ends with index_error no_assembly, which the counter names, no file is extracted and the key answers 404.
// The package whose assembly names the PDB, pushed later, answers the key with its own file (Q-NUGET-34920). The versions' pages say both,
// and of a later version with the same file that an earlier symbol package of its package answers for it; the page of a third package with
// that file says nothing of the others (R-NUGET-038). One installation, the parser's 8 KB package and three of a few hundred bytes with a
// PDB of the same key.
func TestR_NUGET_021_APdbNoAssemblyOfItsPackageNamesIsNotIndexed(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	worker := e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	sym := symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg")
	pdb := pdbIn(t, sym)
	foreign := bytes.Clone(pdb)
	foreign[len(foreign)-1] ^= 0xff // another file with the same PDB ID, so of the same key
	key := func() testenv.Answer {
		return e.st.Do(a, "GET", "/api/nuget/it/nuget-local/v3/symbols/"+symKey, e.tokReader, nil)
	}

	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Other", version: "1.0.0", entries: map[string]string{
		"lib/net10.0/Acme.Symbols.dll": assemblyOf(t, rebuiltPDB(t)),
	}}))
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, snupkg(t, "Acme.Other", "1.0.0", "", map[string]string{"lib/net10.0/Acme.Symbols.pdb": string(foreign)})); ans.Status != 201 {
		t.Fatalf("the symbol push: %d %s", ans.Status, ans.Body)
	}
	e.indexed()
	if got := e.st.Text(`SELECT COALESCE(index_error, 'indexed') FROM nuget_symbol_package`); got != "no_assembly" {
		t.Errorf("the symbol package ended with %q, want no_assembly", got)
	}
	m := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	if got := e.symbolState(m, "Acme.Other", "1.0.0"); got != `{"reason":"no_assembly","state":"refused"}` {
		t.Errorf("the version's page reads %s of the symbol package", got)
	}
	if ans := key(); ans.Status != 404 {
		t.Errorf("the key of a PDB no assembly of its package names: %d, want 404", ans.Status)
	}
	if got := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE '%/.symbols/%' AND trashed_at IS NULL`); got != 0 {
		t.Errorf("%d extracted files", got)
	}
	if got := sumSeries(worker.Metrics(t), `quader_nuget_symbol_index_failures_total{reason="no_assembly"`); got != 1 {
		t.Errorf("the counter of no_assembly = %v, want 1", got)
	}

	e.mustPush(a, "nuget-local", e.tokDev, symbolTestdata(t, "Acme.Symbols.1.0.0.nupkg"))
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, sym); ans.Status != 201 {
		t.Fatalf("the symbol push of the PDB's own package: %d %s", ans.Status, ans.Body)
	}
	e.indexed()
	if ans := key(); ans.Status != 200 || !bytes.Equal(ans.Body, pdb) {
		t.Errorf("the key after the push of its own package: %d, %d bytes", ans.Status, len(ans.Body))
	}

	later := []struct{ id, version string }{{"Acme.Third", "1.0.0"}, {"Acme.Symbols", "1.1.0"}}
	for _, p := range later {
		e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: p.id, version: p.version, entries: map[string]string{
			"lib/net10.0/Acme.Symbols.dll": assemblyOf(t, pdb),
		}}))
		if ans := e.pushSymbols(a, "nuget-local", e.tokDev, snupkg(t, p.id, p.version, "", map[string]string{"lib/net10.0/Acme.Symbols.pdb": string(pdb)})); ans.Status != 201 {
			t.Fatalf("the symbol push of %s %s: %d %s", p.id, p.version, ans.Status, ans.Body)
		}
	}
	e.indexed()
	for _, c := range []struct{ id, version, want string }{
		{"Acme.Symbols", "1.0.0", `{"files":1,"state":"served"}`},
		{"Acme.Third", "1.0.0", `{"files":1,"state":"served"}`},
		{"Acme.Symbols", "1.1.0", `{"files":1,"hidden":1,"state":"served"}`},
	} {
		if got := e.symbolState(m, c.id, c.version); got != c.want {
			t.Errorf("%s %s: the version's page reads %s of the symbol package, want %s", c.id, c.version, got, c.want)
		}
	}
}

// symbolUpstream is a symbol server in front of the test upstream: the PDB of symKey to a request that names its checksum, 403 to a
// request without SymbolChecksum whatever the key (nuget.org's answer, measured on 2026-12-07), 404 otherwise. It counts what it was
// asked.
type symbolUpstream struct {
	pdb   []byte
	asked atomic.Int64
}

func (s *symbolUpstream) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, ok := strings.CutPrefix(r.URL.Path, "/symbols/")
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		s.asked.Add(1)
		switch sums := r.Header.Get("SymbolChecksum"); {
		case sums == "":
			http.Error(w, "forbidden", http.StatusForbidden)
		case strings.EqualFold(key, symKey) && strings.EqualFold(sums, symChecksum):
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(s.pdb)
		default:
			http.NotFound(w, r)
		}
	})
}

// TestR_NUGET_022_ARemoteAsksItsSymbolServerAndAVirtualRepositoryItsMembers: a remote passes a key on to nuget.symbolServerUrl with the
// request's checksums and keeps the file, so the second request is served from its cache; a key the symbol server does not have is
// asked once within the not-found period; a request without checksums that the symbol server refuses is the debugger's 404. Through a
// virtual repository the remote member's cached file is served and named, a key whose name a local member claims never reaches the
// symbol server, nor does one a global claim covers when the remote is addressed directly, and a key the local member holds is served from it
// first, also to a caller whose grants name the file's package alone (R-NUGET-013).
func TestR_NUGET_022_ARemoteAsksItsSymbolServerAndAVirtualRepositoryItsMembers(t *testing.T) {
	up := &symbolUpstream{pdb: pdbIn(t, symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg"))}
	e := newRemoteEnv(t, remoteOptions{Valkey: true, Wrap: up.wrap})
	content := []any{map[string]any{"pattern": "localhost", "sendCredentials": false}}
	e.st.Repository("nuget-sym", "remote", "nuget", withMember(t, e.remoteConfig(300, content), "nuget", map[string]any{"symbolServerUrl": e.srv.URL + "/symbols"}))
	e.mixedVirtual("nuget-symall", `{}`, rLocal, "nuget-sym")
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'contoso.*', 'manual', 'members' FROM repositories WHERE key = $1`, rLocal)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'fabrikam.*', 'manual', 'global' FROM repositories WHERE key = $1`, rLocal)
	// Two callers whose grants name one package each, on the virtual repository and its members.
	one := e.st.User("one")
	e.st.Policy("symbols-one", []string{"read"}, []string{"nuget-symall", "nuget-sym", rLocal}, one)
	narrow := func(id string) string {
		return e.st.Token(one, scope.Scope{Repositories: []scope.Grant{{
			Repositories: []string{"it/nuget-symall", "it/nuget-sym", "it/" + rLocal}, Packages: scope.Patterns{Include: []string{id}}, Actions: []string{"read"},
		}}})
	}
	ofPackage, ofAnother := narrow("acme.symbols"), narrow("acme.other")
	e.st.Exec(`UPDATE repositories SET config = config || '{"hideExistence":"false"}' WHERE key = $1`, rLocal) // it answers a refused read 403
	a := e.start(1)[0]
	get := func(repo, key string, hdr ...string) testenv.Answer {
		return e.st.Do(a, "GET", "/api/nuget/it/"+repo+"/v3/symbols/"+key, e.tokAdmin, nil, hdr...)
	}
	step := func(name, repo, key string, hdr []string, status int, asked int64) testenv.Answer {
		t.Helper()
		ans := get(repo, key, hdr...)
		if ans.Status != status || up.asked.Load() != asked {
			t.Fatalf("%s: %d after %d requests to the symbol server, want %d after %d: %s", name, ans.Status, up.asked.Load(), status, asked, ans.Body)
		}
		return ans
	}
	step("no checksum, refused by the symbol server", "nuget-sym", symKey, nil, 404, 1)
	ans := step("the checksum", "nuget-sym", symKey, []string{"SymbolChecksum", symChecksum}, 200, 2)
	if !bytes.Equal(ans.Body, up.pdb) {
		t.Fatalf("%d bytes, want the PDB", len(ans.Body))
	}
	step("the checksum again, from the cache", "nuget-sym", symKey, []string{"SymbolChecksum", symChecksum}, 200, 2)
	other := strings.ReplaceAll(symKey, "acme.symbols", "acme.other")
	step("a key the symbol server does not have", "nuget-sym", other, []string{"SymbolChecksum", symChecksum}, 404, 3)
	step("the same key again, within the not-found period", "nuget-sym", other, []string{"SymbolChecksum", symChecksum}, 404, 3)
	ans = step("through the virtual repository, from the member's cache", "nuget-symall", symKey, []string{"SymbolChecksum", symChecksum}, 200, 3)
	if got := ans.Header.Get("Quader-Resolved-From"); got != "nuget-sym" || !bytes.Equal(ans.Body, up.pdb) {
		t.Errorf("resolved from %q, %d bytes", got, len(ans.Body))
	}
	claimed := strings.ReplaceAll(symKey, "acme.symbols", "contoso.secret")
	step("a claimed name through the virtual repository", "nuget-symall", claimed, []string{"SymbolChecksum", symChecksum}, 404, 3)
	// R-REPO-023: a global claim holds on the remote itself.
	step("a globally claimed name, the remote addressed directly", "nuget-sym", strings.ReplaceAll(symKey, "acme.symbols", "fabrikam.secret"), []string{"SymbolChecksum", symChecksum}, 404, 3)
	// The local member's own symbol package, once a worker indexed it, comes first: served and named without the symbol server.
	// The package before its symbol package, which needs it: a slice, since a map's order is random.
	for _, p := range []struct{ path, file string }{{"package", "Acme.Symbols.1.0.0.nupkg"}, {"symbolpackage", "Acme.Symbols.1.0.0.snupkg"}} {
		body, ct := form(t, symbolTestdata(t, p.file))
		if ans := e.st.Do(a, "PUT", "/api/nuget/it/"+rLocal+"/v3/"+p.path, e.tokAdmin, body, "Content-Type", ct); ans.Status != 201 {
			t.Fatalf("%s: %d %s", p.path, ans.Status, ans.Body)
		}
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the indexing", 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM nuget_symbol_package WHERE indexed_at IS NOT NULL`) == 1
	})
	ans = step("through the virtual repository, from the local member", "nuget-symall", symKey, []string{"SymbolChecksum", symChecksum}, 200, 3)
	if got := ans.Header.Get("Quader-Resolved-From"); got != rLocal || !bytes.Equal(ans.Body, up.pdb) {
		t.Errorf("resolved from %q, %d bytes", got, len(ans.Body))
	}
	// A caller who may read the package of the file gets it, as from the local member; one who may read another package gets the member's 403
	// there and, through the virtual repository, the answer of a key no member holds (R-REPO-019 step 4). The symbol server is not asked.
	missing := strings.ReplaceAll(symKey, "acme.symbols", "acme.nowhere")
	answers := map[string]string{}
	for _, c := range []struct {
		name, tok, repo, key string
		want                 int
	}{
		{"the package's reader, directly", ofPackage, rLocal, symKey, 200},
		{"the package's reader", ofPackage, "nuget-symall", symKey, 200},
		{"another's reader, directly", ofAnother, rLocal, symKey, 403},
		{"another's reader", ofAnother, "nuget-symall", symKey, 404},
		{"another's reader, a missing key", ofAnother, "nuget-symall", missing, 404},
	} {
		got := e.st.Do(a, "GET", "/api/nuget/it/"+c.repo+"/v3/symbols/"+c.key, c.tok, nil, "SymbolChecksum", symChecksum)
		if got.Status != c.want || up.asked.Load() != 3 {
			t.Errorf("%s: %d after %d requests to the symbol server, want %d after 3: %s", c.name, got.Status, up.asked.Load(), c.want, got.Body)
		}
		answers[c.name] = string(got.Body)
	}
	if held, none := answers["another's reader"], answers["another's reader, a missing key"]; held != none {
		t.Errorf("a key a member refuses says %q, a missing one %q", held, none)
	}
}

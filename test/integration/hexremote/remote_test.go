//go:build integration

package hexremote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/hexstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/osvstub"
)

// Integration, area hexremote: one installation, three remotes over the stub, eight packages of one or two releases of about 5 KB, one of
// them replaced by the upstream; a second replica for the case that answers from Quader's advisory data.
func TestR_HEX_016_And_R_HEX_017_ARemoteReadsAHexRepository(t *testing.T) {
	e := newEnv(t)
	tiny1, tiny2 := release("acme_tiny", "0.1.0"), release("acme_tiny", "0.2.0")
	tiny1.Docs = []byte("the documentation's archive")
	tiny2.Requirements = []string{"acme_core ~> 1.0"}
	tiny2.Retired = &registry.RetirementStatus{Reason: registry.RetiredDeprecated, Message: "use acme_core"}
	changed := release("acme_changed", "1.0.0")
	changed.Serve = hextest.Build(hextest.Spec{Name: "acme_changed", Version: "1.0.0", Note: "another module"})
	e.stub.Add("main", tiny1, tiny2, changed, release("acme_probed", "1.0.0"))
	e.stub.Add("broken", release("acme_tiny", "0.1.0"))

	t.Run("a package is read once per period and served under the remote's own key", func(t *testing.T) {
		e := e.at(t)
		e.pkg(remote, "acme_tiny")
		p := e.pkg(remote, "acme_tiny")
		for _, f := range []string{"packages/acme_tiny", "keys/intermediate", "keys/signing"} {
			if n := e.asked("main", f); n != 1 {
				t.Errorf("%s was asked %d times, want once within its period", f, n)
			}
		}
		if got := versions(p); !slices.Equal(got, []string{"0.1.0", "0.2.0"}) {
			t.Fatalf("the package lists %v", got)
		}
		upstream := hextest.ReleaseOf(hextest.Build(tiny2.Spec), hexstub.Published())
		r := p.Releases[1]
		if !bytes.Equal(r.InnerChecksum, upstream.InnerChecksum) || !bytes.Equal(r.OuterChecksum, upstream.OuterChecksum) || len(r.Dependencies) != 1 ||
			r.Dependencies[0].Package != "acme_core" || r.Dependencies[0].Requirement != upstream.Dependencies[0].Requirement ||
			!reflect.DeepEqual(r.Retired, tiny2.Retired) {
			t.Errorf("0.2.0 is listed as %+v, want the upstream's %+v, retired", r, upstream)
		}
		if _, err := registry.OpenRSA(e.get(remote, "packages/acme_tiny").Body, &e.stub.Keys.RSA.PublicKey, registry.DefaultLimits()); err == nil {
			t.Error("the package verifies with the upstream's key, want the remote's alone")
		}
		if a := e.get(remote, "packages/absent"); a.Status != http.StatusNotFound {
			t.Errorf("a package the upstream does not have: %d %.200s", a.Status, a.Body)
		}
	})

	t.Run("the lookup of a package by its exact name verifies the upstream's file and names its releases, the newest first", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodGet, repos+"/"+remote+"/upstream/package?name=acme_tiny", e.admin, nil)
		vs, _ := a.JSON(t)["versions"].([]any)
		if a.Status != http.StatusOK || len(vs) != 2 || vs[0].(map[string]any)["version"] != "0.2.0" {
			t.Errorf("the lookup: %d %.500s", a.Status, a.Body)
		}
	})

	t.Run("a tarball and a documentation are fetched once and the release is held", func(t *testing.T) {
		e := e.at(t)
		for p, want := range map[string][]byte{tarball("acme_tiny", "0.1.0"): hextest.Build(tiny1.Spec), "docs/acme_tiny-0.1.0.tar.gz": tiny1.Docs} {
			for range 2 {
				if a := e.get(remote, p); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
					t.Fatalf("%s: %d, %d bytes", p, a.Status, len(a.Body))
				}
			}
			if n := e.asked("main", p); n != 1 {
				t.Errorf("%s was asked %d times, want once", p, n)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM hex_releases WHERE repo_id = $1 AND item_id IS NOT NULL AND docs_item_id IS NOT NULL
			AND name = 'acme_tiny' AND version = '0.1.0'`, e.repoID(remote)); n != 1 {
			t.Errorf("%d rows hold the release's tarball and documentation, want one", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id WHERE p.repo_id = $1`, e.repoID(remote)); n != 1 {
			t.Errorf("%d versions of the remote, want the one fetched", n)
		}
		e.st.CopiedOut(e.r, e.admin, "hex", remote, "acme_tiny", "0.1.0")
	})

	t.Run("a tarball that is not the release's is refused and not stored", func(t *testing.T) {
		e := e.at(t)
		p := tarball("acme_changed", "1.0.0")
		if a := e.get(remote, p); a.Status != http.StatusBadGateway || e.items(remote, p) != 0 {
			t.Errorf("the changed tarball: %d %.300s, %d items; want 502 and none", a.Status, a.Body, e.items(remote, p))
		}
		if a := e.get(remote, tarball("acme_changed", "9.0.0")); a.Status != http.StatusNotFound || e.asked("main", tarball("acme_changed", "9.0.0")) != 0 {
			t.Errorf("a release the package does not list: %d, want 404 without a request", a.Status)
		}
	})

	t.Run("a release the upstream dropped stays listed once held", func(t *testing.T) {
		e := e.at(t)
		e.stub.Drop("main", "acme_tiny", "")
		e.stub.Add("main", release("acme_tiny", "0.3.0"))
		e.expire(remote)
		if got := versions(e.pkg(remote, "acme_tiny")); !slices.Equal(got, []string{"0.1.0", "0.3.0"}) {
			t.Errorf("the package lists %v, want the held 0.1.0 and the upstream's 0.3.0", got)
		}
		if a := e.get(remote, tarball("acme_tiny", "0.1.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, hextest.Build(tiny1.Spec)) {
			t.Errorf("the held tarball: %d, %d bytes", a.Status, len(a.Body))
		}
	})

	t.Run("a HEAD of a tarball downloads the release in the background", func(t *testing.T) {
		e := e.at(t)
		p := tarball("acme_probed", "1.0.0")
		if a := e.do(http.MethodHead, remote, p); a.Status != http.StatusOK {
			t.Fatalf("the HEAD: %d", a.Status)
		}
		testenv.WaitFor(t, "the background download of the tarball", 30*time.Second, func() bool { return e.items(remote, p) == 1 })
	})

	t.Run("a file that fails a check is refused with its reason and nothing of it is stored", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			fault hexstub.Fault
			says  string
		}{
			{hexstub.FaultKeyList, "keys/intermediate is not signed by the root keys"},
			{hexstub.FaultSignature, "is not signed by a key of its own key lists"},
			{hexstub.FaultResource, "is not signed by a key of its own key lists"},
			{hexstub.FaultNoFreshness, "carries no proof that it is current"},
			{hexstub.FaultOtherFreshness, "carries no proof that it is current"},
			{hexstub.FaultExpiredFreshness, "was current until"},
			{hexstub.FaultName, `is the file of the package "another"`},
			{hexstub.FaultRepository, `names the repository "acme"`},
		} {
			e.stub.Fault("broken", c.fault)
			for _, p := range []string{"packages/acme_tiny", tarball("acme_tiny", "0.1.0")} {
				if a := e.get(broken, p); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), c.says) {
					t.Errorf("%s with the fault %d: %d %.300s, want 502 that says %q", p, c.fault, a.Status, a.Body, c.says)
				}
			}
		}
		if p, r, i := e.count("hex_packages", broken), e.count("hex_releases", broken), e.count("items", broken); p+r+i != 0 {
			t.Errorf("%d packages, %d releases and %d items stored of files that failed", p, r, i)
		}
		if n := e.asked("broken", tarball("acme_tiny", "0.1.0")); n != 0 {
			t.Errorf("the tarball of an unverified release was asked %d times", n)
		}
		e.stub.Fault("broken", hexstub.FaultNone)
		if got := versions(e.pkg(broken, "acme_tiny")); len(got) != 1 {
			t.Errorf("the mended upstream lists %v", got)
		}
	})

	t.Run("an upstream with one public key needs neither key lists nor a freshness", func(t *testing.T) {
		e := e.at(t)
		asked := e.asked("broken", "keys/intermediate")
		e.stub.Fault("broken", hexstub.FaultSignature)
		if a := e.get(keyed, "packages/acme_tiny"); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "is not signed by the key") {
			t.Errorf("another key's signature: %d %.300s", a.Status, a.Body)
		}
		e.stub.Fault("broken", hexstub.FaultNoFreshness)
		if got := versions(e.pkg(keyed, "acme_tiny")); len(got) != 1 {
			t.Errorf("the package lists %v", got)
		}
		if n := e.asked("broken", "keys/intermediate") - asked; n != 0 {
			t.Errorf("the key lists were asked %d times", n)
		}
	})

	t.Run("a held release has its advisories, its dependents and its documentation, and only its upstream retires it", func(t *testing.T) {
		e := e.at(t)
		vuln, app := release(osvstub.HexVuln, "1.0.0"), release("acme_app", "1.0.0")
		vuln.Docs, vuln.Retired = []byte("the documentation's archive"), &registry.RetirementStatus{Reason: registry.RetiredSecurity, Message: "take 1.0.1"}
		app.Requirements = []string{osvstub.HexVuln + " ~> 1.0"}
		e.stub.Add("main", vuln, release(osvstub.HexVuln, "1.0.1"), app)
		e.advised()
		for _, f := range []string{"docs/" + osvstub.HexVuln + "-1.0.0.tar.gz", tarball(osvstub.HexVuln, "1.0.0"), tarball("acme_app", "1.0.0")} {
			if a := e.get(remote, f); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %.300s", f, a.Status, a.Body)
			}
		}
		p := e.pkg(remote, osvstub.HexVuln)
		if len(p.Advisories) != 1 || p.Advisories[0].ID != osvstub.IDHex || !slices.Equal(p.Releases[0].AdvisoryIndexes, []uint32{0}) || p.Releases[1].AdvisoryIndexes != nil {
			t.Errorf("the package's advisories %+v of %+v, want one of 1.0.0", p.Advisories, p.Releases)
		}
		vs, err := registry.DecodeVersions(e.payload(remote, "versions"), registry.DefaultLimits())
		i := slices.IndexFunc(vs.Packages, func(p registry.VersionsPackage) bool { return p.Name == osvstub.HexVuln })
		if err != nil || i < 0 || !slices.Equal(vs.Packages[i].WithAdvisories, []int32{0}) || !slices.Equal(vs.Packages[i].Retired, []int32{0}) {
			t.Errorf("versions: %+v, %v; want 1.0.0 retired with an advisory", vs, err)
		}
		if n := e.st.Number(`SELECT count(DISTINCT i.version_id) FROM items i JOIN hex_releases h ON i.id IN (h.item_id, h.docs_item_id)
			WHERE h.repo_id = $1 AND h.name = $2 AND i.version_id IS NOT NULL HAVING count(*) = 2`, e.repoID(remote), osvstub.HexVuln); n != 1 {
			t.Errorf("the tarball and the documentation belong to %d versions, want one", n)
		}
		page := "/api/v1/packages/" + view.ID("hex", osvstub.HexVuln) + "/versions/1.0.0"
		if a := e.st.Do(e.r, http.MethodGet, page+"/dependents", e.alice, nil); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"name":"acme_app"`) {
			t.Errorf("the dependents: %d %.500s, want acme_app", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodGet, page, e.alice, nil); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "security: take 1.0.1") {
			t.Errorf("the release's page: %d %.500s, want the upstream's retirement", a.Status, a.Body)
		}
		yank := map[string]any{"version": "1.0.0", "reason": "ours"}
		if a := e.st.Do(e.r, http.MethodPut, repos+"/"+remote+"/packages/"+osvstub.HexVuln+"/yank", e.admin, yank); a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), "not_applicable") {
			t.Errorf("the retirement of a remote's release: %d %.300s, want 422 not_applicable", a.Status, a.Body)
		}
		native := "/api/hex/" + project + "/" + remote + "/api/packages/" + osvstub.HexVuln + "/releases/1.0.0/retire"
		if a := e.st.Do(e.r, http.MethodDelete, native, e.admin, nil); a.Status != http.StatusMethodNotAllowed {
			t.Errorf("mix hex.retire --unretire on a remote: %d %.300s, want 405", a.Status, a.Body)
		}
	})
	t.Run("a release the upstream replaced is listed with the upstream's checksum and its held tarball is fetched anew", func(t *testing.T) {
		e := e.at(t)
		const key, name = remote, "acme_swap"
		first, rebuilt := release(name, "1.0.0"), release(name, "1.0.0")
		rebuilt.Note = "rebuilt"
		e.stub.Add("main", first)
		p := tarball(name, "1.0.0")
		if a := e.get(key, p); a.Status != http.StatusOK || e.items(key, p) != 1 {
			t.Fatalf("the first tarball: %d, %d items", a.Status, e.items(key, p))
		}
		e.stub.Add("main", rebuilt)
		e.expire(key)
		want := hextest.ReleaseOf(hextest.Build(rebuilt.Spec), hexstub.Published()).OuterChecksum
		if r := e.pkg(key, name).Releases; len(r) != 1 || !bytes.Equal(r[0].OuterChecksum, want) {
			t.Fatalf("the package lists %+v, want the upstream's checksum %x", r, want)
		}
		versionsOf := func() int64 {
			return e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id WHERE p.repo_id = $1 AND p.name = $2`,
				e.repoID(key), name)
		}
		if n, v := e.items(key, p), versionsOf(); n != 0 || v != 0 {
			t.Errorf("%d items and %d versions of the replaced tarball, want none", n, v)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'proxy.upstream_replaced' AND details->>'version' = '1.0.0'
			AND details->>'announcedSha256' = $1`, hex.EncodeToString(want)); n != 1 {
			t.Errorf("%d events of the replacement, want one", n)
		}
		if a := e.get(key, p); a.Status != http.StatusOK || !bytes.Equal(a.Body, hextest.Build(rebuilt.Spec)) || e.asked("main", p) != 2 {
			t.Errorf("the new tarball: %d, %d bytes, asked %d times; want it fetched anew", a.Status, len(a.Body), e.asked("main", p))
		}
		if v := versionsOf(); v != 1 {
			t.Errorf("%d versions after the new tarball, want one", v)
		}
	})

	t.Run("R-REPO-011 a file whose fill meets a change of the keys waits for the change, is held to the new keys and not stored", func(t *testing.T) {
		e := e.at(t)
		const name = "acme_meets"
		e.stub.Add("main", release(name, "1.0.0"))
		id := e.repoID(remote)
		stored := func() int64 {
			return e.st.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND path = $2`, id, "packages/"+name)
		}
		// The change as a save makes it: the lock of the settings, then the row. It is taken back below, before any replica hears of it.
		commit := e.changing(id, `UPDATE quader.repositories SET config = jsonb_set(config, '{hex,upstreamRepositoryName}', '"other"') WHERE id = $1`)
		answer := make(chan testenv.Answer, 1)
		go func() { answer <- e.get(remote, "packages/"+name) }()
		testenv.WaitFor(t, "the fill waiting for the change of the settings", 20*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid::bigint = 9 AND objid::bigint = $1
				AND mode = 'ShareLock' AND NOT granted`, id) == 1
		})
		commit()
		if a := <-answer; a.Status != http.StatusServiceUnavailable || !strings.Contains(string(a.Body), "The keys this remote checks its upstream with changed") || stored() != 0 {
			t.Errorf("the file that met the change: %d %.300s, %d stored; want 503 that says the keys changed and none", a.Status, a.Body, stored())
		}
		e.st.Exec(`UPDATE repositories SET config = config #- '{hex,upstreamRepositoryName}' WHERE id = $1`, id)
		if e.pkg(remote, name); stored() != 1 {
			t.Errorf("%d entries of the file asked after the change, want one", stored())
		}
	})

	catalogueCases(t, e)

	t.Run("the purge of a restore leaves the key lists alone and the remote reads anew", func(t *testing.T) {
		e := e.at(t)
		e.purge()
		for table, want := range map[string]int64{"remote_cache_entries": 0, "hex_releases": 0, "hex_packages": 0, "hex_key_lists": 2} {
			if n := e.count(table, remote); n != want {
				t.Errorf("%d rows of %s after the purge, want %d", n, table, want)
			}
		}
		e.stub.Add("main", tiny1)
		if a := e.get(remote, tarball("acme_tiny", "0.1.0")); a.Status != http.StatusOK {
			t.Errorf("the tarball asked first after the purge: %d %.300s", a.Status, a.Body)
		}
	})

	t.Run("a change of the keys drops what was checked with the old ones, and an outage alone keeps serving it", func(t *testing.T) {
		e := e.at(t)
		const key, name = remote, "acme_tiny"
		pkgPath, p := "packages/"+name, tarball(name, "0.1.0")
		e.pkg(key, name)
		if n := e.count("hex_key_lists", key); n != 2 || e.items(key, p) != 1 {
			t.Fatalf("%d key lists and %d held tarballs before the change, want 2 and 1", n, e.items(key, p))
		}
		search := repos + "/" + key + "/upstream/search?q=tiny"
		if a := e.st.Do(e.r, http.MethodGet, search, e.admin, nil); a.Status != http.StatusOK || !strings.Contains(string(a.Body), name) {
			t.Fatalf("the search before the change: %d %.300s", a.Status, a.Body)
		}
		e.expire(key)
		e.stub.Fail("main", http.StatusServiceUnavailable)
		if a := e.get(key, pkgPath); a.Status != http.StatusOK {
			t.Errorf("the package during an outage without a change of the keys: %d %.300s, want the stored one", a.Status, a.Body)
		}
		patch := map[string]any{"hex": map[string]any{"upstreamRootKeys": nil, "upstreamPublicKey": e.stub.Keys.PublicKeyPEM()}}
		if a := e.st.Do(e.r, http.MethodPatch, repos+"/"+key, e.admin, patch, "Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the change of the keys: %d %s", a.Status, a.Body)
		}
		for table, want := range map[string]int64{"hex_key_lists": 0, "hex_packages": 0} {
			if n := e.count(table, key); n != want {
				t.Errorf("%d rows of %s after the change of the keys, want %d", n, table, want)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND kind <> 'artifact'`, e.repoID(key)); n != 0 {
			t.Errorf("%d documents stored after the change of the keys, want none", n)
		}
		if a := e.st.Do(e.r, http.MethodGet, search, e.admin, nil); a.Status == http.StatusOK {
			t.Errorf("the search while the upstream fails after the change answered the names checked with the old keys: %.300s", a.Body)
		}
		if a := e.get(key, pkgPath); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "answered 503") {
			t.Errorf("the package while the upstream fails after the change: %d %.300s, want the 502 that says the upstream answered 503", a.Status, a.Body)
		}
		e.stub.Fail("main", 0)
		// A replica reads the new keys when the update's change reaches it; a fill checked with the old ones before is refused (503).
		testenv.WaitFor(t, "the package read anew with the new key", 10*time.Second, func() bool { return e.get(key, pkgPath).Status == http.StatusOK })
		if got := versions(e.pkg(key, name)); len(got) == 0 || e.items(key, p) != 1 {
			t.Errorf("read anew: %v, %d held tarballs; want the release and its tarball", got, e.items(key, p))
		}
	})

	// Last: it closes the remote. The key is the one the case above set.
	t.Run("R-REPO-061 the replay of the key's removal drops what it verified and closes the remote left without a key", func(t *testing.T) {
		e := e.at(t)
		if n := e.count("hex_packages", remote); n == 0 {
			t.Fatal("no package document is stored before the replay")
		}
		if o := e.replayKeyRemoved(remote, e.stub.Keys.PublicKeyPEM()); o != journal.Suspended {
			t.Errorf("the replay = %s, want suspended", o)
		}
		if n := e.st.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND kind <> 'artifact'`, e.repoID(remote)) + e.count("hex_packages", remote); n != 0 {
			t.Errorf("%d documents and rows of what the removed key verified are left", n)
		}
		if c := e.st.Text(`SELECT concat(config->>'disabled', ' ', config->'hex'->>'upstreamPublicKey') FROM repositories WHERE id = $1`, e.repoID(remote)); c != "true " {
			t.Errorf("the restored document says %q, want it disabled without the key", c)
		}
	})
}

// changing opens a transaction on a connection of its own that holds the settings of the repository id as a save does and makes the
// change; the function it returns commits it.
func (e *env) changing(id int64, change string) (commit func()) {
	e.t.Helper()
	ctx := e.t.Context()
	conn, err := pgx.Connect(ctx, testenv.PgDSN(e.t, e.st.Database()))
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, sql := range []string{`SELECT pg_advisory_xact_lock(9, $1::int)`, change} {
		if _, err := tx.Exec(ctx, sql, id); err != nil {
			e.t.Fatal(err)
		}
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			e.t.Fatal(err)
		}
	}
}

// replayKeyRemoved applies the journal entry of an update that took a key out of a remote, with the hooks the commands of a restore bind
// (app.BindReplayHooks).
func (e *env) replayKeyRemoved(key, keyPEM string) journal.Outcome {
	e.t.Helper()
	block, _ := pem.Decode([]byte(keyPEM))
	if block == nil {
		e.t.Fatal("the key is no PEM block")
	}
	sum := sha256.Sum256(block.Bytes)
	entry, err := json.Marshal(map[string]any{
		"repositoryId": strconv.FormatInt(e.repoID(key), 10), "key": project + "/" + key, "upstreamKeysRemoved": []string{hex.EncodeToString(sum[:])},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "hex-replay", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if err := app.BindReplayHooks(db, audit.Nop{}, testenv.Quiet()); err != nil {
		e.t.Fatal(err)
	}
	h, ok := journal.HandlerFor(audit.EventRepositoryNarrowed)
	if !ok {
		e.t.Fatal("no replay handler for repository.narrowed")
	}
	now := time.Now()
	o := journal.Object{V: journal.Version, ID: "11111111-2222-4333-8444-555555555555", At: now.Add(-time.Minute).UTC(), Event: audit.EventRepositoryNarrowed, Entry: entry}
	var res journal.Result
	if err := db.InTx(context.Background(), func(tx meta.Tx) error {
		var err error
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: now, RestoredTo: now.Add(-time.Hour)}, o)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	return res.Outcome
}

// advised seeds one record of the ecosystem Hex, for osvstub.HexVuln before 1.0.1, with the ecosystem complete, and has the requests after
// it answered by a replica that answers from Quader's data: it starts after the seed, so that it reads the data's state fresh.
func (e *env) advised() {
	e.t.Helper()
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity,
			severity_source, cvss_version, cvss_vector, cvss_score, record_sha256)
		VALUES ('Hex', $1, $1, now(), now(), NULL, 'vulnerability', '{}', 'before 1.0.1', 'high', 'cvss', '3.1',
		        'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H', 7.5, '\x00')`, osvstub.IDHex)
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
		VALUES ('Hex', $1, 0, $2, '[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.1"}]}]'::jsonb, '{}', false)`, osvstub.IDHex, osvstub.HexVuln)
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Hex', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{
		Name: "web-2", Role: "all", DialOverride: e.run.DialOverride(), Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=online"},
	})
}

// purge runs the purger of the format's remote caches, as a restore does (R-BAK-008).
func (e *env) purge() {
	e.t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		e.t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "hex-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	for _, p := range fixup.Purgers() {
		if p.Name == "hex-remote" {
			if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
				e.t.Fatalf("purge: %v", err)
			}
			return
		}
	}
	e.t.Fatal("no purger hex-remote")
}

//go:build integration

package hexremote

import (
	"bytes"
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/hexstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area hexremote: one installation, three remotes over the stub, five packages of one or two releases of about 5 KB.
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

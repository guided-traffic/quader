//go:build integration

package helmremote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/helm"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/helmstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Integration, area helmremote: one installation, two remotes over the stub (one whose upstream index is above 32 MiB), five chart
// versions of about 300 bytes on three hosts (R-HELM-013). The stub's counts show the index asked once per freshness period and an archive
// once; the rows show a refresh writing what changed and the purge leaving nothing.
func TestR_HELM_013_ARemoteServesAnUpstreamIndex(t *testing.T) {
	e := newEnv(t)
	p100 := helmstub.Chart{Name: "podinfo", Version: "1.0.0", Body: chart(t, "podinfo", "1.0.0", "a"), Prov: []byte("a provenance file\n")}
	p110 := helmstub.Chart{Name: "podinfo", Version: "1.1.0", Body: chart(t, "podinfo", "1.1.0", "b"), Host: helmstub.CDNHost}
	redis := helmstub.Chart{Name: "redis", Version: "0.1.0", Body: chart(t, "redis", "0.1.0", "c"), NoDigest: true}
	tampered := helmstub.Chart{Name: "tampered", Version: "1.0.0", Body: chart(t, "tampered", "1.0.0", "d"), Tampered: true}
	faraway := helmstub.Chart{Name: "faraway", Version: "1.0.0", Body: chart(t, "faraway", "1.0.0", "e"), Host: helmstub.OtherHost}
	// A version Helm's SemVer does not read: left out of the rows and the index.
	fourPart := helmstub.Chart{Name: "podinfo", Version: "1.0.0.0", Body: chart(t, "podinfo", "1.0.0.0", "f")}
	e.stub.SetCharts("stable", p100, fourPart, p110, redis, tampered, faraway)
	e.stub.Huge("huge", helm.MaxDocumentBytes+1)
	e.repo("helm-remote", "stable")
	e.repo("helm-huge", "huge")
	e.start()

	t.Run("the index twice is asked once and rendered from its entries", func(t *testing.T) {
		got := index(t, e.get("helm-remote", "index.yaml"))
		index(t, e.get("helm-remote", "index.yaml"))
		want := map[string][]string{
			"podinfo": {
				"1.1.0 charts/podinfo/podinfo-1.1.0.tgz " + digest(p110.Body), "1.0.0 charts/podinfo/podinfo-1.0.0.tgz " + digest(p100.Body),
			},
			"redis":    {"0.1.0 charts/redis/redis-0.1.0.tgz "},
			"tampered": {"1.0.0 charts/tampered/tampered-1.0.0.tgz " + digest(tampered.Body)},
			"faraway":  {"1.0.0 charts/faraway/faraway-1.0.0.tgz " + digest(faraway.Body)},
		}
		for name, vs := range want {
			if !slices.Equal(got[name], vs) {
				t.Errorf("the index lists %s as %v, want %v", name, got[name], vs)
			}
		}
		if n := e.requests(helmstub.KindIndex, "/stable/index.yaml"); n != 1 {
			t.Errorf("the stub was asked for the index %d times, want once within its 600 s", n)
		}
		if n := e.count("helm_remote_entries", "helm-remote"); n != 5 {
			t.Errorf("%d rows of the upstream's entries, want 5", n)
		}
	})

	t.Run("an archive is fetched once from its entry's address and becomes a version", func(t *testing.T) {
		for _, c := range []helmstub.Chart{p100, p110, redis} {
			p := helm.ArchivePath(c.Name, c.Version)
			for range 2 {
				if a := e.get("helm-remote", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, c.Body) {
					t.Fatalf("%s: %d %.200s", p, a.Status, a.Body)
				}
			}
			if n := e.requests(helmstub.KindArchive, "/stable/"+c.File()); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", c.File(), n)
			}
		}
		if n := e.stub.Counts().OnHost(helmstub.CDNHost); n != 1 {
			t.Errorf("the CDN host was asked %d times, want once, for the archive its entry names there", n)
		}
		if a := e.get("helm-remote", helm.ArchivePath("podinfo", "1.0.0")+".prov"); a.Status != http.StatusOK || !bytes.Equal(a.Body, p100.Prov) {
			t.Errorf("the .prov: %d %q", a.Status, a.Body)
		}
		if n := e.count("helm_versions", "helm-remote"); n != 3 {
			t.Errorf("%d version rows, want the three fetched archives'", n)
		}
	})

	t.Run("a tampered archive, a foreign host and an unlisted version are refused", func(t *testing.T) {
		for _, c := range []helmstub.Chart{tampered, faraway} {
			if a := e.get("helm-remote", helm.ArchivePath(c.Name, c.Version)); a.Status != http.StatusBadGateway {
				t.Errorf("%s: %d %.200s, want 502", c.Name, a.Status, a.Body)
			}
		}
		if n := e.stub.Counts().OnHost(helmstub.OtherHost); n != 0 {
			t.Errorf("the host no extra host lists was asked %d times", n)
		}
		if n := e.count("helm_versions", "helm-remote"); n != 3 {
			t.Errorf("%d version rows after the refusals, want still the three fetched archives'", n)
		}
		before := e.stub.Counts().Total()
		for range 2 {
			if a := e.get("helm-remote", helm.ArchivePath("podinfo", "9.9.9")); a.Status != http.StatusNotFound {
				t.Errorf("an unlisted version: %d, want 404", a.Status)
			}
		}
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("an unlisted version asked the stub %d times, want never", n)
		}
	})

	t.Run("a refresh writes the entry that changed and drops the one the upstream dropped", func(t *testing.T) {
		rebuilt := p110
		rebuilt.Description = "A rebuilt chart"
		e.stub.SetCharts("stable", p100, rebuilt, tampered, faraway)
		rev := e.st.Number(`SELECT revision FROM helm_index_revisions WHERE repo_id = $1`, e.repoID("helm-remote"))
		e.expire("helm-remote")
		got := index(t, e.get("helm-remote", "index.yaml"))
		if n := e.requests(helmstub.KindIndex, "/stable/index.yaml"); n != 2 {
			t.Errorf("the stub was asked for the index %d times, want twice", n)
		}
		// redis 0.1.0 is held by the remote: it stays listed (R-REPO-029); its entry's row is gone.
		if len(got["redis"]) != 1 || e.count("helm_remote_entries", "helm-remote") != 4 {
			t.Errorf("after the refresh redis is %v with %d entry rows, want listed as held, 4 rows", got["redis"],
				e.count("helm_remote_entries", "helm-remote"))
		}
		desc := e.st.Text(`SELECT chart->>'description' FROM helm_remote_entries WHERE repo_id = $1 AND name = 'podinfo' AND version = '1.1.0'`,
			e.repoID("helm-remote"))
		if after := e.st.Number(`SELECT revision FROM helm_index_revisions WHERE repo_id = $1`, e.repoID("helm-remote")); desc != "A rebuilt chart" || after <= rev {
			t.Errorf("the changed entry says %q at revision %d (before %d), want the rebuilt description at a raised revision", desc, after, rev)
		}
	})

	t.Run("an index above 32 MiB is refused unread", func(t *testing.T) {
		a := e.get("helm-huge", "index.yaml")
		if a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "32 MiB") {
			t.Errorf("the huge index: %d %.300s, want 502 naming the bound", a.Status, a.Body)
		}
	})

	t.Run("the purge of a restore leaves nothing and the next request reads the upstream again", func(t *testing.T) {
		purgeAndRefetch(t, e)
	})
}

// purgeAndRefetch is the purge of a restore that left the remote caches out (R-BAK-008, R-HELM-013): the cached archives, the stored
// index, the URL map's rows, the entries' rows and the version rows are gone, a second purge finds nothing, and the index afterwards is
// fetched again and lists the upstream's entries: an archive asked first, as by a client that kept its index, makes the remote read the
// index once and then the archive once (HELM-P1).
func purgeAndRefetch(t *testing.T, e *tenv) {
	t.Helper()
	tables := []string{"remote_cache_entries", "helm_remote_entries", "helm_versions"}
	for _, tb := range tables {
		if e.count(tb, "helm-remote") == 0 {
			t.Fatalf("no rows of %s before the purge", tb)
		}
	}
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "helm-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "helm-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger helm-remote")
	}
	purge()
	for _, tb := range tables {
		if n := e.count(tb, "helm-remote"); n != 0 {
			t.Errorf("%d rows of %s left after the purge", n, tb)
		}
	}
	purge() // repeatable

	e.stub.Reset()
	if a := e.get("helm-remote", helm.ArchivePath("podinfo", "1.0.0")); a.Status != http.StatusOK {
		t.Fatalf("the archive asked first after the purge: %d %.200s", a.Status, a.Body)
	}
	if i, n := e.requests(helmstub.KindIndex, "/stable/index.yaml"), e.requests(helmstub.KindArchive, "/podinfo-1.0.0.tgz"); i != 1 || n != 1 {
		t.Errorf("the archive asked first made the remote ask the index %d and the archive %d times, want once each", i, n)
	}
	got := index(t, e.get("helm-remote", "index.yaml"))
	if n := e.requests(helmstub.KindIndex, "/stable/index.yaml"); n != 1 || len(got["podinfo"]) != 2 || got["redis"] != nil {
		t.Errorf("after the purge the index was asked %d times and lists %v, want once, podinfo's two versions and no redis", n, got)
	}
}

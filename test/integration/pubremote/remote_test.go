//go:build integration

package pubremote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pubstub"
)

// remote is the key of the remote over the stub's registry hosted.
const remote = "pub-remote"

// archive is a remote's path of a version's archive.
func archive(name, v string) string { return pubtest.Path(pubtest.Spec{Name: name, Version: v}) }

// sha is the SHA-256 of b in hexadecimal.
func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Integration, area pubremote: one installation, one remote over the stub with its archives on the stub's second host, archives of about
// a kilobyte (R-PUB-014 to R-PUB-016), and the catalogue's cases of R-PUB-017 (catalogue_test.go) over further remotes of the stub. The
// stub's counts show each listing asked once per freshness period and with the API's Accept, an archive once, a stale listing
// revalidated with a 304; the rows show the fills, the unchecked mark, the held version and the purge leaving nothing.
func TestR_PUB_014_To_R_PUB_017_ARemoteReadsAPubRepository(t *testing.T) {
	e := newEnv(t)
	c100, c110, c200 := version("acme_core", "1.0.0"), version("acme_core", "1.1.0"), version("acme_core", "2.0.0")
	c110.NoSHA = true
	e.stub.SetPackage("hosted", pubstub.Package{Name: "acme_core", Versions: []pubstub.Version{c100, c110, c200}})
	bad := version("acme_bad", "1.0.0")
	bad.Tampered = true
	e.stub.SetPackage("hosted", pubstub.Package{Name: "acme_bad", Versions: []pubstub.Version{bad}})
	foreign := version("acme_foreign", "1.0.0")
	foreign.Host = pubstub.ForeignHost
	e.stub.SetPackage("hosted", pubstub.Package{Name: "acme_foreign", Versions: []pubstub.Version{foreign}})
	g100, g110 := version("acme_gone", "1.0.0"), version("acme_gone", "1.1.0")
	e.stub.SetPackage("hosted", pubstub.Package{Name: "acme_gone", Versions: []pubstub.Version{g100, g110}})
	e.repo(remote, "hosted")
	pusher := catalogueRepos(e)
	e.start()

	t.Run("a listing twice is asked once with the API's Accept and served on Quader's addresses without the upstream's advisories' time", func(t *testing.T) {
		e := e.at(t)
		var l listing
		for range 2 {
			l = read(t, e.get(remote, "api/packages/acme_core"), "acme_core")
		}
		if n := e.requests(pubstub.KindListing, "/api/packages/acme_core"); n != 1 {
			t.Errorf("the listing was asked %d times, want once within its 120 s", n)
		}
		for _, a := range e.stub.Accepts() {
			if a != pubstub.MediaAPI {
				t.Errorf("a listing was asked with Accept %q, want %s", a, pubstub.MediaAPI)
			}
		}
		if len(l.Versions) != 3 || l.Latest.Version != "2.0.0" {
			t.Fatalf("the listing names %+v, latest %s; want three versions, latest 2.0.0", l.Versions, l.Latest.Version)
		}
		for _, v := range l.Versions {
			if !strings.HasSuffix(v.ArchiveURL, "/api/pub/"+project+"/"+remote+"/"+archive("acme_core", v.Version)) || strings.Contains(v.ArchiveURL, "pub.localhost") {
				t.Errorf("%s's archive_url %s is not on Quader", v.Version, v.ArchiveURL)
			}
		}
		if l.AdvisoriesUpdated != nil && *l.AdvisoriesUpdated == pubstub.AdvisoriesUpdated {
			t.Error("the upstream's advisoriesUpdated reaches the client")
		}
		if v, _ := l.version("1.0.0"); v.ArchiveSHA256 == nil || *v.ArchiveSHA256 != sha(c100.Body) {
			t.Errorf("1.0.0's archive_sha256 %v, want the listing's", v.ArchiveSHA256)
		}
		if v, _ := l.version("1.1.0"); v.ArchiveSHA256 != nil {
			t.Errorf("1.1.0's archive_sha256 %q, want none as the upstream names none", *v.ArchiveSHA256)
		}
	})

	t.Run("an archive is fetched once from the archive host and one without a SHA-256 is stored unchecked", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []pubstub.Version{c100, c110} {
			for range 2 {
				if a := e.get(remote, archive("acme_core", v.Version)); a.Status != http.StatusOK || !bytes.Equal(a.Body, v.Body) {
					t.Fatalf("%s: %d %.200s", v.Version, a.Status, a.Body)
				}
			}
			if n := e.requests(pubstub.KindArchive, "acme_core-"+v.Version+".tar.gz"); n != 1 {
				t.Errorf("the archive of %s was asked %d times, want once", v.Version, n)
			}
		}
		if n := e.stub.Counts().OnHost(pubstub.ArchiveHost); n != 2 {
			t.Errorf("the archive host was asked %d times, want twice", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM pub_versions WHERE repo_id = $1 AND state = 'live'`, e.repoID(remote)); n != 2 {
			t.Errorf("%d version rows, want the two fetched archives'", n)
		}
		if a, b := e.property(remote, archive("acme_core", "1.0.0"), "pub.unchecked"), e.property(remote, archive("acme_core", "1.1.0"), "pub.unchecked"); a != 0 || b != 1 {
			t.Errorf("pub.unchecked on 1.0.0 %d and on 1.1.0 %d times, want only on the archive its listing named no SHA-256 of", a, b)
		}
		l := read(t, e.get(remote, "api/packages/acme_core"), "acme_core")
		if v, _ := l.version("1.1.0"); v.ArchiveSHA256 == nil || *v.ArchiveSHA256 != sha(c110.Body) {
			t.Errorf("1.1.0's archive_sha256 %v, want the stored archive's", v.ArchiveSHA256)
		}
		e.st.CopiedOut(e.r, e.admin, "pub", remote, "acme_core", "1.0.0")
	})

	t.Run("a version the listing does not name, a mismatching archive and a foreign archive store nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.stub.Counts().OfKind(pubstub.KindArchive, "")
		if a := e.get(remote, archive("acme_core", "9.9.9")); a.Status != http.StatusNotFound {
			t.Errorf("a version the listing does not name: %d %.200s, want 404", a.Status, a.Body)
		}
		if n := e.stub.Counts().OfKind(pubstub.KindArchive, "") - before; n != 0 {
			t.Errorf("the stub was asked for %d archives, want none", n)
		}
		if a := e.get(remote, archive("acme_bad", "1.0.0")); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "upstream_integrity_mismatch") {
			t.Errorf("the tampered archive: %d %.300s, want 502 upstream_integrity_mismatch", a.Status, a.Body)
		}
		if a := e.get(remote, archive("acme_foreign", "1.0.0")); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "foreign_host_denied") {
			t.Errorf("an archive outside extraHosts: %d %.300s, want 502 foreign_host_denied", a.Status, a.Body)
		}
		for _, p := range []string{archive("acme_bad", "1.0.0"), archive("acme_foreign", "1.0.0")} {
			if n := e.items(remote, p); n != 0 {
				t.Errorf("%d items at %s, want none", n, p)
			}
		}
		if n := e.stub.Counts().OnHost(pubstub.ForeignHost); n != 0 {
			t.Errorf("the foreign host was asked %d times", n)
		}
	})

	t.Run("an unknown package's 404 is remembered and answered in pub's JSON", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get(remote, "api/packages/nothing"); a.Status != http.StatusNotFound || a.Header.Get("Content-Type") != pubstub.MediaAPI {
				t.Errorf("an unknown package: %d %q %.200s, want 404 in pub's JSON", a.Status, a.Header.Get("Content-Type"), a.Body)
			}
		}
		if n := e.requests(pubstub.KindListing, "/api/packages/nothing"); n != 1 {
			t.Errorf("the stub was asked for the unknown package %d times, want once within its 600 s", n)
		}
	})

	t.Run("a stale listing is revalidated with one 304, and a version the upstream retracts and drops stays listed, retracted and marked", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(remote, archive("acme_gone", "1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, g100.Body) {
			t.Fatalf("the archive of acme_gone 1.0.0: %d %.200s", a.Status, a.Body)
		}
		e.expire(remote)
		e.stub.Reset()
		read(t, e.get(remote, "api/packages/acme_gone"), "acme_gone")
		if c := e.stub.Counts(); c.OfKind(pubstub.KindListing, "") != 1 || c.Entries[0].Statuses["304"] != 1 {
			t.Errorf("the stale listing's refresh: %+v, want one conditional request answered 304", c.Entries)
		}
		// The upstream retracts 1.0.0, then drops it: the held version keeps the retraction its row mirrored.
		retracted := g100
		retracted.Retracted = true
		e.stub.SetPackage("hosted", pubstub.Package{Name: "acme_gone", Versions: []pubstub.Version{retracted, g110}})
		e.expire(remote)
		if v, _ := read(t, e.get(remote, "api/packages/acme_gone"), "acme_gone").version("1.0.0"); !v.Retracted {
			t.Errorf("1.0.0 the upstream retracted is listed as %+v", v)
		}
		e.stub.SetPackage("hosted", pubstub.Package{Name: "acme_gone", Versions: []pubstub.Version{g110}})
		e.expire(remote)
		l := read(t, e.get(remote, "api/packages/acme_gone"), "acme_gone")
		if v, ok := l.version("1.0.0"); !ok || !v.Retracted || v.ArchiveSHA256 == nil || *v.ArchiveSHA256 != sha(g100.Body) {
			t.Errorf("the dropped version 1.0.0 is listed %v as %+v, want it retracted with the stored archive's SHA-256", ok, v)
		}
		if _, ok := l.version("1.1.0"); !ok || len(l.Versions) != 2 {
			t.Errorf("the listing names %+v, want 1.1.0 and the held 1.0.0", l.Versions)
		}
		if n := e.st.Number(`SELECT count(*) FROM version_upstream_gone g JOIN packages p ON p.id = g.package_id
			WHERE p.repo_id = $1 AND p.name = 'acme_gone'`, e.repoID(remote)); n != 1 {
			t.Errorf("%d versions of acme_gone marked as gone from the upstream, want the stored 1.0.0", n)
		}
		before := e.stub.Counts().OfKind(pubstub.KindArchive, "")
		if a := e.get(remote, archive("acme_gone", "1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, g100.Body) {
			t.Errorf("the held archive: %d %.200s", a.Status, a.Body)
		}
		if n := e.stub.Counts().OfKind(pubstub.KindArchive, "") - before; n != 0 {
			t.Errorf("the held archive was asked of the stub %d times, want never", n)
		}
	})

	catalogueCases(t, e, pusher)

	t.Run("the purge of a restore leaves nothing and an archive asked first fills its listing", func(t *testing.T) {
		e := e.at(t)
		tables := []string{"remote_cache_entries", "pub_versions", "pub_packages"}
		for _, tb := range tables {
			if e.count(tb, remote) == 0 {
				t.Fatalf("no rows of %s before the purge", tb)
			}
		}
		loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
		if err != nil {
			t.Fatal(err)
		}
		db, err := postgres.Open(context.Background(), loaded.Config.Database, "pub-purge", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		purged := false
		for _, p := range fixup.Purgers() {
			if p.Name == "pub-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				purged = true
			}
		}
		if !purged {
			t.Fatal("no purger pub-remote")
		}
		for _, tb := range tables {
			if n := e.count(tb, remote); n != 0 {
				t.Errorf("%d rows of %s left after the purge", n, tb)
			}
		}
		if n := e.items(remote, archive("acme_core", "1.0.0")); n != 0 {
			t.Errorf("%d items of acme_core 1.0.0 left after the purge", n)
		}
		listings := e.requests(pubstub.KindListing, "/api/packages/acme_core")
		if a := e.get(remote, archive("acme_core", "1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, c100.Body) {
			t.Fatalf("the archive asked first after the purge: %d %.200s", a.Status, a.Body)
		}
		if n := e.requests(pubstub.KindListing, "/api/packages/acme_core") - listings; n != 1 {
			t.Errorf("the archive asked first read the listing %d times, want once", n)
		}
	})
}

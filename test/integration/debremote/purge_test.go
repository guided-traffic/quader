//go:build integration

package debremote

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// A restore without remote caches deletes the cache rows of every Debian remote: the releases, the files they list, the parsed indexes
// and their entries (R-BAK-008, R-DEB-023). The purger empties the cached items first, through the storage delete path, and the rows
// after. The rollback floors stay, and an upstream that went back is refused (R-DEB-019, Q-DEB-37510). About 1 s beside the stack, the
// stub's release of 6.5 KB and one index.
func TestR_BAK_008_ARestoreWithoutRemoteCachesDeletesTheRowsOfADebianRemote(t *testing.T) {
	e := newEnv(t)
	e.fetchIndexes(rKeyed)
	eventually(t, 10*time.Second, "the rows", func() bool { return e.liveRows(e.repoID(rKeyed), "") > 0 })
	for _, table := range []string{"deb_remote_releases", "deb_remote_files", "deb_remote_indexes", "deb_remote_entries"} {
		if e.rows(table, rKeyed) == 0 {
			t.Fatalf("%s holds no row before the purge", table)
		}
	}
	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "debremote-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var erased []string
	err = debdata.PurgeRemoteCaches(context.Background(), db, func(_ context.Context, _ int64, name qname.Repo, format string) error {
		if format != "deb" {
			t.Errorf("the purger erases a repository of the format %s", format)
		}
		erased = append(erased, name.Key)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(erased) == 0 {
		t.Fatal("no cache was erased")
	}
	for _, table := range []string{"deb_remote_releases", "deb_remote_files", "deb_remote_indexes", "deb_remote_entries"} {
		if n := e.st.Number(`SELECT count(*) FROM `+table, nil...); n != 0 {
			t.Errorf("%s holds %d rows after the purge", table, n)
		}
	}
	// A second run finds nothing to do.
	if err := debdata.PurgeRemoteCaches(context.Background(), db, func(context.Context, int64, qname.Repo, string) error { return nil }); err != nil {
		t.Errorf("second run: %v", err)
	}

	// The floor stays (R-DEB-019): the remote stores no release older than the one it had verified before the restore, neither as an
	// InRelease nor as a pair, and takes the newer one again.
	if err := e.stub.SetMode(debstub.Mode{Date: debstub.DateOlder}); err != nil {
		t.Fatal(err)
	}
	for _, doc := range []string{"InRelease", "Release"} {
		if a := e.get(rKeyed, suitePath+doc); a.Status != http.StatusBadGateway || a.Code(t) != "deb_release_invalid" || !strings.Contains(string(a.Body), "older than the newest release verified") {
			t.Errorf("an older %s after the purge: %d %.300s", doc, a.Status, a.Body)
		}
	}
	if n, m := e.rows("deb_remote_releases", rKeyed), e.rows("remote_cache_entries", rKeyed); n != 0 || m != 0 {
		t.Errorf("the older release left %d records and %d cache entries", n, m)
	}
	if err := e.stub.SetMode(debstub.Mode{}); err != nil {
		t.Fatal(err)
	}
	if a := e.get(rKeyed, suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Errorf("the release of before: %d %.300s", a.Status, a.Body)
	}
}

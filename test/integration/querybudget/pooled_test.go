//go:build integration

package querybudget

import (
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-ARCH-027, R-HA-058, Q-ARCH-1292: behind a transaction-mode pooler, as the HA legs run every replica, a download costs the one
// statement as well: the item lookup, a read outside a transaction in pgx's Exec mode. The replica's main pool and control connection go
// through the stack's PgBouncer whatever QUADER_TEST_PG_POOLED says (testenv.StackOptions.Pooled), and PgBouncer counts the replica's
// connections among its clients. One replica, one npm tarball of about 200 bytes, the window's 30 downloads.
func TestR_ARCH_027_ADownloadThroughAPoolerCostsOneStatement(t *testing.T) {
	e := newEnvWith(t, envOptions{pooled: true})
	r := e.start(t, testenv.ReplicaOptions{Name: "web-1"})
	if n := testenv.PgBouncerClients(t, e.st.Database()); n == 0 {
		t.Fatalf("no client of PgBouncer is connected to %s: the replica's pools do not go through the pooler", e.st.Database())
	}
	e.publish(r, rNPM, "pooled", "1.0.0")
	got := perDownload(t, e, r, npmTarballPath(rNPM, "pooled", "1.0.0"))
	total := 0
	for _, v := range got {
		total += v
	}
	t.Logf("statements per download through PgBouncer: %d (%s)", total, describe(got))
	if total != 1 || got["GetLiveItem"] != 1 {
		t.Errorf("a download through PgBouncer runs %s, want the item lookup GetLiveItem alone", describe(got))
	}
}

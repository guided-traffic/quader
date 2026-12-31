//go:build integration

package coordination

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
)

// R-VULN-057, Q-OPS-225: a scanner of the kind grype names the digest of the archive its pod holds; the list names its build time while
// that is the digest of the source grype, the database in use, and none once the source names another, whatever the source trivy says.
// One database, one row, no file.
func TestR_VULN_057_AGrypeScannersDatabaseIsInUseByTheSourceGrype(t *testing.T) {
	e := newEnv(t)
	sys := defaultSystem()
	web := e.newReplica("scan-grype", replicaOpts{role: "web", sys: sys})
	db := web.db.Main()
	ctx := context.Background()
	store := cluster.ScannerReplicas{DB: db, System: sys, MaxRows: 2}
	held, other := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	built := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	e.exec(`INSERT INTO vuln_source_state (source, ecosystem, state, etag) VALUES ('grype', 'OCI', 'complete', $1), ('trivy', 'OCI', 'complete', $2)`,
		"sha256:"+held, "sha256:"+other)
	uid := uuidV4()
	if ok, err := store.Record(ctx, "grype", uid, cluster.ScannerRecord{
		Name: "quader-vuln-scanner-grype-7d9f-abcde", Version: "0.42.0", State: "ready", ToolVersion: "0.122.1+syft.1.57.2.stereoscope.0.4.3-0.20261216101112-abcdef123456.rpmdb.0.2.2.readers.1a2b3c4d.settings.1", Slots: 1,
		Database: held, DatabaseBuiltAt: built,
	}); err != nil || !ok {
		t.Fatalf("the report: %v %v", ok, err)
	}
	row := func() cluster.ScannerReplica {
		t.Helper()
		rows, err := cluster.ListScannerReplicas(ctx, db, sys)
		if err != nil || len(rows) != 1 {
			t.Fatalf("the list: %+v %v", rows, err)
		}
		return rows[0]
	}
	if r := row(); r.Kind != "grype" || r.DatabaseVersion != held || !r.DatabaseBuiltAt.Equal(built) {
		t.Fatalf("the database in use: %+v", r)
	}
	e.exec(`UPDATE vuln_source_state SET etag = $1 WHERE source = 'grype'`, "sha256:"+other)
	if r := row(); r.DatabaseVersion != held || !r.DatabaseBuiltAt.IsZero() {
		t.Fatalf("an older database: %+v", r)
	}
}

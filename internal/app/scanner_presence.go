package app

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability/health"
	"github.com/guided-traffic/quader/internal/vuln/report"
)

// scannerPresence answers whether a scanner of a kind is connected now (Q-VULN-277), from what the System page's list of scanner
// replicas reads (R-OPS-048, Q-OPS-223), so that a list cell and the System page never disagree. A live, ready row of the kind is proof
// of one, whatever this replica's configuration says. Without one, the configuration decides how much the missing row says (presenceOf):
// no address of the kind here means none configured (the chart gives every role the same address); replicas that report themselves mean
// none ready; replicas that cannot report (no TLS, or no name to admit them by) leave it unknown, and a row's own code then names a
// scanner its last call could not reach. One statement over the small table scanner_replica, asked at most once per answer and only when
// an artifact waits for its scan.
type scannerPresence struct{ a *App }

// presence is the answer for a kind of scanner (grype, trivy, clamav).
func (p scannerPresence) presence(ctx context.Context, kind gen.ScannerKindKind) (report.Presence, error) {
	mode := gen.ScannerKindReplicasNone
	for _, k := range scannerKinds(p.a.cfg) {
		if k.Kind == kind {
			mode = k.Replicas
		}
	}
	ready := false
	if db := p.a.database(); db != nil {
		var err error
		if ready, err = readyReplica(ctx, db, p.a.cfg.System, string(kind)); err != nil {
			return report.PresenceUnknown, err
		}
	}
	return presenceOf(ready, mode), nil
}

// presenceOf decides from whether a live row of the kind is ready and how the kind's replicas are known to this replica.
func presenceOf(ready bool, mode gen.ScannerKindReplicas) report.Presence {
	switch {
	case ready:
		return report.PresenceReady
	case mode == gen.ScannerKindReplicasUnverified:
		return report.PresenceUnknown
	}
	return report.PresenceNone
}

// readyReplica reads whether a live row of the kind is ready.
func readyReplica(ctx context.Context, db *postgres.DB, sys config.System, kind string) (bool, error) {
	var rows []cluster.ScannerReplica
	if err := db.Read(ctx, func(c q.DBTX) (err error) {
		rows, err = cluster.ListScannerReplicas(ctx, c, sys)
		return err
	}); err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.Kind == kind && !r.Lost && r.State == "ready" {
			return true, nil
		}
	}
	return false, nil
}

// ImageScanners is the answer for the image scanner (report.Scanners).
func (p scannerPresence) ImageScanners(ctx context.Context) (report.Presence, error) {
	return p.presence(ctx, gen.ScannerKindKind(p.a.imageTool()))
}

// MalwareScanners is the answer for the malware scanner.
func (p scannerPresence) MalwareScanners(ctx context.Context) (report.Presence, error) {
	return p.presence(ctx, gen.ScannerKindKindClamav)
}

// MalwareEngine is the newest ClamAV version the ready, live replicas of the malware scanner state in their reports (R-MAL-040, H-2404):
// the engine today's signatures are checked with, which a verdict of an older engine is behind (R-MAL-037, Q-MAL-141); "" while none
// states one. One statement over scanner_replica, read by GET /api/v1/malware/signatures and by the scan controller at each run.
func (p scannerPresence) MalwareEngine(ctx context.Context) (string, error) {
	db := p.a.database()
	if db == nil {
		return "", nil
	}
	var rows []cluster.ScannerReplica
	if err := db.Read(ctx, func(c q.DBTX) (err error) {
		rows, err = cluster.ListScannerReplicas(ctx, c, p.a.cfg.System)
		return err
	}); err != nil {
		return "", err
	}
	newest := ""
	for _, r := range rows {
		if r.Kind == string(gen.ScannerKindKindClamav) && !r.Lost && r.State == "ready" && r.ToolVersion != "" && malware.NewerEngine(r.ToolVersion, newest) {
			newest = r.ToolVersion
		}
	}
	return newest, nil
}

// unreadyCounts is how long a malware scanner that stopped being ready still counts as one that can scan: longer than its loader waits for
// clamd to load a signature set, which holds clamd's answers and so the readiness.
const unreadyCounts = 10 * time.Minute

// OtherMalwareScanner tells whether a malware scanner other than the replica named instance can scan (the scan controller's Others,
// Q-MAL-59580), by the replicas' reports: one statement over scanner_replica, read when a scanner refuses the signature set in use.
func (p scannerPresence) OtherMalwareScanner(ctx context.Context, instance string) (bool, error) {
	db := p.a.database()
	if db == nil {
		return false, nil
	}
	var rows []cluster.ScannerReplica
	if err := db.Read(ctx, func(c q.DBTX) (err error) {
		rows, err = cluster.ListScannerReplicas(ctx, c, p.a.cfg.System)
		return err
	}); err != nil {
		return false, err
	}
	return otherScanner(rows, instance, time.Now()), nil
}

// otherScanner tells whether the rows name a malware scanner besides instance that reports itself, is not stopping, holds a signature set,
// and is ready or was within unreadyCounts. One that never loaded a set does not count: it may wait for the very set that is refused. A
// refusal without a name is one of the rows itself.
func otherScanner(rows []cluster.ScannerReplica, instance string, now time.Time) bool {
	n := 0
	for _, r := range rows {
		if r.Kind != string(gen.ScannerKindKindClamav) || r.Lost || r.DatabaseVersion == "" || r.Name == instance {
			continue
		}
		if r.State == string(health.StateReady) || (r.State != string(health.StateDraining) && now.Sub(r.StateSince) < unreadyCounts) {
			n++
		}
	}
	if instance == "" {
		n--
	}
	return n > 0
}

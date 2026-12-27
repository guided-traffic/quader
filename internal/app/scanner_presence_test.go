package app

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/vuln/report"
)

// R-VULN-039, Q-VULN-277: a live, ready replica of the kind proves a scanner whatever this replica's configuration says; without one, no
// address of the kind or replicas that report themselves mean none, and replicas that cannot report leave it unknown (a row's code then
// speaks). Unit, microseconds.
func TestR_VULN_039_AScannerIsConnectedWhileAReplicaOfItsKindIsReady(t *testing.T) {
	for _, tc := range []struct {
		ready bool
		mode  gen.ScannerKindReplicas
		want  report.Presence
	}{
		{true, gen.ScannerKindReplicasNone, report.PresenceReady},
		{true, gen.ScannerKindReplicasUnverified, report.PresenceReady},
		{true, gen.ScannerKindReplicasReporting, report.PresenceReady},
		{false, gen.ScannerKindReplicasNone, report.PresenceNone},
		{false, gen.ScannerKindReplicasReporting, report.PresenceNone},
		{false, gen.ScannerKindReplicasUnverified, report.PresenceUnknown},
	} {
		if got := presenceOf(tc.ready, tc.mode); got != tc.want {
			t.Errorf("ready %v, replicas %s: %v, want %v", tc.ready, tc.mode, got, tc.want)
		}
	}
}

// R-MAL-010: another malware scanner that can scan is one that reports itself, holds a signature set and is ready, or stopped being ready
// so lately that it may be loading the next set; one that never loaded a set, stops or is lost is none, nor is a scanner of another kind,
// nor the one that asks. Unit, microseconds.
func TestR_MAL_010_AnotherScannerThatCanScan(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	row := func(name, state, db string, ago time.Duration) cluster.ScannerReplica {
		return cluster.ScannerReplica{Kind: "clamav", Name: name, State: state, DatabaseVersion: db, StateSince: now.Add(-ago)}
	}
	self, lost, image := row("a", "ready", "v1", time.Hour), row("b", "ready", "v1", time.Hour), row("b", "ready", "sha256:00", time.Hour)
	lost.Lost, image.Kind = true, "trivy"
	for name, tc := range map[string]struct {
		rows     []cluster.ScannerReplica
		instance string
		want     bool
	}{
		"alone":                            {[]cluster.ScannerReplica{self}, "a", false},
		"a ready one":                      {[]cluster.ScannerReplica{self, row("b", "ready", "v1", time.Hour)}, "a", true},
		"one that loads a set":             {[]cluster.ScannerReplica{self, row("b", "unready", "v1", time.Minute)}, "a", true},
		"one that is not ready for long":   {[]cluster.ScannerReplica{self, row("b", "unready", "v1", time.Hour)}, "a", false},
		"one that never loaded a set":      {[]cluster.ScannerReplica{self, row("b", "unready", "", time.Minute)}, "a", false},
		"one that stops":                   {[]cluster.ScannerReplica{self, row("b", "draining", "v1", time.Second)}, "a", false},
		"one that is lost":                 {[]cluster.ScannerReplica{self, lost}, "a", false},
		"an image scanner":                 {[]cluster.ScannerReplica{self, image}, "a", false},
		"without a name, alone":            {[]cluster.ScannerReplica{self}, "", false},
		"without a name, beside a second":  {[]cluster.ScannerReplica{self, row("b", "ready", "v1", time.Hour)}, "", true},
		"without a name and without a row": {nil, "", false},
	} {
		if got := otherScanner(tc.rows, tc.instance, now); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

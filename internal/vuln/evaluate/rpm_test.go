package evaluate

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// rpmRow is the stored entry of a record of Rocky Linux or AlmaLinux for a key: every version below the fixed one is affected.
func rpmRow(record, key, fixed string) store.AffectedRow {
	return store.AffectedRow{
		Name: key, RecordID: record, CanonicalID: record, Kind: advisory.KindVulnerability, Severity: advisory.SeverityHigh,
		Entry: advisory.Affected{Name: key, Fixed: []string{fixed}, Ranges: []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{
			{Kind: advisory.EventIntroduced, Version: "0"}, {Kind: advisory.EventFixed, Version: fixed},
		}}}},
	}
}

// rpmPaths is what a package of Rocky Linux is found affected by on the two paths of the evaluation: as a stored version and as a miss.
func rpmPaths(t *testing.T, rows []store.AffectedRow, name, evr string) map[string]map[string]*matched {
	t.Helper()
	keys, err := RPMKeys.Versions(context.Background(), nil, []store.StoredVersion{{VersionID: 1, Name: name, Version: evr}})
	if err != nil {
		t.Fatal(err)
	}
	path := "8/AppStream/x86_64/os/Packages/" + name[:1] + "/" + name + "-" + rpmkey.WithoutEpoch(evr) + ".x86_64.rpm"
	miss := rpmMiss(vuln.Miss{Name: name, Version: rpmkey.WithoutEpoch(evr), Path: path}, []store.RPMPackage{{
		Name: name, EVR: evr, Path: path, Upstream: "https://dl.rockylinux.org/pub/rocky/", Ecosystem: rpmkey.RockyLinux,
	}})
	a := rpm.New().AdapterOf(rpmkey.RockyLinux)
	var st stats
	return map[string]map[string]*matched{
		"stored": matchKeys(a, groupAffected(rows), keys[1], &st),
		"miss":   matchKeys(a, groupAffected(rows), miss.Keys, &st),
	}
}

// TestR_VULN_009_ARockyPackageIsMatchedByBothStoredPaths (formats/rpm.md R-RPM-027, Q-RPM-100050): a record of Rocky Linux that names the
// package's epoch by its last digit affects the stored version below its fix, and the same package before its fetch; the finding shows the
// fixed version with the package's epoch. Unit, microseconds, strings.
func TestR_VULN_009_ARockyPackageIsMatchedByBothStoredPaths(t *testing.T) {
	rows := []store.AffectedRow{rpmRow("RLSA-2026:93925", "8/bind", "2:9.11.36-18.el8_10")}
	for path, found := range rpmPaths(t, rows, "bind", "32:9.11.36-16.el8_10.16") {
		if m := found["RLSA-2026:93925"]; m == nil || !m.FixAvailable || !slices.Equal(m.Fixed, []string{"32:9.11.36-18.el8_10"}) {
			t.Errorf("%s, below the fix: %+v, want the finding with the package's epoch", path, m)
		}
	}
	for path, found := range rpmPaths(t, rows, "bind", "32:9.11.36-18.el8_10") {
		if len(found) != 0 {
			t.Errorf("%s, the fix itself: %v", path, found)
		}
	}
}

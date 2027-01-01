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

// TestR_VULN_009_ABuildARecordNamesAsFixedIsNotAffectedByIt (formats/rpm.md R-RPM-027, Q-RPM-100060): a record of Rocky Linux names two
// builds of a module's package as fixed, one of them below the other in rpm's order. Neither is affected by it, every older build is, and
// another record still counts. Unit, microseconds, strings.
func TestR_VULN_009_ABuildARecordNamesAsFixedIsNotAffectedByIt(t *testing.T) {
	const (
		name, key    = "perl-DBI", "8/perl-DBI"
		upper, lower = "1.641-12.module+el8.10.0+40428+64a2217e", "1.641-12.module+el8.10.0+40428+f1d2b26f"
		older        = "1.641-10.module+el8.9.0+1520+f1d2b26f"
	)
	record := []store.AffectedRow{rpmRow("RLSA-2026:99210", key, upper), rpmRow("RLSA-2026:99210", key, lower)}
	later := append(slices.Clone(record), rpmRow("RLSA-2026:99999", key, "1.641-13.module+el8.10.0+50000+00000000"))
	for _, c := range []struct {
		what, evr string
		rows      []store.AffectedRow
		want      []string
	}{
		{"the lower fixed build", lower, record, nil},
		{"the upper fixed build", upper, record, nil},
		{"an older build", older, record, []string{"RLSA-2026:99210"}},
		{"a fixed build below another record's fix", lower, later, []string{"RLSA-2026:99999"}},
	} {
		for path, found := range rpmPaths(t, c.rows, name, c.evr) {
			if got := sortedIDs(found); !slices.Equal(got, c.want) {
				t.Errorf("%s, %s: %v, want %v", c.what, path, got, c.want)
			}
		}
	}
	// A cut epoch names the build too (Q-RPM-100050).
	cut := []store.AffectedRow{rpmRow("RLSA-1", "8/bind", "2:9-2.el8+b"), rpmRow("RLSA-1", "8/bind", "2:9-2.el8+a")}
	for path, found := range rpmPaths(t, cut, "bind", "32:9-2.el8+a") {
		if len(found) != 0 {
			t.Errorf("a fixed build whose epoch the record cuts, %s: %v", path, found)
		}
	}
	// An ecosystem whose fixed versions are not builds: each entry is asked by itself.
	var st stats
	if got := matchVersion(rpm.New(), groupAffected(record)[key], lower, &st); len(got) != 1 {
		t.Errorf("an adapter without ExactFix: %v, want the finding of the entry", got)
	}
}

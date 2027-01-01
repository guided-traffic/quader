package report

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-039, Q-APK-11840: while Alpine's data is not complete the form of a directory alone says whether it names a branch, and the data is
// not asked (the service has no store here): a package in v3.0 waits for the data, one in edge stands in no release. Unit, microseconds.
func TestR_VULN_039_AnApkVersionWaitsForDataThatIsNotComplete(t *testing.T) {
	for _, data := range []map[string]DataInfo{nil, {"Alpine": {}}, {"Debian": {Complete: true}}} {
		old, edge := store.ApkDirs{Dirs: []string{"v3.0/main/x86_64"}}, store.ApkDirs{Dirs: []string{"edge/main/x86_64"}}
		has, err := (&Service{}).apkBranches(t.Context(), data, slices.Values([]store.ApkDirs{old, edge}))
		if err != nil {
			t.Fatal(err)
		}
		if _, state := releaseCoverage(vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData, apkUnreleased(old, has)); state != vuln.CheckNoAdvisoryData {
			t.Errorf("%v: a package in v3.0 says %s, want %s", data, state, vuln.CheckNoAdvisoryData)
		}
		if _, state := releaseCoverage(vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData, apkUnreleased(edge, has)); state != vuln.CheckNoRelease {
			t.Errorf("%v: a package in edge says %s, want %s", data, state, vuln.CheckNoRelease)
		}
	}
}

// R-VULN-039, Q-RPM-13860: the same for RPM. While an ecosystem's data is not complete a package of any release waits for it, and one that
// names no release stands in none. Unit, microseconds.
func TestR_VULN_039_AnRPMVersionWaitsForDataThatIsNotComplete(t *testing.T) {
	const rocky, opensuse = "https://dl.rockylinux.org/pub/rocky/", "https://downloadcontentcdn.opensuse.org/"
	for _, tc := range []struct {
		at   store.RPMPackage
		want vuln.CheckState
	}{
		{store.RPMPackage{EVR: "1.0-1.el7", Upstream: rocky, Ecosystem: "Rocky Linux"}, vuln.CheckNoAdvisoryData},
		{store.RPMPackage{EVR: "1.0-1", Upstream: rocky, Ecosystem: "Rocky Linux"}, vuln.CheckNoRelease},
		{store.RPMPackage{EVR: "1.0-1.1", Path: "distribution/leap/42.3/repo/oss/x86_64", Upstream: opensuse, Ecosystem: "openSUSE"}, vuln.CheckNoAdvisoryData},
		{store.RPMPackage{EVR: "1.0-1.1", Path: "repositories/devel/leap/15.6/x86_64", Upstream: opensuse, Ecosystem: "openSUSE"}, vuln.CheckNoRelease},
	} {
		for _, data := range []map[string]DataInfo{nil, {"Rocky Linux": {}, "openSUSE": {}}, {"Debian": {Complete: true}}} {
			has, err := (&Service{}).rpmReleases(t.Context(), data, slices.Values([][]store.RPMPackage{{tc.at}}))
			if err != nil {
				t.Fatal(err)
			}
			if _, state := releaseCoverage(vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData, rpmUnreleased([]store.RPMPackage{tc.at}, has)); state != tc.want {
				t.Errorf("%v: %+v says %s, want %s", data, tc.at, state, tc.want)
			}
		}
	}
}

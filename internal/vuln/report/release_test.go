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

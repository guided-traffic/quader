//go:build integration

package packages

import (
	"slices"
	"strconv"
	"testing"
)

// TestR_API_029_VersionsWithoutAStoredKeyKeepTheirPlace: version rows without a sort key, as the release before migration 00116 wrote
// them and as a migration step that changes a format's answer leaves them (formats.ViewAdapter.SortKey), are listed in the order of the
// versions among the rows that carry one, on every page in both directions and under the pre-release filter, and the latest version of
// the package list counts them (Q-API-430). left-pad of npm-local holds the seeded 1.0.0, two keyed rows and 31 rows without a key, all
// tiny; 5.9 s on the stack, measured on a loaded machine.
func TestR_API_029_VersionsWithoutAStoredKeyKeepTheirPlace(t *testing.T) {
	e := newEnv(t)
	e.seed()
	pkg := e.st.Text(`SELECT p.id::text FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-local' AND p.name = 'left-pad'`)
	keyed := func(v string) {
		t.Helper()
		key, pre := e.st.VersionKey("npm", v)
		e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) VALUES ($1::bigint, $2, $2, $3, $4)`, pkg, v, key, pre)
	}
	unkeyed := func(v string, g int) {
		t.Helper()
		e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, created_at) VALUES ($1::bigint, $2, $2, now() + make_interval(secs => $3::int))`, pkg, v, g)
	}
	keyed("0.5.0")
	keyed("2.0.0-rc.1")
	// The highest release has no key, so the latest version is one the stored keys do not know.
	unkeyed("1.5.0", 0)
	// 0.0.1 … 0.0.30, every tenth a pre-release.
	var low []string
	for g := 1; g <= 30; g++ {
		v := "0.0." + strconv.Itoa(g)
		if g%10 == 0 {
			v += "-rc.1"
		}
		low = append(low, v)
		unkeyed(v, g)
	}
	want := []string{"2.0.0-rc.1", "1.5.0", "1.0.0", "0.5.0"}
	for i := len(low) - 1; i >= 0; i-- {
		want = append(want, low[i])
	}
	wantAsc := slices.Clone(want)
	slices.Reverse(wantAsc)
	wantPre := []string{"2.0.0-rc.1", "0.0.30-rc.1", "0.0.20-rc.1", "0.0.10-rc.1"}

	id := e.idOf(e.tokE, "left-pad")
	base := "/api/v1/packages/" + id + "/versions?limit=4"
	check := func(when string) {
		t.Helper()
		if got := versionsOf(e.all(e.tokE, base+"&sort=-version")); !slices.Equal(got, want) {
			t.Errorf("%s: highest first, pages of 4: %v\nwant %v", when, got, want)
		}
		if got := versionsOf(e.all(e.tokE, base+"&sort=version")); !slices.Equal(got, wantAsc) {
			t.Errorf("%s: lowest first, pages of 4: %v\nwant %v", when, got, wantAsc)
		}
		if got := versionsOf(e.all(e.tokE, base+"&sort=-version&prerelease=true")); !slices.Equal(got, wantPre) {
			t.Errorf("%s: the pre-releases: %v, want %v", when, got, wantPre)
		}
		lp := pkgByName(e.page(e.tokE, "/api/v1/packages?repository=it/npm-local").Items, "left-pad")
		if lp == nil || lp["latestVersion"] != "1.5.0" || num(lp["versionCount"]) != int64(len(want)) {
			t.Errorf("%s: the package list: %v", when, lp)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM package_versions WHERE sort_key IS NULL`); n != 31 {
		t.Fatalf("%d rows without a key, want 31", n)
	}
	check("without their keys")
}

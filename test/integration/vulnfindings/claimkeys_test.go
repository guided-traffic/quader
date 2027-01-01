//go:build integration

package vulnfindings

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// versionKeys is a key rule whose key of a version is its package and its version.
type versionKeys struct{ evaluate.Keys }

func (versionKeys) Versions(_ context.Context, _ *store.Eval, versions []store.StoredVersion) (map[int64][]evaluate.Key, error) {
	out := map[int64][]evaluate.Key{}
	for _, v := range versions {
		out[v.VersionID] = []evaluate.Key{{Name: v.Name + "/" + v.Version, Version: v.Version}}
	}
	return out, nil
}

// R-VULN-010 (Q-VULN-32400): a change of a claim asks the key rule for the live versions the claim decides, however many pages they
// are, and for no other: not a name the claim does not cover, a trashed version, one that a copy brought out of a remote, one of a
// remote repository or of another format. Integration, without a replica: 1,010 rows of a few bytes, under 1 s.
func TestR_VULN_010_AClaimAsksForTheKeysOfTheVersionsItDecides(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vulnfind"})
	e := &env{t: t, st: st}
	st.Repository("npm-one", "local", "npm", `{}`)
	st.Repository("npm-two", "local", "npm", `{}`)
	st.Repository("npm-remote", "remote", "npm", remoteCfg("https://registry.npmjs.org/", ""))
	st.Repository("nuget-local", "local", "nuget", `{}`)
	want := []string{}
	e.addVersion("npm-one", "corp-many", "0.0.1")
	st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		SELECT v.package_id, '1.0.' || g, '1.0.' || g, v.sort_key, false FROM package_versions v, generate_series(1, $1::int) g`, evaluate.BatchNames)
	for i := range evaluate.BatchNames {
		want = append(want, "corp-many/1.0."+strconv.Itoa(i+1))
	}
	e.addVersion("npm-two", "corp-ui", "1.0.0")
	e.addVersion("npm-two", "left-pad", "1.0.0")
	want = append(want, "corp-many/0.0.1", "corp-ui/1.0.0", "left-pad/1.0.0")
	e.addVersion("npm-two", "corp-ui", "2.0.0")
	st.Exec(`UPDATE package_versions SET trashed_at = now() WHERE version = '2.0.0'`)
	e.addVersion("npm-two", "corp-ui", "3.0.0")
	st.Exec(`UPDATE package_versions SET upstream = true, fetched = true WHERE version = '3.0.0'`)
	e.addVersion("npm-two", "left-pad-2", "1.0.0")
	e.addVersion("npm-two", "cor", "1.0.0")
	e.addVersion("npm-remote", "corp-remote", "1.0.0")
	e.addVersion("nuget-local", "corp-other", "1.0.0")
	slices.Sort(want)

	port := evaluate.NewClaimKeys([]evaluate.Ecosystem{{Name: "keyed", Formats: []string{"npm"}, Keys: versionKeys{}}, {Name: "npm", Formats: []string{"npm"}}})
	if err := e.replayDB().InTx(context.Background(), func(tx meta.Tx) error {
		got, keyed, err := port.KeyNames(context.Background(), tx, "keyed", []string{"left-pad", "corp-ui", "absent"}, []string{"corp-"})
		if err != nil {
			return err
		}
		if !keyed || !slices.Equal(got, want) {
			t.Errorf("keyed %t, %d key names, want these %d:\n%v\ngot\n%v", keyed, len(got), len(want), want, got)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

//go:build integration

package cargoremote

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/test/cargostub"
)

// TestR_STOR_019_ACrateReadASecondTimeHasWhatAFetchGivesIt: a stored .crate an older release could not read, its version with its name
// alone, gets the facts, the README and the attributes a fetch gives it once a later release reads it again (Q-STOR-8750); its line stays,
// and the upstream is asked neither for the .crate nor for its index file.
//
// Integration, in process against the stack; one crate of about 500 bytes.
func TestR_STOR_019_ACrateReadASecondTimeHasWhatAFetchGivesIt(t *testing.T) {
	const repo, name = "crates-unread", "kit"
	e := newEnv(t)
	e.stub.SetCrate("crates", name, cargostub.Version{Name: name, Version: "1.0.0", Body: cargotest.Crate(cargotest.Spec{
		Name: name, Version: "1.0.0", RustVersion: "1.70", Description: "A kit", Readme: "# Kit\n", Package: []string{`license = "MIT"`},
	})})
	e.repo(repo, "crates")
	e.start()
	p := names.CratePath(name, "1.0.0")
	if a := e.get(repo, p); a.Status != http.StatusOK {
		t.Fatalf("the .crate: %d %.300s", a.Status, a.Body)
	}
	id := e.repoID(repo)
	held := func() string {
		return e.st.Text(`SELECT concat_ws(' ', c.facts::text, encode(c.readme, 'escape'), c.readme_cut, encode(c.line, 'escape'), c.yanked, c.state, v.attributes::text,
				(SELECT string_agg(x.key || '=' || x.value, ' ' ORDER BY x.key) FROM item_properties x WHERE x.item_id = v.lead_item_id AND x.key <> 'cargo.unreadBy'))
			FROM cargo_versions c JOIN packages p ON p.repo_id = c.repo_id AND p.name = c.name_canon JOIN package_versions v ON v.package_id = p.id
			WHERE c.repo_id = $1`, id)
	}
	fetched := held()
	e.st.Exec(`UPDATE cargo_versions SET facts = '{"name":"kit","version":"1.0.0","unread":true}', readme = '' WHERE repo_id = $1`, id)
	e.st.Exec(`UPDATE package_versions v SET attributes = '{"name":"kit","version":"1.0.0","unread":true}' FROM packages p WHERE p.id = v.package_id AND p.repo_id = $1`, id)
	if held() == fetched {
		t.Fatal("the version does not stand as an older release left it")
	}
	asked := e.stub.Counts().Total()
	if out := e.st.ReadAgain(e.r, e.admin, repo, "cargo.", p); out[p] != "taken" {
		t.Errorf("the second read ended %q, want taken", out[p])
	}
	if got := held(); got != fetched {
		t.Errorf("after the second read: %s\nwant what the fetch left: %s", got, fetched)
	}
	if n := e.stub.Counts().Total(); n != asked {
		t.Errorf("the second read sent the upstream %d requests, want none", n-asked)
	}
}

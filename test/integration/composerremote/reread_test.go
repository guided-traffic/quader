//go:build integration

package composerremote

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/test/composerstub"
)

// TestR_STOR_019_AnArchiveReadASecondTimeHasWhatAFetchGivesIt: a stored archive an older release could not read, its version without a
// README, gets the README a fetch gives it once a later release reads it again (Q-STOR-8750); the version keeps its entry, and the upstream
// is asked neither for the archive nor for its document.
//
// Integration, in process against the stack; one archive of about 500 bytes.
func TestR_STOR_019_AnArchiveReadASecondTimeHasWhatAFetchGivesIt(t *testing.T) {
	const repo, name = "composer-unread", "acme/kit"
	e := newEnv(t)
	v := composerstub.Version{Name: name, Version: "1.0.0", Body: composertest.Archive(composertest.Spec{Name: name, Version: "1.0.0", Readme: "# Kit\n"})}
	e.stub.SetPackage("packagist", name, v)
	e.repo(repo, "packagist")
	e.start()
	if a := e.get(repo, dist(v)); a.Status != http.StatusOK {
		t.Fatalf("the archive: %d %.300s", a.Status, a.Body)
	}
	id := e.repoID(repo)
	p := e.st.Text(`SELECT path FROM items WHERE repo_id = $1 AND kind = 'file'`, id)
	held := func() string {
		return e.st.Text(`SELECT concat_ws(' ', c.readme_file, encode(c.readme, 'escape'), encode(c.entry, 'escape'), encode(c.sha256, 'hex'), c.state, c.changed_at,
				v.attributes::text, (SELECT string_agg(x.key || '=' || x.value, ' ' ORDER BY x.key) FROM item_properties x WHERE x.item_id = v.lead_item_id AND x.key <> 'composer.unreadBy'))
			FROM composer_versions c JOIN packages p ON p.repo_id = c.repo_id AND p.name = c.name JOIN package_versions v ON v.package_id = p.id
			WHERE c.repo_id = $1`, id)
	}
	fetched := held()
	e.st.Exec(`UPDATE composer_versions SET readme = '', readme_file = '' WHERE repo_id = $1`, id)
	if held() == fetched {
		t.Fatal("the version does not stand as an older release left it")
	}
	asked := e.stub.Counts().Total()
	if out := e.st.ReadAgain(e.r, e.admin, repo, "composer.", p); out[p] != "taken" {
		t.Errorf("the second read ended %q, want taken", out[p])
	}
	if got := held(); got != fetched {
		t.Errorf("after the second read: %s\nwant what the fetch left: %s", got, fetched)
	}
	if n := e.stub.Counts().Total(); n != asked {
		t.Errorf("the second read sent the upstream %d requests, want none", n-asked)
	}
}

//go:build integration

package debremote

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub"
)

// TestR_DEB_014_ARemoteNamesTheSuitesItHoldsWithTheirReleases: the index state of a remote names each suite it stores a release document of,
// with the document's date, when it was stored, and the release of the end-of-life data the suite's name is the codename of (Q-DEB-30090);
// nothing before the first read, nothing of a suite the upstream does not have, and nothing of one whose document the cache cleanup
// removed. The stub's suites are stable and testing, so the data gets a line of that codename, written as the source eol stores it.
// Integration, about 3 s with the installation, two release documents of a few kilobytes.
func TestR_DEB_014_ARemoteNamesTheSuitesItHoldsWithTheirReleases(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`INSERT INTO runtime_eol_line (product, line, release_date, eol_from, latest, codename) VALUES
		('debian', '11', '2021-08-14', '2026-08-31', '11.11', 'Stable')`)
	type unit struct {
		Unit                  string
		PublishedAt, StoredAt *time.Time
		Release               *struct{ Product, Name, Declared, State, Since string }
	}
	read := func() []unit {
		t.Helper()
		var body struct {
			Units    []any
			Upstream []unit
		}
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+rAbsent+"/index", e.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the index state: %d %s", a.Status, a.Body)
		}
		if err := json.Unmarshal(a.Body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Units == nil || len(body.Units) != 0 || body.Upstream == nil {
			t.Fatalf("the state of a remote: %s, want no unit of its own and the list upstream", a.Body)
		}
		return body.Upstream
	}
	if got := read(); len(got) != 0 {
		t.Fatalf("before the first read: %+v", got)
	}
	if err := e.stub.SetMode(debstub.Mode{NotFound: []string{"testing"}}); err != nil {
		t.Fatal(err)
	}
	if a := e.get(rAbsent, "dists/stable/InRelease"); a.Status != http.StatusOK {
		t.Fatalf("the release of stable: %d %s", a.Status, a.Body)
	}
	if a := e.get(rAbsent, "dists/testing/InRelease"); a.Status != http.StatusNotFound {
		t.Fatalf("the release of testing: %d %s", a.Status, a.Body)
	}
	got := read()
	if len(got) != 1 || got[0].Unit != "stable" || got[0].PublishedAt == nil || got[0].StoredAt == nil || time.Since(*got[0].StoredAt) > time.Hour {
		t.Fatalf("after the first read: %+v, want stable with its date and when it was stored", got)
	}
	if r := got[0].Release; r == nil || r.Product != "debian" || r.Name != "Debian 11" || r.Declared != "stable" || r.State != "end_of_life" || r.Since != "2026-08-31" {
		t.Errorf("the release stable names: %+v", r)
	}
	// What the cache cleanup leaves of a suite nobody reads: the record without its document (storage.md R-STOR-045).
	e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(rAbsent))
	if got := read(); len(got) != 0 {
		t.Errorf("after the cleanup: %+v, want no suite", got)
	}
}

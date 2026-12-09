//go:build integration

package ociremote

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-CUR-010, R-CUR-008: a bulk of every version of an image of a Docker Hub remote is expanded through the catalogue, which reads the
// tags on Docker Hub's API host (hub.docker.com, the preset's catalogue host), not on the registry: the bulk reaches that host as the
// tab Upstream does and queues its rows, although the host is no extraHosts entry of the repository. The rows are not awaited; what
// they fetch is R-CUR-011's. Integration tier, about 2 s, the API stub's tags of acme/a.
func TestR_CUR_010_ABulkOfADockerHubRemoteReadsTheTagsWhereTheCatalogueReadsThem(t *testing.T) {
	e := newEnv(t, options{env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	rep := e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.dial})
	path := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rHub
	a := e.st.Do(rep, http.MethodPost, path+"/downloads", e.admin, map[string]any{"level": "package", "name": "acme/a", "maxVersions": 2})
	if a.Status != http.StatusAccepted {
		t.Fatalf("the bulk: %d %s", a.Status, a.Body)
	}
	id := a.JSON(t)["bulk"].(map[string]any)["id"].(string)
	var bulk map[string]any
	testenv.WaitFor(t, "the bulk expanded", 30*time.Second, func() bool {
		_ = e.st.Do(rep, http.MethodPost, "/api/v1/system/tasks/remote-downloads-dispatch/run", e.admin, nil)
		bulk = e.st.Do(rep, http.MethodGet, path+"/download-bulks/"+id, e.admin, nil).JSON(t)
		return bulk["state"] != "expanding"
	})
	if bulk["state"] == "failed" || bulk["versionsQueued"] != float64(2) {
		t.Fatalf("the bulk of acme/a: %v", bulk)
	}
	if n := e.st.Number(`SELECT count(*) FROM remote_download WHERE bulk_id = $1::uuid AND version IN ('2.0', '1.2')`, id); n != 2 {
		t.Errorf("the bulk queued %d rows of the two newest tags by the tag order, want 2", n)
	}
	// The rows run in the order the catalogue listed them, highest version first (Q-CUR-180), and the tab Downloads lists the rows of
	// one bulk, which share their creation time, in that order (R-CUR-012, Q-CUR-181).
	if got := e.st.Text(`SELECT string_agg(version, ',' ORDER BY id) || ' ' || count(DISTINCT created_at)::text FROM remote_download
	                     WHERE bulk_id = $1::uuid`, id); got != "2.0,1.2 1" {
		t.Errorf("the bulk's rows by their id and their creation times: %s, want 2.0,1.2 at one time", got)
	}
	var listed []string
	testenv.WaitFor(t, "the bulk's rows ended", 30*time.Second, func() bool {
		_ = e.st.Do(rep, http.MethodPost, "/api/v1/system/tasks/remote-downloads-dispatch/run", e.admin, nil)
		items, _ := e.st.Do(rep, http.MethodGet, path+"/downloads?bulk="+id, e.admin, nil).JSON(t)["items"].([]any)
		listed = listed[:0]
		for _, it := range items {
			row := it.(map[string]any)
			if row["state"] == "waiting" || row["state"] == "running" {
				return false
			}
			listed = append(listed, row["version"].(string))
		}
		return len(listed) == 2
	})
	if !slices.Equal(listed, []string{"2.0", "1.2"}) {
		t.Errorf("the tab Downloads lists the bulk's rows %v, want 2.0 before 1.2", listed)
	}
	if e.hubAPI.requests.Load() == 0 {
		t.Error("the catalogue host of Docker Hub was not asked")
	}
	// The repository's bulks list it (Q-CUR-168), as the person's, with its counters.
	l := e.st.Do(rep, http.MethodGet, path+"/download-bulks?limit=1", e.admin, nil)
	items, _ := l.JSON(t)["items"].([]any)
	if l.Status != http.StatusOK || len(items) != 1 {
		t.Fatalf("the list of bulks: %d %s", l.Status, l.Body)
	}
	if got := items[0].(map[string]any); got["id"] != id || got["origin"] != "person" || got["versionsQueued"] != float64(2) {
		t.Errorf("the listed bulk: %v", got)
	}
}

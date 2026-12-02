//go:build integration

package npm

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_CUR_015_AnObjectOfARemoteIsNotFoundUnderAnotherRepository: the objects a remote repository keeps by ID (a delivery rule, an
// allow request, a download row, a bulk and a sync) are bound to the repository in their statements (R-CUR-001, R-CUR-010, R-CUR-015,
// R-CUR-027). The administrator, who manages both remotes, addresses each object of npm-remote under npm-gated, with every method the
// object's routes take: every answer is 404, and every object is still there and unchanged under npm-remote. One replica, one request
// for examination of one version of the stub's corpus; about 5 s, most of it the stack's start.
func TestR_CUR_015_AnObjectOfARemoteIsNotFoundUnderAnotherRepository(t *testing.T) {
	r, rep := requestsEnv(t)
	p := upstreamPackage(t, 2)
	o := otherPackage(t, 2, p.Name)
	own := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rRemote
	other := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rGated
	do := func(method, path string, body any) testenv.Answer { return r.st.Do(rep, method, path, r.opsPAT, body) }
	id := func(a testenv.Answer, keys ...string) string {
		t.Helper()
		m := a.JSON(t)
		for _, k := range keys[:len(keys)-1] {
			m, _ = m[k].(map[string]any)
		}
		s, _ := m[keys[len(keys)-1]].(string)
		if s == "" {
			t.Fatalf("no %v in %s", keys, a.Body)
		}
		return s
	}

	rule := r.st.MustPutDeliveryRule(rep, r.opsPAT, testenv.DefaultProject+"/"+rRemote, testenv.VersionRule(p.Name, p.Versions[0].Version, "allow"))
	a := r.st.Do(rep, http.MethodPost, own+"/delivery-requests", r.tokA, map[string]any{"name": o.Name, "note": "for the build"})
	if a.Status != http.StatusCreated {
		t.Fatalf("alice's ask: %d %s", a.Status, a.Body)
	}
	request := id(a, "id")
	a = do(http.MethodPost, own+"/downloads", map[string]any{"level": "version", "name": p.Name, "version": p.Versions[0].Version})
	if a.Status != http.StatusAccepted && a.Status != http.StatusConflict {
		t.Fatalf("the download: %d %s", a.Status, a.Body)
	}
	download := id(a, "download", "id")
	a = do(http.MethodPost, own+"/download-syncs", map[string]any{"level": "package", "name": p.Name, "maxVersions": 1})
	if a.Status != http.StatusCreated {
		t.Fatalf("the sync: %d %s", a.Status, a.Body)
	}
	sync, bulk := id(a, "sync", "id"), id(a, "bulk", "id")
	if a := do(http.MethodGet, other+"/download-syncs", nil); a.Status != http.StatusOK {
		t.Fatalf("the administrator does not manage %s: %d %s", rGated, a.Status, a.Body)
	}

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodDelete, "/delivery-rules/" + rule, nil},
		{http.MethodPost, "/delivery-requests/" + request + "/allow", map[string]any{}},
		{http.MethodPost, "/delivery-requests/" + request + "/decline", map[string]any{"reason": "not here"}},
		{http.MethodPost, "/delivery-requests/" + request + "/withdraw", map[string]any{}},
		{http.MethodGet, "/downloads/" + download, nil},
		{http.MethodPost, "/downloads/" + download + "/retry", map[string]any{}},
		{http.MethodPost, "/downloads/" + download + "/cancel", map[string]any{}},
		{http.MethodGet, "/download-bulks/" + bulk, nil},
		{http.MethodPost, "/download-bulks/" + bulk + "/cancel", map[string]any{}},
		{http.MethodPost, "/download-syncs/" + sync + "/run", map[string]any{}},
		{http.MethodPost, "/download-syncs/" + sync + "/pause", map[string]any{}},
		{http.MethodPost, "/download-syncs/" + sync + "/resume", map[string]any{}},
		{http.MethodDelete, "/download-syncs/" + sync, nil},
	} {
		if a := do(c.method, other+c.path, c.body); a.Status != http.StatusNotFound {
			t.Errorf("%s %s under %s: %d %.200s, want 404", c.method, c.path, rGated, a.Status, a.Body)
		}
	}

	for _, path := range []string{"/downloads/" + download, "/download-bulks/" + bulk} {
		if a := do(http.MethodGet, own+path, nil); a.Status != http.StatusOK {
			t.Errorf("GET %s under %s after the foreign calls: %d %s", path, rRemote, a.Status, a.Body)
		}
	}
	if n := r.st.Number(`SELECT count(*) FROM remote_delivery_rules WHERE id = $1::uuid AND repo_id = (SELECT id FROM repositories WHERE key = $2)`, rule, rRemote); n != 1 {
		t.Errorf("the rule is gone from %s after the foreign calls", rRemote)
	}
	if n := r.st.Number(`SELECT count(*) FROM remote_download_syncs WHERE id = $1::uuid AND NOT paused`, sync); n != 1 {
		t.Errorf("the sync is gone or paused after the foreign calls")
	}
	if st := r.st.Text(`SELECT state FROM remote_delivery_requests WHERE id = $1::uuid`, request); st != "open" {
		t.Errorf("the request is %q after the foreign calls, want open", st)
	}
}

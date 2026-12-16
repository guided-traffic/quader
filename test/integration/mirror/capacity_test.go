//go:build integration

package mirror

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// capacityEnv is the environment of a replica whose one connection states capacity (storage.md R-STOR-050), on the stack's bucket.
func capacityEnv(t *testing.T, st *testenv.Stack, capacity string) string {
	t.Helper()
	var els []map[string]any
	if err := json.Unmarshal([]byte(testenv.ConnectionsJSON(t, st.Dir(), st.ObjectPrefix())), &els); err != nil {
		t.Fatal(err)
	}
	els[0]["capacity"] = capacity
	b, err := json.Marshal(els)
	if err != nil {
		t.Fatal(err)
	}
	return "QUADER_STORAGE_CONNECTIONS=" + string(b)
}

// R-REPO-052, storage.md R-STOR-029: at the capacity guard's warning level a mirror's pass adds nothing and ends bound_reached with the
// bound capacity, while a client's cache miss is still fetched; at the refusal level a client's new cache miss is refused with 507
// quota_exceeded (scope system) and what is cached is still served. The stored bytes are set on the folded total; the tarballs are a
// few hundred bytes.
func TestR_STOR_029_TheCapacityStopsAMirrorAndRefusesANewFill(t *testing.T) {
	r := newRig(t, rigOptions{public: true, include: []string{"@acme/*"}, mirror: settings{"concurrency": 1}})
	for i := range 3 {
		if err := r.stub.Publish(fmt.Sprintf("@acme/c%d", i), "1.0.0", nil); err != nil {
			t.Fatal(err)
		}
	}
	const gib = int64(1) << 30
	stored := func(share float64) {
		r.st.Exec(`UPDATE storage_usage_totals SET physical_bytes = $1 WHERE id = 1`, int64(share*float64(gib)))
	}
	capEnv := capacityEnv(t, r.st, "1GiB")
	stored(0.85)
	run, web := r.runner("runner", capEnv), r.web("web", capEnv)

	t.Run("R-REPO-052 at the warning level the pass adds nothing and ends at the bound capacity", func(t *testing.T) {
		r := r.at(t)
		at := r.pass(run)
		r.waitPass(at, "full", "bound_reached", passWithin)
		if n := r.storedItems(); n != 0 {
			t.Fatalf("the pass stored %d tarballs", n)
		}
		a := r.api(web, http.MethodGet, "/api/v1/projects/it/repositories/"+repoKey+"/mirror", nil)
		bound, _ := a.JSON(t)["bound"].(map[string]any)
		if a.Status != http.StatusOK || bound["reached"] != "capacity" {
			t.Fatalf("status %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-STOR-029 below the refusal level a client's miss is fetched and kept", func(t *testing.T) {
		r := r.at(t)
		if a := r.get(web, tarballPath("@acme/c0", "1.0.0")); a.Status != http.StatusOK {
			t.Fatalf("GET: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-STOR-029 at the refusal level a new miss answers 507 and the cached tarball is served", func(t *testing.T) {
		r := r.at(t)
		stored(0.96)
		a := r.get(web, tarballPath("@acme/c1", "1.0.0"))
		if a.Status != http.StatusInsufficientStorage {
			t.Fatalf("GET of a miss: %d %s", a.Status, a.Body)
		}
		var body map[string]any
		_ = json.Unmarshal(a.Body, &body)
		if body["code"] != "quota_exceeded" {
			t.Fatalf("body %s", a.Body)
		}
		if r.storedItem(tarballPath("@acme/c1", "1.0.0")) {
			t.Fatal("the refused miss was stored")
		}
		if a := r.get(web, tarballPath("@acme/c0", "1.0.0")); a.Status != http.StatusOK {
			t.Fatalf("GET of the cached tarball: %d %s", a.Status, a.Body)
		}
	})
}

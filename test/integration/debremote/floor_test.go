//go:build integration

package debremote

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// patch sends a merge patch of a repository's document as the administrator, whatever its version is.
func (e *denv) patch(key string, doc map[string]any) {
	e.t.Helper()
	if st, _, raw := e.api(http.MethodPatch, reposPath+"/"+key, doc, "Content-Type", "application/merge-patch+json", "If-Match", "*"); st != http.StatusOK {
		e.t.Fatalf("patch %s: %d %s", key, st, raw)
	}
}

// expire makes every stored document of a remote count as expired, so that its next request asks the upstream (R-REPO-045).
func (e *denv) expire(key string) {
	e.t.Helper()
	if st, _, raw := e.api(http.MethodPost, reposPath+"/"+key+"/cache/invalidate", map[string]any{"scope": "metadata"}); st != http.StatusOK {
		e.t.Fatalf("invalidate %s: %d %s", key, st, raw)
	}
}

// floorOf is the address and the time of a repository's rollback floor of dists/stable, "" for none.
func (e *denv) floorOf(key string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE((SELECT upstream || ' ' || extract(epoch FROM floor_date)::bigint FROM deb_remote_floors
		WHERE repo_id = $1 AND dir = 'dists/stable'), '')`, e.repoID(key))
}

// verifiedFloor is what floorOf says once the stored InRelease of a repository, fetched from the address, set the floor.
func (e *denv) verifiedFloor(key, address string) string {
	e.t.Helper()
	return address + " " + e.st.Text(`SELECT extract(epoch FROM release_date)::bigint::text FROM deb_remote_releases
		WHERE repo_id = $1 AND dir = 'dists/stable' AND document = 'InRelease' AND verified_by IS NOT NULL`, e.repoID(key))
}

// TestR_DEB_019_TheRollbackFloorBelongsToTheAddressItWasVerifiedFrom: the floor of a release directory holds one upstream to its own past
// (Q-DEB-45090). In process against two addresses of the stub, releases of about 2 KB, about 3 s past the stack.
func TestR_DEB_019_TheRollbackFloorBelongsToTheAddressItWasVerifiedFrom(t *testing.T) {
	e := newEnv(t)
	second := httptest.NewServer(e.stub)
	t.Cleanup(second.Close)
	addrB := second.URL + "/debian/"
	mode := func(t *testing.T, m debstub.Mode) string {
		t.Helper()
		if err := e.stub.SetMode(m); err != nil {
			t.Fatal(err)
		}
		return sum(e.stubGet(inRelease))
	}
	newer := func(t *testing.T) string { t.Helper(); return mode(t, debstub.Mode{}) }
	older := func(t *testing.T) string { t.Helper(); return mode(t, debstub.Mode{Date: debstub.DateOlder}) }
	served := func(e *denv, key string) string {
		e.t.Helper()
		a := e.get(key, suitePath+"InRelease")
		if a.Status != http.StatusOK {
			e.t.Fatalf("the InRelease of %s: %d %s", key, a.Status, a.Body)
		}
		return sum(a.Body)
	}
	becomes := func(e *denv, key, want, what string) {
		e.t.Helper()
		eventually(e.t, 10*time.Second, what, func() bool { return served(e, key) == want })
	}

	t.Run("a new address starts the floor anew and is held to it", func(t *testing.T) {
		e := e.at(t)
		first := newer(t)
		e.createRemote("fl-moved", e.keyA, 300)
		if got := served(e, "fl-moved"); got != first {
			t.Fatal("the first release is not the upstream's")
		}
		second := older(t)
		e.patch("fl-moved", map[string]any{"remote": map[string]any{"url": addrB}})
		becomes(e, "fl-moved", second, "the older release of the new address")
		if got, want := e.floorOf("fl-moved"), e.verifiedFloor("fl-moved", addrB); got != want {
			t.Errorf("the floor is %q, want that of the new address's release, %q", got, want)
		}
		// From here on the new address is held to its own past, also after a change of the keys.
		newer(t)
		e.expire("fl-moved")
		becomes(e, "fl-moved", first, "the newer release of the new address")
		ring, err := e.stub.Keyring("a", "b")
		if err != nil {
			t.Fatal(err)
		}
		if st, raw := e.setKeys("fl-moved", string(ring)); st != http.StatusOK {
			t.Fatalf("%d %s", st, raw)
		}
		floor := e.floorOf("fl-moved")
		older(t)
		e.expire("fl-moved")
		e.stub.Reset()
		if got := served(e, "fl-moved"); got != first {
			t.Error("a release older than the floor of its own address replaced the verified one")
		}
		if n := e.requests(inRelease); n == 0 {
			t.Error("the upstream was not asked: the refusal was not met")
		}
		if got := e.floorOf("fl-moved"); got != floor || !strings.HasPrefix(got, addrB+" ") {
			t.Errorf("the floor moved from %q to %q", floor, got)
		}
		// A Release that was served without being stored, verified after the address it came from was left: nothing is recorded.
		port, ok := e.r.App.FormatHost().FormatData(debformat.ID).(*debdata.Store)
		if !ok {
			t.Fatal("the replica has no data port of the Debian format")
		}
		dec, err := port.RecordVerified(t.Context(), rows.ReleaseRecord{
			RepoID: e.repoID("fl-moved"), Dir: "dists/stable", Document: rows.DocRelease, SHA256: [32]byte{1}, ReleaseDate: time.Now(),
			Upstream: e.srv.URL + "/debian/", KeysSet: true, VerifiedBy: e.fingerprint("a"),
		})
		if err != nil || !dec.Moved || dec.Stored {
			t.Errorf("a release of the address before that is not stored: %+v %v", dec, err)
		}
		if got := e.floorOf("fl-moved"); got != floor {
			t.Errorf("it moved the floor from %q to %q", floor, got)
		}
	})

	// The record of the release stays when its document goes with the address (Q-REPO-85600): a verification of it that ends afterwards is
	// recorded, and says nothing of the new address.
	t.Run("a recorded release of the address before sets no floor for the new one", func(t *testing.T) {
		e := e.at(t)
		first := newer(t)
		e.createRemote("fl-recorded", e.keyA, 300)
		served(e, "fl-recorded")
		floor := e.floorOf("fl-recorded")
		second := older(t)
		e.patch("fl-recorded", map[string]any{"remote": map[string]any{"url": addrB}})
		port, ok := e.r.App.FormatHost().FormatData(debformat.ID).(*debdata.Store)
		if !ok {
			t.Fatal("the replica has no data port of the Debian format")
		}
		digest, err := hex.DecodeString(first)
		if err != nil {
			t.Fatal(err)
		}
		dec, err := port.RecordVerified(t.Context(), rows.ReleaseRecord{
			RepoID: e.repoID("fl-recorded"), Dir: "dists/stable", Document: rows.DocInRelease, SHA256: [32]byte(digest), ReleaseDate: time.Now(),
			Upstream: addrB, KeysSet: true, VerifiedBy: e.fingerprint("a"),
		})
		if err != nil || !dec.Stored {
			t.Errorf("the recorded release verified again: %+v %v", dec, err)
		}
		if got := e.floorOf("fl-recorded"); got != floor {
			t.Errorf("the release of the address before moved the floor from %q to %q", floor, got)
		}
		becomes(e, "fl-recorded", second, "the older release of the new address")
		if got, want := e.floorOf("fl-recorded"), e.verifiedFloor("fl-recorded", addrB); got != want {
			t.Errorf("the floor is %q, want %q", got, want)
		}
	})

	// The stub holds the answer of the address before while the address changes: what arrives is neither recorded nor stored, and the client
	// is told to ask again (Q-REPO-85600).
	t.Run("a fetch that spans the change of the address", func(t *testing.T) {
		e := e.at(t)
		older(t)
		e.createRemote("fl-spans", e.keyA, 300)
		served(e, "fl-spans")
		floor := e.floorOf("fl-spans")
		newer(t)
		e.expire("fl-spans")
		if err := e.stub.SetMode(debstub.Mode{DelayMS: map[string]int{debstub.ClassRelease: 1500}}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.SetMode(debstub.Mode{}) })
		answer := make(chan testenv.Answer, 1)
		go func() { answer <- e.get("fl-spans", suitePath+"InRelease") }()
		testenv.WaitFor(t, "the release request to reach the stub", 30*time.Second, func() bool { return e.stub.Inflight().Open > 0 })
		e.patch("fl-spans", map[string]any{"remote": map[string]any{"url": addrB}})
		if e.stub.Inflight().Open == 0 {
			t.Fatal("the stub had answered the release before the address changed: the fetch did not span the change")
		}
		if a := <-answer; a.Status != http.StatusServiceUnavailable || a.Header.Get("Retry-After") != "1" {
			t.Errorf("the answer of the fetch = %d with Retry-After %q, want 503 with 1", a.Status, a.Header.Get("Retry-After"))
		}
		if got := e.floorOf("fl-spans"); got != floor {
			t.Errorf("a release of the address before moved the floor from %q to %q", floor, got)
		}
		next := newer(t)
		becomes(e, "fl-spans", next, "the release of the new address")
		if got, want := e.floorOf("fl-spans"), e.verifiedFloor("fl-spans", addrB); got != want {
			t.Errorf("the floor is %q, want %q", got, want)
		}
	})
}

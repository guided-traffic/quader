//go:build integration

package querybudget

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// firstRequestStatements serves a path once and returns the statements that request ran, by name: the statements of the first
// request after a write, which renders what no cache holds yet. They are the ones the replica's query tracer attributes to the
// request's ID (X-Request-Id), so a statement of the replica's own loops (the readiness check reads system_state twice, the
// registration, the change-log poll) or of the stack's other writers never falls into the count, whatever instant it ran in
// (F-125). Before the request the replica polls its change log once, which applies every change committed before (the write's
// invalidation of the caches), however long a poll takes on a loaded host; a fixed second stood there before.
func firstRequestStatements(t *testing.T, e *env, r *testenv.Replica, rt *testenv.RequestTransactions, path, token string) map[string]int {
	t.Helper()
	if err := r.App.Changes().PollNow(t.Context()); err != nil {
		t.Fatalf("the change-log poll before the request: %v", err)
	}
	rt.Count(true)
	defer rt.Count(false)
	a := e.st.Do(r, "GET", path, token, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("%s: %d %.200s", path, a.Status, a.Body)
	}
	id := a.Header.Get("X-Request-Id")
	if id == "" {
		t.Fatalf("%s: the answer carries no X-Request-Id", path)
	}
	return rt.Of(id).Statements()
}

// leastOf keeps, per statement name, the smallest count of the rounds: a statement another part of the replica sent into
// one window (a credential read whose cache entry expired, a replica count) is not one every round has, so it falls out.
func leastOf(rounds []map[string]int) (map[string]int, int) {
	least := map[string]int{}
	for name := range rounds[0] {
		least[name] = rounds[0][name]
		for _, r := range rounds[1:] {
			least[name] = min(least[name], r[name])
		}
		if least[name] == 0 {
			delete(least, name)
		}
	}
	total := 0
	for _, n := range least {
		total += n
	}
	return least, total
}

// R-ARCH-027: the statements of a request are the ones that ran with its own context, whatever else the database logs in the
// same instants. The replica's readiness check reads system_state (GetSystemState twice) on its own schedule; the first-request
// measurement counted that read when it fell into the window (F-125). A statement another connection sends while the request
// runs, named like one of the replica's, is not the request's.
func TestR_ARCH_027_AStatementOfAnotherConnectionIsNotTheRequests(t *testing.T) {
	e := newEnv(t)
	rt := e.rt
	r := e.start(t, testenv.ReplicaOptions{Name: "web-foreign"})
	e.publish(r, rNPM, "budget-foreign", "1.0.0")
	path := "/api/npm/it/" + rNPM + "/budget-foreign"

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				e.st.Exec("-- name: GetSystemState :one\nSELECT 1")
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()
	got := firstRequestStatements(t, e, r, rt, path, e.tokReader)
	close(stop)
	<-done
	if n := got["GetSystemState"]; n != 0 {
		t.Errorf("the request is charged %d GetSystemState it did not run (%s)", n, describe(got))
	}
	if len(got) == 0 {
		t.Errorf("the request ran no statement the measurement saw; it reads nothing")
	}
}

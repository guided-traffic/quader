//go:build integration

package signatures

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_026_ATargetQueuedAgainForgetsItsFetch: the queue statement of the background fetch queues a target once and not again while
// it reads fetched; queued again (an npm tarball stored anew after an eviction) it is claimed whatever it reads and its fetch is forgotten,
// so that the gate waits for the new run; a target queued less than a day ago is not claimed twice (R-SIG-026, R-SIG-067, H-1201).
// Integration, about a second, no payload.
func TestR_SIG_026_ATargetQueuedAgainForgetsItsFetch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, testenv.PgDSN(t, e.st.Database()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	qs := q.New(conn)
	repo := e.st.Number(`SELECT id FROM repositories WHERE key = 'files-internal'`)
	const target = "left-pad@1.3.0"
	queue := func(again bool) bool {
		t.Helper()
		got, err := qs.SignatureFetchQueue(ctx, q.SignatureFetchQueueParams{
			RepoID: repo, Target: target, Format: "npm", Subject: make([]byte, 32), Again: again, RefreshAfterSeconds: 86400,
		})
		if err != nil {
			t.Fatal(err)
		}
		return len(got) == 1
	}
	fetchedAt := func() string {
		return e.st.Text(`SELECT COALESCE(fetched_at::text, 'none') FROM signature_fetches WHERE repo_id = $1 AND target = $2`, repo, target)
	}

	if !queue(false) {
		t.Fatal("a new target was not claimed")
	}
	if _, err := qs.SignatureFetchDone(ctx, q.SignatureFetchDoneParams{Fetched: true, RepoID: repo, Target: target}); err != nil {
		t.Fatal(err)
	}
	if queue(false) {
		t.Fatal("a fetched target was claimed again without being asked to")
	}
	if !queue(true) {
		t.Fatal("a target queued again was not claimed")
	}
	if got := fetchedAt(); got != "none" {
		t.Fatalf("fetched_at %s after the target was queued again, want it forgotten", got)
	}
	if queue(true) {
		t.Fatal("a target queued less than a day ago was claimed twice")
	}
}

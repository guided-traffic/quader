//go:build integration

package signatures

import (
	"bytes"
	"context"
	"log/slog"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/fetch"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_026_ATargetQueuedAgainForgetsItsFetch: the queue statement of the background fetch queues a target once and not again while
// it reads fetched; queued again (an npm tarball stored anew after an eviction) it is claimed whatever it reads and its fetch is forgotten,
// so that the gate waits for the new run; a target queued less than a day ago is not claimed twice (R-SIG-026, R-SIG-067).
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

// TestR_SIG_026_ATargetOfTheLongestPathIsQueued: a target of the bound, of characters that do not compress, is queued with its job, whose
// key holds it whole; one byte more writes no row and one line of the log, which names its length and never the target. Integration, area
// signatures, milliseconds, two rows.
func TestR_SIG_026_ATargetOfTheLongestPathIsQueued(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	e.st.Repository("fetch/files", "remote", "generic", "{}")
	repo := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'fetch' AND r.key = 'files'`)
	reg := jobs.NewRegistry()
	fetch.RegisterKind(reg, nil)
	var out bytes.Buffer
	qu := fetch.NewQueue(fetch.Options{
		DB: e.db, Jobs: jobs.NewQueue(jobs.QueueOptions{DB: e.db.Main(), Registry: reg}), Log: slog.New(slog.NewTextHandler(&out, nil)),
	})
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed text that does not compress
	longest := make([]byte, fetch.MaxTargetBytes)
	for i := range longest {
		longest[i] = chars[rnd.IntN(len(chars))]
	}
	for _, target := range []string{string(longest), string(longest) + "a"} {
		if err := qu.Enqueue(ctx, nil, repo, "generic", target, [32]byte{1}, false); err != nil {
			t.Fatalf("a target of %d bytes: %v", len(target), err)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_fetches f JOIN job j ON j.dedup_key = 'signature-fetch:' || f.repo_id || ':' || f.target
		WHERE f.repo_id = $1 AND f.target = $2`, repo, string(longest)); n != 1 {
		t.Errorf("%d rows with their job for the longest target, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_fetches WHERE repo_id = $1`, repo); n != 1 {
		t.Errorf("%d targets queued, want 1", n)
	}
	if line := out.String(); strings.Count(line, "\n") != 1 || !strings.Contains(line, "bytes=2121") || !strings.Contains(line, "format=generic") ||
		strings.Contains(line, string(longest[:32])) {
		t.Errorf("the log of a longer target: %q", line)
	}
}

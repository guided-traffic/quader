//go:build integration

package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/uploads"
)

// The cap on the open sessions of a principal on a repository is held by the insert itself (Q-STOR-176).
func TestR_STOR_011_AStartAboveTheCapIsRefusedByTheDatabase(t *testing.T) {
	w := newWorld(t)
	r := newReplica(t, w.e, w.p, func(c *config.Storage) { c.Uploads.MaxOpenSessions = 2 })
	ctx := context.Background()
	var first uploads.Session
	for i := range 2 {
		s, err := r.svc.Start(ctx, w.p.repo, w.sc, 0, 0)
		if err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		if i == 0 {
			first = s
		}
	}
	if _, err := r.svc.Start(ctx, w.p.repo, w.sc, 0, 0); kind(err) != errs.RateLimited {
		t.Fatalf("the third start: %v", err)
	}
	other := w.sc
	other.Principal = uuid.NewString()
	if _, err := r.svc.Start(ctx, w.p.repo, other, 0, 0); err != nil {
		t.Fatalf("another principal: %v", err)
	}
	anon := w.sc
	anon.Principal = uploads.AnonymousKey("192.0.2.1")
	for i := range 2 {
		if _, err := r.svc.Start(ctx, w.p.repo, anon, 0, 0); err != nil {
			t.Fatalf("anonymous start %d: %v", i, err)
		}
	}
	if _, err := r.svc.Start(ctx, w.p.repo, anon, 0, 0); kind(err) != errs.RateLimited {
		t.Fatalf("the third anonymous start: %v", err)
	}
	anon.Principal = uploads.AnonymousKey("192.0.2.2")
	if _, err := r.svc.Start(ctx, w.p.repo, anon, 0, 0); err != nil {
		t.Fatalf("an anonymous start from another address: %v", err)
	}
	if err := r.svc.Abort(ctx, first.ID, w.sc); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Start(ctx, w.p.repo, w.sc, 0, 0); err != nil {
		t.Fatalf("after an abort: %v", err)
	}
}

// Starts that race do not exceed the cap: the lock of the repository row makes them one after the other, and the count of the one behind
// sees the session of the one before.
func TestR_STOR_011_ConcurrentStartsNeverExceedTheCapOfOpenSessions(t *testing.T) {
	w := newWorld(t)
	const cap = 5
	r := newReplica(t, w.e, w.p, func(c *config.Storage) { c.Uploads.MaxOpenSessions = cap })
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make([]error, 30)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = r.svc.Start(ctx, w.p.repo, w.sc, 0, 0)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		switch {
		case err == nil:
			ok++
		case kind(err) != errs.RateLimited:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != cap {
		t.Fatalf("%d starts succeeded, want exactly %d", ok, cap)
	}
	if n := w.p.count(t, "upload_sessions WHERE state = 'open'"); n != cap {
		t.Fatalf("%d open rows", n)
	}
}

// The count of a start, the staged bytes of a principal (H-590) and the listing of the cleaning are served by their indexes at the
// size where it matters.
func TestR_STOR_011_TheCapCountAndTheCleaningListingUseTheirIndexes(t *testing.T) {
	w := newWorld(t)
	// a session stays on its connection (storage.md R-STOR-054), whose row it refers to
	w.p.exec(t, `INSERT INTO quader.storage_connections (id, bucket, prefix) VALUES ('default', 'blobs', 'quader') ON CONFLICT DO NOTHING`)
	w.p.exec(t, `INSERT INTO quader.upload_sessions (id, repo_id, addressed_repo_id, principal_id, hash_state, part_size, s3_upload_id, state, received, last_activity_at, connection_id)
		SELECT gen_random_uuid(), CASE WHEN g % 2 = 0 THEN $1::bigint ELSE $2::bigint END, $1::bigint,
		       CASE WHEN g % 7 = 0 THEN NULL ELSE ('00000000-0000-4000-8000-' || lpad((g % 400)::text, 12, '0'))::uuid END,
		       '\x00', 16777216, '', (ARRAY['open','completing','assembled','done','aborted'])[1 + g % 5], 1 + g % 3, now() - (g || ' seconds')::interval, 'default'
		FROM generate_series(1, 60000) g`, w.p.repo, w.p.other)
	w.p.exec(t, "ANALYZE quader.upload_sessions")
	plan := func(sql string, args ...any) string {
		t.Helper()
		rows, err := w.p.admin.Query(context.Background(), "EXPLAIN "+sql, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	const zero = `'00000000-0000-0000-0000-000000000000'::uuid`
	for name, principal := range map[string]string{"a principal": `'00000000-0000-4000-8000-000000000007'::uuid`, "none": `NULL::uuid`} {
		p := plan(`SELECT count(*) FROM quader.upload_sessions o WHERE o.repo_id = $1 AND COALESCE(o.principal_id, `+zero+`) = COALESCE(`+principal+`, `+zero+`)
			AND o.state IN ('open', 'completing', 'assembled')`, w.p.repo)
		if !strings.Contains(p, "upload_sessions_open_per_principal") {
			t.Errorf("the count for %s does not use its index:\n%s", name, p)
		}
		p = plan(`SELECT COALESCE(sum(received), 0) FROM quader.upload_sessions WHERE COALESCE(principal_id, ` + zero + `) = COALESCE(` + principal + `, ` + zero + `)
			AND state IN ('open', 'completing', 'assembled')`)
		if !strings.Contains(p, "upload_sessions_staged_per_principal") {
			t.Errorf("the staged bytes of %s do not use their index (H-590):\n%s", name, p)
		}
	}
	for _, state := range []string{"aborted", "done"} {
		p := plan(`SELECT id FROM quader.upload_sessions WHERE state = '` + state + `' AND NOT cleaned AND received > 0 ORDER BY last_activity_at LIMIT 200`)
		if !strings.Contains(p, "upload_sessions_cleanup") || strings.Contains(p, "Sort") {
			t.Errorf("the listing of the %s sessions does not read its index in order:\n%s", state, p)
		}
	}
}

// H-590: the bytes one principal stages are summed over its sessions on every repository and every replica, by the database; at the
// bound a start and a chunk answer 429 upload_staging_limit on any replica, while another principal goes on.
func TestR_STOR_011_TheStagedBytesOfAPrincipalAreBoundedAcrossRepositoriesAndReplicas(t *testing.T) {
	w := newWorld(t)
	bound := func(c *config.Storage) { c.Uploads.MaxStagedBytes = 2048 }
	a, b := newReplica(t, w.e, w.p, bound), newReplica(t, w.e, w.p, bound)
	ctx := context.Background()
	other := w.sc
	other.Addressed = w.p.other
	one, err := a.svc.Start(ctx, w.p.repo, w.sc, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.append(w.sc, one.ID, -1, random(1024)); err != nil {
		t.Fatal(err)
	}
	two, err := b.svc.Start(ctx, w.p.other, other, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.append(other, two.ID, -1, random(1024)); err != nil {
		t.Fatal(err)
	}
	staged := func(err error) bool {
		e, ok := errs.As(err)
		return ok && e.Kind == errs.RateLimited && e.Code == errs.CodeUploadStagingLimit
	}
	if _, err := b.svc.Start(ctx, w.p.repo, w.sc, 0, 0); !staged(err) {
		t.Fatalf("a start at the bound: %v", err)
	}
	if _, err := a.append(w.sc, one.ID, -1, random(16)); !staged(err) {
		t.Fatalf("a chunk at the bound: %v", err)
	}
	stranger := w.sc
	stranger.Principal = uuid.NewString()
	if _, err := a.svc.Start(ctx, w.p.repo, stranger, 0, 0); err != nil {
		t.Fatalf("another principal: %v", err)
	}
	if err := b.svc.Abort(ctx, two.ID, other); err != nil {
		t.Fatal(err)
	}
	if _, err := a.append(w.sc, one.ID, -1, random(16)); err != nil {
		t.Fatalf("a chunk once a session ended: %v", err)
	}
}

// Q-STOR-1420: the statement a start reads answers the bytes and the number of a principal's live sessions on every repository, a group's
// members each; an ended session and another principal's are not in it. Under 1 s; three sessions of a few bytes.
func TestR_STOR_011_TheSessionsOfAPrincipalAreCountedAcrossRepositories(t *testing.T) {
	w := newWorld(t)
	r := newReplica(t, w.e, w.p, func(*config.Storage) {})
	ctx := context.Background()
	held := func() q.UploadStagedBytesRow {
		t.Helper()
		w.p.exec(t, "SET search_path TO quader")
		row, err := q.New(w.p.admin).UploadStagedBytes(ctx, w.sc.Principal)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	member, other, stranger := w.sc, w.sc, w.sc
	member.Binding = "acme/tiny" + uploads.Unit + "g1" + uploads.Unit + "x1"
	second := member
	second.Binding = "acme/tiny" + uploads.Unit + "g1" + uploads.Unit + "x2"
	other.Addressed, stranger.Principal = w.p.other, uuid.NewString()
	var last uploads.Session
	for i, c := range []struct {
		repo int64
		sc   uploads.Scope
	}{{w.p.repo, stranger}, {w.p.repo, member}, {w.p.repo, second}, {w.p.other, other}} {
		s, err := r.svc.Start(ctx, c.repo, c.sc, 0, 0)
		if err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		if _, err := r.append(c.sc, s.ID, -1, random(5+i)); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
		last = s
	}
	if got := held(); got.Bytes != 6+7+8 || got.Sessions != 3 {
		t.Fatalf("the principal holds %+v, want 21 bytes in 3 sessions", got)
	}
	if err := r.svc.Abort(ctx, last.ID, other); err != nil {
		t.Fatal(err)
	}
	if got := held(); got.Bytes != 6+7 || got.Sessions != 2 {
		t.Fatalf("once a session ended the principal holds %+v, want 13 bytes in 2 sessions", got)
	}
}

// ADR-541: the sessions of one group (a Hugging Face Xet upload's xorbs) count once toward the cap, decided by the insert; a session that
// joins a live group starts at the cap, a new group or a plain session does not. A grouped session is found by its binding alone and read
// back from the bucket. About 1 s; blobs of 40 bytes.
func TestR_STOR_011_TheSessionsOfAGroupCountOnceTowardTheCap(t *testing.T) {
	w := newWorld(t)
	r := newReplica(t, w.e, w.p, func(c *config.Storage) { c.Uploads.MaxOpenSessions = 2 })
	ctx := context.Background()
	member := func(group, name string) uploads.Scope {
		sc := w.sc
		sc.Binding = "acme/tiny" + uploads.Unit + group + uploads.Unit + name
		return sc
	}
	var held uploads.Session
	data := random(40)
	for i, name := range []string{"x1", "x2", "x3"} {
		sc := member("g1", name)
		s, _, err := r.svc.Hold(ctx, w.p.repo, sc, sha256.Sum256(append([]byte(name), data...)), 40+int64(len(name)), 0)
		if err != nil {
			t.Fatalf("member %d of the group: %v", i, err)
		}
		held = s
	}
	if _, err := r.svc.Start(ctx, w.p.repo, w.sc, 0, 0); err != nil {
		t.Fatalf("a plain session beside the group: %v", err)
	}
	if _, err := r.svc.Start(ctx, w.p.repo, w.sc, 0, 0); kind(err) != errs.RateLimited {
		t.Fatalf("a plain session at the cap: %v", err)
	}
	if _, _, err := r.svc.Hold(ctx, w.p.repo, member("g2", "x1"), sha256.Sum256(data), 40, 0); kind(err) != errs.RateLimited {
		t.Fatalf("a new group at the cap: %v", err)
	}
	if _, _, err := r.svc.Hold(ctx, w.p.repo, member("g1", "x4"), sha256.Sum256(data), 40, 0); err != nil {
		t.Fatalf("a member joining its group at the cap: %v", err)
	}

	sc := member("g1", "x3")
	whole := append([]byte("x3"), data...)
	if _, err := r.svc.Assemble(ctx, held.ID, sc, 0, sha256.Sum256(whole), bytes.NewReader(whole), 0, 0); err != nil {
		t.Fatal(err)
	}
	found, ok, err := r.svc.FindBound(ctx, sc)
	if err != nil || !ok || found.ID != held.ID {
		t.Fatalf("FindBound: %+v %v %v", found, ok, err)
	}
	rc, err := r.svc.Read(ctx, found.ID, sc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, whole) {
		t.Fatalf("Read: %d bytes, %v", len(got), err)
	}
}

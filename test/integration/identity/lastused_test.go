//go:build integration

package identity

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_AUTH_031_LastUsedIsRecordedInBatches: a successful authentication records
// last_used_at and last_used_addr when the replica flushes its buffer, the
// filter lastUsedBefore finds only the tokens not used since, and a second use
// inside last_used_granularity does not change the row again.
func TestR_AUTH_031_LastUsedIsRecordedInBatches(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{tokens: func(c *config.AuthTokens) { c.LastUsedGranularity = time.Hour }})
	alice := a.user("alice")
	used, idle := a.pat(alice), a.pat(alice)
	ctx := context.Background()

	for i := 0; i < 2; i++ { // the second presentation answers from the cache and counts as well
		if _, err := a.bearer(used.Secret, "/api/v1/auth/whoami"); err != nil {
			t.Fatal(err)
		}
	}
	stale := func() map[string]bool {
		recs, err := a.tokens.List(ctx, token.ListFilter{OwnerID: alice.ID, LastUsedBefore: time.Now().Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, r := range recs {
			m[r.ID] = true
		}
		return m
	}
	if m := stale(); !m[used.Record.ID] || !m[idle.Record.ID] {
		t.Fatalf("before the flush neither token has a last use: %v", m)
	}
	if err := a.tokens.FlushLastUsed(ctx); err != nil {
		t.Fatal(err)
	}
	if m := stale(); m[used.Record.ID] || !m[idle.Record.ID] {
		t.Fatalf("after the flush only the unused token is stale: %v", m)
	}
	recs, err := a.tokens.List(ctx, token.ListFilter{OwnerID: alice.ID, State: "all"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if r.ID == used.Record.ID && (r.LastUsedAt == nil || time.Since(*r.LastUsedAt) > time.Minute) {
			t.Fatalf("lastUsedAt of the used token = %v", r.LastUsedAt)
		}
		if r.ID == idle.Record.ID && r.LastUsedAt != nil {
			t.Fatalf("lastUsedAt of the idle token = %v, want null", r.LastUsedAt)
		}
	}

	read := func() time.Time {
		var at time.Time
		if err := e.admin.QueryRow(ctx, `SELECT last_used_at FROM api_token WHERE id = $1::uuid`, used.Record.ID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	first := read()
	time.Sleep(20 * time.Millisecond)
	if _, err := a.bearer(used.Secret, "/api/v1/auth/whoami"); err != nil {
		t.Fatal(err)
	}
	if err := a.tokens.FlushLastUsed(ctx); err != nil {
		t.Fatal(err)
	}
	if second := read(); !second.Equal(first) {
		t.Fatalf("a use inside the granularity changed the row: %v -> %v", first, second)
	}
}

// TestR_AUTH_031_AReplicaWithAFastClockDoesNotFreezeTheColumn: the time written is the
// replica's wall clock, so one whose clock runs an hour ahead must not leave
// last_used_at in the future, where every later, correct use would look older than
// the granularity allows and be dropped.
func TestR_AUTH_031_AReplicaWithAFastClockDoesNotFreezeTheColumn(t *testing.T) {
	e := newEnv(t)
	fast := e.newReplica("fast", replicaOpts{now: func() time.Time { return time.Now().Add(time.Hour) }})
	pat := fast.pat(fast.user("alice"))
	ctx := context.Background()
	if _, err := fast.bearer(pat.Secret, "/api/v1/auth/whoami"); err != nil {
		t.Fatal(err)
	}
	if err := fast.tokens.FlushLastUsed(ctx); err != nil {
		t.Fatal(err)
	}
	var ahead bool
	if err := e.admin.QueryRow(ctx, `SELECT last_used_at > now() FROM api_token WHERE id = $1::uuid`, pat.Record.ID).Scan(&ahead); err != nil {
		t.Fatal(err)
	}
	if ahead {
		t.Fatal("last_used_at is in the future: the clamp to the database clock is missing")
	}
}

// TestR_AUTH_031_AFlushNeverWaitsForARowAnotherTransactionHolds: a transaction that holds a token's row while the replica flushes (the
// expiry notice's update, here left open) costs the flush that token's use, not a wait: the flush returns at once without an error,
// writes the other token's use and leaves the held row as it is (Q-ARCH-1329). Before, the flush waited out the database's lock timeout
// of 5 s and failed the replica's stop.
func TestR_AUTH_031_AFlushNeverWaitsForARowAnotherTransactionHolds(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{})
	alice := a.user("alice")
	held, free := a.pat(alice), a.pat(alice)
	ctx := context.Background()
	for _, p := range []string{held.Secret, free.Secret} {
		if _, err := a.bearer(p, "/api/v1/auth/whoami"); err != nil {
			t.Fatal(err)
		}
	}
	other := e.st.admin(t, e.db)
	tx, err := other.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE quader.api_token SET expiry_notified_at = now() WHERE id = $1::uuid`, held.Record.ID); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	if err := a.tokens.FlushLastUsed(ctx); err != nil {
		t.Fatalf("the flush failed after %s: %v", time.Since(start), err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the flush took %s: it waited for the held row", took)
	}
	used := func(id string) bool {
		var ok bool
		if err := e.admin.QueryRow(ctx, `SELECT last_used_at IS NOT NULL FROM api_token WHERE id = $1::uuid`, id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !used(free.Record.ID) {
		t.Error("the free token's use was not written")
	}
	if used(held.Record.ID) {
		t.Error("the held token's row was written past the other transaction's lock")
	}
}

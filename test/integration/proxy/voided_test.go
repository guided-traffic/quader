//go:build integration

package proxy

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_045_ADocumentStaysVoidedOnceTheInvalidationIsGone: what an invalidation covered is told from what is only past its period also
// after the task deleted the invalidation, whether the document had expired before it or not, and until the upstream confirms it. A document
// that was confirmed after the invalidation is current, and says that what was read of it before does not count. Integration, area proxy,
// under 1 s: four documents of 5 bytes.
func TestR_REPO_045_ADocumentStaysVoidedOnceTheInvalidationIsGone(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	r := e.newReplica("a", replicaOpts{invalidations: true})
	rem := e.remote("voided", up)
	ctx := context.Background()
	read := func(path string) {
		t.Helper()
		if s := r.metadata(rem, path); s.status != 200 {
			t.Fatalf("%s: %d %s", path, s.status, s.body)
		}
	}
	const live, old, renewed, later = "live/index", "old/index", "renewed/index", "later/index"
	paths := []string{live, old, renewed, later}
	for _, p := range paths {
		up.Set("/"+p, proxytest.Route{Body: []byte("names"), Type: "application/json"})
	}
	for _, p := range []string{live, old, renewed} {
		read(p)
	}
	e.exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 second' WHERE path = $1`, old)
	if _, err := r.invSvc.Invalidate(ctx, repository.Caller{}, rem.Repo, "", invalidation.ScopeAll); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the invalidation on the replica", slotsBound, func() bool { return r.inv.Len() == 1 })
	at := e.number(`SELECT (extract(epoch FROM created_at) * 1000000)::bigint FROM remote_cache_invalidations`)
	read(renewed) // before the task ran
	read(later)

	deleteInvalidations(t, r)
	states := func() map[string]proxy.DocumentState {
		t.Helper()
		st, err := r.engine.DocumentStates(ctx, rem, paths)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := states()
	for p, voided := range map[string]bool{live: true, old: true, renewed: false, later: false} {
		if s := st[p]; !s.Stored || s.Current == voided || s.Voided != voided || s.VoidedAt.UnixMicro() != at {
			t.Errorf("%s once the invalidation is gone: %+v, want voided %t, by the one of %s", p, s, voided, time.UnixMicro(at).UTC())
		}
	}
	read(live)
	if s := states()[live]; !s.Current || s.Voided || s.VoidedAt.UnixMicro() != at {
		t.Errorf("confirmed again: %+v, want it current with the time of the invalidation kept, %s", s, time.UnixMicro(at).UTC())
	}
}

// TestR_REPO_045_AnInvalidationCoversADeletedDocumentsMark: a document the upstream deleted is current until an invalidation is newer than
// its mark, told by the invalidation and by the entry once the task deleted it. The next 404 marks it anew, which is no second deletion: no
// other event, and a 404 without an invalidation in between leaves the time of the mark (R-REPO-029, Q-REPO-206360). The upstream's 200
// clears the mark. Integration, area proxy, under 1 s: one document of 5 bytes.
func TestR_REPO_045_AnInvalidationCoversADeletedDocumentsMark(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	r := e.newReplica("a", replicaOpts{invalidations: true})
	rem := e.remote("deleted", up, func(s *repository.RemoteSettings) { s.Cache.NotFoundTTLSeconds = 0 }) // every read asks
	ctx := context.Background()
	const path = "deleted/index"
	read := func() {
		t.Helper()
		if s := r.metadata(rem, path); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
	}
	state := func(when string, current bool) {
		t.Helper()
		st, err := r.engine.DocumentStates(ctx, rem, []string{path})
		if err != nil {
			t.Fatal(err)
		}
		if s := st[path]; !s.Stored || s.Current != current || s.Voided == current {
			t.Errorf("%s: %+v, want current %t and voided %t", when, s, current, !current)
		}
	}
	mark := func() int64 {
		return e.number(`SELECT COALESCE((extract(epoch FROM upstream_gone_at) * 1000000)::bigint, 0)::bigint FROM remote_cache_entries WHERE path = $1`, path)
	}
	invalidate := func() {
		t.Helper()
		if _, err := r.invSvc.Invalidate(ctx, repository.Caller{}, rem.Repo, "", invalidation.ScopeAll); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the invalidation on the replica", slotsBound, func() bool { return r.inv.Len() == 1 })
	}
	up.Set("/"+path, proxytest.Route{Body: []byte("names"), Type: "application/json"})
	read()
	up.Remove("/" + path)
	e.exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 second' WHERE path = $1`, path)
	read()
	first := mark()
	state("deleted", true)
	read()
	if at := mark(); first == 0 || at != first {
		t.Errorf("a second 404 moved the mark from %d to %d", first, at)
	}

	invalidate()
	state("deleted, then invalidated", false)
	read()
	state("the upstream still has none", true)
	if at := mark(); at <= first {
		t.Errorf("the 404 after the invalidation left the mark at %d", at)
	}
	deleteInvalidations(t, r)
	state("the invalidation before the mark is deleted", true)

	invalidate()
	deleteInvalidations(t, r)
	state("the invalidation after the mark is deleted", false)
	if n := len(r.rec.ofType(audit.EventProxyUpstreamGone)); n != 1 {
		t.Errorf("%d events of the deletion, want 1", n)
	}
	up.Set("/"+path, proxytest.Route{Body: []byte("names"), Type: "application/json"})
	read()
	state("the upstream has it again", true)
	if at := mark(); at != 0 {
		t.Errorf("the mark stayed: %d", at)
	}
}

// deleteInvalidations runs the task that folds the one invalidation there is into the entries and deletes it, as of the time it may.
func deleteInvalidations(t *testing.T, r *replica) {
	t.Helper()
	fold, err := invalidation.NewFolder(invalidation.FolderOptions{
		Runner: r.db, Notifier: r.changes, Log: quiet, Clock: func() time.Time { return time.Now().Add(invalidation.NegativeRetention + time.Second) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := fold.Fold(t.Context()); err != nil || res.DeletedRows != 1 {
		t.Fatalf("the task: %+v %v, want the row deleted", res, err)
	}
	waitFor(t, "the row to leave the replica", slotsBound, func() bool { return r.inv.Len() == 0 })
}

//go:build integration

package proxy

import (
	"context"
	"testing"
	"time"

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

	fold, err := invalidation.NewFolder(invalidation.FolderOptions{
		Runner: r.db, Notifier: r.changes, Log: quiet, Clock: func() time.Time { return time.Now().Add(invalidation.NegativeRetention + time.Second) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := fold.Fold(ctx); err != nil || res.DeletedRows != 1 {
		t.Fatalf("the task: %+v %v, want the row deleted", res, err)
	}
	waitFor(t, "the row to leave the replica", slotsBound, func() bool { return r.inv.Len() == 0 })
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

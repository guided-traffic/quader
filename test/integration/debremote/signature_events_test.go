//go:build integration

package debremote

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// events records the security events a replica's data port writes.
type events struct {
	audit.Nop
	mu  sync.Mutex
	got []audit.Event
}

func (e *events) Record(_ context.Context, ev audit.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.got = append(e.got, ev)
}

func (e *events) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.got)
}

// Two replicas that meet the same failed verification write its security event once an hour for the cluster, per repository and
// directory (H-738 closed, Q-DEB-146), and each counts every failure it meets. The data ports of two replicas run in process on one
// database; no replica process is started.
func TestR_DEB_020_TwoReplicasWriteTheEventOfAFailedVerificationOnce(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "debsigev"})
	st.Repository("deb-sig", "remote", "deb", "{}")
	repoID := st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = 'deb-sig'`, project)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	replica := func(name string) (*debdata.Store, *events, *int) {
		db, err := postgres.Open(ctx, st.DatabaseConfig(), name, meta.RoleWorker, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		rec := &events{}
		s, err := debdata.New(debdata.Options{DB: db, Recorder: rec})
		if err != nil {
			t.Fatal(err)
		}
		counted := new(int)
		s.BindSignatureCounter(func(string, string) { *counted++ })
		return s, rec, counted
	}
	a, aEvents, aCounted := replica("debsig-a")
	b, bEvents, bCounted := replica("debsig-b")

	a.SignatureFailed(ctx, repoID, project, "deb-sig", "dists/stable", "unknown_key")
	b.SignatureFailed(ctx, repoID, project, "deb-sig", "dists/stable", "unknown_key")
	if n := aEvents.count() + bEvents.count(); n != 1 {
		t.Fatalf("%d events of one directory from two replicas, want 1", n)
	}
	// Outside a request the actor is the remote class's jobs: an event without an actor would be refused by the writer.
	if ev := append(aEvents.got, bEvents.got...)[0]; ev.Actor.Kind != "system" || ev.Actor.Name != "deb-remote" {
		t.Errorf("the actor of a job's event = %+v", ev.Actor)
	}
	if *aCounted != 1 || *bCounted != 1 {
		t.Errorf("counted %d and %d, want every failure on each replica", *aCounted, *bCounted)
	}
	// Another directory has its own hour.
	b.SignatureFailed(ctx, repoID, project, "deb-sig", "dists/testing", "bad_signature")
	if bEvents.count() != 1 {
		t.Fatalf("the failure of another directory wrote %d events on b, want 1", bEvents.count())
	}
	// An hour after the claim, the replica that did not write it may: the claim is the cluster's, not the replica's.
	st.Exec(`UPDATE deb_remote_signature_events SET written_at = written_at - interval '61 minutes' WHERE repo_id = $1 AND dir = 'dists/stable'`, repoID)
	before := aEvents.count() + bEvents.count()
	b2, b2Events, _ := replica("debsig-b2")
	b2.SignatureFailed(ctx, repoID, project, "deb-sig", "dists/stable", "unknown_key")
	if b2Events.count() != 1 || aEvents.count()+bEvents.count() != before {
		t.Errorf("after the hour: %d events of a fresh replica, want 1", b2Events.count())
	}
	if n := st.Number(`SELECT count(*) FROM deb_remote_signature_events WHERE repo_id = $1`, repoID); n != 2 {
		t.Errorf("%d claims, want one per directory", n)
	}
}

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_API_087_TheJobWritesOnlyWhatMoved: a run of status-badges rewrites a kept address whose states moved, deletes one that names
// nothing public any more, writes nothing for an unchanged one and leaves one whose read failed as it is. Microseconds, four addresses.
func TestR_API_087_TheJobWritesOnlyWhatMoved(t *testing.T) {
	clean := []statusbadge.State{statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeCurrent})}
	found := []statusbadge.State{statusbadge.MalwareScan(statusbadge.Malware{State: "infected", Files: 1})}
	kept := []badgestore.Kept{
		{Key: badgestore.Key{RepoID: 1, Subject: "same"}, Fingerprint: badgestore.Fingerprint(clean)},
		{Key: badgestore.Key{RepoID: 1, Subject: "moved"}, Fingerprint: badgestore.Fingerprint(clean)},
		{Key: badgestore.Key{RepoID: 1, Subject: "gone"}, Fingerprint: badgestore.Fingerprint(clean)},
		{Key: badgestore.Key{RepoID: 1, Subject: "failed"}, Fingerprint: badgestore.Fingerprint(clean)},
	}
	now := map[string][]statusbadge.State{"same": clean, "moved": found, "gone": nil}
	changes, failures := badgeChanges(kept, func(k badgestore.Kept) ([]statusbadge.State, error) {
		if k.Subject == "failed" {
			return nil, errors.New("the read failed")
		}
		return now[k.Subject], nil
	})
	if len(failures) != 1 || len(changes) != 2 || changes[0].Key.Subject != "moved" || len(changes[0].States) != 1 ||
		changes[1].Key.Subject != "gone" || len(changes[1].States) != 0 {
		t.Fatalf("changes %+v, failures %v", changes, failures)
	}
}

// TestR_API_087_AReleaseThatDrawsAnotherPictureReplacesTheKeptOnes: a row whose states stand but whose pictures another drawing made, as
// after an upgrade to a release with a new look, is rewritten by the job's next run, and not a second time. Microseconds, one address.
func TestR_API_087_AReleaseThatDrawsAnotherPictureReplacesTheKeptOnes(t *testing.T) {
	states := []statusbadge.State{statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeCurrent})}
	read := func(badgestore.Kept) ([]statusbadge.State, error) { return states, nil }
	// What a row kept of its states says nothing of the drawing its pictures come from.
	said, err := json.Marshal(states)
	if err != nil {
		t.Fatal(err)
	}
	old := badgestore.Kept{Key: badgestore.Key{RepoID: 1, Subject: "kept"}, Fingerprint: string(said)}
	if changes, failures := badgeChanges([]badgestore.Kept{old}, read); len(failures) != 0 || len(changes) != 1 || len(changes[0].States) != 1 {
		t.Errorf("a row of another drawing stays: changes %+v, failures %v", changes, failures)
	}
	_, now := badgestore.Render(states)
	if changes, _ := badgeChanges([]badgestore.Kept{{Key: old.Key, Fingerprint: now}}, read); len(changes) != 0 {
		t.Errorf("a row of this drawing is written again: %+v", changes)
	}
}

// TestR_ARCH_005_AnAddressIsAStepOfTheBadgesRun: what the read of one address charges to the replica's memory is given back with its
// states, so that a run charges the address it reads and no sum of its addresses. Microseconds, no data.
func TestR_ARCH_005_AnAddressIsAStepOfTheBadgesRun(t *testing.T) {
	const page = 1 << 20
	readers := map[string]http.Handler{"default": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := workmem.Hold(r.Context(), page); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	})}
	job := &formattest.JobLedger{}
	for _, subject := range []string{"one", "two"} {
		k := badgestore.Kept{Key: badgestore.Key{Endpoint: "default", RepoID: 1, Subject: subject}, Project: "team", Repository: "images"}
		if _, err := liveBadge(job.In(t.Context()), readers, k); err != nil {
			t.Fatal(err)
		}
		if _, held := job.Now(); held != 0 {
			t.Errorf("the run holds %d bytes after the address %s, want none", held, subject)
		}
	}
	if job.Most != page {
		t.Errorf("the run held at most %d bytes, want one address's %d", job.Most, page)
	}
}

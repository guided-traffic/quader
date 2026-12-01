package app

import (
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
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

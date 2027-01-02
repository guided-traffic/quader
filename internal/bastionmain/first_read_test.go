package bastionmain

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/cache"
)

// TestR_BAS_133_AReplicaServesOnceItHasReadTheRegistrations: Start returns with the registrations read, so a disabled Bastion is disabled
// on the replica from its first request.
func TestR_BAS_133_AReplicaServesOnceItHasReadTheRegistrations(t *testing.T) {
	calls := 0
	s := newRegistrationSnapshot(func(context.Context) ([]SnapshotRow, error) {
		if calls++; calls < 2 {
			return nil, errors.New("the database does not answer")
		}
		return []SnapshotRow{{ID: "b1", Disabled: iface.DisableSoft}}, nil
	}, nil, nil)
	s.first = cache.FirstRead{Pause: time.Millisecond}
	if err := s.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	mode := s.Disabled("b1")
	if err := s.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if mode != iface.DisableSoft {
		t.Errorf("the replica started with the registration disabled %q", mode)
	}
}

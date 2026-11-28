package bastionmain

import (
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_BAS_138_OnlyAWrittenContactThatRaisesTheCountIsAJoin: the contact's row records bastion.deployments.changed only when it was
// written and raised the registration's live deployments above one; a repeat the statement skipped, a new replica of a live
// deployment, a replica that moved to another base URL alone and the only deployment's contact are none. The handshake's count is held to 1 to MaxDeployments. No I/O.
func TestR_BAS_138_OnlyAWrittenContactThatRaisesTheCountIsAJoin(t *testing.T) {
	for name, c := range map[string]struct {
		row  q.BastionContactUpsertRow
		want bool
	}{
		"a second deployment's first contact":       {q.BastionContactUpsertRow{Written: 1, DeploymentsBefore: 1, DeploymentsAfter: 2}, true},
		"a third deployment's first contact":        {q.BastionContactUpsertRow{Written: 1, DeploymentsBefore: 2, DeploymentsAfter: 3}, true},
		"the only deployment's first contact":       {q.BastionContactUpsertRow{Written: 1, DeploymentsBefore: 0, DeploymentsAfter: 1}, false},
		"a repeat the statement skipped":            {q.BastionContactUpsertRow{Written: 0, DeploymentsBefore: 1, DeploymentsAfter: 2}, false},
		"a new replica of a live deployment":        {q.BastionContactUpsertRow{Written: 1, DeploymentsBefore: 1, DeploymentsAfter: 1}, false},
		"a replica alone moved to another base URL": {q.BastionContactUpsertRow{Written: 1, DeploymentsBefore: 2, DeploymentsAfter: 2}, false},
	} {
		if got := deploymentJoined(c.row); got != c.want {
			t.Errorf("%s: joined %v, want %v", name, got, c.want)
		}
	}
	for n, want := range map[int64]int{0: 1, 1: 1, 3: 3, iface.MaxDeployments + 5: iface.MaxDeployments} {
		if got := boundDeployments(n); got != want {
			t.Errorf("boundDeployments(%d) = %d, want %d", n, got, want)
		}
	}
}

package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
)

// TestR_BAS_004_AReplicaWithoutIdentityBuildsNoBastionService: the registration service and the authenticator
// are built from the identity area and the database; a process that has neither (a worker, the shell profile)
// gets nil, which the management API answers with 503 and the recognition stage never calls.
func TestR_BAS_004_AReplicaWithoutIdentityBuildsNoBastionService(t *testing.T) {
	a := &App{parts: &wiring{}}
	if a.bastionRegistrations() != nil {
		t.Error("a registration service without a database")
	}
	if a.bastionAuthenticator() != nil {
		t.Error("an authenticator without a token service")
	}
}

// TestR_BAS_019_AClosedEndpointNamesNoConstantRoute: where the default endpoint admits no request without a credential, the handshake's
// table holds every format without its constant routes, and the table a forward is judged by keeps them.
func TestR_BAS_019_AClosedEndpointNamesNoConstantRoute(t *testing.T) {
	table := maintest.Formats()
	count := func(t iface.HandshakeFormats) (n int) {
		for _, f := range t {
			n += len(f.ConstantRoutes)
		}
		return n
	}
	named := count(table)
	open, closed := handshakeFormats(table, true), handshakeFormats(table, false)
	if named == 0 || count(open) != named || count(closed) != 0 || len(closed) != len(table) || closed[0].ConstantRoutes == nil || count(table) != named {
		t.Errorf("%d constant routes, %d on an open endpoint, %d on a closed one with %d of %d formats", named, count(open), count(closed), len(closed), len(table))
	}
}

//go:build integration

package debvirtual

import (
	"context"
	"errors"
	"strconv"
	"testing"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_025_TheVirtualBuildIsQueuedWithTheMembersGeneration: the build of every virtual repository that lists a local member is
// queued in the transaction that commits the member's new generation (Q-DEB-174, H-726): a transaction that rolls back queues none, one
// that commits queues it with the generation, so no crash between the two leaves a published generation without its virtual build.
// Integration tier, about 1 s, no package: the enqueue of a publication in a transaction of the test's own.
func TestR_DEB_025_TheVirtualBuildIsQueuedWithTheMembersGeneration(t *testing.T) {
	e := newEnv(t, options{})
	port, ok := e.r.App.FormatHost().FormatData(debformat.ID).(*debdata.Store)
	if !ok {
		t.Fatalf("the data port is %T", e.r.App.FormatHost().FormatData(debformat.ID))
	}
	ctx := context.Background()
	db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "debvirtual-enqueue", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	id := func(key string) int64 {
		return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
	}
	// A virtual repository and its member no build was queued for yet, written beside the service. A worker may run the build at once, so
	// the builds are counted in any state.
	const member, fresh = "deb-fresh", "apt-fresh"
	e.st.Repository(member, "local", "deb", `{"local":{"packageOwnership":"off"}}`)
	e.virtual(fresh, `{"deb":{"suites":["stable"],"components":["main"],"architectures":["amd64"]}}`, "", member)
	local, target := id(member), strconv.FormatInt(id(fresh), 10)
	queued := func() int64 {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND target_key = $2`, debdata.IndexJobKind, target)
	}
	if n := queued(); n != 0 {
		t.Fatalf("%d builds of %s before a publication", n, fresh)
	}

	rollback := errors.New("the generation is not committed")
	err = db.InTx(ctx, func(tx meta.Tx) error {
		if err := port.EnqueueMemberVirtuals(ctx, tx, local, 0); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("InTx = %v", err)
	}
	if n := queued(); n != 0 {
		t.Errorf("a rolled-back publication queued %d builds of %s", n, fresh)
	}

	if err := db.InTx(ctx, func(tx meta.Tx) error { return port.EnqueueMemberVirtuals(ctx, tx, local, 0) }); err != nil {
		t.Fatal(err)
	}
	if n := queued(); n != 1 {
		t.Errorf("a committed publication queued %d builds of %s, want 1", n, fresh)
	}
}

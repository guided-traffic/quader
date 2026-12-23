package retention

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
)

// Whoever may write to the target adds backups of a far future: they must not push a genuine one out of the policy, and nothing of
// the pool may go while Quader cannot tell what they name.
func TestR_BAK_034_AForgedBackupNeitherCountsNorEvictsAGenuineOne(t *testing.T) {
	e := newEnv(t, Policy{KeepLast: 2})
	key, trusted := fixture.SigningKey(t)
	theirs, _ := fixture.SigningKey(t)
	e.stage.Trusted = trusted
	for n := 1; n <= 3; n++ {
		e.put(t, fixture.Spec{ID: fixture.ID(n), Blobs: []string{fmt.Sprint("blob", n)}, SigningKey: key})
	}
	forged := []format.ID{"20990101T000000Z-aaaa", "20990102T000000Z-aaaa", "20990103T000000Z-aaaa"}
	e.put(t, fixture.Spec{ID: forged[0]})
	e.put(t, fixture.Spec{ID: forged[1], SigningKey: theirs})
	e.put(t, fixture.Spec{ID: forged[2], SigningKey: key})
	raw, _ := e.mem.Data(e.l.Manifest(forged[2]))
	e.mem.Set(e.l.Manifest(forged[2]), []byte(strings.Replace(string(raw), "inst-1", "inst-2", 1)))

	res := &backup.Result{BackupID: string(fixture.ID(3))}
	if err := e.stage.prune(context.Background(), &fakeFence{}, res, false); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res.BackupsDeleted) != fmt.Sprint([]string{string(fixture.ID(1))}) || len(res.Retained) != 2 {
		t.Fatalf("deleted %v, retained %d: the policy counts the signed backups alone", res.BackupsDeleted, len(res.Retained))
	}
	for _, id := range append(forged, fixture.ID(2), fixture.ID(3)) {
		if !e.has(e.l.Manifest(id)) {
			t.Errorf("backup %s is gone", id)
		}
	}
	if len(e.poolKeys()) != 3 || res.PoolSweptAt != nil {
		t.Errorf("the pool was swept beside backups nobody could read: %v", e.poolKeys())
	}
	var states []string
	for _, r := range res.Refused {
		states = append(states, r.BackupID+" "+string(r.Signature))
	}
	want := []string{string(forged[2]) + " invalid", string(forged[1]) + " unknown_key", string(forged[0]) + " unsigned"}
	if fmt.Sprint(states) != fmt.Sprint(want) {
		t.Errorf("refused = %v, want %v", states, want)
	}
	if res.Outcome != string(backup.StateCompletedWithWarning) || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], theirs.Public().ID()) {
		t.Errorf("outcome %s, warnings %v", res.Outcome, res.Warnings)
	}
}

func TestR_BAK_034_ARefusedBackupIsRemovedByHand(t *testing.T) {
	r := newRunEnv(t, Policy{KeepLast: 7})
	key, trusted := fixture.SigningKey(t)
	r.stage.Trusted = trusted
	r.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"x"}, SigningKey: key})
	r.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"y"}})
	// The genuine one is the last that counts, whatever else has a manifest.
	if _, err := r.runner.Delete(context.Background(), backup.DeleteOptions{ID: fixture.ID(1)}); backup.ExitCode(err) != backup.ExitUsage {
		t.Fatalf("the only signed backup: exit %d, %v", backup.ExitCode(err), err)
	}
	res, err := r.runner.Delete(context.Background(), backup.DeleteOptions{ID: fixture.ID(2)})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res.BackupsDeleted) != fmt.Sprint([]string{string(fixture.ID(2))}) || len(res.Refused) != 0 || res.PoolSweptAt == nil || len(r.poolKeys()) != 1 {
		t.Fatalf("result %+v, pool %v", res, r.poolKeys())
	}
	for _, k := range r.mem.Keys() {
		if strings.HasPrefix(k, r.l.Dir(fixture.ID(2))) {
			t.Errorf("%s is left", k)
		}
	}
	if fmt.Sprint(r.audit.deleted) != fmt.Sprint([]string{string(fixture.ID(2)) + ":manual"}) {
		t.Errorf("audit = %v", r.audit.deleted)
	}
	// An installation that forgot to trust its key sees no complete backup at all: a deletion there needs the flag, too.
	r.stage.Trusted = func() *format.TrustedKeys { _, other := fixture.SigningKey(t); return other }()
	if _, err := r.runner.Delete(context.Background(), backup.DeleteOptions{ID: fixture.ID(1)}); backup.ExitCode(err) != backup.ExitUsage || !strings.Contains(err.Error(), "--allow-last") {
		t.Fatalf("no trusted backup at all: exit %d, %v", backup.ExitCode(err), err)
	}
}

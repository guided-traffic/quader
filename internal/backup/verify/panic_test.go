package verify

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
	"github.com/guided-traffic/quader/internal/backup/runstoretest"
)

// R-ARCH-028, R-BAK-019: a panic in the check of a pool object ends the verification failed and is recorded so; a verification that did
// not check every object never reads clean. Unit tier, 0.01 s, three blobs of one byte.
func TestR_ARCH_028_APanicInAPoolCheckFailsTheVerification(t *testing.T) {
	e := newEnv(t)
	rec := &runstoretest.Verifications{}
	e.v.Record, e.v.NewID = rec, func() string { return "00000000-0000-7000-8000-000000000001" }
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a", "b", "c"}})
	e.v.Store = hookStore{Store: e.mem, head: func(key string) {
		if key == e.l.Pool(fixture.Digest("b")) {
			panic("a defect of the check")
		}
	}}
	_, err := e.verify(backup.VerifyOptions{Latest: true})
	if err == nil || !strings.Contains(err.Error(), "panic in ") || backup.ExitCode(err) != backup.ExitFailed {
		t.Fatalf("exit %d: %v, want a failed verification with the contained panic", backup.ExitCode(err), err)
	}
	if rows := rec.Rows(); len(rows) != 1 || rows[0].State != backup.StateFailed {
		t.Fatalf("rows = %+v, want one failed verification", rows)
	}
}

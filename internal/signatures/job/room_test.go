package job

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	qopenpgp "github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
	"github.com/guided-traffic/quader/internal/signatures/store"
)

// packages is a job with one check due per id: the header signature of an RPM package of a few hundred bytes, whose reader charges what
// it holds and gives nothing back (formats/rpm.md Q-RPM-207).
func packages(t *testing.T, f *fakeStore, ids ...int64) *work {
	t.Helper()
	k, _ := pkitest.ReleaseKey(t, "release", time.Now().Add(-time.Hour))
	var sig []byte
	pkg := rpmtest.BuildSigned(rpmtest.Spec{PayloadDigest: true, Payload: []byte("the payload")}, func(hdr []byte) []rpmtest.Entry {
		var err error
		if sig, err = qopenpgp.DetachSignBinary(hdr, []*qopenpgp.Key{k}, time.Now().Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		return []rpmtest.Entry{rpmtest.Bin(268, sig)}
	})
	blobs := pkitest.NewBlobs()
	d := blobs.Put(pkg)
	for _, id := range ids {
		c := due(id, 1, t0)
		c.Object = signatures.Object{Scheme: signatures.SchemeOpenPGP, Size: int64(len(sig)), Raw: sig}
		c.Signature.Subject, c.Signature.ContentBlob, c.Signature.ContentLocator = d, d, "rpm-header"
		f.queue = append(f.queue, c)
	}
	j := newJob(t, f, Options{Concurrency: 1, Blobs: blobs})
	return &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
}

// R-ARCH-005 (Q-ARCH-179560): each check of a run is a step of it: what its reader charged to the run's ticket is given back when the
// check ends, so a run over many packages holds one check's memory. Unit tier, milliseconds, three packages of a few hundred bytes.
func TestR_ARCH_005_ARunOfChecksHoldsOneChecksMemory(t *testing.T) {
	f, ledger := newFake(), &formattest.JobLedger{}
	w := packages(t, f, 1, 2, 3)
	var held []int64
	w.j.fetch = func(ctx context.Context, limit int, inFlight []int64) ([]store.Check, error) {
		held = append(held, ledger.Held)
		return f.DueChecks(ctx, limit, inFlight)
	}
	n, _, err := w.loop(ledger.In(t.Context()), time.Time{})
	if err != nil || n != 3 || len(f.results) != 3 || ledger.Charged == 0 {
		t.Fatalf("%d checks, %v, results %v, %d bytes charged; want three verdicts and their charges", n, err, f.results, ledger.Charged)
	}
	if want := []int64{0, 0, 0, 0}; !slices.Equal(held, want) || ledger.Most*3 != ledger.Charged {
		t.Errorf("held before and after each check %v, at most %d of %d charged; want nothing and a third", held, ledger.Most, ledger.Charged)
	}
}

// R-SIG-011: a check that found no room in the replica's memory says nothing of the signature: it spends no attempt, the last one
// included, stays pending and is due again after the back-off. Unit tier, milliseconds, a package of a few hundred bytes.
func TestR_SIG_011_ACheckWithoutRoomSpendsNoAttempt(t *testing.T) {
	f, full := newFake(), &formattest.WorkLedger{Refuse: true}
	w := packages(t, f, 1, 2)
	f.queue[1].Signature.Attempts = w.j.o.MaxAttempts - 1
	if n, _, err := w.loop(full.In(t.Context()), time.Time{}); err != nil || n != 2 || full.Refused != 2 {
		t.Fatalf("%d checks, %v, %d refused; want two checks without room", n, err, full.Refused)
	}
	want := []store.Deferral{
		{ID: 1, NotBefore: t0.Add(Backoff(1)), Due: true, State: signatures.StatePending},
		{ID: 2, NotBefore: t0.Add(Backoff(w.j.o.MaxAttempts)), Due: true, State: signatures.StatePending},
	}
	if !slices.Equal(f.defers, want) {
		t.Errorf("deferred %+v, want %+v", f.defers, want)
	}
}

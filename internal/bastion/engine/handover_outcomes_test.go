package engine

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_075_TheReplicaKeepsEachConnectionsLastHandover: the account the replica's status reports (H-1480) is empty before a
// handover, holds a read's time for its connection, and for each outcome that is not a read the outcome, its time, the store's
// status where it answered one and the reason: a 403 of the store (fallback), a read cut after 128 KiB (continued), bytes that are
// not the blob (refused). A failure leaves the connection's last read, and one connection's failure leaves another's state. Blobs of
// 8 to 192 KiB.
func TestR_BAS_075_TheReplicaKeepsEachConnectionsLastHandover(t *testing.T) {
	x := newHandoverRig(t, options{})
	x.e.handoverCooldown = time.Second
	outcomes := x.client.Outcomes()
	if got := outcomes.States(); len(got) != 0 {
		t.Fatalf("before any handover: %+v", got)
	}
	state := func(connection string) iface.HandoverState {
		t.Helper()
		for _, s := range outcomes.States() {
			if s.Connection == connection {
				return s
			}
		}
		t.Fatalf("no state of %q in %+v", connection, outcomes.States())
		return iface.HandoverState{}
	}
	valid := func() {
		t.Helper()
		if err := (iface.ReplicaStatus{Handovers: outcomes.States()}).Validate(); err != nil {
			t.Fatalf("the status the account gives: %v", err)
		}
	}

	// A read of the connection default.
	small := payload(8 << 10)
	x.hand(t, hoTgz, small, false)
	if w := x.get(hoTgz, "Authorization", bearer(x.full)); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), small) {
		t.Fatalf("the read: %d", w.Code)
	}
	read := state("default")
	if read.LastRead == nil || read.Failure != nil {
		t.Fatalf("after a read: %+v", read)
	}
	valid()

	// A 403 of the store on the connection archive: fallback with the store's status.
	x.mutate = func(h *iface.Handover) { h.Connection = "archive" }
	x.store.SetStatus(x.hand(t, hoTgz2, payload(16<<10), false), http.StatusForbidden)
	x.get(hoTgz2, "Authorization", bearer(x.full))
	archive := state("archive")
	if f := archive.Failure; archive.LastRead != nil || f == nil || f.Outcome != iface.HandoverFallback || f.Status == nil || *f.Status != http.StatusForbidden ||
		f.Reason != "the store answered 403" || f.At.IsZero() {
		t.Fatalf("after a 403: %+v %+v", archive, archive.Failure)
	}
	if s := state("default"); s.Failure != nil || s.LastRead == nil || !s.LastRead.Equal(*read.LastRead) {
		t.Fatalf("archive's failure changed default: %+v", s)
	}
	valid()

	// A read of default cut after 128 KiB: continued, no status, the reason names where it broke off; the last read stays.
	x.clock.advance(time.Second) // the cooldown of the 403
	x.mutate = nil
	big := payload(192 << 10)
	x.store.CutAfter(x.hand(t, hoTgz3, big, false), 128<<10)
	if w := x.get(hoTgz3, "Authorization", bearer(x.full)); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), big) {
		t.Fatalf("the continued fill: %d", w.Code)
	}
	cut := state("default")
	if f := cut.Failure; f == nil || f.Outcome != iface.HandoverContinued || f.Status != nil ||
		!strings.HasPrefix(f.Reason, "the read broke off after 131072 of 196608 bytes") || cut.LastRead == nil || !cut.LastRead.Equal(*read.LastRead) {
		t.Fatalf("after a cut: %+v %+v", cut, cut.Failure)
	}
	valid()

	// Bytes that are not the blob: refused.
	blob := payload(96 << 10)
	obj := x.hand(t, hoTgz4, blob, false)
	bad := append([]byte(nil), blob...)
	bad[len(bad)-1] ^= 0xff
	x.store.Put(obj, bad)
	_, done := serveAsync(x.harness, hoTgz4, "Authorization", bearer(x.full))
	if !waitDone(t, done) {
		t.Fatal("the caller of a fill whose digest failed was not cut")
	}
	eventuallyTrue(t, hoBound, "the refusal", func() bool {
		f := state("default").Failure
		return f != nil && f.Outcome == iface.HandoverRefused
	})
	if f := state("default").Failure; f.Status != nil || f.Reason == "" {
		t.Fatalf("the refusal: %+v", f)
	}
	valid()
}

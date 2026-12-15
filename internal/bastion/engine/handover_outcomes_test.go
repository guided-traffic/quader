package engine

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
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

// TestR_BAS_075_AHandoverWhoseRequestEndedBeforeItsReadCountsAbandoned: a client that goes away as the handover arrives, before the fill
// takes the request (Q-BAS-573's window, here as the main installation's answer is returned), leaves a handover nobody reads. It counts
// abandoned (Q-BAS-583) and no other outcome, enters no connection's account, opens no read of the store, keeps nothing, and destroys the
// handed data key; the next request is a handover read as any. An encrypted blob of 64 KiB.
func TestR_BAS_075_AHandoverWhoseRequestEndedBeforeItsReadCountsAbandoned(t *testing.T) {
	x := newHandoverRig(t, options{})
	blob := payload(64 << 10)
	x.hand(t, hoTgz, blob, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	via := x.main.doFn
	var once sync.Once
	x.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := via(f)
		if err == nil && r.Handover != nil {
			once.Do(cancel) // the client goes away as the handover arrives
		}
		return r, err
	}
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+hoTgz, nil).WithContext(ctx)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(x.full))
	x.e.ServeHTTP(httptest.NewRecorder(), req)

	if x.answers.Load() != 1 || x.handovers(metrics.HandoverAbandoned) != 1 {
		t.Fatalf("handovers answered %d, abandoned %v", x.answers.Load(), x.handovers(metrics.HandoverAbandoned))
	}
	for _, o := range []string{metrics.HandoverRead, metrics.HandoverFallback, metrics.HandoverContinued, metrics.HandoverRefused} {
		if n := x.handovers(o); n != 0 {
			t.Errorf("%s counted %v for a handover nobody read", o, n)
		}
	}
	if got := x.client.Outcomes().States(); len(got) != 0 {
		t.Fatalf("the connections' account holds %+v", got)
	}
	if n := len(x.store.Requests()); n != 0 {
		t.Fatalf("the store was asked %d times", n)
	}
	if x.cache.entryCount() != 0 || x.keysLeft() != 0 || x.closed.Load() != 1 {
		t.Fatalf("entries %d, keys left %d, bodies closed %d", x.cache.entryCount(), x.keysLeft(), x.closed.Load())
	}

	x.main.doFn = via
	if w := x.get(hoTgz, "Authorization", bearer(x.full)); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), blob) {
		t.Fatalf("the next request: %d, %d bytes", w.Code, w.Body.Len())
	}
	if x.handovers(metrics.HandoverRead) != 1 || x.handovers(metrics.HandoverAbandoned) != 1 {
		t.Fatalf("read %v, abandoned %v", x.handovers(metrics.HandoverRead), x.handovers(metrics.HandoverAbandoned))
	}
}

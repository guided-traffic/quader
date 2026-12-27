package proxy

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// A caller's share of the replica's spool (storage.md R-STOR-004, H-14) at the remote engine: files of 256 KiB, a spool of 1 MiB, so one
// caller's share holds two of them.

func newShareWorld(t *testing.T) *arrivingWorld {
	t.Helper()
	w := newArrivingWorld(t)
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 4 * arrivingSize, MaxPrincipalPercent: 50, MemoryThreshold: 4 << 10})
	if err != nil {
		t.Fatal(err)
	}
	w.items.spool = sp
	return w
}

// by makes the request the caller's, for path.
func by(caller, path string) func(*Request) {
	return func(rq *Request) { rq.Path, rq.Caller.SpoolKey = path, caller }
}

// shareRefusal checks that the request was refused for its caller's share, before a byte or a status line.
func shareRefusal(t *testing.T, r request) {
	t.Helper()
	out := within(t, "the refusal", 5*time.Second, r.done)
	ee, ok := errs.As(out.err)
	if !ok || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter <= 0 ||
		!strings.HasPrefix(ee.Detail, "The files you are fetching and uploading hold your share of this replica's spool") || !strings.Contains(ee.Detail, "storage.spool.max_principal_percent") {
		t.Fatalf("the fetch beyond the share ended %+v, want a 503 with Retry-After that names the share", out)
	}
	if status, _ := r.has(); status != 0 || r.header.Get("Content-Length") != "" {
		t.Fatalf("the refusal follows a status line %d and the headers %v", status, r.header)
	}
	if f := Describe(context.Background(), ee); f.Side != remotecuration.SideQuader {
		t.Fatalf("the refusal is described as %+v, want Quader's own", f)
	}
}

func TestR_STOR_004_AFetchBeyondItsCallersShareOfTheSpoolIsRefused(t *testing.T) {
	w := newShareWorld(t)
	answers := make(chan struct{})
	w.asked = func(path string) {
		if strings.HasSuffix(path, "/c.bin") {
			<-answers
		}
	}
	// The first is led and read by the same caller, who pays for it once.
	first, second := w.get(by("alice", "pkg/a.bin"), "Range", "bytes=0-"), w.get(by("alice", "pkg/b.bin"))
	first.holds(t, "the first", arrivingHalf)
	waitFor(t, func() bool { return w.items.spool.Reserved() == 2*arrivingSize })

	third := w.get(by("alice", "pkg/c.bin"))
	waitFor(t, func() bool { return w.flightOf("pkg/c.bin") != nil })
	joined := w.get(by("bob", "pkg/c.bin"))
	waitFor(t, func() bool { return w.flightOf("pkg/c.bin").joined.Load() == 1 })
	close(answers)
	shareRefusal(t, third)
	waitFor(t, func() bool { return w.items.spool.Reserved() == 3*arrivingSize }) // bob, who had joined, fetches it on his own share

	close(w.rest)
	close(w.items.gate)
	w.whole(t, "the first", first, 206, 0, arrivingSize)
	w.whole(t, "the second", second, 200, 0, arrivingSize)
	w.whole(t, "bob", joined, 200, 0, arrivingSize)
	w.idle(t)
	w.whole(t, "the third, asked again", w.get(by("alice", "pkg/d.bin")), 200, 0, arrivingSize)
	w.idle(t)
}

func TestR_STOR_004_AReaderBeyondItsShareOfTheSpoolWaitsForTheStoredFile(t *testing.T) {
	w := newShareWorld(t)
	first := w.get(by("alice", "pkg/b.bin"))
	waitFor(t, func() bool { return w.items.spool.Reserved() == arrivingSize })
	leader := w.get(by("bob", "pkg/a.bin"))
	waitFor(t, func() bool { return w.items.spool.Reserved() == 2*arrivingSize })
	sharing := w.get(by("alice", "pkg/a.bin"))
	sharing.holds(t, "a reader within its share", arrivingHalf)
	third := w.get(by("carol", "pkg/c.bin"))
	waitFor(t, func() bool { return w.items.spool.Reserved() == 3*arrivingSize })
	beyond := w.get(by("alice", "pkg/c.bin"))
	waitFor(t, func() bool { return w.flightOf("pkg/c.bin").joined.Load() == 1 })

	close(w.rest)
	for range 3 {
		within(t, "the commit", 3*time.Second, w.items.committing)
	}
	sharing.holds(t, "a reader within its share", early)
	if status, n := beyond.has(); status != 0 || n != 0 {
		t.Fatalf("the reader beyond its share was answered %d with %d bytes before the file is stored", status, n)
	}
	close(w.items.gate)
	for what, r := range map[string]request{"alice's fetch": first, "bob's fetch": leader, "carol's fetch": third, "the reader within its share": sharing, "the reader beyond its share": beyond} {
		w.whole(t, what, r, 200, 0, arrivingSize)
	}
	if *sharing.fromStore || !*beyond.fromStore {
		t.Fatalf("from the store: the reader within its share %v, the one beyond it %v; want false and true", *sharing.fromStore, *beyond.fromStore)
	}
	w.idle(t)
}

// A background request's fetch counts on nobody, whoever its caller facts name.
func TestR_STOR_004_ABackgroundFetchCountsOnNoCallersShare(t *testing.T) {
	rq := Request{Caller: CallerFacts{SpoolKey: "alice"}}
	if rq.spoolKey() != "alice" {
		t.Fatalf("a client's fetch counts on %q", rq.spoolKey())
	}
	if rq.Priority = PriorityBackground; rq.spoolKey() != "" {
		t.Fatalf("a background fetch counts on %q", rq.spoolKey())
	}
}

// A document's refresh that a share of its caller's refuses, of the spool or of the fetch slots, is answered as a failed one: with the
// stored copy where it may be served, else with the refusal, which is no result of the flight's other requests.
func TestR_STOR_004_ADocumentRefusedForTheShareIsAnsweredFromItsStoredCopy(t *testing.T) {
	w := newShareWorld(t)
	for _, cause := range []error{blob.ErrSpoolShare, &slotRefusal{bound: boundCaller}} {
		st := &reqState{}
		f := &fetcher{e: w.e, rq: Request{Remote: w.rem, Kind: Metadata}, st: st}
		refused := errs.E(errs.Unavailable, errs.CodeUnavailable, "", errs.WithCause(cause))
		res := f.shareHeld(refused)
		if errors.Is(refused, blob.ErrSpoolShare) {
			res = f.bodyFailure(context.Background(), refused, nil)
		}
		if res.err != nil || !errors.Is(res.own, cause) || res.usable() {
			t.Fatalf("the result of the flight is %+v, want an outcome of its leader's own", res)
		}
		held := heldCopy{found: true, en: entry{ValidatedAt: time.Now(), TTL: time.Minute}, doc: func(cs CacheStatus) *Document { return &Document{Status: cs} }}
		d, err := w.e.metadataAnswer(context.Background(), f.rq, st, held, res, endDone)
		if err != nil || !d.Status.Stale {
			t.Fatalf("with a stored copy: %+v, %v", d, err)
		}
		if _, err = w.e.metadataAnswer(context.Background(), f.rq, st, heldCopy{}, res, endDone); !errors.Is(err, cause) {
			t.Fatalf("without a stored copy: %v, want the refusal", err)
		}
		// A request a fill hook made for the leader that met the share refuses no bytes: no failed download, nothing remembered.
		if res := f.refuse(context.Background(), refused, [32]byte{1}, 200); res.err != nil || !errors.Is(res.own, cause) {
			t.Fatalf("the refusal of a nested request: %+v, want the leader's own", res)
		}
	}
}

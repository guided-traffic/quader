package proxy

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/uploads"
)

// The part a staged fill holds in the spool, on its caller's share (storage.md R-STOR-004), and the wait for a cut fill's stage, which
// holds no fetch slot (R-STOR-118). The window world without a window: files of 256 KiB in parts of 64 KiB, about 0.1 s in all.

const stagedTestPart = 64 << 10

// newPartsWorld is a window world whose callers' share of the spool is two parts, and the count of the fills that began to read a body.
func newPartsWorld(t *testing.T, window int64) (*arrivingWorld, *atomic.Int64) {
	t.Helper()
	w := newWindowWorld(t, window, nil)
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 4 * stagedTestPart, MaxPrincipalPercent: 50, MemoryThreshold: 4 << 10})
	if err != nil {
		t.Fatal(err)
	}
	w.items.spool, w.e.o.Spool = sp, sp
	began, stage := new(atomic.Int64), w.e.stageFill
	w.e.stageFill = func(ctx context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error) {
		began.Add(1)
		return stage(ctx, body, o)
	}
	return w, began
}

// owes says whether caller holds anything on its share of the spool: one that holds nothing is admitted for a body of any size.
func (w *arrivingWorld) owes(caller string) bool {
	h, err := w.items.spool.HoldPart(w.items.spool.Share()+1, caller)
	h.Release()
	return err != nil
}

func TestR_STOR_004_AStagedFillHoldsOnePartOnItsCallersShareFromStartToEnd(t *testing.T) {
	t.Run("R-STOR-004 the fill beyond the share is refused before a byte of its body, another caller's is not", func(t *testing.T) {
		w, began := newPartsWorld(t, 0)
		first, second := w.get(by("alice", "pkg/a.bin")), w.get(by("alice", "pkg/b.bin"))
		waitFor(t, func() bool { return began.Load() == 2 })
		shareRefusal(t, w.get(by("alice", "pkg/c.bin")))
		if began.Load() != 2 {
			t.Fatal("the body of the refused fill was read")
		}
		other := w.get(by("bob", "pkg/d.bin"))
		waitFor(t, func() bool { return began.Load() == 3 })
		close(w.rest)
		close(w.items.gate)
		for _, r := range []request{first, second, other} {
			w.whole(t, "a fill within the share", r, 200, 0, arrivingSize)
		}
		if w.owes("alice") || w.owes("bob") {
			t.Fatal("a caller whose fills have ended holds a part of the spool")
		}
	})
	t.Run("R-STOR-004 the part is given back by a fill that fails, one that panics and one the upstream cut", func(t *testing.T) {
		w, _ := newPartsWorld(t, 0)
		staged := w.e.stageFill
		for name, end := range map[string]func() (stagedFill, error){
			"fails":  func() (stagedFill, error) { return nil, io.ErrUnexpectedEOF },
			"panics": func() (stagedFill, error) { panic("the store") },
		} {
			var held atomic.Bool
			w.e.stageFill = func(context.Context, io.Reader, uploads.FillOptions) (stagedFill, error) {
				held.Store(w.owes("alice"))
				return end()
			}
			out := within(t, name, 5*time.Second, w.get(by("alice", "pkg/"+name+".bin")).done)
			if (out.err == nil && !out.cut) || !held.Load() || w.owes("alice") {
				t.Errorf("a fill that %s: %v, held a part %v, holds one afterwards %v", name, out, held.Load(), w.owes("alice"))
			}
		}
		w.e.stageFill = staged
		w.answers = func(rw http.ResponseWriter, _ *http.Request) {
			rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize))
			_, _ = rw.Write(w.body[:arrivingHalf])
			rw.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		if out := within(t, "the cut", 5*time.Second, w.get(by("alice", "pkg/cut.bin")).done); (out.err == nil && !out.cut) || w.owes("alice") {
			t.Errorf("a fill the upstream cut: %v, holds a part afterwards %v", out, w.owes("alice"))
		}
	})
	t.Run("R-STOR-004 a caller that holds nothing gets a file whose part is larger than its share", func(t *testing.T) {
		w, _ := newPartsWorld(t, 0)
		w.e.o.Stager = windowStager{partStager{part: 3 * stagedTestPart}, nil}
		close(w.rest)
		close(w.items.gate)
		w.whole(t, "the file", w.get(by("alice", "pkg/a.bin")), 200, 0, arrivingSize)
	})
	t.Run("R-STOR-004 a caller's window gives way to the part of its next fill, and its own part does not cost it the window", func(t *testing.T) {
		w, began := newPartsWorld(t, stagedTestPart+1<<10)
		part := []string{"Range", "bytes=100000-100999"} // the leader of a part waits for nobody's place in the window
		first := w.get(by("alice", "pkg/a.bin"), part...)
		w.whole(t, "a part of the first", first, 206, 100000, 101000)
		second := w.get(by("alice", "pkg/b.bin"))
		waitFor(t, func() bool { return began.Load() == 2 })
		close(w.rest)
		close(w.items.gate)
		w.whole(t, "the second", second, 200, 0, arrivingSize)
		waitFor(t, func() bool { return !w.owes("alice") })
		w.idle(t)
	})
}

// A fill of unknown length counts its first part as a spooled body does, and one part from the second on, which no share refuses.
func TestR_STOR_004_AFillOfUnknownLengthHoldsAPartOnceItsSecondBegins(t *testing.T) {
	w, _ := newPartsWorld(t, 0)
	w.answers = func(rw http.ResponseWriter, _ *http.Request) {
		rw.(http.Flusher).Flush()
		_, _ = rw.Write(w.body)
	}
	other, err := w.items.spool.HoldPart(2*stagedTestPart, "alice") // its share is full
	if err != nil {
		t.Fatal(err)
	}
	staged := w.e.stageFill
	var before, after bool
	w.e.stageFill = func(ctx context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error) {
		other.Release()
		before = w.owes("alice")
		other, _ = w.items.spool.HoldPart(2*stagedTestPart, "alice")
		for _, n := range []int64{2, 3} {
			if err := o.Room(n * stagedTestPart); err != nil {
				return nil, err
			}
		}
		other.Release()
		after = w.owes("alice")
		return staged(ctx, body, o)
	}
	close(w.items.gate)
	w.whole(t, "the file", w.get(by("alice", "pkg/a.bin")), 200, 0, arrivingSize)
	if before || !after || w.owes("alice") {
		t.Fatalf("a part is held before the second begins %v, from then on %v, after the end %v; want false, true, false", before, after, w.owes("alice"))
	}
}

// The part of a background fill is nobody's.
func TestR_STOR_004_ThePartOfABackgroundFillCountsOnNobody(t *testing.T) {
	w, _ := newPartsWorld(t, 0)
	f := boundFetcher(w.e, "alice", true)
	f.rq.Caller.SpoolKey = "alice"
	f.inStagedRoom(context.Background(), arrivingSize, func() flightResult {
		if w.owes("alice") {
			t.Error("a background fill counts on the caller it was started by")
		}
		return flightResult{}
	})
}

// waitingStager has a stage of pkg/a.bin whose claim runs until free is closed, and none of any other path.
type waitingStager struct {
	windowStager
	asked atomic.Int64
	free  chan struct{}
}

func (s *waitingStager) FindStages(_ context.Context, _ int64, path string) ([]uploads.Stage, error) {
	if path != "pkg/a.bin" {
		return nil, nil
	}
	s.asked.Add(1)
	st := *s.stage
	select {
	case <-s.free:
	default:
		st.Claimed = time.Millisecond
	}
	return []uploads.Stage{st}, nil
}

func TestR_STOR_118_AFetchThatWaitsForAStagesClaimHoldsNoSlot(t *testing.T) {
	const staged = 64 << 10
	stage := &uploads.Stage{Received: staged, Facts: uploads.StageFacts{ETag: `"v1"`, Length: arrivingSize}}
	w := newWindowWorld(t, 0, stage)
	w.rem.Settings.Limits.MaxConcurrentFetches = 1
	u, err := url.Parse(w.rem.Settings.URL + "pkg/a.bin")
	if err != nil {
		t.Fatal(err)
	}
	stage.Facts.Source = sourceKey(w.rem.Settings, u)
	s := &waitingStager{windowStager: windowStager{partStager{part: staged}, stage}, free: make(chan struct{})}
	w.e.o.Stager = s
	var ranges atomic.Pointer[string]
	w.answers = func(rw http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/a.bin") {
			http.Error(rw, "", http.StatusNotFound)
			return
		}
		got := r.Header.Get("Range")
		ranges.Store(&got)
		rw.Header().Set("ETag", `"v1"`)
		rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize-staged))
		rw.Header().Set("Content-Range", "bytes "+strconv.Itoa(staged)+"-"+strconv.Itoa(arrivingSize-1)+"/"+strconv.Itoa(arrivingSize))
		rw.WriteHeader(http.StatusPartialContent)
		_, _ = rw.Write(w.body[staged:])
	}
	close(w.items.gate)

	waits := w.get(by("alice", "pkg/a.bin"))
	waitFor(t, func() bool { return s.asked.Load() > 1 })
	other := within(t, "another file of the remote", 3*time.Second, w.get(by("bob", "pkg/b.bin")).done)
	if ee, ok := errs.As(other.err); !ok || ee.Status() != http.StatusNotFound {
		t.Fatalf("another file of the remote, whose one slot nothing should hold: %v, want the upstream's 404", other)
	}
	if ranges.Load() != nil {
		t.Fatal("the upstream was asked before the claim ran out")
	}
	close(s.free)
	w.whole(t, "the file whose stage was waited for", waits, 200, 0, arrivingSize)
	if got := ranges.Load(); got == nil || *got != "bytes=65536-" {
		t.Fatalf("the upstream was asked for %v, want the rest behind the stage", got)
	}

	// A client that leaves while its fetch waits ends it: nothing is sent, and the flight is over.
	s.free = make(chan struct{})
	asked := s.asked.Load()
	ctx, leave := context.WithCancel(context.Background())
	ranges.Store(nil)
	gone := w.ask(ctx, &taker{}, by("alice", "pkg/a.bin"))
	waitFor(t, func() bool { return s.asked.Load() > asked })
	leave()
	within(t, "the end of the request that left", 3*time.Second, gone.done)
	waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil })
	if ranges.Load() != nil {
		t.Fatal("the upstream was asked for a file nobody waits for")
	}
}

// A stage that holds every byte is committed without a body: the fill puts nothing in the spool and holds no part of it.
func TestR_STOR_004_AStageThatHoldsEveryByteTakesNoPart(t *testing.T) {
	w, _ := newPartsWorld(t, 0)
	u, err := url.Parse(w.rem.Settings.URL + "pkg/a.bin")
	if err != nil {
		t.Fatal(err)
	}
	w.e.o.Stager = windowStager{partStager{part: stagedTestPart}, &uploads.Stage{
		Received: arrivingSize, Whole: true, Facts: uploads.StageFacts{Length: arrivingSize, Source: sourceKey(w.rem.Settings, u)},
	}}
	w.e.stageFill = func(context.Context, io.Reader, uploads.FillOptions) (stagedFill, error) {
		h := blob.NewHasher()
		_, _ = h.Write(w.body)
		return hashedFill{blob.Hashed(h.Digests())}, nil
	}
	w.answers = func(http.ResponseWriter, *http.Request) {
		t.Error("the upstream was asked for a file that is staged whole")
	}
	other, err := w.items.spool.HoldPart(2*stagedTestPart, "alice") // its share is full
	if err != nil {
		t.Fatal(err)
	}
	defer other.Release()
	close(w.items.gate)
	w.whole(t, "the file whose stage is whole", w.get(by("alice", "pkg/a.bin")), 200, 0, arrivingSize)
}

// movingAdapter is a format whose document names a file at an address that changes, "" once it names the file no more. The engine reads the
// URL map's row in the same step ([fetcher.buildRequest]).
type movingAdapter struct {
	sharingAdapter
	at *atomic.Pointer[string]
}

func (a movingAdapter) UpstreamRequest(ctx context.Context, b UpstreamBase, _, variant string) (*http.Request, error) {
	at := *a.at.Load()
	if at == "" {
		return nil, notNamedByDocument()
	}
	return a.sharingAdapter.UpstreamRequest(ctx, b, at, variant)
}

// A fetch may queue for its slot, and wait for a stage's claim before that: the address it asks is the one that holds once it has the slot.
func TestR_REPO_043_AFetchReadsItsAddressUnderItsSlot(t *testing.T) {
	first, second, none := "pkg/first.bin", "pkg/second.bin", ""
	for _, c := range []struct {
		name  string
		moved *string
		stage bool
		asked []string
	}{
		{"R-REPO-043 the address that replaced the first one while the fetch queued is asked", &second, false, []string{"/pkg/busy.bin", "/pkg/second.bin"}},
		{"R-REPO-043 a file the document names no more is not asked for", &none, false, []string{"/pkg/busy.bin"}},
		{"R-STOR-118 a stage of the address before is not continued", &second, true, []string{"/pkg/busy.bin", "/pkg/second.bin"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWindowWorld(t, 0, nil)
			w.rem.Settings.Limits.MaxConcurrentFetches = 1
			busy, asked := make(chan struct{}), make(chan string, 4)
			var ranged atomic.Bool
			w.answers = func(rw http.ResponseWriter, r *http.Request) {
				asked <- r.URL.Path
				ranged.Store(ranged.Load() || r.Header.Get("Range") != "")
				if strings.HasSuffix(r.URL.Path, "/busy.bin") {
					<-busy
				}
				rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize))
				_, _ = rw.Write(w.body)
			}
			if c.stage {
				u, err := url.Parse(w.rem.Settings.URL + first)
				if err != nil {
					t.Fatal(err)
				}
				s := &waitingStager{free: make(chan struct{}), windowStager: windowStager{
					partStager{part: stagedTestPart},
					&uploads.Stage{Received: stagedTestPart, Facts: uploads.StageFacts{Length: arrivingSize, Source: sourceKey(w.rem.Settings, u)}},
				}}
				close(s.free)
				w.e.o.Stager = s
			}
			close(w.items.gate)
			other := w.get(by("bob", "pkg/busy.bin"))
			got := []string{within(t, "the request that holds the slot", 3*time.Second, asked)}

			var at atomic.Pointer[string]
			at.Store(&first)
			waits := w.get(func(rq *Request) { rq.Path, rq.Adapter = "pkg/a.bin", movingAdapter{at: &at} })
			waitFor(t, func() bool {
				w.e.slots.mu.Lock()
				defer w.e.slots.mu.Unlock()
				return len(w.e.slots.line) == 1
			})
			at.Store(c.moved)
			close(busy)
			out := within(t, "the fetch that queued", 5*time.Second, waits.done)
			if gone := *c.moved == ""; gone != (out.err != nil) {
				t.Errorf("the fetch ended with %v", out.err)
			}
			within(t, "the other fetch", 5*time.Second, other.done)
			close(asked)
			for path := range asked {
				got = append(got, path)
			}
			if !slices.Equal(got, c.asked) || ranged.Load() {
				t.Errorf("the upstream was asked for %q, a part of it %v; want %q whole", got, ranged.Load(), c.asked)
			}
		})
	}
}

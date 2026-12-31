package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
)

// The first client of a staged file reads the window its fetch keeps in the spool, and the fetch waits for it where it would pass it
// (R-REPO-026, R-STOR-118, Q-REPO-102450), in the world of staged_window_test.go: 256 KiB a request, no wait for a time to pass.

// ofAlice makes the request alice's: a window is kept for a caller that has a part of the spool.
var ofAlice = by("alice", "pkg/a.bin")

// slowly starts alice's GET of the whole file, whose client takes nothing before takes is closed, and waits for its first write.
func (w *arrivingWorld) slowly(t *testing.T, with func(*Request)) request {
	t.Helper()
	tk := &taker{takes: make(chan struct{})}
	r := w.ask(context.Background(), tk, func(rq *Request) {
		ofAlice(rq)
		if with != nil {
			with(rq)
		}
	})
	waitFor(t, tk.asked.Load)
	return r
}

// window is the window of the file's fetch.
func (w *arrivingWorld) window(t *testing.T) *blob.Window {
	t.Helper()
	win, ok := w.flightOf("pkg/a.bin").arriving.Load().body.(*blob.Window)
	if !ok {
		t.Fatal("the fetch keeps no window")
	}
	return win
}

// fetched waits until the fetch has ended and holds no slot.
func (w *arrivingWorld) fetched(t *testing.T) {
	t.Helper()
	waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil && w.e.slots.held() == 0 })
}

// stands checks that the answer has not ended.
func (r request) stands(t *testing.T) {
	t.Helper()
	select {
	case out := <-r.done:
		t.Fatalf("the first client's answer ended before it took its bytes: %+v", out)
	default:
	}
}

// Within the window no client paces the fetch: while the first one takes nothing, the file is fetched and stored and the slot is free.
func TestR_REPO_026_TheFirstClientOfAStagedFileDoesNotPaceItsFetchWithinTheWindow(t *testing.T) {
	w := newWindowWorld(t, arrivingSize, nil)
	close(w.rest)
	close(w.items.gate)
	first := w.slowly(t, nil)
	within(t, "the commit of the file", 3*time.Second, w.items.committing)
	w.fetched(t)
	if n := w.items.spool.Reserved(); n != 0 {
		t.Fatalf("the spool holds %d bytes of a stored file for the client that still reads", n)
	}
	first.stands(t)
	close(first.takes)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	if got := first.delivered(); *first.fromStore || len(got) != 1 || !got[0].Stored {
		t.Fatalf("the first client: from the store %v, recorded as %+v", *first.fromStore, got)
	}
	w.counted(t, nil) // it is not among those the window's size is judged by
}

// A file of four windows: the fetch waits a window ahead of the first client, which has every byte before the last 64 KiB from the window
// and those from the stored file.
func TestR_REPO_026_TheFetchOfAStagedFileWaitsWhereItWouldPassItsFirstClient(t *testing.T) {
	const size = 64 << 10
	w := newWindowWorld(t, size, nil)
	close(w.rest)
	first := w.slowly(t, nil)
	win := w.window(t)
	waitFor(t, win.Waiting)
	if n := win.Arrived(); n <= size || n > 2*size { // at most a window is in its client's hands, and one is ahead of it
		t.Fatalf("%d bytes were fetched while the client took nothing, want the fetch a window of %d ahead", n, size)
	}
	if n := w.items.spool.Reserved(); n != size {
		t.Fatalf("the spool holds %d bytes, want the window's %d", n, size)
	}
	follower := w.get(by("bob", "pkg/a.bin"))
	reading(t, follower)
	close(first.takes)
	within(t, "the commit", 3*time.Second, w.items.committing)
	first.holds(t, "the first client", early)
	if got := w.e.o.Blobs.(*storedBlobs).reads(); len(got) != 0 {
		t.Fatalf("the stored file was read from %v before it was stored", got)
	}
	close(w.items.gate)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	w.whole(t, "the second client", follower, 200, 0, arrivingSize)
	if got := w.e.o.Blobs.(*storedBlobs).reads(); !slices.Equal(got, []int64{early}) || *first.fromStore {
		t.Fatalf("the stored file was read from %v, and the first client answered anew: %v", got, *first.fromStore)
	}
	w.idle(t)
	w.counted(t, map[string]float64{windowStored: 1})
}

// What frees the fetch of a first client that the window would pass: a write its client did not take in time, and the shutdown.
func TestR_REPO_026_AFirstClientThatIsGoneHoldsNoStagedFetch(t *testing.T) {
	t.Run("R-REPO-026 a client that misses the deadline of a write", func(t *testing.T) {
		w := newWindowWorld(t, 64<<10, nil)
		close(w.rest)
		close(w.items.gate)
		stalled := w.ask(context.Background(), &taker{stalls: true}, ofAlice)
		if out := within(t, "the stalled client", 5*time.Second, stalled.done); !out.cut {
			t.Fatalf("the stalled client ended %+v, want it cut", out)
		}
		within(t, "the commit", 3*time.Second, w.items.committing)
		w.fetched(t)
		w.idle(t)
	})
	t.Run("R-REPO-026 a client that left before the answer of the upstream", func(t *testing.T) {
		w := newWindowWorld(t, 64<<10, nil)
		asked, answers := make(chan struct{}), make(chan struct{})
		w.asked = func(string) { close(asked); <-answers }
		ctx, leave := context.WithCancel(context.Background())
		first := w.ask(ctx, &taker{}, ofAlice)
		within(t, "the upstream's request", 3*time.Second, asked)
		leave()
		within(t, "the end of the client that left", 3*time.Second, first.done)
		close(answers)
		close(w.rest)
		close(w.items.gate)
		within(t, "the commit", 3*time.Second, w.items.committing)
		w.fetched(t)
		w.idle(t)
	})
	t.Run("R-ARCH-024 the shutdown, while the client still stands", func(t *testing.T) {
		w := newWindowWorld(t, 64<<10, nil)
		close(w.rest)
		first := w.slowly(t, nil)
		win := w.window(t)
		waitFor(t, win.Waiting)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		w.e.Quiesce(ctx)
		if w.flightOf("pkg/a.bin") != nil || w.e.slots.held() != 0 || w.items.commits.Load() != 0 {
			t.Fatal("the fetch outlived the shutdown")
		}
		first.stands(t)
		close(first.takes)
		if out := within(t, "the first client", 5*time.Second, first.done); !out.cut {
			t.Fatalf("the first client ended %+v, want it cut", out)
		}
		w.idle(t)
	})
}

// Where no window can be kept for it, the first client is written to as the file is staged, at its pace, and the others read a window that
// waits for nobody. Its last bytes are written without the fetch's slot.
func TestR_REPO_026_AFirstClientWithoutAWindowOfItsOwnIsStreamedTo(t *testing.T) {
	for _, c := range []struct {
		name string
		with func(*Request)
		max  int64 // the spool's, half of which is a caller's
	}{
		{"its part of the spool has no room for the window", nil, arrivingSize + arrivingHalf},
		{"only the stored file answers its request", func(rq *Request) { rq.Arriving = nil }, 4 * arrivingSize},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w := newWindowWorld(t, arrivingSize, nil)
			sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: config.ByteSize(c.max), MaxPrincipalPercent: 50, MemoryThreshold: 4 << 10})
			if err != nil {
				t.Fatal(err)
			}
			w.items.spool, w.e.o.Spool = sp, sp
			tk := &taker{takes: make(chan struct{}), before: early}
			first := w.ask(context.Background(), tk, func(rq *Request) {
				ofAlice(rq)
				if c.with != nil {
					c.with(rq)
				}
			})
			first.streams(t, arrivingHalf-withheldTail)
			second := w.get(by("bob", "pkg/a.bin"))
			second.holds(t, "the second client", arrivingHalf)
			close(w.rest)
			within(t, "the commit", 3*time.Second, w.items.committing)
			first.streams(t, early)
			close(w.items.gate)
			waitFor(t, tk.asked.Load)
			waitFor(t, func() bool { return w.e.slots.held() == 0 })
			first.stands(t)
			close(tk.takes)
			w.whole(t, "the first client", first, 200, 0, arrivingSize)
			w.whole(t, "the second client", second, 200, 0, arrivingSize)
			if first.header.Get("Accept-Ranges") != "" {
				t.Fatal("the first client was answered from a window")
			}
			w.idle(t)
			w.counted(t, map[string]float64{windowRead: 1})
		})
	}
}

// The first client the fetch writes to has the status line and every byte that was written, too, when the fetch fails: the upstream ends
// its transfer 1,000 bytes behind the 64 KiB that are withheld.
func TestR_REPO_026_AnAnswerTheFetchWritesReachesItsClientWhenTheFetchFails(t *testing.T) {
	const written = 1000
	w := newWindowWorld(t, arrivingSize, nil)
	w.answers = func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize))
		_, _ = rw.Write(w.body[:withheldTail+written])
		rw.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	first := w.get(func(rq *Request) {
		ofAlice(rq)
		rq.Arriving = nil // only the stored file answers it, so the fetch writes to it
	})
	out := within(t, "the end of the answer", 5*time.Second, first.done)
	if status, n := first.has(); !out.cut || status != http.StatusOK || n != written || !bytes.Equal(first.written.Bytes(), w.body[:written]) {
		t.Fatalf("the answer ended %+v, its client with the status %d and %d bytes; want it cut after the status 200 and the file's first %d", out, status, n, written)
	}
	w.idle(t)
}

// firstReadFails is a blob store whose first opened file fails at its first read; closed tells that this one was closed.
type firstReadFails struct {
	*storedBlobs
	opened, closed atomic.Bool
}

func (b *firstReadFails) Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error) {
	rc, err := b.storedBlobs.Open(ctx, d, size, o)
	if err != nil || b.opened.Swap(true) {
		return rc, err
	}
	return closingReader{iotest.ErrReader(errors.New("the store broke the read")), func() error { b.closed.Store(true); return nil }}, nil
}

type closingReader struct {
	io.Reader
	close func() error
}

func (r closingReader) Close() error { return r.close() }

// A first client whose answer begins only after the commit gets it from the stored file, its first byte before the status line: where that
// read fails the request is answered as one that waited for the stored file, never with a status line and a closed connection.
func TestR_REPO_026_AFirstClientAfterTheCommitHasNoStatusLineWithoutAByte(t *testing.T) {
	for _, fails := range []bool{false, true} {
		t.Run("R-REPO-026 the first read of the stored file fails: "+strconv.FormatBool(fails), func(t *testing.T) {
			w := newWindowWorld(t, 64<<10+arrivingSize, nil)
			broken := &firstReadFails{storedBlobs: w.e.o.Blobs.(*storedBlobs)}
			if broken.opened.Store(!fails); fails {
				w.e.o.Blobs = broken
			}
			close(w.rest)
			close(w.items.gate)
			first := w.get(func(rq *Request) {
				ofAlice(rq)
				serve := rq.Arriving.Serve
				rq.Arriving.Serve = func(ctx context.Context, rw http.ResponseWriter, f ArrivingFile) error {
					if fl := w.flightOf("pkg/a.bin"); fl != nil {
						<-fl.done
					}
					return serve(ctx, rw, f)
				}
			})
			w.whole(t, "the first client", first, 200, 0, arrivingSize)
			if *first.fromStore != fails || broken.closed.Load() != fails {
				t.Fatalf("answered anew: %v, the broken read closed: %v; want both %v", *first.fromStore, broken.closed.Load(), fails)
			}
			w.idle(t)
		})
	}
}

// A file the object store did not take reaches its first client whole from the window, which stays until that one has it, and counts as
// nothing stored.
func TestR_STOR_036_AStagedFileThatIsNotStoredReachesItsFirstClientWhole(t *testing.T) {
	w := newWindowWorld(t, 96<<10, nil)
	w.e.o.Items = lateDownItems{downItems{w.items}, t, func() bool { w.items.committing <- ""; <-w.items.gate; return true }}
	close(w.rest)
	first := w.slowly(t, nil)
	waitFor(t, w.window(t).Waiting)
	close(first.takes)
	within(t, "the commit", 3*time.Second, w.items.committing)
	close(w.items.gate)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	if got := first.delivered(); len(got) != 1 || got[0].Stored || got[0].Item.Size != arrivingSize || *first.fromStore {
		t.Fatalf("recorded as %+v, from the store %v; want one download of a file that is not stored", got, *first.fromStore)
	}
	w.idle(t)
}

// An upstream that ends a transfer which mostly waited for its first client's place did not fail (Q-REPO-31370): the circuit does not
// count it.
func TestR_REPO_025_AStagedTransferThatWaitedForItsFirstClientIsNoFailureOfTheUpstream(t *testing.T) {
	const size, sent = 64 << 10, early
	for _, c := range []struct {
		name          string
		stands, sends time.Duration
		counted       bool
	}{
		{"the client took most of the time", 3 * time.Second, 2 * time.Second, false},
		{"the upstream took most of the time", 2 * time.Second, 300 * time.Second, true},
	} {
		t.Run("R-REPO-025 "+c.name, func(t *testing.T) {
			w := newWindowWorld(t, size, nil)
			clk, breaks := newFakeClock(), make(chan struct{})
			w.e.o.Now = clk.now
			w.answers = func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize))
				_, _ = rw.Write(w.body[:sent])
				rw.(http.Flusher).Flush()
				<-breaks
				panic(http.ErrAbortHandler)
			}
			before := w.runner.n.Load()
			first := w.slowly(t, nil)
			win := w.window(t)
			waitFor(t, win.Waiting)
			clk.advance(c.stands)
			close(first.takes)
			waitFor(t, func() bool { return win.Arrived() == sent })
			clk.advance(c.sends)
			close(breaks)
			if out := within(t, "the first client", 5*time.Second, first.done); !out.cut {
				t.Fatalf("the first client ended %+v, want it cut", out)
			}
			w.e.bg.Wait()
			// The reads of the entry and of the address open two transactions, a failure that counts two more.
			if n := w.runner.n.Load() - before; n != map[bool]int64{true: 4, false: 2}[c.counted] {
				t.Fatalf("%d transactions, want the failure counted: %v", n, c.counted)
			}
			w.idle(t)
		})
	}
}

// The bytes of the first client's answer are charged once, where the fetch read them (R-LIM-006), those of the stored file included: also
// where the file was stored before the client read its first byte.
func TestR_LIM_006_TheFirstClientOfAStagedFilePaysItsBytesOnce(t *testing.T) {
	for _, c := range []struct {
		name   string
		window int64
		late   bool
	}{{"it reads as the file arrives", 64 << 10, false}, {"it reads only after the commit", arrivingSize, true}} {
		t.Run("R-LIM-006 "+c.name, func(t *testing.T) {
			w := newWindowWorld(t, c.window, nil)
			ctx, charge := openLimits()("alice")
			comes := make(chan struct{})
			first := w.ask(ctx, &taker{}, func(rq *Request) {
				ofAlice(rq)
				serve := rq.Arriving.Serve
				rq.Arriving.Serve = func(ctx context.Context, rw http.ResponseWriter, f ArrivingFile) error {
					<-comes
					return serve(ctx, rw, f)
				}
			})
			close(w.rest)
			close(w.items.gate)
			if c.late {
				within(t, "the commit", 3*time.Second, w.items.committing)
				w.fetched(t)
			}
			close(comes)
			w.whole(t, "the first client", first, 200, 0, arrivingSize)
			w.idle(t)
			if cached, uncached := charge.Totals(); cached != 0 || uncached != arrivingSize {
				t.Fatalf("it pays %d cached and %d uncached bytes, want 0 and %d", cached, uncached, arrivingSize)
			}
			if got := first.delivered(); *first.fromStore || len(got) != 1 || !got[0].Stored {
				t.Fatalf("answered anew from the store: %v, recorded as %+v; want one download of its own fetch", *first.fromStore, got)
			}
		})
	}
}

func TestR_REPO_026_WhatPacesAFetchNow(t *testing.T) {
	w := newWindowWorld(t, 0, nil)
	l, err := w.items.spool.LedWindow(context.Background(), time.Now, 2000, 1000, "alice")
	if err != nil {
		t.Fatal(err)
	}
	f := &fetcher{win: l.Window}
	if f.pacedNow() || (&fetcher{}).pacedNow() || !(&fetcher{paced: true}).pacedNow() || !(&fetcher{tee: &stream{}}).pacedNow() {
		t.Fatal("want a fetch paced by its caller's rate and by the client it writes to, and by nothing else")
	}
	done := make(chan struct{})
	go func() { defer close(done); _, _ = l.Write(make([]byte, 2000)) }()
	waitFor(t, f.pacedNow)
	l.Took(1000)
	within(t, "the end of the write", 3*time.Second, done)
	if f.pacedNow() {
		t.Fatal("the fetch is paced by a client that is not behind")
	}
	_ = l.Close()
}

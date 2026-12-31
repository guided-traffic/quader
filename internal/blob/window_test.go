package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/syncwrite"
)

// The window of a staged fill (R-STOR-118): rings of a few hundred bytes, in milliseconds.

func window(t *testing.T, s *Spool, length, base, capacity int64, owner string) *Window {
	t.Helper()
	w, err := s.Window(length, base, capacity, owner, 0)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// readWindow reads the window at off once as nobody's reader, which must give want or its error.
func readWindow(t *testing.T, w *Window, off int64, want []byte, wantErr error) {
	t.Helper()
	readWindowAs(t, w, "", off, want, wantErr)
}

// readWindowAs is readWindow for a reader of caller.
func readWindowAs(t *testing.T, w *Window, caller string, off int64, want []byte, wantErr error) {
	t.Helper()
	p := make([]byte, max(len(want), 1))
	n, err := w.ReadAt(context.Background(), caller, p, off)
	if !errors.Is(err, wantErr) || !bytes.Equal(p[:n], want) {
		t.Fatalf("%q at %d: %d bytes and %v, want %d and %v", caller, off, n, err, len(want), wantErr)
	}
}

// waitWindow starts a read of caller at off, which the body has not reached.
func waitWindow(w *Window, caller string, off int64) <-chan error {
	got := make(chan error, 1)
	go func() { _, err := w.ReadAt(context.Background(), caller, make([]byte, 1), off); got <- err }()
	return got
}

// retain holds w for a reader of each caller.
func retain(t *testing.T, w *Window, callers ...string) {
	t.Helper()
	for _, c := range callers {
		if !w.Retain(c) {
			t.Fatalf("the reader %q did not get the window", c)
		}
	}
}

// wantEmpty checks that nothing of a test is left in the spool.
func wantEmpty(t *testing.T, s *Spool) {
	t.Helper()
	wantHeld(t, s, "at the end", 0, nil)
	if left := files(t, s.Dir()); len(left) != 0 {
		t.Fatalf("%v are left", left)
	}
}

func TestR_STOR_118_AWindowHoldsTheNewestBytesOfABody(t *testing.T) {
	body := data(1000)
	s := newSpool(t, nil)

	t.Run("what the ring replaced is passed, and what a continued body did not bring was never there", func(t *testing.T) {
		w := window(t, s, 1000, 100, 300, "")
		readWindow(t, w, 99, nil, ErrPassed)
		_, _ = w.Write(body[100:350])
		readWindow(t, w, 100, body[100:350], nil)
		_, _ = w.Write(body[350:600]) // over the end of the ring
		readWindow(t, w, 299, nil, ErrPassed)
		readWindow(t, w, 300, body[300:400], nil)
		readWindow(t, w, 400, body[400:600], nil)
		if w.Arrived() != 600 || w.Length() != 1000 {
			t.Fatalf("%d of %d bytes", w.Arrived(), w.Length())
		}
		_, _ = w.Write(append(body[600:1000:1000], "more than was announced"...))
		w.Finish(nil)
		readWindow(t, w, 950, body[950:], nil)
		readWindow(t, w, 1000, nil, io.EOF)
		if err := errors.Join(w.Close(), w.Close(), (*Window)(nil).Close()); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a body of at most its capacity is read whole, and a reader of one that fails gets the error", func(t *testing.T) {
		w := window(t, s, 200, 0, 300, "")
		_, _ = w.Write(body[:200])
		readWindow(t, w, 0, body[:200], nil)
		cut := errors.New("cut")
		w.Finish(cut)
		w.Finish(nil)
		readWindow(t, w, 0, nil, cut)
		_ = w.Close()
	})

	t.Run("a reader that waits is woken by its byte, by the end and by its own context", func(t *testing.T) {
		w := window(t, s, 200, 0, 300, "")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := w.ReadAt(ctx, "", make([]byte, 1), 0); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		got := make(chan error, 2)
		for _, off := range []int64{0, 150} {
			go func() { _, err := w.ReadAt(context.Background(), "", make([]byte, 1), off); got <- err }()
		}
		_, _ = w.Write(body[:100])
		if err := <-got; err != nil {
			t.Fatal(err)
		}
		w.Finish(nil)
		if err := <-got; !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(err)
		}
		_ = w.Close()
	})
	if s.Reserved() != 0 || len(files(t, s.Dir())) != 0 {
		t.Fatalf("%d bytes and %v are left", s.Reserved(), files(t, s.Dir()))
	}
}

// A reader never gets a byte the writer put in the place of another: four readers of a ring that wraps 400 times, undisturbed, and with
// one of them let go and the window ended while they read and the body still comes.
func TestR_STOR_118_AReaderOfAWindowNeverGetsAnotherOffsetsBytes(t *testing.T) {
	const length, capacity = 40000, 100
	body := make([]byte, length)
	for i := range body {
		body[i] = byte(i ^ i>>8)
	}
	callers := []string{"alice", "bob", "carol", "dave"}
	read := func(w *Window, caller string) {
		p := make([]byte, 64)
		for off := int64(0); ; {
			n, err := w.ReadAt(context.Background(), caller, p, off)
			switch {
			case errors.Is(err, io.EOF), errors.Is(err, ErrEnded), errors.Is(err, ErrPassed) && !w.yields(true, caller):
				return
			case errors.Is(err, ErrPassed):
				off = max(off+1, w.Arrived()-capacity/2)
			case err != nil || !bytes.Equal(p[:n], body[off:off+int64(n)]):
				t.Errorf("at %d: %v, or other bytes", off, err)
				return
			default:
				off += int64(n)
			}
		}
	}
	for _, disturbed := range []bool{false, true} {
		s := newSpool(t, nil)
		w := window(t, s, length, 0, capacity, "")
		retain(t, w, callers...)
		var readers sync.WaitGroup
		for _, caller := range callers {
			readers.Go(func() { read(w, caller) })
		}
		for off := 0; off < length; off += 37 {
			_, _ = w.Write(body[off:min(off+37, length)])
			switch {
			case disturbed && off == 37*400:
				w.leave("alice")
			case disturbed && off == 37*800:
				w.End()
			}
		}
		w.Finish(nil)
		readers.Wait()
		for _, caller := range callers {
			_ = w.Release(caller)
		}
		_ = w.Close()
		wantEmpty(t, s)
	}
}

func TestR_STOR_118_AWindowCountsOnTheSpoolLikeASpooledBody(t *testing.T) {
	const n = 1 << 10 // of a budget of 10 KiB and a share of 5
	s := shareSpool(t)
	w := window(t, s, 100*n, 0, n, "alice")
	for _, reader := range []string{"bob", "bob", "alice", ""} {
		if !w.Retain(reader) {
			t.Fatalf("the reader %q did not get the window", reader)
		}
	}
	wantHeld(t, s, "with its readers", n, map[string]int64{"alice": n, "bob": n})
	_ = w.Close()
	_ = w.Release("alice")
	_ = w.Release("bob")
	wantHeld(t, s, "with a reader of bob's and one of nobody", n, map[string]int64{"bob": n})
	_ = w.Release("bob")
	_ = w.Release("")
	wantHeld(t, s, "without one", 0, nil)
	if w.Retain("bob") {
		t.Fatal("a window nobody holds is read")
	}

	full, _ := spooled(t, s, "", 10*n)
	if _, err := s.Window(100*n, 0, n, "alice", 0); !errors.Is(err, ErrSpoolFull) {
		t.Fatalf("a window on a full spool: %v", err)
	}
	_ = full.Close()
	own, _ := spooled(t, s, "alice", 5*n)
	if _, err := s.Window(100*n, 0, n, "alice", 0); !errors.Is(err, ErrSpoolShare) {
		t.Fatalf("a window beyond the share: %v", err)
	}
	_ = own.Close()
	wantHeld(t, s, "after the refusals", 0, nil)
	if left := files(t, s.Dir()); len(left) != 0 {
		t.Fatalf("%v are left", left)
	}
}

func TestR_STOR_118_AWindowGivesItsRoomToABodyThatFindsNone(t *testing.T) {
	const n = 1 << 10
	body := data(3 * n)

	t.Run("the budget takes the oldest window, whose readers are passed, and it is given back once", func(t *testing.T) {
		s := shareSpool(t)
		first, second := window(t, s, 100*n, 0, 3*n, "alice"), window(t, s, 100*n, 0, 3*n, "bob")
		_, _ = first.Write(body)
		if !first.Retain("carol") {
			t.Fatal("no reader")
		}
		upload, _ := spooled(t, s, "dave", 5*n)
		wantHeld(t, s, "with the upload", 8*n, map[string]int64{"bob": 3 * n, "dave": 5 * n})
		readWindow(t, first, 0, nil, ErrPassed)
		readWindow(t, first, 50*n, nil, ErrPassed) // it waits for nothing that does not come
		_, _ = first.Write(body)
		if first.Retain("alice") {
			t.Fatal("a window that holds nothing is read")
		}
		_ = first.Release("carol")
		_ = first.Close()
		wantHeld(t, s, "after the window's end", 8*n, map[string]int64{"bob": 3 * n, "dave": 5 * n})

		if _, err := s.Ingest(context.Background(), bytes.NewReader(body), IngestOptions{ContentLength: 6 * n}); !errors.Is(err, ErrSpoolFull) {
			t.Fatalf("a body no window makes room for: %v", err)
		}
		if !second.Retain("bob") {
			t.Fatal("a window went for a body it could not make room for")
		}
		_ = second.Release("bob")
		_ = second.Close()
		_ = upload.Close()
		wantHeld(t, s, "at the end", 0, nil)
		if left := files(t, s.Dir()); len(left) != 0 {
			t.Fatalf("%v are left", left)
		}
	})

	t.Run("a caller's share takes the windows that count on it alone", func(t *testing.T) {
		s := shareSpool(t)
		others, own := window(t, s, 100*n, 0, 2*n, "bob"), window(t, s, 100*n, 0, 2*n, "alice")
		upload, _ := spooled(t, s, "alice", 4*n)
		wantHeld(t, s, "with alice's upload", 6*n, map[string]int64{"bob": 2 * n, "alice": 4 * n})
		_, _, _ = others.Close(), own.Close(), upload.Close()
	})
}

func TestR_STOR_118_ACallersOwnShortageTakesTheWindowFromThatCallerAlone(t *testing.T) {
	const n = 1 << 10 // of a budget of 10 KiB and a share of 5
	body := data(100 * n)

	t.Run("the others read on, and the caller comes back as a new reader", func(t *testing.T) {
		s := shareSpool(t)
		w := window(t, s, 100*n, 0, 3*n, "bob")
		_, _ = w.Write(body[:n])
		retain(t, w, "alice", "alice", "carol")
		ahead, others := waitWindow(w, "alice", 2*n), waitWindow(w, "carol", 2*n)
		upload, _ := spooled(t, s, "alice", 4*n)
		wantHeld(t, s, "with alice's upload", 7*n, map[string]int64{"alice": 4 * n, "bob": 3 * n, "carol": 3 * n})
		if err := <-ahead; !errors.Is(err, ErrPassed) {
			t.Fatalf("alice's reader that waited: %v", err)
		}
		readWindowAs(t, w, "alice", 0, nil, ErrPassed)
		readWindowAs(t, w, "carol", 0, body[:n], nil)
		readWindowAs(t, w, "bob", 0, body[:n], nil)
		_, _ = w.Write(body[n : 5*n])
		if err := <-others; err != nil {
			t.Fatalf("carol's reader that waited: %v", err)
		}
		readWindowAs(t, w, "carol", 3*n, body[3*n:5*n], nil)
		readWindowAs(t, w, "alice", 3*n, nil, ErrPassed)

		_ = upload.Close()
		_ = w.Release("alice")
		if w.Retain("alice") {
			t.Fatal("alice reads a window that has let her go while a reader of hers still holds it")
		}
		_ = w.Release("alice")
		wantHeld(t, s, "without alice", 3*n, map[string]int64{"bob": 3 * n, "carol": 3 * n})
		retain(t, w, "alice")
		wantHeld(t, s, "with alice again", 3*n, map[string]int64{"alice": 3 * n, "bob": 3 * n, "carol": 3 * n})
		readWindowAs(t, w, "alice", 3*n, body[3*n:5*n], nil)
		_, _, _ = w.Release("alice"), w.Release("carol"), w.Close()
		wantEmpty(t, s)
	})

	t.Run("a window that lets its owner go stays for its readers and goes with the last of them", func(t *testing.T) {
		s := shareSpool(t)
		w := window(t, s, 100*n, 0, 3*n, "alice")
		retain(t, w, "carol")
		upload, _ := spooled(t, s, "alice", 4*n)
		_, _ = w.Write(body[:n])
		readWindowAs(t, w, "carol", 0, body[:n], nil)
		wantHeld(t, s, "with carol's reader", 7*n, map[string]int64{"alice": 4 * n, "carol": 3 * n})
		_ = w.Release("carol")
		wantHeld(t, s, "without it, though the fetch still runs", 4*n, map[string]int64{"alice": 4 * n})
		_, _ = w.Write(body[n : 2*n])
		if w.Retain("carol") {
			t.Fatal("a window nobody pays for is read")
		}
		_, _ = w.Close(), upload.Close()
		wantEmpty(t, s)
	})

	t.Run("a window on nobody's share stays when its one reader is let go", func(t *testing.T) {
		s := shareSpool(t)
		w := window(t, s, 100*n, 0, 3*n, "")
		retain(t, w, "alice")
		upload, _ := spooled(t, s, "alice", 4*n)
		_ = w.Release("alice")
		wantHeld(t, s, "with alice's upload", 7*n, map[string]int64{"alice": 4 * n})
		retain(t, w, "carol")
		_, _, _ = w.Release("carol"), w.Close(), upload.Close()
		wantEmpty(t, s)
	})

	t.Run("nobody is let go for a body the caller's windows make no room for", func(t *testing.T) {
		s := shareSpool(t)
		w := window(t, s, 100*n, 0, n, "bob")
		_, _ = w.Write(body[:n])
		retain(t, w, "alice")
		upload, _ := spooled(t, s, "alice", 4*n)
		if _, err := s.Ingest(context.Background(), bytes.NewReader(body), IngestOptions{ContentLength: 2 * n, Caller: "alice"}); !errors.Is(err, ErrSpoolShare) {
			t.Fatalf("a body beyond the share: %v", err)
		}
		readWindowAs(t, w, "alice", 0, body[:n], nil)
		_, _, _ = w.Release("alice"), w.Close(), upload.Close()
		wantEmpty(t, s)
	})
}

func TestR_STOR_118_AWindowEndsWithItsStoredBody(t *testing.T) {
	const n = 1 << 10 // of a budget of 10 KiB and a share of 5
	body := data(3 * n)
	s := shareSpool(t)
	w := window(t, s, 3*n, 0, 2*n, "bob")
	retain(t, w, "alice", "carol")
	_, _ = w.Write(body[:n])
	upload, _ := spooled(t, s, "alice", 4*n)
	waiting := waitWindow(w, "carol", 2*n)
	w.End()
	wantHeld(t, s, "with two readers of an ended window", 4*n, map[string]int64{"alice": 4 * n})
	if left := files(t, s.Dir()); len(left) != 1 {
		t.Fatalf("the spool directory holds %v, want the upload alone", left)
	}
	if w.Retain("dave") {
		t.Fatal("an ended window is read")
	}
	if err := <-waiting; !errors.Is(err, ErrEnded) {
		t.Fatalf("a reader that waited: %v", err)
	}
	readWindowAs(t, w, "carol", 0, nil, ErrEnded)
	readWindowAs(t, w, "alice", 0, nil, ErrPassed) // it had let her go before
	w.End()
	_, _, _, _ = w.Close(), w.Release("alice"), w.Release("carol"), upload.Close()
	(*Window)(nil).End()
	wantEmpty(t, s)

	passed := window(t, s, 3*n, 0, 2*n, "bob")
	_, _ = passed.Write(body)
	passed.Finish(nil)
	passed.End()
	readWindowAs(t, passed, "bob", n-1, nil, ErrPassed) // the ring had replaced it
	readWindowAs(t, passed, "bob", n, nil, ErrEnded)
	_ = passed.Close()

	dropped := window(t, s, 3*n, 0, 2*n, "bob")
	_, _ = dropped.Write(body[:n])
	dropped.drop()
	dropped.End()
	readWindowAs(t, dropped, "bob", 0, nil, ErrPassed)
	_ = dropped.Close()
	wantEmpty(t, s)
}

// failingFile is a volume that takes no byte.
type failingFile struct{ syncwrite.File }

func (failingFile) Write([]byte) (int, error) { return 0, os.ErrInvalid }

func TestR_STOR_118_AWindowTheVolumeRefusesEndsAndTheBodyGoesOn(t *testing.T) {
	s := newSpool(t, func(c *config.StorageSpool) { c.MemoryThreshold = 0 })
	s.wrapFile = func(f syncwrite.File) syncwrite.File { return failingFile{f} }
	w := window(t, s, 1000, 0, 100, "")
	if n, err := w.Write(data(500)); n != 500 || err != nil {
		t.Fatalf("%d, %v", n, err)
	}
	readWindow(t, w, 0, nil, ErrPassed)
	_ = w.Close()
	if s.Reserved() != 0 || len(files(t, s.Dir())) != 0 {
		t.Fatal("the window left something")
	}
}

func TestR_STOR_004_ABodyItsCallersShareRefusesTakesNoWindowFromAnybodyElse(t *testing.T) {
	const n = 1 << 10 // of a budget of 10 KiB and a share of 5
	body := data(100 * n)
	s := shareSpool(t)
	w := window(t, s, 100*n, 0, 3*n, "bob")
	_, _ = w.Write(body[:n])
	uploads, _ := spooled(t, s, "alice", 4*n)
	others, _ := spooled(t, s, "carol", 3*n)
	callers := map[string]int64{"alice": 4 * n, "bob": 3 * n, "carol": 3 * n}
	wantHeld(t, s, "with the budget full", 10*n, callers)

	if _, err := s.Ingest(context.Background(), bytes.NewReader(body[:2*n]), IngestOptions{ContentLength: 2 * n, Caller: "alice"}); !errors.Is(err, ErrSpoolShare) {
		t.Fatalf("a body beyond its caller's share and the budget: %v, want the refusal of the share", err)
	}
	wantHeld(t, s, "after the refused body", 10*n, callers)
	readWindowAs(t, w, "bob", 0, body[:n], nil)

	// within its share the same caller gets the room of the window
	small, _ := spooled(t, s, "alice", n)
	wantHeld(t, s, "after a body within the share", 8*n, map[string]int64{"alice": 5 * n, "carol": 3 * n})
	_, _, _, _ = w.Close(), uploads.Close(), others.Close(), small.Close()
	wantEmpty(t, s)
}

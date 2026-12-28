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
	w, err := s.Window(length, base, capacity, owner)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// readWindow reads the window at off once, which must give want or its error.
func readWindow(t *testing.T, w *Window, off int64, want []byte, wantErr error) {
	t.Helper()
	p := make([]byte, max(len(want), 1))
	n, err := w.ReadAt(context.Background(), p, off)
	if !errors.Is(err, wantErr) || !bytes.Equal(p[:n], want) {
		t.Fatalf("at %d: %d bytes and %v, want %d and %v", off, n, err, len(want), wantErr)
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
		if _, err := w.ReadAt(ctx, make([]byte, 1), 0); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		got := make(chan error, 2)
		for _, off := range []int64{0, 150} {
			go func() { _, err := w.ReadAt(context.Background(), make([]byte, 1), off); got <- err }()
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

// A reader never gets a byte the writer put in the place of another: four readers of a ring that wraps 400 times.
func TestR_STOR_118_AReaderOfAWindowNeverGetsAnotherOffsetsBytes(t *testing.T) {
	const length, capacity = 40000, 100
	body := make([]byte, length)
	for i := range body {
		body[i] = byte(i ^ i>>8)
	}
	w := window(t, newSpool(t, nil), length, 0, capacity, "")
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			p := make([]byte, 64)
			for off := int64(0); ; {
				n, err := w.ReadAt(context.Background(), p, off)
				switch {
				case errors.Is(err, io.EOF):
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
		})
	}
	for off := 0; off < length; off += 37 {
		_, _ = w.Write(body[off:min(off+37, length)])
	}
	w.Finish(nil)
	readers.Wait()
	_ = w.Close()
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
	if _, err := s.Window(100*n, 0, n, "alice"); !errors.Is(err, ErrSpoolFull) {
		t.Fatalf("a window on a full spool: %v", err)
	}
	_ = full.Close()
	own, _ := spooled(t, s, "alice", 5*n)
	if _, err := s.Window(100*n, 0, n, "alice"); !errors.Is(err, ErrSpoolShare) {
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

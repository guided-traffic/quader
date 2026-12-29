package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// A body read while the spool receives it (R-STOR-004): 200 KiB from a pipe, in milliseconds.

// arriving starts an ingest of a body of size bytes read from r and returns its arrival and its outcome.
func arriving(t *testing.T, s *Spool, r io.Reader, size int64) (*Arrival, <-chan ingested) {
	t.Helper()
	offered, done := make(chan *Arrival, 1), make(chan ingested, 1)
	go func() {
		sp, err := s.Ingest(context.Background(), r, IngestOptions{ContentLength: size, Arriving: func(a *Arrival) {
			a.Retain("")
			offered <- a
		}})
		done <- ingested{sp, err}
	}()
	return <-offered, done
}

type ingested struct {
	sp  *Spooled
	err error
}

// readTo reads the arrival from off until it has n bytes.
func readTo(t *testing.T, a *Arrival, off, n int64) []byte {
	t.Helper()
	out := make([]byte, 0, n)
	for int64(len(out)) < n {
		p := make([]byte, n-int64(len(out)))
		m, err := a.ReadAt(context.Background(), "", p, off+int64(len(out)))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p[:m]...)
	}
	return out
}

func TestR_STOR_004_ABodyIsReadWhileItArrives(t *testing.T) {
	const size, half = 200 << 10, 100 << 10
	body := data(size)
	for name, threshold := range map[string]config.ByteSize{"from the spool file": 4 << 10, "from memory": 1 << 20} {
		t.Run(name, func(t *testing.T) {
			s := newSpool(t, func(c *config.StorageSpool) { c.MemoryThreshold = threshold })
			before := s.Reserved()
			pr, pw := io.Pipe()
			a, done := arriving(t, s, pr, size)
			if _, err := pw.Write(body[:half]); err != nil {
				t.Fatal(err)
			}
			if got := readTo(t, a, 10, half-10); !bytes.Equal(got, body[10:half]) {
				t.Fatal("the bytes read while the body arrives differ from the body's")
			}
			if n := a.Arrived(); n != half || a.Length() != size {
				t.Fatalf("%d of %d bytes arrived, want %d of %d", n, a.Length(), half, size)
			}
			rest := make(chan []byte, 1)
			go func() { rest <- readTo(t, a, half, size-half) }() // waits: nothing of it has arrived
			if _, err := pw.Write(body[half:]); err != nil {
				t.Fatal(err)
			}
			_ = pw.Close()
			if got := <-rest; !bytes.Equal(got, body[half:]) {
				t.Fatal("the bytes a waiting read got differ from the body's")
			}
			res := <-done
			if res.err != nil {
				t.Fatal(res.err)
			}
			if _, err := a.ReadAt(context.Background(), "", make([]byte, 1), size); !errors.Is(err, io.EOF) {
				t.Fatalf("a read at the end: %v, want io.EOF", err)
			}

			// The owner lets go first: the reader still reads, and the budget comes back with it.
			held := s.Reserved()
			if err := res.sp.Close(); err != nil {
				t.Fatal(err)
			}
			if s.Reserved() != held {
				t.Fatalf("the owner's close returned the budget under a reader: %d, want %d", s.Reserved(), held)
			}
			if got := readTo(t, a, 0, size); !bytes.Equal(got, body) {
				t.Fatal("the body differs after its owner let go")
			}
			if err := a.Release(""); err != nil {
				t.Fatal(err)
			}
			if s.Reserved() != before || len(files(t, s.Dir())) != 0 {
				t.Fatalf("after the last reader %d bytes are reserved and %v lies in the spool; want %d and nothing", s.Reserved(), files(t, s.Dir()), before)
			}
			if a.Retain("") {
				t.Fatal("a body nobody holds was held again")
			}
		})
	}
}

func TestR_STOR_004_AReaderOfABodyThatFailsGetsItsError(t *testing.T) {
	const size, half = 200 << 10, 100 << 10
	cut := errors.New("the sender went away")
	for name, threshold := range map[string]config.ByteSize{"from the spool file": 4 << 10, "from memory": 1 << 20} {
		t.Run(name, func(t *testing.T) {
			s := newSpool(t, func(c *config.StorageSpool) { c.MemoryThreshold = threshold })
			before := s.Reserved()
			pr, pw := io.Pipe()
			a, done := arriving(t, s, pr, size)
			if _, err := pw.Write(data(half)); err != nil {
				t.Fatal(err)
			}
			waits := make(chan error, 1)
			go func() {
				_, err := a.ReadAt(context.Background(), "", make([]byte, 1), half)
				waits <- err
			}()
			_ = pw.CloseWithError(cut)
			if err := <-waits; !errors.Is(err, cut) {
				t.Fatalf("a waiting read ended with %v, want %v", err, cut)
			}
			if res := <-done; !errors.Is(res.err, cut) {
				t.Fatalf("the ingest ended with %v, want %v", res.err, cut)
			}
			if err := a.Release(""); err != nil {
				t.Fatal(err)
			}
			if s.Reserved() != before || len(files(t, s.Dir())) != 0 {
				t.Fatalf("%d bytes reserved and %v in the spool, want %d and nothing", s.Reserved(), files(t, s.Dir()), before)
			}
		})
	}
	t.Run("a reader whose client has gone stops waiting", func(t *testing.T) {
		pr, pw := io.Pipe()
		a, done := arriving(t, newSpool(t, nil), pr, size)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := a.ReadAt(ctx, "", make([]byte, 1), 0); !errors.Is(err, context.Canceled) {
			t.Fatalf("%v, want %v", err, context.Canceled)
		}
		_ = pw.CloseWithError(cut)
		<-done
		_ = a.Release("")
	})
	t.Run("a body of unknown length is offered to nobody", func(t *testing.T) {
		sp, err := newSpool(t, nil).Ingest(context.Background(), bytes.NewReader(data(10)), IngestOptions{
			ContentLength: -1, Arriving: func(*Arrival) { t.Error("offered") },
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = sp.Close()
	})
}

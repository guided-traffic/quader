package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
)

// A window whose writer waits for one reader (R-STOR-118, Q-REPO-102450): rings of a few hundred bytes to 5 KiB, in milliseconds.

func ledWindow(ctx context.Context, t *testing.T, s *Spool, length, capacity int64, owner string) Leader {
	t.Helper()
	l, err := s.LedWindow(ctx, time.Now, length, capacity, owner)
	if err != nil {
		t.Fatal(err)
	}
	retain(t, l.Window, owner)
	return l
}

// writes writes body to w and closes the channel when the writer is through.
func writes(w *Window, body []byte) <-chan struct{} {
	done := make(chan struct{})
	go func() { defer close(done); _, _ = w.Write(body) }()
	return done
}

// stands waits until the writer of l waits for the leader.
func stands(t *testing.T, l Leader) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !l.Waiting(); time.Sleep(100 * time.Microsecond) {
		if time.Now().After(end) {
			t.Fatal("the writer does not wait for the leader")
		}
	}
}

func goesOn(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("the writer still waits after %s", what)
	}
}

func TestR_STOR_118_TheWriterOfALedWindowWaitsForItsLeaderAlone(t *testing.T) {
	body := data(1000)
	s := newSpool(t, nil)
	now := time.Now()
	l, err := s.LedWindow(context.Background(), func() time.Time { return now }, 1000, 300, "alice")
	if err != nil {
		t.Fatal(err)
	}
	retain(t, l.Window, "alice", "alice", "bob")
	done := writes(l.Window, body)
	stands(t, l)
	if l.Arrived() != 300 {
		t.Fatalf("%d bytes arrived, want the ring's 300", l.Arrived())
	}
	readWindowAs(t, l.Window, "bob", 0, body[:300], nil) // a reader that is no leader moves nothing
	readWindowAs(t, l.Window, "alice", 0, body[:300], nil)
	if !l.Waiting() || l.Arrived() != 300 {
		t.Fatal("the writer went on for another reader")
	}
	now = now.Add(time.Second)
	if waited, of := l.Waited(); waited != time.Second || of != time.Second {
		t.Fatalf("waited %v of %v", waited, of)
	}
	l.Took(120)
	for l.Arrived() != 420 {
		time.Sleep(100 * time.Microsecond)
	}
	stands(t, l)
	readWindowAs(t, l.Window, "bob", 119, nil, ErrPassed)
	readWindowAs(t, l.Window, "alice", 120, body[120:300], nil)
	l.Took(100) // it does not go back
	l.Took(1000)
	goesOn(t, "the leader has all", done)
	if waited, _ := l.Waited(); l.Waiting() || waited != time.Second {
		t.Fatalf("waiting %v, waited %v in all", l.Waiting(), waited)
	}
	goesOn(t, "the end of the announced body", writes(l.Window, []byte("more than was announced")))
	_, _, _ = l.Window.Release("alice"), l.Release("alice"), l.Window.Release("bob")
	_ = l.Close()
	wantEmpty(t, s)

	if waited, of := (*Window)(nil).Waited(); waited != 0 || of != 0 || (*Window)(nil).Waiting() {
		t.Fatal("no window waited")
	}
}

func TestR_STOR_118_WhatFreesTheWriterOfALedWindow(t *testing.T) {
	body := data(1000)
	for _, c := range []struct {
		name string
		free func(l Leader, cancel func())
		// goes says that the window goes on without its leader, whom it passes then.
		goes bool
	}{
		{"the leader's release", func(l Leader, _ func()) { _ = l.Release("alice") }, true},
		{"the end of the fetch's context", func(_ Leader, cancel func()) { cancel() }, true},
		{"the end of the body", func(l Leader, _ func()) { l.Finish(io.ErrUnexpectedEOF) }, false},
		{"the end of the window", func(l Leader, _ func()) { l.End() }, false},
		{"a volume that takes no more", func(l Leader, _ func()) { l.drop() }, false},
	} {
		t.Run("R-STOR-118 "+c.name, func(t *testing.T) {
			s := newSpool(t, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			l := ledWindow(ctx, t, s, 1000, 300, "alice")
			done := writes(l.Window, body)
			stands(t, l)
			c.free(l, cancel)
			goesOn(t, c.name, done)
			if got := l.Arrived() == 1000; got != c.goes {
				t.Fatalf("%d bytes arrived", l.Arrived())
			}
			if c.goes {
				readWindow(t, l.Window, 0, nil, ErrPassed)
				readWindow(t, l.Window, 700, body[700:900], nil)
			}
			if l.payers["alice"] == 2 {
				_ = l.Release("alice")
			}
			_ = l.Close()
			wantEmpty(t, s)
		})
	}
}

// The leader of a ring that wraps 400 times gets every byte and is never passed, whatever reads beside it; nobody gets another offset's.
func TestR_STOR_118_TheLeaderOfAWindowGetsEveryByte(t *testing.T) {
	const length, capacity = 40000, 100
	body := make([]byte, length)
	for i := range body {
		body[i] = byte(i ^ i>>8)
	}
	s := newSpool(t, nil)
	l := ledWindow(context.Background(), t, s, length, capacity, "alice")
	retain(t, l.Window, "bob")
	var readers sync.WaitGroup
	readers.Go(func() {
		p := make([]byte, 64)
		for off := int64(0); off < length; {
			n, err := l.ReadAt(context.Background(), "alice", p, off)
			if err != nil || !bytes.Equal(p[:n], body[off:off+int64(n)]) {
				t.Errorf("the leader at %d: %v, or other bytes", off, err)
				l.LetGo()
				return
			}
			off += int64(n)
			l.Took(off)
		}
	})
	readers.Go(func() {
		p := make([]byte, 64)
		for off := int64(0); off < length; {
			n, err := l.ReadAt(context.Background(), "bob", p, off)
			switch {
			case errors.Is(err, ErrPassed):
				off = max(off+1, l.Arrived()-capacity/2)
			case err != nil || !bytes.Equal(p[:n], body[off:off+int64(n)]):
				t.Errorf("the other reader at %d: %v, or other bytes", off, err)
				return
			default:
				off += int64(n)
			}
		}
	})
	for off := 0; off < length; off += 37 {
		_, _ = l.Write(body[off:min(off+37, length)])
	}
	readers.Wait()
	_, _, _ = l.Release("alice"), l.Window.Release("bob"), l.Close()
	wantEmpty(t, s)
}

func TestR_STOR_118_ALedWindowIsKeptWithinItsOwnersPartOfTheSpool(t *testing.T) {
	const n = 1 << 10 // of a budget of 10 KiB and a part of 5
	body := data(100 * n)
	refused := func(t *testing.T, s *Spool, what string, length int64, caller string, want error) {
		t.Helper()
		if _, err := s.Ingest(context.Background(), bytes.NewReader(body), IngestOptions{ContentLength: length, Caller: caller}); !errors.Is(err, want) {
			t.Fatalf("%s: %v, want %v", what, err, want)
		}
	}

	t.Run("R-STOR-118 no body takes it from its leader, and any body once that one has let go", func(t *testing.T) {
		var free uint64 = 1 << 40
		s := newSpool(t, func(c *config.StorageSpool) {
			c.MaxBytes, c.MaxPrincipalPercent, c.MemoryThreshold, c.MinFreeBytes = 10*n, 50, 0, n
		}, WithFreeBytes(func(string) (uint64, error) { return free, nil }))
		l := ledWindow(context.Background(), t, s, 100*n, 3*n, "alice")
		retain(t, l.Window, "bob")
		_, _ = l.Write(body[:n])
		refused(t, s, "a body the budget is short for", 8*n, "carol", ErrSpoolFull)
		refused(t, s, "a body of the leader's own", 3*n, "alice", ErrSpoolShare)
		free = 2 * n
		refused(t, s, "a body the volume is short for", 2*n, "carol", ErrSpoolFull)
		free = 1 << 40
		readWindowAs(t, l.Window, "alice", 0, body[:n], nil)
		wantHeld(t, s, "after the refusals", 3*n, map[string]int64{"alice": 3 * n, "bob": 3 * n})

		own, _ := spooled(t, s, "bob", 4*n) // another caller leaves it for a body of its own
		readWindowAs(t, l.Window, "bob", 0, nil, ErrPassed)
		readWindowAs(t, l.Window, "alice", 0, body[:n], nil)
		_ = own.Close()

		_ = l.Release("alice")
		upload, _ := spooled(t, s, "carol", 8*n)
		wantHeld(t, s, "with the upload", 8*n, map[string]int64{"carol": 8 * n})
		_, _, _ = l.Window.Release("bob"), l.Close(), upload.Close()
		wantEmpty(t, s)
	})

	t.Run("R-STOR-118 it is given within the percentage alone, whatever an upload may take", func(t *testing.T) {
		s := newSpool(t, func(c *config.StorageSpool) { c.MaxBytes, c.MaxPrincipalPercent, c.MemoryThreshold = 10*n, 50, 0 }, WithUploadFloor(8*n))
		led := func(capacity int64, caller string) error {
			l, err := s.LedWindow(context.Background(), time.Now, 100*n, capacity, caller)
			if err == nil {
				_ = l.Close()
			}
			return err
		}
		if err := led(6*n, "alice"); !errors.Is(err, ErrSpoolShare) {
			t.Fatalf("one above the part of a caller that holds nothing: %v", err)
		}
		if err := led(5*n, "alice"); err != nil {
			t.Fatalf("one of the whole part: %v", err)
		}
		if err := led(n, ""); err == nil {
			t.Fatal("one of nobody's")
		}
		own, _ := spooled(t, s, "alice", 3*n)
		if err := led(3*n, "alice"); !errors.Is(err, ErrSpoolShare) {
			t.Fatalf("one that passes the part with what its caller holds, and not the share: %v", err)
		}
		first := ledWindow(context.Background(), t, s, 100*n, 2*n, "alice")
		if err := led(n, "alice"); !errors.Is(err, ErrSpoolShare) {
			t.Fatalf("a second one beside a full part: %v", err)
		}
		w := window(t, s, 100*n, 0, 3*n, "alice") // one that is not kept goes by the share, as before
		_, _, _, _ = w.Close(), first.Release("alice"), first.Close(), own.Close()
		wantEmpty(t, s)
	})
}

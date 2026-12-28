package blob

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/guided-traffic/quader/internal/syncwrite"
)

// ErrPassed ends a read of a [Window] at an offset it holds no more, or never held.
var ErrPassed = errors.New("blob: the window has passed the offset")

// Window is the newest bytes of a body the spool does not hold whole: a remote's fill that is staged in the object store (storage.md
// R-STOR-118). Any number of readers take them from one spool file, used as a ring, while the body arrives.
//
//	body ──Write──▶ [low, arrived) in the ring ──ReadAt──▶ reader, reader, …
//	                 └ the writer waits for nobody: a reader behind low gets ErrPassed
//
// The ring counts against the spool's budget from its creation until its last holder lets go, and against the share of its owner and of
// each caller that reads it, as a spooled body does ([Arrival]). It is the first to go when the spool runs short: a body that finds no
// room takes a window's ([Spool.reserve]), whose readers are passed then.
type Window struct {
	length, base, room int64
	owner              string
	spool              *Spool
	file               *os.File
	ring               *ring             // the writer's alone
	out                *syncwrite.Writer // the writer's alone

	mu      sync.Mutex
	low     int64 // the first offset that can be read
	arrived int64 // the offset behind the last one
	ended   bool
	err     error         // why the body did not arrive whole; read once ended
	more    chan struct{} // closed and replaced when what a reader waits for changes
	holders int           // the owner and every reader
	closed  bool          // the owner has let go
	dropped bool          // nothing is held any more and the room is given back
	payers  map[string]int
}

// ring writes the file of a window at the offset at, which the window sets.
type ring struct {
	file *os.File
	at   int64
}

func (r *ring) Write(p []byte) (int, error) {
	n, err := r.file.WriteAt(p, r.at)
	r.at += int64(n)
	return n, err
}

func (r *ring) Sync() error { return r.file.Sync() }

// Window makes the window of a body of length bytes that gets the bytes from base on, of at most capacity bytes, on the share of owner
// (empty: nobody's). It fails and leaves nothing when the spool has no room for it; it never takes another window's.
func (s *Spool) Window(length, base, capacity int64, owner string) (*Window, error) {
	room := min(length-base, capacity)
	if base < 0 || room <= 0 {
		return nil, errors.New("blob: a window needs a body and room")
	}
	if no := s.take(room, owner, 0); no != nil {
		return nil, no.err
	}
	f, err := s.create()
	if err != nil {
		s.discharge(room, owner)
		s.release(room)
		return nil, err
	}
	w := &Window{
		length: length, base: base, room: room, owner: owner, spool: s, file: f, ring: &ring{file: f},
		low: base, arrived: base, more: make(chan struct{}), holders: 1, payers: map[string]int{owner: 1},
	}
	var file syncwrite.File = w.ring
	if s.wrapFile != nil {
		file = s.wrapFile(file)
	}
	w.out = syncwrite.NewWriter(file, s.syncEvery)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.windows = append(s.windows, w)
	return w, nil
}

// Length is the length of the whole body.
func (w *Window) Length() int64 { return w.length }

// Arrived is the offset up to which the body has arrived.
func (w *Window) Arrived() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.arrived
}

// passed says that off cannot be read any more.
func (w *Window) passed(off int64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return off < w.low
}

// Write takes the next bytes of the body. It waits for no reader and never fails: a file the volume refuses ends the window, and the body
// goes on without it.
func (w *Window) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		k := w.makeRoom(int64(len(p)))
		if k == 0 {
			break
		}
		if _, err := w.out.Write(p[:k]); err != nil {
			w.drop("", false)
			break
		}
		w.advance(k)
		p = p[k:]
	}
	return n, nil
}

// makeRoom points the ring at the next bytes and returns how many of n it takes there, 0 when the window takes none any more. What they
// replace cannot be read from then on.
func (w *Window) makeRoom(n int64) int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dropped || w.ended {
		return 0
	}
	w.ring.at = (w.arrived - w.base) % w.room
	n = min(n, w.length-w.arrived, w.room-w.ring.at)
	w.low = max(w.low, w.arrived+n-w.room)
	return n
}

// advance lets the readers have the n bytes just written.
func (w *Window) advance(n int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.arrived += n
	if w.dropped { // while they were written
		_ = w.file.Truncate(0)
		return
	}
	w.wake()
}

// Finish ends the body: with nil when it is whole, else with why it is not, which every reader gets. The first call counts.
func (w *Window) Finish(err error) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.ended {
		w.ended, w.err = true, err
		w.wake()
	}
}

// wake wakes the readers that wait. The caller holds mu.
func (w *Window) wake() {
	close(w.more)
	w.more = make(chan struct{})
}

// ReadAt reads into p from offset off and waits until at least one byte is there. It returns fewer bytes than p holds when fewer are
// there, ErrPassed for an offset the window holds no more, io.EOF at the end of the body, the error the body ended with once it has, and
// the error of ctx when that ends first. The caller holds the window ([Window.Retain]).
func (w *Window) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	if off >= w.length {
		return 0, io.EOF
	}
	for {
		w.mu.Lock()
		low, arrived, ended, err, more := w.low, w.arrived, w.ended, w.err, w.more
		w.mu.Unlock()
		switch {
		case err != nil:
			return 0, err
		case off < low:
			return 0, ErrPassed
		case off < arrived:
			at := (off - w.base) % w.room
			n, err := w.file.ReadAt(p[:min(int64(len(p)), arrived-off, w.room-at)], at)
			// The writer raises low before it overwrites: bytes read while they were replaced lie below it now. The stored file has
			// what the volume does not give back, too.
			if err != nil || w.passed(off) {
				return 0, ErrPassed
			}
			return n, nil
		case ended:
			return 0, io.ErrUnexpectedEOF
		}
		select {
		case <-more:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

// Retain holds the window for a reader until its Release and counts it on the share of caller, whose reader it is (empty: nobody's). It
// reports false when there is nothing to read any more, and when the caller's share cannot take it.
func (w *Window) Retain(caller string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.holders == 0 || w.dropped || w.payers[caller] == 0 && !w.spool.charge(w.room, caller) {
		return false
	}
	w.payers[caller]++
	w.holders++
	return true
}

// Release ends a Retain of caller; the last holder removes the file and gives its room back.
func (w *Window) Release(caller string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.payers[caller]--; w.payers[caller] == 0 && !w.dropped {
		w.spool.discharge(w.room, caller)
	}
	if w.holders--; w.holders > 0 {
		return nil
	}
	if w.dropped {
		return w.file.Close() // its name is gone
	}
	err := errors.Join(w.file.Close(), os.Remove(w.file.Name()))
	w.spool.forget(w)
	return err
}

// Close is the owner's Release. It is safe to call more than once and on nil.
func (w *Window) Close() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	closed := w.closed
	w.closed = true
	w.mu.Unlock()
	if closed {
		return nil
	}
	return w.Release(w.owner)
}

// drop gives the room of the window back before its readers let go, who are passed then: every window's, or with ofCaller only one that
// counts on the share of caller. It reports whether the window had room to give.
func (w *Window) drop(caller string, ofCaller bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dropped || w.holders == 0 || ofCaller && w.payers[caller] == 0 {
		return false
	}
	w.dropped, w.low = true, w.length
	for c, n := range w.payers {
		if n > 0 {
			w.spool.discharge(w.room, c)
		}
	}
	_ = os.Remove(w.file.Name())
	_ = w.file.Truncate(0) // its readers hold the file open
	w.spool.forget(w)
	w.wake()
	return true
}

// pays says that the window counts on the share of caller.
func (w *Window) pays(caller string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.payers[caller] > 0
}

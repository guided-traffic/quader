package blob

import (
	"context"
	"io"
	"os"
	"sync"
)

// Arrival is a body of an announced length while the spool receives it (storage.md R-STOR-004): any number of readers take its bytes
// from the spool file, or from the buffer of a body kept in memory, as soon as they are written.
//
//	Ingest ──writes──▶ spool file or buffer ──ReadAt──▶ reader, reader, …
//	Spooled.Close ─┐
//	last Release ──┴─▶ the file is removed and its part of the budget given back
//
// Who holds the spool file pays for it from its share of the spool, for as long as it holds it: the caller of Ingest until Close, a
// reader until its Release, and one caller once however often it holds the file (H-14). A body kept in memory counts on nobody.
//
// What a reader holds is unverified until the caller of Ingest says otherwise: an Arrival knows how much has arrived and nothing of
// what it is worth.
type Arrival struct {
	length int64
	file   *os.File // nil for a body kept in memory
	mem    []byte   // the buffer of a body kept in memory, length bytes

	mu      sync.Mutex
	written int64
	ended   bool
	err     error         // why the body did not arrive whole; read once ended
	more    chan struct{} // closed and replaced when written or ended changes
	holders int           // the owner of the Spooled and every reader
	free    func() error  // set by the owner's Close; runs when nobody holds the body
	spool   *Spool
	payers  map[string]int // how often each caller holds the spool file, itself counted once on its share
}

// newArrival is the body of owner, whose share holds the length of file already.
func newArrival(length int64, file *os.File, mem []byte, spool *Spool, owner string) *Arrival {
	return &Arrival{length: length, file: file, mem: mem, more: make(chan struct{}), holders: 1, spool: spool, payers: map[string]int{owner: 1}}
}

// Length is the announced length of the body.
func (a *Arrival) Length() int64 { return a.length }

// Arrived is how many bytes can be read now.
func (a *Arrival) Arrived() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.written
}

// Retain holds the body for a reader until its Release and counts it on the share of caller, whose reader it is (empty: nobody's). It
// reports false when nobody holds the body any more, so that there is nothing to read, and when the caller's share cannot take it.
func (a *Arrival) Retain(caller string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.holders == 0 || a.file != nil && a.payers[caller] == 0 && !a.spool.charge(a.length, caller) {
		return false
	}
	a.payers[caller]++
	a.holders++
	return true
}

// Release ends a Retain of caller; the last holder removes the spool file and returns its budget.
func (a *Arrival) Release(caller string) error {
	a.mu.Lock()
	if a.payers[caller]--; a.payers[caller] == 0 && a.file != nil {
		a.spool.discharge(a.length, caller)
	}
	a.holders--
	free := a.free
	if a.holders > 0 {
		free = nil
	}
	a.mu.Unlock()
	if free == nil {
		return nil
	}
	return free()
}

// ReadAt reads into p from offset off and waits until at least one byte is there. It returns fewer bytes than p holds when fewer have
// arrived, io.EOF at the end of the body, the error the body ended with once it has, whatever arrived before, and the error of ctx when
// that ends first. The reader holds the body ([Arrival.Retain]); whose it is makes no difference, unlike in a [Window].
func (a *Arrival) ReadAt(ctx context.Context, _ string, p []byte, off int64) (int, error) {
	if off >= a.length {
		return 0, io.EOF
	}
	for {
		a.mu.Lock()
		written, ended, err, more := a.written, a.ended, a.err, a.more
		a.mu.Unlock()
		switch {
		case err != nil:
			return 0, err
		case written > off:
			p = p[:min(int64(len(p)), written-off)]
			if a.file == nil {
				return copy(p, a.mem[off:]), nil
			}
			return a.file.ReadAt(p, off)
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

// advance notes that n bytes are written.
func (a *Arrival) advance(n int64) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.written = n
	a.wake()
}

// finish ends the arrival: with nil when the body is whole, else with why it is not.
func (a *Arrival) finish(err error) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ended, a.err = true, err
	a.wake()
}

// wake wakes the readers that wait. The caller holds mu.
func (a *Arrival) wake() {
	close(a.more)
	a.more = make(chan struct{})
}

// letGo is the Close of owner: free runs now, or when the last reader releases the body.
func (a *Arrival) letGo(free func() error, owner string) error {
	a.mu.Lock()
	a.free = free
	a.mu.Unlock()
	return a.Release(owner)
}

package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
)

// Idle detects a transfer in which no byte moved for d (R-STOR-033): body
// transfers have no fixed total timeout, they fail when they stall. It cancels
// the context of the request when the timer fires.
type Idle struct {
	d      time.Duration
	cancel context.CancelFunc
	mu     sync.Mutex
	t      *time.Timer
	fired  atomic.Bool
}

func NewIdle(d time.Duration, cancel context.CancelFunc) *Idle {
	return &Idle{d: d, cancel: cancel}
}

func (w *Idle) Touch() {
	if w == nil || w.d <= 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.t == nil {
		w.t = time.AfterFunc(w.d, func() { w.fired.Store(true); w.cancel() })
		return
	}
	w.t.Reset(w.d)
}

func (w *Idle) stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.t != nil {
		w.t.Stop()
	}
}

// Stalled returns the error a stalled transfer fails with, or nil.
func (w *Idle) Stalled(op, key string) error {
	if w == nil || !w.fired.Load() {
		return nil
	}
	return &object.StoreError{
		Op: op, Key: key, Kind: object.KindTransient,
		Err: fmt.Errorf("no byte moved for %s: %w", w.d, io.ErrUnexpectedEOF),
	}
}

// Seeker wraps a request body: every read or seek counts as progress, the end of
// the body stops the timer (the wait for the answer is bounded by the response
// header timeout instead).
type Seeker struct {
	RS io.ReadSeeker
	W  *Idle
}

func (s *Seeker) Read(p []byte) (int, error) {
	s.W.Touch()
	n, err := s.RS.Read(p)
	if errors.Is(err, io.EOF) {
		s.W.stop()
	} else {
		s.W.Touch()
	}
	return n, err
}

func (s *Seeker) Seek(off int64, whence int) (int64, error) {
	s.W.Touch()
	return s.RS.Seek(off, whence)
}

// Body wraps a response body: reads count as progress, Close ends the watch and
// the request context.
type Body struct {
	io.ReadCloser
	W      *Idle
	Cancel context.CancelFunc
	Op     string
	Key    string
}

// Read arms the watch only while it waits for the network: a consumer that stops reading (a restore worker busy elsewhere, a
// streaming copy whose upload retries) is not a stalled store, so the timer is off between two reads.
func (b *Body) Read(p []byte) (int, error) {
	b.W.Touch()
	n, err := b.ReadCloser.Read(p)
	b.W.stop()
	if err != nil && !errors.Is(err, io.EOF) {
		if serr := b.W.Stalled(b.Op, b.Key); serr != nil {
			return n, serr
		}
	}
	return n, err
}

func (b *Body) Close() error {
	b.W.stop()
	err := b.ReadCloser.Close()
	b.Cancel()
	return err
}

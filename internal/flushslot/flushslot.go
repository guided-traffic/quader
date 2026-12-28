// Package flushslot is the turn of the flushes of a write-only buffer (architecture.md R-ARCH-032, Q-ARCH-48830). A flush takes its batch
// out of the buffer before it writes it, so a second flush beside it finds nothing and would report success while the batch is still on its
// way. Every flush of the buffer therefore holds the buffer's [Slot] from before it takes the batch until the batch is written, dropped or
// back in the buffer.
//
// Standard library only: a leaf every layer may import.
package flushslot

import (
	"context"
	"sync"
)

// Slot is held by one flush at a time. The zero value is free and ready to use; a Slot must not be copied after its first use.
type Slot struct {
	once sync.Once
	held chan struct{}
}

// Take waits until the slot is free and takes it, as long as ctx lives. When ctx has ended it returns the context's error and has taken
// nothing; after nil the caller owes a [Slot.Free].
func (s *Slot) Take(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s.turn() <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Free gives back the slot its caller took.
func (s *Slot) Free() { <-s.turn() }

func (s *Slot) turn() chan struct{} {
	s.once.Do(func() { s.held = make(chan struct{}, 1) })
	return s.held
}

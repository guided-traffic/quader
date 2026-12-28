package flushslot

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

// R-ARCH-032: the slot is held by one flush at a time, another waits for it as long as its context lives, and an ended context takes
// nothing, also of a free slot. Unit, on the test's own clock, no data.
func TestR_ARCH_032_TheSlotIsHeldByOneFlushAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Slot
		ended, cancel := context.WithCancel(t.Context())
		cancel()
		if err := s.Take(ended); !errors.Is(err, context.Canceled) {
			t.Fatalf("a take of the free slot with an ended context answered %v", err)
		}
		if err := s.Take(t.Context()); err != nil {
			t.Fatal(err)
		}
		waiting, giveUp := context.WithCancel(t.Context())
		gaveUp, second := make(chan error, 1), make(chan error, 1)
		go func() { gaveUp <- s.Take(waiting) }()
		go func() { second <- s.Take(t.Context()) }()
		synctest.Wait()
		if len(gaveUp)+len(second) != 0 {
			t.Fatal("a second take returned while the slot was held")
		}
		giveUp()
		if err := <-gaveUp; !errors.Is(err, context.Canceled) {
			t.Fatalf("a take whose context ended while it waited answered %v", err)
		}
		s.Free()
		if err := <-second; err != nil {
			t.Fatalf("the take after the slot was freed: %v", err)
		}
		s.Free()
	})
}

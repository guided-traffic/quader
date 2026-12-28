package filelinks

import (
	"context"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/flushslot"
)

// UsesFlushInterval is how often a replica adds the downloads it counted to their links (R-STOR-113).
const UsesFlushInterval = 30 * time.Second

// usesFlushTimeout bounds one flush of the loop.
const usesFlushTimeout = 10 * time.Second

// uses is the write-only buffer of the counted downloads (R-ARCH-032): a served download writes it, nothing on the request path
// reads it, and a flush writes one row per link however often the link was used.
type uses struct {
	mu      sync.Mutex
	pending map[string]*Use
	// writing is held by the flush that writes, until its batch is written or lost.
	writing flushslot.Slot
}

// NoteUse counts one download through the link now: the answer carried the file's content.
func (s *Service) NoteUse(id string) {
	if id == "" {
		return
	}
	now := s.o.Now()
	s.uses.mu.Lock()
	defer s.uses.mu.Unlock()
	if s.uses.pending == nil {
		s.uses.pending = map[string]*Use{}
	}
	u := s.uses.pending[id]
	if u == nil {
		u = &Use{ID: id}
		s.uses.pending[id] = u
	}
	u.N++
	u.At = now
}

func (b *uses) take() []Use {
	b.mu.Lock()
	batch := b.pending
	b.pending = nil
	b.mu.Unlock()
	out := make([]Use, 0, len(batch))
	for _, u := range batch {
		out = append(out, *u)
	}
	return out
}

// FlushUses writes the counted downloads. A batch that fails is lost: the count is a figure for the publisher, not a record; the
// request log and the audit's downloads keep every download (R-OPS-054). A flush waits for the one that is writing, until ctx ends; it
// then returns the context's error and has taken nothing.
func (s *Service) FlushUses(ctx context.Context) error {
	if err := s.uses.writing.Take(ctx); err != nil {
		return err
	}
	defer s.uses.writing.Free()
	batch := s.uses.take()
	if len(batch) == 0 || s.o.Store == nil {
		return nil
	}
	return s.o.Store.NoteUses(ctx, batch)
}

// RunUses flushes the counted downloads every UsesFlushInterval until ctx ends.
func (s *Service) RunUses(ctx context.Context) {
	t := time.NewTicker(UsesFlushInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), usesFlushTimeout)
			if err := s.FlushUses(fctx); err != nil {
				s.o.Log.Warn("the downloads of links were not written", "error", err)
			}
			cancel()
		}
	}
}

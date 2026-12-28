package formattest

import (
	"context"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/docstamp"
)

// Stamps is the in-memory docstamp.Port a twin of a data port embeds: Hosts that share the twin share the dates, as replicas share the
// table. It dates by the Host's clock ([Clocked]).
type Stamps struct {
	mu  sync.Mutex
	now func() time.Time
	at  map[[32]byte]stamp
}

type stamp struct {
	content [32]byte
	at      time.Time
}

var _ docstamp.Port = (*Stamps)(nil)

// UseClock implements Clocked.
func (s *Stamps) UseClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

// DocumentDate implements docstamp.Port as the statements of document_stamps.sql do.
func (s *Stamps) DocumentDate(_ context.Context, document, content [32]byte) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	last, ok := s.at[document]
	if ok && last.content == content {
		return last.at, nil
	}
	at := now().UTC().Truncate(time.Second)
	if ok && !at.After(last.at) {
		at = last.at.Add(time.Second)
	}
	if s.at == nil {
		s.at = map[[32]byte]stamp{}
	}
	s.at[document] = stamp{content: content, at: at}
	return at, nil
}

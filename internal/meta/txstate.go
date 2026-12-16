package meta

import (
	"context"
	"maps"
	"sync"
)

// TxState implements the hook and slot half of Tx. The PostgreSQL transaction
// of internal/meta/postgres embeds it, and so do the fake transactions of unit
// tests, which then run the hooks the way a runner does with RunBefore,
// RunAfter and RunRollback.
//
// The zero value is ready to use. A TxState belongs to one attempt.
type TxState struct {
	mu sync.Mutex
	// before holds the pre-commit hooks per stage, ran how many of each stage have run, and at the stage of the hook that runs.
	before   [stages][]func(context.Context, Tx) error
	ran      [stages]int
	at       Stage
	after    []func()
	rollback []func()
	values   map[any]any
}

// Before implements Tx.
func (s *TxState) Before(fn func(context.Context, Tx) error) { s.BeforeAt(StageWork, fn) }

// BeforeAt implements Tx.
func (s *TxState) BeforeAt(stage Stage, fn func(context.Context, Tx) error) {
	if stage < 0 || stage >= stages {
		panic("meta: a pre-commit hook of an unknown stage")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stage < s.at {
		// It would run while the transaction holds the rows of the stage that runs, which is what the stages are for.
		panic("meta: a pre-commit hook registered a hook of an earlier stage")
	}
	s.before[stage] = append(s.before[stage], fn)
}

// After implements Tx.
func (s *TxState) After(fn func()) {
	s.mu.Lock()
	s.after = append(s.after, fn)
	s.mu.Unlock()
}

// OnRollback implements Tx.
func (s *TxState) OnRollback(fn func()) {
	s.mu.Lock()
	s.rollback = append(s.rollback, fn)
	s.mu.Unlock()
}

// HookMark is a position in the hooks of a transaction attempt, with the values
// the slot held there and the restores of those that change in place.
type HookMark struct {
	before          [stages]int
	after, rollback int
	values          map[any]any
	rewinds         []func()
}

// Rewindable is a value of the slot that its step changes in place and that a
// hook the step registered holds as well: a pending raise, a list of notes, a
// record of what was raised. A copy of the slot keeps the pointer, so work undone
// to a savepoint would still reach the commit through the hook; Mark therefore
// asks the value for a function that puts it back as it is, and Discard runs it
// (storage.md Q-STOR-776). A value the step only replaces needs nothing.
type Rewindable interface {
	Checkpoint() (restore func())
}

// Mark returns the current position of the hooks, a copy of the values and the
// checkpoints of the Rewindable ones, for [TxState.Discard].
func (s *TxState) Mark() HookMark {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := HookMark{after: len(s.after), rollback: len(s.rollback), values: maps.Clone(s.values)}
	for i := range s.before {
		m.before[i] = len(s.before[i])
	}
	for _, v := range s.values {
		if r, ok := v.(Rewindable); ok {
			m.rewinds = append(m.rewinds, r.Checkpoint())
		}
	}
	return m
}

// Discard forgets the Before and After hooks registered since the mark, runs
// the OnRollback hooks registered since it and puts the values back as they were
// at the mark: the work that registered them was undone inside the transaction (a
// rollback to a savepoint), so it must neither write at commit, nor keep what it
// holds, nor leave a value a later step decides on (a pending claim, a check the
// commit confirms), also inside a value a kept hook holds ([Rewindable]). The
// transaction goes on.
func (s *TxState) Discard(m HookMark) {
	for _, restore := range m.rewinds {
		restore()
	}
	s.mu.Lock()
	s.values = m.values
	var undo []func()
	for i := range s.before {
		if len(s.before[i]) > m.before[i] {
			s.before[i] = s.before[i][:m.before[i]]
			s.ran[i] = min(s.ran[i], m.before[i])
		}
	}
	if len(s.after) > m.after {
		s.after = s.after[:m.after]
	}
	if len(s.rollback) > m.rollback {
		undo = append(undo, s.rollback[m.rollback:]...)
		s.rollback = s.rollback[:m.rollback]
	}
	s.mu.Unlock()
	for _, fn := range undo {
		fn()
	}
}

// Value implements Tx.
func (s *TxState) Value(key any) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values[key]
}

// SetValue implements Tx.
func (s *TxState) SetValue(key, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values == nil {
		s.values = map[any]any{}
	}
	s.values[key] = v
}

// RunBefore runs the pre-commit hooks on tx, the transaction that embeds s:
// stage by stage, and within a stage in registration order. A hook may register
// another, which runs once every hook of an earlier stage, and every one
// registered before it in its own, has run. The first error stops the run and is
// returned.
func (s *TxState) RunBefore(ctx context.Context, tx Tx) error {
	for {
		fn := s.nextBefore()
		if fn == nil {
			return nil
		}
		if err := fn(ctx, tx); err != nil {
			return err
		}
	}
}

// nextBefore takes the next pre-commit hook to run, nil when every one ran.
func (s *TxState) nextBefore() func(context.Context, Tx) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.before {
		if s.ran[i] < len(s.before[i]) {
			fn := s.before[i][s.ran[i]]
			s.ran[i]++
			s.at = Stage(i)
			return fn
		}
	}
	return nil
}

// RunAfter runs the After hooks and drops every hook and value: the attempt is
// over. Call it once COMMIT succeeded.
func (s *TxState) RunAfter() {
	s.mu.Lock()
	after := s.after
	s.before, s.ran, s.at, s.after, s.rollback, s.values = [stages][]func(context.Context, Tx) error{}, [stages]int{}, StageWork, nil, nil, nil
	s.mu.Unlock()
	for _, f := range after {
		f()
	}
}

// RunRollback runs the OnRollback hooks and drops every hook and value. Call it
// when the attempt ended without a commit.
func (s *TxState) RunRollback() {
	s.mu.Lock()
	rb := s.rollback
	s.before, s.ran, s.at, s.after, s.rollback, s.values = [stages][]func(context.Context, Tx) error{}, [stages]int{}, StageWork, nil, nil, nil
	s.mu.Unlock()
	for _, f := range rb {
		f()
	}
}

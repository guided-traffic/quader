package meta

import (
	"context"
	"testing"
)

// TestR_API_014_DiscardForgetsTheHooksOfUndoneWork: the hooks of work that was
// rolled back to a savepoint neither write at commit nor keep what they hold.
func TestR_API_014_DiscardForgetsTheHooksOfUndoneWork(t *testing.T) {
	var s TxState
	var ran []string
	s.Before(func(context.Context, Tx) error { ran = append(ran, "before-kept"); return nil })
	mark := s.Mark()
	s.Before(func(context.Context, Tx) error { ran = append(ran, "before-dropped"); return nil })
	s.After(func() { ran = append(ran, "after-dropped") })
	s.OnRollback(func() { ran = append(ran, "rollback-ran") })
	s.Discard(mark)
	if len(ran) != 1 || ran[0] != "rollback-ran" {
		t.Fatalf("after Discard: %v", ran)
	}
	if err := s.RunBefore(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	s.RunAfter()
	if len(ran) != 2 || ran[1] != "before-kept" {
		t.Fatalf("at commit: %v", ran)
	}
}

// TestR_STOR_019_DiscardPutsTheValuesBackAsTheyWereAtTheMark: a value the undone work set or replaced (a claim it decided to write,
// a check the commit confirms) is gone after Discard, and a value set before the mark stays.
func TestR_STOR_019_DiscardPutsTheValuesBackAsTheyWereAtTheMark(t *testing.T) {
	type key string
	var s TxState
	s.SetValue(key("kept"), 1)
	s.SetValue(key("replaced"), []string{"a"})
	mark := s.Mark()
	s.SetValue(key("replaced"), []string{"a", "b"})
	s.SetValue(key("new"), true)
	s.Discard(mark)
	if got, _ := s.Value(key("replaced")).([]string); len(got) != 1 {
		t.Errorf("a value replaced after the mark: %v", got)
	}
	if s.Value(key("new")) != nil || s.Value(key("kept")) != 1 {
		t.Errorf("after Discard: new %v, kept %v", s.Value(key("new")), s.Value(key("kept")))
	}
}

// counter is a value of the slot that its step changes in place and a hook holds.
type counter struct{ n int }

func (c *counter) Checkpoint() func() {
	n := c.n
	return func() { c.n = n }
}

// TestR_STOR_019_DiscardRewindsAValueAKeptHookHolds: a value a hook registered before the mark holds, changed in place by the undone
// work, is put back for that hook too (Q-STOR-776), so the commit acts only on what the kept work added.
func TestR_STOR_019_DiscardRewindsAValueAKeptHookHolds(t *testing.T) {
	type key struct{}
	var s TxState
	c := &counter{n: 1}
	s.SetValue(key{}, c)
	var seen int
	s.Before(func(context.Context, Tx) error { seen = c.n; return nil })
	mark := s.Mark()
	s.Value(key{}).(*counter).n++
	s.Discard(mark)
	if err := s.RunBefore(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if seen != 1 || s.Value(key{}) != c {
		t.Fatalf("the hook saw %d, the slot holds %v; want 1 and the same value", seen, s.Value(key{}))
	}
}

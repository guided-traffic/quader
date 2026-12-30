package replay

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_HA_054_AHandlerLooksOverItsEntriesBeforeTheFirstIsApplied: a handler with a survey gets its own entries, of all its events, once
// and in the replay's order, before any entry is applied, and finds the result in every Apply; an object that does not authenticate is not
// among them. A handler without a survey finds nil, and so does one whose survey panics; the replay goes on. No database.
func TestR_HA_054_AHandlerLooksOverItsEntriesBeforeTheFirstIsApplied(t *testing.T) {
	var steps []string
	found := map[string]any{}
	apply := func(_ context.Context, _ meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
		steps = append(steps, "apply "+o.ID)
		found[o.ID] = env.Survey
		return o.Result(journal.Applied, ""), nil
	}
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"surveytest.first", "surveytest.second"}, Apply: apply,
		Survey: func(entries []journal.Object) any {
			for _, o := range entries {
				steps = append(steps, "survey "+o.ID)
			}
			return len(entries)
		},
	})
	journal.Register(journal.Handler{Domain: "test", Events: []string{"surveytest.plain"}, Apply: apply})
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"surveytest.panic"}, Apply: apply, Survey: func([]journal.Object) any { panic("no survey") },
	})
	s := &memStore{objs: map[string][]byte{}}
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	for n, event := range []string{"surveytest.plain", "surveytest.second", "surveytest.panic", "surveytest.first", "surveytest.first"} {
		o := put(t, s, n+1, now.Add(time.Duration(n+1)*time.Second), event)
		if n == 4 {
			s.objs[journal.Key(prefix, o)] = []byte(`{}`) // does not authenticate
		}
	}
	sum, err := New(Options{DB: &fakeRunner{}, Reader: reader(s, now)}).Replay(t.Context(), journal.ReplayOptions{RestoredTo: now})
	if err != nil || sum.Counts[journal.Applied] != 4 {
		t.Fatalf("%v, %v; want four entries applied", sum, err)
	}
	want := []string{"survey " + id(2), "survey " + id(4), "apply " + id(1), "apply " + id(2), "apply " + id(3), "apply " + id(4)}
	if !slices.Equal(steps, want) {
		t.Errorf("steps %v, want %v", steps, want)
	}
	if found[id(1)] != nil || found[id(2)] != 2 || found[id(3)] != nil || found[id(4)] != 2 {
		t.Errorf("the entries found %v, want 2 for the handler with a survey and nil for the others", found)
	}
}

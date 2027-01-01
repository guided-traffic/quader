package replay

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// R-CI-020 (Q-CI-11): a replayed mapping disable suspends the later mappings of its tier, and the replay prints each as
// suspended, on a line of its own with its detail.
func TestR_CI_020_TheReplayPrintsTheFurtherResultsOfAnEntry(t *testing.T) {
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"alsotest.disable"},
		Apply: func(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
			r := o.Result(journal.Applied, "gitlab/first")
			later := o.Result(journal.Suspended, "gitlab/later")
			later.Detail = []byte(`{"reason":"first_match_fall_through"}`)
			r.Also = []journal.Result{later}
			return r, nil
		},
	})
	s := &memStore{objs: map[string][]byte{}}
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	put(t, s, 1, now.Add(time.Second), "alsotest.disable")
	rd := reader(s, now)
	var out bytes.Buffer
	sum, err := New(Options{DB: &fakeRunner{}, Reader: rd}).Replay(t.Context(), journal.ReplayOptions{RestoredTo: now, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	want := "\"alsotest.disable\" \"gitlab/first\" " + id(1) + " applied\n" +
		"\"alsotest.disable\" \"gitlab/later\" " + id(1) + " suspended\n" +
		`  {"reason":"first_match_fall_through"}` + "\n"
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}
	if sum.Counts[journal.Applied] != 1 || sum.Counts[journal.Suspended] != 1 || !strings.Contains(sum.Results[1].Subject, "later") {
		t.Errorf("summary = %+v", sum)
	}
}

// R-HA-054 (Q-HA-77310): an object that is switched off already and stores more than the journaled state is in effect, with a note that is
// counted as a warning, in the event too, and with that state, which the note asks to compare. The detail of any other entry in effect is not printed.
func TestR_HA_054_TheReplayPrintsTheStateOfAnObjectThatKeepsMore(t *testing.T) {
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"keepstest.updated"},
		Apply: func(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
			r := o.Result(journal.AlreadyInEffect, "gitlab/off").KeepsMore([]byte(`{"enabled":true}`))
			within := o.Result(journal.AlreadyInEffect, "gitlab/within")
			within.Detail = []byte(`{"enabled":false}`)
			r.Also = []journal.Result{within}
			return r, nil
		},
	})
	s := &memStore{objs: map[string][]byte{}}
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	put(t, s, 1, now.Add(time.Second), "keepstest.updated")
	var out bytes.Buffer
	rec := &recorded{}
	sum, err := New(Options{DB: &fakeRunner{}, Reader: reader(s, now), Recorder: rec}).Replay(t.Context(), journal.ReplayOptions{RestoredTo: now, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	want := "\"keepstest.updated\" \"gitlab/off\" " + id(1) + " already in effect\n" +
		"  warning: " + journal.NoteKeepsMore + "\n" +
		`  {"enabled":true}` + "\n" +
		"\"keepstest.updated\" \"gitlab/within\" " + id(1) + " already in effect\n"
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}
	if len(sum.Warnings) != 1 || sum.Counts[journal.Suspended] != 0 {
		t.Errorf("summary = %+v", sum)
	}
	if got := string(rec.details["warnings"]); got != "1" {
		t.Errorf("the event counts %q warnings, want 1: a later run has no other sign of the object", got)
	}
}

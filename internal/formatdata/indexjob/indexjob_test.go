package indexjob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_STOR_019_ARefusedUnitLeavesNoRaise: a copy's unit runs in a savepoint (Q-STOR-763); the raise of a unit the target refuses goes
// with it, also when an earlier unit's raise already holds the transaction's pending raises (Q-STOR-776), so the pre-commit step raises
// and builds only what the accepted unit changed.
func TestR_STOR_019_ARefusedUnitLeavesNoRaise(t *testing.T) {
	r := Raiser[int64]{Slot: "test"}
	tx := &meta.TxState{}
	r.Add(tx, 7, []string{"stable"}, true, nil) // the accepted unit
	mark := tx.Mark()
	r.Add(tx, 7, []string{"testing"}, true, nil) // the refused unit: another unit of the same target
	r.Add(tx, 8, []string{"stable"}, true, nil)  // and another repository
	tx.Discard(mark)

	p, _ := tx.Value(slotKey{"test"}).(*pendingRaises[int64])
	if p == nil {
		t.Fatal("the accepted unit's raise is gone")
	}
	if ids := slices.Sorted(maps.Keys(p.repos)); !slices.Equal(ids, []int64{7}) {
		t.Fatalf("pending raises of repositories %v, want [7]", ids)
	}
	if units := slices.Sorted(maps.Keys(p.repos[7].units)); !slices.Equal(units, []string{"stable"}) || !p.repos[7].changed {
		t.Fatalf("pending raise of repository 7: units %v, changed %t; want [stable], true", units, p.repos[7].changed)
	}
}

// TestR_REPO_081_ThePreCommitStepRaisesThenBuildsThenReads: per repository in the order of its id, one raise of its units in their order,
// the build of a change, then the readers with the raised numbers; two formats' raisers keep slots of their own.
func TestR_REPO_081_ThePreCommitStepRaisesThenBuildsThenReads(t *testing.T) {
	var log []string
	r := Raiser[int64]{
		Slot:  "a",
		Count: func(context.Context, meta.Tx) error { log = append(log, "count"); return nil },
		Raise: func(_ context.Context, _ meta.Tx, repoID int64, units []string) (map[string]int64, error) {
			log = append(log, "raise", units[0])
			out := map[string]int64{}
			for i, u := range units {
				out[u] = repoID*10 + int64(i)
			}
			return out, nil
		},
		Enqueue: func(_ context.Context, _ meta.Tx, repoID int64) error {
			log = append(log, "build")
			return nil
		},
	}
	other := Raiser[int64]{Slot: "b"}
	tx := &meta.TxState{}
	var got map[string]int64
	r.Add(tx, 9, []string{"z", "a"}, true, func(_ context.Context, _ meta.Tx, raised map[string]int64) error {
		got = raised
		log = append(log, "read")
		return nil
	})
	r.Add(tx, 3, []string{"m"}, false, nil)
	other.Add(tx, 1, []string{"x"}, true, nil)
	if p, _ := tx.Value(slotKey{"b"}).(*pendingRaises[int64]); p == nil || len(p.repos) != 1 {
		t.Fatal("the second format's raise is not in a slot of its own")
	}
	p, _ := tx.Value(slotKey{"a"}).(*pendingRaises[int64])
	if err := r.atCommit(context.Background(), tx, p); err != nil {
		t.Fatal(err)
	}
	if want := []string{"count", "raise", "m", "raise", "a", "build", "read"}; !slices.Equal(log, want) {
		t.Fatalf("the step ran %v, want %v", log, want)
	}
	if got["a"] != 90 || got["z"] != 91 {
		t.Fatalf("the reader got %v", got)
	}
}

// TestR_REPO_011_AWriteIsHeldToTheSettingsBeforeItsUnitsAreRaised: the repositories a write goes by are locked in one call in the order of
// their ids and then held to their settings, all before the raise of the first unit; a repository only a refused unit named is not
// among them.
func TestR_REPO_011_AWriteIsHeldToTheSettingsBeforeItsUnitsAreRaised(t *testing.T) {
	var log []string
	note := func(what string, id int64) error { log = append(log, fmt.Sprintf("%s %d", what, id)); return nil }
	r := Raiser[int64]{
		Slot:   "test",
		Settle: func(_ context.Context, _ meta.Tx, repoID int64) error { return note("settle", repoID) },
		Count:  func(context.Context, meta.Tx) error { log = append(log, "count"); return nil },
		Raise: func(_ context.Context, _ meta.Tx, repoID int64, _ []string) (map[string]int64, error) {
			return nil, note("raise", repoID)
		},
		share: func(_ context.Context, _ meta.Tx, repoIDs []int64) error {
			log = append(log, fmt.Sprintf("share %v", repoIDs))
			return nil
		},
	}
	tx := &meta.TxState{}
	r.Add(tx, 3, []string{"stable"}, false, nil)
	r.GoesBy(tx, 9)
	mark := tx.Mark()
	r.GoesBy(tx, 5) // the refused unit
	tx.Discard(mark)
	r.GoesBy(tx, 3)
	r.GoesBy(tx, 9)
	if err := tx.RunBefore(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"share [3 9]", "settle 3", "settle 9", "count", "raise 3"}; !slices.Equal(log, want) {
		t.Fatalf("the steps ran %v, want %v", log, want)
	}
}

// TestR_REPO_011_AWriteTheSettingsRefuseRaisesNothing: the refusal of the settings ends the commit step before a unit is raised.
func TestR_REPO_011_AWriteTheSettingsRefuseRaisesNothing(t *testing.T) {
	refused := errors.New("refused")
	r := Raiser[int64]{
		Slot:   "test",
		Settle: func(context.Context, meta.Tx, int64) error { return refused },
		Raise: func(context.Context, meta.Tx, int64, []string) (map[string]int64, error) {
			t.Error("a unit was raised")
			return nil, nil
		},
		share: func(context.Context, meta.Tx, []int64) error { return nil },
	}
	tx := &meta.TxState{}
	r.Add(tx, 3, []string{"stable"}, true, nil)
	r.GoesBy(tx, 3)
	if err := tx.RunBefore(t.Context(), tx); !errors.Is(err, refused) {
		t.Fatalf("the commit step answered %v, want the refusal", err)
	}
}

// TestR_REPO_011_AWriteNamesItsSettingsBeforeTheirStageEnds: a hook of a later stage that names a repository to GoesBy panics, as one that
// registers a hook of an earlier stage does: the locks are taken, and the write would commit without this one.
func TestR_REPO_011_AWriteNamesItsSettingsBeforeTheirStageEnds(t *testing.T) {
	r := Raiser[int64]{Slot: "test", share: func(_ context.Context, _ meta.Tx, repoIDs []int64) error {
		if !slices.Equal(repoIDs, []int64{1}) {
			t.Errorf("the locks of %v were taken, want those of [1]", repoIDs)
		}
		return nil
	}}
	tx := &meta.TxState{}
	r.GoesBy(tx, 1)
	tx.BeforeAt(meta.StageRepositoryRows, func(_ context.Context, tx meta.Tx) error {
		defer func() {
			if recover() == nil {
				t.Error("a repository was named after the locks of the settings were taken, and nothing said so")
			}
		}()
		r.GoesBy(tx, 2)
		return nil
	})
	if err := tx.RunBefore(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
}

// TestR_REPO_081_TheStateOfAUnit: a failed build stays failed; changes no build published are pending; else current.
func TestR_REPO_081_TheStateOfAUnit(t *testing.T) {
	for _, c := range []struct {
		stored        string
		change, built int64
		want          string
	}{
		{StateFailed, 3, 2, StateFailed},
		{StateCurrent, 3, 2, StatePending},
		{StatePending, 3, 3, StateCurrent},
	} {
		if got := StateOf(c.stored, c.change, c.built); got != c.want {
			t.Errorf("StateOf(%q, %d, %d) = %q, want %q", c.stored, c.change, c.built, got, c.want)
		}
	}
}

// TestR_API_090_AWaitForANumberTheUnitHasNotBeenGivenEndsAtOnce: a number above the unit's change number, which no build publishes, is
// answered with the state after one read; the unit's own change number is waited for until a build published it. Unit, one tick
// (250 ms), no data.
func TestR_API_090_AWaitForANumberTheUnitHasNotBeenGivenEndsAtOnce(t *testing.T) {
	type unit struct{ change, built int64 }
	facts := func(u unit) (change, built int64, state string) {
		return u.change, u.built, StateOf("", u.change, u.built)
	}
	due := func(context.Context, time.Duration) (bool, error) {
		t.Error("the queue was asked about a unit whose build has not failed")
		return false, nil
	}
	for _, c := range []struct {
		name  string
		rows  []unit // what the reads find, the last one from then on
		seq   int64
		reads int
	}{
		{"above the change number", []unit{{7, 6}}, 8, 1},
		{"above the change number of a unit that is current", []unit{{7, 7}}, 1 << 62, 1},
		{"published", []unit{{7, 6}}, 6, 1},
		{"published by the next build", []unit{{7, 6}, {7, 7}}, 7, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			reads := 0
			read := func(context.Context) (unit, bool, error) {
				reads++
				return c.rows[min(reads, len(c.rows))-1], true, nil
			}
			got, found, err := Wait(t.Context(), read, facts, due, c.seq, 2*time.Second)
			if err != nil || !found || got != c.rows[len(c.rows)-1] || reads != c.reads {
				t.Fatalf("Wait = %+v, %t, %v after %d reads; want %+v after %d", got, found, err, reads, c.rows[len(c.rows)-1], c.reads)
			}
		})
	}
}

// TestR_API_090_AWaitEndsWhenTheBuildFailedAndNoneIsDue: a wait for a unit whose build has failed ends once no build runs or is due before
// the wait's own end, with the row read after that answer; while one is, it goes on to the publish. The rows and the queue's answers are
// given, so nothing depends on time but the poll. Unit, at most two ticks (500 ms), no data.
func TestR_API_090_AWaitEndsWhenTheBuildFailedAndNoneIsDue(t *testing.T) {
	const maxWait = time.Minute // a wait that misses its end fails the test's context instead of passing late
	failed, published := unitRow{7, 6, StateFailed}, unitRow{7, 7, StateCurrent}
	broken := errors.New("the queue cannot be read")
	for _, c := range []struct {
		name  string
		rows  []unitRow // what the reads find, the last one from then on
		due   []bool    // what the queue answers, one per question
		err   error     // the queue's error instead
		reads int
	}{
		{name: "none is due", rows: []unitRow{failed}, due: []bool{false}, reads: 2},
		{name: "none is due, and the last one published before the queue was asked", rows: []unitRow{failed, published}, due: []bool{false}, reads: 2},
		{name: "the failed build is run again and publishes", rows: []unitRow{failed, published}, due: []bool{true}, reads: 2},
		{name: "the failed build is run again and fails for good", rows: []unitRow{failed}, due: []bool{true, false}, reads: 3},
		{name: "the queue cannot be read", rows: []unitRow{failed}, err: broken, reads: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			reads, asked := 0, 0
			read := func(context.Context) (unitRow, bool, error) {
				reads++
				return c.rows[min(reads, len(c.rows))-1], true, nil
			}
			due := func(_ context.Context, within time.Duration) (bool, error) {
				if within <= 0 || within > maxWait {
					t.Errorf("the queue was asked about the next %s of a wait of %s", within, maxWait)
				}
				asked++
				if c.err != nil {
					return false, c.err
				}
				return c.due[min(asked, len(c.due))-1], nil
			}
			got, found, err := Wait(ctx, read, unitRow.facts, due, 7, maxWait)
			want := c.rows[len(c.rows)-1]
			if !errors.Is(err, c.err) || !found || got != want || reads != c.reads || asked != max(1, len(c.due)) {
				t.Fatalf("Wait = %+v, %t, %v after %d reads and %d questions; want %+v, %v after %d and %d",
					got, found, err, reads, asked, want, c.err, c.reads, max(1, len(c.due)))
			}
		})
	}
}

// unitRow is a unit's row as a format's data port reads it.
type unitRow struct {
	change, built int64
	state         string
}

func (u unitRow) facts() (change, built int64, state string) { return u.change, u.built, u.state }

// onceQueued is a queue that holds one waiting job: an enqueue merges its arguments as the kind's coalesce mode does.
type onceQueued struct{ args json.RawMessage }

func (q *onceQueued) Enqueue(_ context.Context, _ meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error) {
	if q.args == nil {
		raw, err := json.Marshal(e.Args)
		q.args = raw
		return jobs.Result{Created: true}, err
	}
	if e.MergeArgs != nil {
		if merged, changed := e.MergeArgs(q.args); changed {
			q.args = merged
		}
	}
	return jobs.Result{}, nil
}

func (q *onceQueued) Running(context.Context, meta.Tx, string) (jobs.Job, bool, error) {
	return jobs.Job{}, false, nil
}

// TestR_DEB_019_TheRequestToJudgeDatesIsKeptByTheJobThatWaits: whatever else asks for the one index job of a repository, before or after it,
// the job that runs judges the dates of the remote's releases, and a reindex stays one.
func TestR_DEB_019_TheRequestToJudgeDatesIsKeptByTheJobThatWaits(t *testing.T) {
	ctx := context.Background()
	dates := func(q Queue) error { return EnqueueDates(ctx, nil, q, "deb-index", 7) }
	build := func(q Queue) error { return Enqueue(ctx, nil, q, "deb-index", 7, 0) }
	reindex := func(q Queue) error { _, _, err := Reindex(ctx, nil, q, "deb-index", 7, ""); return err }
	for name, c := range map[string]struct {
		order []func(Queue) error
		want  Args
	}{
		"alone":            {[]func(Queue) error{dates}, Args{Dates: true}},
		"after a build":    {[]func(Queue) error{build, dates}, Args{Dates: true}},
		"before a build":   {[]func(Queue) error{dates, build}, Args{Dates: true}},
		"after a reindex":  {[]func(Queue) error{reindex, dates}, Args{Full: true, Reindex: true, Dates: true}},
		"before a reindex": {[]func(Queue) error{dates, reindex}, Args{Full: true, Reindex: true, Dates: true}},
	} {
		q := &onceQueued{}
		for _, ask := range c.order {
			if err := ask(q); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		var got Args
		if err := json.Unmarshal(q.args, &got); err != nil || got != c.want {
			t.Errorf("%s: the job waits with %s, want %+v", name, q.args, c.want)
		}
	}
	if err := EnqueueDates(ctx, nil, nil, "deb-index", 7); err != nil {
		t.Errorf("without a queue: %v", err)
	}
}

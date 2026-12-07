package nuget

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_NUGET_025_TheReindexStepsToTheEndAndCountsAcrossAResume: the pass runs the steps from the checkpoint until a step reaches the
// end, saves the cursor and the counts after every step, and a pass resumed from a saved checkpoint continues after its cursor with the
// counts of the run before (R-HA-011); a failed step stops it with the last saved checkpoint.
func TestR_NUGET_025_TheReindexStepsToTheEndAndCountsAcrossAResume(t *testing.T) {
	steps := map[int64]ReindexStep{
		0:  {ReindexResult: ReindexResult{Cleared: 1, Queued: 2}, Next: 10},
		10: {ReindexResult: ReindexResult{Cleared: 0, Queued: 1}, Next: 20},
		20: {ReindexResult: ReindexResult{Cleared: 2, Queued: 2}, Next: 25, Done: true},
	}
	var asked []int64
	step := func(_ context.Context, after int64) (ReindexStep, error) {
		asked = append(asked, after)
		s, ok := steps[after]
		if !ok {
			return ReindexStep{}, errors.New("no step after " + strconv.FormatInt(after, 10))
		}
		return s, nil
	}
	var saved []reindexCheckpoint
	save := func(c reindexCheckpoint) error { saved = append(saved, c); return nil }

	cp := reindexCheckpoint{}
	if err := reindexPass(context.Background(), step, &cp, save); err != nil {
		t.Fatal(err)
	}
	if want := []int64{0, 10, 20}; !reflect.DeepEqual(asked, want) {
		t.Errorf("steps asked after %v, want %v", asked, want)
	}
	if want := (reindexCheckpoint{After: 25, ReindexResult: ReindexResult{Cleared: 3, Queued: 5}}); cp != want || len(saved) != 3 || saved[2] != want {
		t.Errorf("checkpoint %+v, saved %+v", cp, saved)
	}

	// A run released after the first step resumes from its checkpoint and records the counts of the whole reindex.
	asked, saved = nil, nil
	cp = reindexCheckpoint{After: 10, ReindexResult: ReindexResult{Cleared: 1, Queued: 2}}
	if err := reindexPass(context.Background(), step, &cp, save); err != nil {
		t.Fatal(err)
	}
	if want := []int64{10, 20}; !reflect.DeepEqual(asked, want) || cp.Cleared != 3 || cp.Queued != 5 {
		t.Errorf("resumed: asked %v, checkpoint %+v", asked, cp)
	}

	// A step that fails ends the pass with its error; the checkpoint stays at the last step that ended.
	saved = nil
	cp = reindexCheckpoint{After: 20}
	steps[20] = ReindexStep{Next: 22}
	if err := reindexPass(context.Background(), step, &cp, save); err == nil || cp.After != 22 || len(saved) != 1 {
		t.Errorf("failed step: err %v, checkpoint %+v, saved %d", err, cp, len(saved))
	}
}

// TestR_NUGET_028_TheLagIsTheLargestPerLabel: every local repository keeps its own value, 0 included, and the repositories beyond the
// label cap that share "_other" report the largest of theirs (R-OPS-007).
func TestR_NUGET_028_TheLagIsTheLargestPerLabel(t *testing.T) {
	rows := []SymbolIndexLag{
		{Repo: qname.Repo{Project: "it", Key: "a"}, Seconds: 12},
		{Repo: qname.Repo{Project: "it", Key: "b"}, Seconds: 0},
		{Repo: qname.Repo{Project: "it", Key: "c"}, Seconds: 30},
		{Repo: qname.Repo{Project: "it", Key: "d"}, Seconds: 7},
	}
	capped := map[string]bool{"it/a": true, "it/b": true}
	label := func(r qname.Repo) string {
		if capped[r.String()] {
			return r.String()
		}
		return "_other"
	}
	got := LagByLabel(rows, label)
	if want := map[string]float64{"it/a": 12, "it/b": 0, "_other": 30}; !reflect.DeepEqual(got, want) {
		t.Errorf("lag by label = %v, want %v", got, want)
	}
	if got := LagByLabel(nil, label); len(got) != 0 {
		t.Errorf("no repository: %v", got)
	}
}

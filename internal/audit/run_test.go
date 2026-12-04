package audit

import (
	"context"
	"encoding/json"
	"testing"
)

// R-OPS-056 (H-2343): the removals a system actor makes in a job's run name the job, so that the run's row joins them; a person's
// delete in a job, a system actor's event of another act, a delete that names no unit and a removal outside a job name none. Unit
// tier, microseconds.
func TestR_OPS_056_ARunsRemovalsNameItsJob(t *testing.T) {
	inRun := WithJob(context.Background(), "0193a1b2-run")
	system, person := Actor{Kind: "system", Name: "removal"}, Actor{Kind: "user", ID: "5f0e1111-2222-4333-8444-555566667711"}
	unit := json.RawMessage(`{"path":"left-pad/-/left-pad-1.0.0.tgz","package":"left-pad","unit":"left-pad"}`)
	jobOf := func(ctx context.Context, ev Event) any {
		var d map[string]any
		_ = json.Unmarshal(withRun(ctx, ev).Details, &d)
		return d["job"]
	}
	for _, c := range []struct {
		name string
		ctx  context.Context
		ev   Event
		want any
	}{
		{"a retention run's removal of a file", inRun, Event{Type: EventArtifactDeleted, Actor: system, Details: unit}, "0193a1b2-run"},
		{"a retention run's removal of a version", inRun, Event{Type: EventNPMUnpublish, Actor: system, Details: unit}, "0193a1b2-run"},
		{"a person's delete that runs as a job", inRun, Event{Type: EventArtifactDeleted, Actor: person, Details: unit}, nil},
		{"a system actor's upload in a job", inRun, Event{Type: EventArtifactDeployed, Actor: system, Details: unit}, nil},
		{"a removal that names no unit", inRun, Event{Type: EventArtifactDeleted, Actor: system, Details: json.RawMessage(`{"path":"a.bin"}`)}, nil},
		{"a removal outside a job", context.Background(), Event{Type: EventArtifactDeleted, Actor: system, Details: unit}, nil},
	} {
		if got := jobOf(c.ctx, c.ev); got != c.want {
			t.Errorf("%s: job %v, want %v", c.name, got, c.want)
		}
	}
}

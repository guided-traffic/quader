package audit

import (
	"context"
	"encoding/json"
)

// The removals of one run of the system are one row of the audit log (operations-and-observability.md R-OPS-056, H-2343): a retention
// run, the cleanup of a remote's examined versions or the sweep of a registry removes many packages at once, each the unit of its delete,
// and the row's key would make it a row per package. The job worker names the job of the run in the context of its handler; the writer
// adds the job's ID to every event of a delete that a system actor writes in that context, and the key of a row (audit_row_key, migration
// 00196) takes the job in place of the unit, so the run's removals join by it.

type jobKey struct{}

// WithJob returns ctx naming the job whose handler runs in it.
func WithJob(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, jobKey{}, id)
}

// JobFrom returns the job [WithJob] named in ctx, "" for none.
func JobFrom(ctx context.Context) string {
	id, _ := ctx.Value(jobKey{}).(string)
	return id
}

// withRun names the job of ctx in the details of ev (details.job) when ev is a delete that a system actor writes in a job's run and names
// its unit; every other event is returned as it is. A person's delete that runs as a job (a large folder) stays a row per package, as the
// same delete that runs at once does.
func withRun(ctx context.Context, ev Event) Event {
	job := JobFrom(ctx)
	if job == "" || ev.Actor.Kind != "system" || ActOf(ev.Type) != ActDelete {
		return ev
	}
	var d map[string]json.RawMessage
	if err := json.Unmarshal(ev.Details, &d); err != nil || d["unit"] == nil {
		return ev
	}
	d["job"], _ = json.Marshal(job)
	raw, err := json.Marshal(d)
	if err != nil {
		return ev
	}
	ev.Details = raw
	return ev
}

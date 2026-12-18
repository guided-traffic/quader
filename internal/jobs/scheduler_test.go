package jobs

import (
	"testing"
	"time"
)

// TestR_ARCH_016_ATasksJobCarriesItsKindsDedupMode: the scheduler wrote every task's job exclusive, also where the kind coalesces
// (signature-verify), so the row said a mode the kind does not have. A task's job now carries the kind's own mode, and a kind
// without one, whose task's job still has a key, writes it exclusive (Q-ARCH-1361). The statement runs against PostgreSQL in
// test/integration/coordination. Microseconds, no data.
func TestR_ARCH_016_ATasksJobCarriesItsKindsDedupMode(t *testing.T) {
	slot := time.Date(2026, 12, 18, 10, 5, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		mode DedupMode
		want DedupMode
	}{
		{"a coalesce kind", Coalesce, Coalesce},
		{"an exclusive kind", Exclusive, Exclusive},
		{"a kind without a mode", NoDedup, Exclusive},
	} {
		spec := normalize(KindSpec{DedupMode: c.mode, Queue: "signatures", Priority: 50, MaxAttempts: 3})
		task := scheduledTask{name: "signature-verify", kind: "signature-verify", dedupKey: "signature-verify", args: []byte("{}")}
		p := taskJob(task, spec, slot)
		if p.DedupMode != string(c.want) {
			t.Errorf("%s: the task's job is %q, want %q", c.name, p.DedupMode, c.want)
		}
		if p.ID == "" || p.Kind != "signature-verify" || p.DedupKey != "signature-verify" || p.Task != "signature-verify" ||
			p.Queue != "signatures" || p.Priority != 50 || p.MaxAttempts != 3 || p.Args != "{}" || p.ScheduledUnix != slot.Unix() {
			t.Errorf("%s: the task's job is not the kind's slot: %+v", c.name, p)
		}
	}
}

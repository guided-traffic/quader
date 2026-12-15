package support

import (
	"bytes"
	"context"
	"io"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/expfmt"
)

// The part of one replica (R-OPS-027 step 2): what only the replica itself can capture. Its ring-buffer logs (R-OPS-009), goroutine
// dumps and profiles of runtime/pprof, a snapshot of its metrics, its readiness, its pools and its Valkey client state. It is written
// in the replica's process and holds no database connection while it captures.

// ReplicaSources are what a replica's part reads; a nil source leaves its file absent.
type ReplicaSources struct {
	// Name, Role, Version and Revision describe the replica in replica.json.
	Name, Role, Version, Revision string
	// Logs returns the ring buffer's records, oldest first (observability.Ring.Records).
	Logs func() []string
	// Metrics is the replica's registry of metrics.
	Metrics prometheus.Gatherer
	// Readiness, Pools and Valkey return the replica's readiness checks, its database pools' statistics and its Valkey client state
	// (current primary, circuit, Sentinels reachable, the errors by kind; never a credential), each as a JSON value.
	Readiness, Pools, Valkey func(context.Context) (any, error)
}

// replicaInfo is replica.json.
type replicaInfo struct {
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Version     string    `json:"version"`
	Revision    string    `json:"revision"`
	CollectedAt time.Time `json:"collectedAt"`
	Bundle      string    `json:"bundle"`
}

// WriteReplicaPart writes the part of the replica src describes for the bundle into w and returns its part list. cpuLimit is
// support.max_cpu_profile_seconds, which bounds the CPU profile whatever the stored parameters say. An error is one of the writer or
// the end of ctx; a source that fails marks its file failed and the part goes on.
func WriteReplicaPart(ctx context.Context, w io.Writer, bundle string, src ReplicaSources, in Include, cpuLimit time.Duration) ([]Item, error) {
	now := time.Now().UTC()
	p := newPartWriter(w, ReplicaPlan(in), now)
	steps := []func() error{
		func() error {
			return p.json(itemReplica, replicaInfo{Name: src.Name, Role: src.Role, Version: src.Version, Revision: src.Revision, CollectedAt: now, Bundle: bundle})
		},
		func() error { return p.logs(src.Logs) },
		func() error { return p.goroutines(ctx, in) },
		func() error { return p.heap() },
		func() error { return p.cpu(ctx, min(time.Duration(in.CPUProfileSeconds)*time.Second, cpuLimit)) },
		func() error { return p.metrics(src.Metrics) },
		func() error { return p.source(ctx, itemReadiness, src.Readiness) },
		func() error { return p.source(ctx, itemPools, src.Pools) },
		func() error { return p.source(ctx, itemValkey, src.Valkey) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if err := p.close(); err != nil {
		return nil, err
	}
	return p.items, nil
}

// logs writes the ring buffer's records, one JSON object per line. Every record was redacted on its way into the ring; it passes
// [Text] once more, for a secret the logger's rules did not know.
func (p *partWriter) logs(records func() []string) error {
	if !p.asked(itemLogs) {
		return nil
	}
	if records == nil {
		p.absent(itemLogs, "this replica keeps no ring buffer")
		return nil
	}
	var b strings.Builder
	for _, r := range records() {
		b.WriteString(Text(r))
		b.WriteByte('\n')
	}
	return p.raw(itemLogs, []byte(b.String()))
}

// goroutines writes the asked goroutine dumps in the text form with full stacks (debug=2), the interval apart. A stack names functions,
// files and argument words, never the value of a string; a header's profiling labels are dropped (Q-OPS-494), and the dump passes
// [Text] all the same.
func (p *partWriter) goroutines(ctx context.Context, in Include) error {
	for n := 1; n <= in.GoroutineDumps; n++ {
		if n > 1 && in.DumpInterval() > 0 {
			t := time.NewTimer(in.DumpInterval())
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}
		var b bytes.Buffer
		if err := pprof.Lookup("goroutine").WriteTo(&b, 2); err != nil {
			p.fail(goroutineItem(n), err)
			continue
		}
		if err := p.text(goroutineItem(n), dumpWithoutLabels(b.String())); err != nil {
			return err
		}
	}
	return nil
}

// heap writes the heap profile in pprof's protocol buffer form. It names functions and files and holds no data of the heap; it
// passes [partWriter.profile], the one binary file of a part besides the CPU profile.
func (p *partWriter) heap() error {
	if !p.asked(itemHeap) {
		return nil
	}
	var b bytes.Buffer
	if err := pprof.Lookup("heap").WriteTo(&b, 0); err != nil {
		p.fail(itemHeap, err)
		return nil
	}
	return p.profile(itemHeap, b.Bytes())
}

// cpu writes a CPU profile of d. Only one CPU profile runs in a process at a time: a profile already running (a second bundle, a
// debugger) marks the file failed.
func (p *partWriter) cpu(ctx context.Context, d time.Duration) error {
	if !p.asked(itemCPU) {
		return nil
	}
	if d <= 0 {
		p.absent(itemCPU, "support.max_cpu_profile_seconds is 0 on this replica")
		return nil
	}
	var b bytes.Buffer
	if err := pprof.StartCPUProfile(&b); err != nil {
		p.fail(itemCPU, err)
		return nil
	}
	t := time.NewTimer(d)
	select {
	case <-ctx.Done():
	case <-t.C:
	}
	t.Stop()
	pprof.StopCPUProfile()
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.profile(itemCPU, b.Bytes())
}

// profile writes a profile of runtime/pprof without its string labels (Q-OPS-494): a label's value is whatever the code that set it
// was handed. A profile that does not parse marks the file failed rather than pass as it is.
func (p *partWriter) profile(name string, gz []byte) error {
	clean, err := profileWithoutLabels(gz)
	if err != nil {
		p.fail(name, err)
		return nil
	}
	return p.raw(name, clean)
}

// metrics writes the registry in the Prometheus text format, the exposition /metrics serves, after [Text].
func (p *partWriter) metrics(g prometheus.Gatherer) error {
	if !p.asked(itemMetrics) {
		return nil
	}
	if g == nil {
		p.absent(itemMetrics, "this replica has no registry of metrics")
		return nil
	}
	families, err := g.Gather()
	if err != nil && len(families) == 0 {
		p.fail(itemMetrics, err)
		return nil
	}
	var b bytes.Buffer
	enc := expfmt.NewEncoder(&b, expfmt.NewFormat(expfmt.TypeTextPlain))
	for _, f := range families {
		if err := enc.Encode(f); err != nil {
			p.fail(itemMetrics, err)
			return nil
		}
	}
	return p.text(itemMetrics, b.String())
}

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/observability"
)

// R-OPS-018, Q-OPS-500: a job's run is a span of its own in the trace its enqueue stored, a new trace where the job holds none, and
// every log line of the run carries that trace_id, also a line written without the run's context. Unit tier, milliseconds: the worker's
// Wrap around a handler that logs three lines, a tracer that exports nothing.

func TestR_OPS_018_AJobsRunContinuesTheTraceOfItsEnqueue(t *testing.T) {
	tracer, err := observability.Tracing(config.Tracing{})
	if err != nil {
		t.Fatal(err)
	}
	wrap := jobRunWrap(tracer, nil)
	hex32 := regexp.MustCompile(`^[0-9a-f]{32}$`)

	// run runs a job through the Wrap and returns the trace_id of each line the handler wrote and the trace its context carried.
	run := func(t *testing.T, j jobs.Job) (lines []string, inRun string) {
		t.Helper()
		var buf bytes.Buffer
		logging := observability.NewLogging(config.Log{
			Format: "json", Level: "info", RingBufferRecords: 10, RingBufferBytes: config.MiB, OverrideMaxDuration: time.Hour,
		}, &buf)
		ctx := observability.ContextWithLogger(context.Background(), logging.Component("jobs"))
		err := wrap(ctx, j, func(ctx context.Context) error {
			inRun = observability.RequestID(ctx)
			log := observability.LoggerFrom(ctx)
			log.Info("a line without the run's context")
			log.InfoContext(ctx, "a line with it")
			log.With("repo", "npm-remote").Warn("a line of a derived logger")
			return errors.New("the attempt failed")
		})
		if err == nil || err.Error() != "the attempt failed" {
			t.Fatalf("the run's error %v", err)
		}
		for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			var rec map[string]any
			if err := json.Unmarshal([]byte(l), &rec); err != nil {
				t.Fatalf("%q: %v", l, err)
			}
			id, _ := rec["trace_id"].(string)
			lines = append(lines, id)
		}
		if len(lines) != 3 {
			t.Fatalf("%d lines, want 3: %s", len(lines), buf.String())
		}
		return lines, inRun
	}

	t.Run("a job with its enqueue's traceparent continues that trace", func(t *testing.T) {
		const enqueue = "4bf92f3577b34da6a3ce929d0e0e4736"
		lines, inRun := run(t, jobs.Job{
			ID: "0193f3c4-7e00-7000-8000-000000000001", Kind: "remote-download",
			Traceparent: "00-" + enqueue + "-00f067aa0ba902b7-01",
		})
		if inRun != enqueue {
			t.Errorf("the run's context has the trace %q, want the enqueue's %s", inRun, enqueue)
		}
		for i, id := range lines {
			if id != enqueue {
				t.Errorf("line %d has trace_id %q, want %s", i, id, enqueue)
			}
		}
	})

	t.Run("a job without one runs in a new trace, one for all its lines", func(t *testing.T) {
		lines, inRun := run(t, jobs.Job{ID: "0193f3c4-7e00-7000-8000-000000000002", Kind: "remote-downloads-dispatch"})
		if !hex32.MatchString(inRun) || inRun == strings.Repeat("0", 32) {
			t.Fatalf("the run's trace %q", inRun)
		}
		for i, id := range lines {
			if id != inRun {
				t.Errorf("line %d has trace_id %q, want the run's %s", i, id, inRun)
			}
		}
		other, _ := run(t, jobs.Job{ID: "0193f3c4-7e00-7000-8000-000000000003", Kind: "remote-downloads-dispatch", Traceparent: "not a traceparent"})
		if other[0] == inRun || !hex32.MatchString(other[0]) {
			t.Errorf("a second run without a valid traceparent has the trace %q, want a new one", other[0])
		}
	})

	t.Run("an enqueue in the run stores the run's trace for the job it starts", func(t *testing.T) {
		var tp string
		_ = wrap(context.Background(), jobs.Job{ID: "0193f3c4-7e00-7000-8000-000000000004", Kind: "remote-downloads-dispatch"},
			func(ctx context.Context) error {
				tp = observability.Traceparent(ctx)
				if !strings.Contains(tp, "-"+observability.RequestID(ctx)+"-") {
					t.Errorf("traceparent %q does not name the run's trace %s", tp, observability.RequestID(ctx))
				}
				return nil
			})
		lines, _ := run(t, jobs.Job{ID: "0193f3c4-7e00-7000-8000-000000000005", Kind: "remote-download", Traceparent: tp})
		if !strings.Contains(tp, "-"+lines[0]+"-") {
			t.Errorf("the started job's lines name %q, not the trace of the run that enqueued it (%s)", lines[0], tp)
		}
	})
}

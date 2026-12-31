package blob

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
)

func valueOf(t *testing.T, g prometheus.Gauge) float64 {
	t.Helper()
	var m dto.Metric
	if err := g.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetGauge().GetValue()
}

// wantUsed checks the four values of quader_spool_used_bytes, which the spool holds in all.
func wantUsed(t *testing.T, sp *Spool, m *SpoolMetrics, when string, upload, fetch, window, other int64) {
	t.Helper()
	for kind, want := range [spoolKinds]int64{heldUpload: upload, heldFetch: fetch, heldWindow: window, heldOther: other} {
		if v := valueOf(t, m.used[kind]); v != float64(want) {
			t.Errorf("%s: the spool holds %v bytes of the kind %s, want %d", when, v, spoolKindNames[kind], want)
		}
	}
	if all := upload + fetch + window + other; sp.Reserved() != all {
		t.Errorf("%s: the spool holds %d bytes, want %d", when, sp.Reserved(), all)
	}
}

func TestSpoolGauges(t *testing.T) {
	const free = uint64(10 << 30)
	t.Run("R-OPS-007 quader_spool_used_bytes is the budget held by running uploads and quader_spool_free_bytes the free space of the volume", func(t *testing.T) {
		m := NewMetrics(observability.NewMetrics("packages"))
		sp := newSpool(t, func(c *config.StorageSpool) { c.MaxBytes = 64 << 20 },
			WithSpoolMetrics(m), WithFreeBytes(func(string) (uint64, error) { return free, nil }))
		body := data(3 << 20)
		got, err := sp.Ingest(context.Background(), bytes.NewReader(body), IngestOptions{ContentLength: int64(len(body))})
		if err != nil {
			t.Fatal(err)
		}
		wantUsed(t, sp, m.spool, "while the upload runs", int64(len(body)), 0, 0, 0)
		if v := valueOf(t, m.spool.free); v != float64(free) {
			t.Fatalf("free = %v, want %d", v, free)
		}
		if err := got.Close(); err != nil {
			t.Fatal(err)
		}
		wantUsed(t, sp, m.spool, "after the upload ended", 0, 0, 0, 0)
	})

	t.Run("R-STOR-004 a spool of its own room shows the free space from its start and a hold in the used bytes", func(t *testing.T) {
		m := NewSpoolMetrics(observability.NewMetrics("scanner"))
		sp := newSpool(t, nil, WithSpoolRoom(m), WithFreeBytes(func(string) (uint64, error) { return free, nil }))
		wantUsed(t, sp, m, "at the start", 0, 0, 0, 0)
		if f := valueOf(t, m.free); f != float64(free) {
			t.Fatalf("at the start free %v, want %d", f, free)
		}
		h, err := sp.Hold(5 << 20)
		if err != nil {
			t.Fatal(err)
		}
		wantUsed(t, sp, m, "while held", 0, 0, 0, 5<<20)
		h.Release()
		wantUsed(t, sp, m, "after the release", 0, 0, 0, 0)
	})

	t.Run("R-STOR-004 the used bytes say what holds them, and each kind goes with its own end", func(t *testing.T) {
		const n = 1 << 10
		ctx, body := context.Background(), data(8*n)
		reg := observability.NewMetrics("packages")
		m := NewSpoolMetrics(reg)
		sp := newSpool(t, func(c *config.StorageSpool) { c.MaxBytes = 64 * n; c.MemoryThreshold = 0 }, WithSpoolRoom(m))
		upload, err := sp.Ingest(ctx, bytes.NewReader(body[:n]), IngestOptions{ContentLength: n})
		if err != nil {
			t.Fatal(err)
		}
		grown, err := sp.Ingest(ctx, bytes.NewReader(body[:n]), IngestOptions{ContentLength: -1, MaxSize: n, Fill: true})
		if err != nil {
			t.Fatal(err)
		}
		wantUsed(t, sp, m, "with an upload and a fill", n, n, 0, 0)
		part, err := sp.IngestSegment(ctx, nil, bytes.NewReader(body), 2*n, SegmentOptions{})
		if err != nil {
			t.Fatal(err)
		}
		filled, err := sp.IngestSegment(ctx, nil, bytes.NewReader(body), 3*n, SegmentOptions{Fill: true})
		if err != nil {
			t.Fatal(err)
		}
		wantUsed(t, sp, m, "with a part of each", 3*n, 4*n, 0, 0)
		w, ended := window(t, sp, 100*n, 0, 5*n, "alice"), window(t, sp, 100*n, 0, n, "")
		held, err := sp.Hold(6 * n)
		if err != nil {
			t.Fatal(err)
		}
		found := sp.Adopt(7 * n)
		wantUsed(t, sp, m, "with everything", 3*n, 4*n, 6*n, 13*n)
		if got := series(t, reg, "quader_spool_used_bytes"); !slices.Equal(got, []string{"fetch", "other", "upload", "window"}) {
			t.Errorf("the kinds of quader_spool_used_bytes are %v", got)
		}

		_, _ = upload.Close(), filled.Close()
		wantUsed(t, sp, m, "without the upload and the part of a fill", 2*n, n, 6*n, 13*n)
		ended.End()
		wantUsed(t, sp, m, "after a window's stored body", 2*n, n, 5*n, 13*n)
		_, _ = w.Close(), ended.Close()
		held.Release()
		wantUsed(t, sp, m, "without the windows and the hold", 2*n, n, 0, 7*n)
		found.Release()
		_, _ = part.Close(), grown.Close()
		wantUsed(t, sp, m, "at the end", 0, 0, 0, 0)
	})

	t.Run("R-OPS-007 a probe of the volume that fails leaves its last answer in the free bytes", func(t *testing.T) {
		m := NewSpoolMetrics(observability.NewMetrics("scanner"))
		var fails error
		sp := newSpool(t, nil, WithSpoolRoom(m), WithFreeBytes(func(string) (uint64, error) {
			if fails != nil {
				return 0, fails
			}
			return free, nil
		}))
		fails = errors.New("the volume does not answer")
		h, err := sp.Hold(1 << 10)
		if err != nil {
			t.Fatal(err)
		}
		found := sp.Adopt(1 << 10)
		wantUsed(t, sp, m, "without an answer of the volume", 0, 0, 0, 2<<10)
		h.Release()
		found.Release()
		if f := valueOf(t, m.free); f != float64(free) {
			t.Fatalf("free = %v, want the last answer %d", f, free)
		}
	})

	t.Run("R-OPS-007 the free bytes are read again when the budget is returned", func(t *testing.T) {
		m := NewMetrics(observability.NewMetrics("packages"))
		now := free
		sp := newSpool(t, nil, WithSpoolMetrics(m), WithFreeBytes(func(string) (uint64, error) { return now, nil }))
		body := data(3 << 20)
		got, err := sp.Ingest(context.Background(), bytes.NewReader(body), IngestOptions{ContentLength: int64(len(body))})
		if err != nil {
			t.Fatal(err)
		}
		now = free / 2
		if err := got.Close(); err != nil {
			t.Fatal(err)
		}
		if v := valueOf(t, m.spool.free); v != float64(free/2) {
			t.Fatalf("free after the release = %v, want %d", v, free/2)
		}
	})
}

// series are the values of the label kind a family has, sorted.
func series(t *testing.T, m *observability.Metrics, family string) []string {
	t.Helper()
	fs, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range fs {
		if f.GetName() != family {
			continue
		}
		for _, s := range f.GetMetric() {
			for _, l := range s.GetLabel() {
				if l.GetName() == "kind" {
					out = append(out, l.GetValue())
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

func TestR_STOR_004_TheWarningOfAFullSpoolSaysWhatFillsIt(t *testing.T) {
	const n = 1 << 10 // of a budget of 10 KiB, whose warning level is passed by everything held
	const id, other = "7d9f5f0e-3c1c-4b43-9d0f-0a6c1f2e5b11", "0b6f7f55-1f5e-4f0a-8f43-5d2b7a1c9e22"
	type held map[string]int64
	for name, c := range map[string]struct {
		callers held // what each uploads
		window  int64
		want    map[string]any
	}{
		"a caller that holds half of it": {held{id: 3 * n, other: n}, 2 * n, map[string]any{
			"upload_bytes": 4.0 * n, "window_bytes": 2.0 * n, "reserved_bytes": 6.0 * n, "caller": id, "caller_bytes": 3.0 * n,
		}},
		"nobody that holds half of it": {held{id: 2 * n, other: 2 * n}, 2 * n, map[string]any{
			"upload_bytes": 4.0 * n, "window_bytes": 2.0 * n, "reserved_bytes": 6.0 * n, "caller": nil, "caller_bytes": nil,
		}},
		"no caller at all": {held{"": 4 * n}, 2 * n, map[string]any{
			"upload_bytes": 4.0 * n, "window_bytes": 2.0 * n, "reserved_bytes": 6.0 * n, "caller": nil, "caller_bytes": nil,
		}},
		"an anonymous caller, without its address": {held{"anonymous:192.0.2.0/24": 5 * n}, 0, map[string]any{
			"upload_bytes": 5.0 * n, "window_bytes": 0.0, "caller": "anonymous", "caller_bytes": 5.0 * n,
		}},
		"the anonymous uploaders": {held{AnonymousUploader: 5 * n}, 0, map[string]any{"caller": "anonymous"}},
		"a certificate, without its name": {held{"certificate:CN=scan-01.example.com": 5 * n}, 0, map[string]any{
			"caller": "certificate",
		}},
		"a key of no known form": {held{"192.0.2.7": 5 * n}, 0, map[string]any{"caller": "other"}},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			sp := newSpool(t, func(c *config.StorageSpool) {
				c.MaxBytes, c.WarnPercent, c.MaxPrincipalPercent, c.MemoryThreshold = 10*n, 0, 100, 0
			}, WithSpoolLogger(slog.New(slog.NewJSONHandler(&out, nil))))
			sp.warnedAt = time.Now() // nothing is said until everything is held
			if c.window > 0 {
				w := window(t, sp, 100*n, 0, c.window, "")
				defer func() { _ = w.Close() }()
			}
			for caller, size := range c.callers {
				body := uploaded(t, sp, caller, size)
				t.Cleanup(func() { _ = body.Close() })
			}
			if out.Len() != 0 {
				t.Fatalf("logged within the minute after a warning: %s", out.String())
			}
			sp.warnedAt = time.Time{}
			h, err := sp.Hold(0)
			if err != nil {
				t.Fatal(err)
			}
			h.Release()
			var line map[string]any
			if err := json.Unmarshal(out.Bytes(), &line); err != nil {
				t.Fatalf("want one warning: %v in %q", err, out.String())
			}
			c.want["msg"], c.want["fetch_bytes"], c.want["other_bytes"] = "spool budget is above its warning level", 0.0, 0.0
			for k, v := range c.want {
				if line[k] != v {
					t.Errorf("%s = %v, want %v in %s", k, line[k], v, out.String())
				}
			}
		})
	}
}

// uploaded spools a body of n bytes a caller uploads.
func uploaded(t *testing.T, s *Spool, caller string, n int64) *Spooled {
	t.Helper()
	sp, err := s.Ingest(context.Background(), bytes.NewReader(data(int(n))), IngestOptions{ContentLength: n, Caller: caller})
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func TestGCLastSuccess(t *testing.T) {
	t.Run("R-OPS-007 quader_gc_last_success_timestamp_seconds holds the end of the last successful run in seconds", func(t *testing.T) {
		m := NewMetrics(observability.NewMetrics("worker"))
		if n := testCount(m.gcLastOK); n != 0 {
			t.Fatalf("%d series before any run, want none: an install that never ran GC must not report a time of 0", n)
		}
		at := time.Unix(1_700_000_000, 500_000_000)
		m.gcSucceeded(at)
		if v := valueOf(t, m.gcLastOK.WithLabelValues()); v != 1_700_000_000.5 {
			t.Fatalf("= %v, want 1700000000.5", v)
		}
	})
}

// testCount is the number of series a vector holds.
func testCount(v *prometheus.GaugeVec) int {
	ch := make(chan prometheus.Metric, 8)
	v.Collect(ch)
	close(ch)
	n := 0
	for range ch {
		n++
	}
	return n
}

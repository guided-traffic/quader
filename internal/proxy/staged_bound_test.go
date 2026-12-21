package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/uploads"
)

// minPart is the smallest storage.uploads.part_size the configuration admits: a fill above it is staged.
const minPart = 5 << 20

// boundEngine is an engine whose stager stages above minPart, with proxy.staged_fills of maxBytes and a caller's share of pct percent.
func boundEngine(t *testing.T, maxBytes int64, pct int, st Stager) *Engine {
	t.Helper()
	cfg := hsProxyConfig(t)
	cfg.StagedFills = config.ProxyStagedFills{MaxBytes: config.ByteSize(maxBytes), MaxCallerPercent: pct}
	m := newMetrics(nil)
	return &Engine{
		o: Options{Config: cfg, Stager: st, Now: time.Now}, m: m, log: slog.New(slog.DiscardHandler), throttled: map[string]time.Time{},
		staged: newStagedBound(cfg.StagedFills, m),
	}
}

// boundFetcher is a fetch of an artifact charged to the user who, a mirror's pass when bg is set.
func boundFetcher(e *Engine, who string, bg bool) *fetcher {
	rq := Request{Kind: Artifact, Remote: testRemote(), Adapter: admitting{}}
	if bg {
		rq.Priority = PriorityBackground
	}
	return &fetcher{e: e, rq: rq, st: &reqState{}, charge: &limits.Charge{Subject: limits.Subject{Kind: limits.KindUser, Ref: who}}}
}

// heldFill is a fill running under its room that blocks until end hands it its outcome.
type heldFill struct {
	end  chan func() flightResult
	done chan flightResult
}

// startFill runs a fill of the announced length under f's room. It returns once the fill holds its room, or with the refusal of a
// fill that found none. A fill that panics is recovered and ends with an error that says so.
func startFill(f *fetcher, length int64) (*heldFill, flightResult, bool) {
	h := &heldFill{end: make(chan func() flightResult), done: make(chan flightResult, 1)}
	in := make(chan struct{})
	go func() {
		defer func() {
			if p := recover(); p != nil {
				h.done <- flightResult{err: fmt.Errorf("panicked: %v", p)}
			}
		}()
		h.done <- f.inStagedRoom(length, func() flightResult {
			close(in)
			return (<-h.end)()
		})
	}()
	select {
	case <-in:
		return h, flightResult{}, true
	case res := <-h.done:
		return nil, res, false
	}
}

// finish ends the fill with the outcome and waits for it.
func (h *heldFill) finish(outcome func() flightResult) flightResult {
	h.end <- outcome
	return <-h.done
}

func stored() flightResult { return flightResult{stored: true} }

// metricOf reads a gauge's or a counter's value.
func metricOf(t *testing.T, c prometheus.Metric) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetGauge().GetValue() + m.GetCounter().GetValue()
}

// TestR_STOR_118_TheFillsAReplicaStagesAreBoundedInTotalAndPerCaller: with parts of 5 MiB, a bound of 24 MiB and a caller's share of
// half of it, fills of 6 MiB block on a channel while they hold their room. A caller's third fill is refused while its two run, a third
// caller's while four run; a client is answered 503 with Retry-After, a mirror's pass waits as for a full spool; a fill above the share
// is refused for good and a fill of one part is not counted. The room comes back when a fill is stored, fails or panics, and a fill of
// unknown length holds the share. No body is read.
func TestR_STOR_118_TheFillsAReplicaStagesAreBoundedInTotalAndPerCaller(t *testing.T) {
	const fill = 6 << 20
	e := boundEngine(t, 24<<20, 50, partStager{part: minPart})
	a, b, c := boundFetcher(e, "a", false), boundFetcher(e, "b", false), boundFetcher(e, "c", false)
	hold := func(f *fetcher, length int64) *heldFill {
		t.Helper()
		h, res, ok := startFill(f, length)
		if !ok {
			t.Fatalf("a fill of %d bytes found no room: %+v", length, res)
		}
		return h
	}
	refused := func(f *fetcher, length int64) flightResult {
		t.Helper()
		_, res, ok := startFill(f, length)
		if ok {
			t.Fatalf("a fill of %d bytes was admitted", length)
		}
		return res
	}
	unavailable := func(res flightResult, key string) {
		t.Helper()
		ee, ok := errs.As(res.err)
		if !ok || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter != 5*time.Second || !strings.Contains(ee.Detail, key) {
			t.Fatalf("want 503 with Retry-After 5 naming %s, got %+v", key, res)
		}
	}
	reserved := func(caller string, total, own int64) {
		t.Helper()
		if gotTotal, gotOwn := e.staged.reserved(caller); gotTotal != total || gotOwn != own {
			t.Fatalf("reserved %d, %s %d; want %d, %d", gotTotal, caller, gotOwn, total, own)
		}
		if g := metricOf(t, e.m.stagedBytes); g != float64(total) {
			t.Fatalf("quader_remote_staged_fill_bytes = %v, want %d", g, total)
		}
	}

	a1, a2 := hold(a, fill), hold(a, fill)
	unavailable(refused(a, fill), "proxy.staged_fills.max_caller_percent")
	b1, b2 := hold(b, fill), hold(b, fill)
	reserved("user:a", 24<<20, 12<<20)
	unavailable(refused(c, fill), "proxy.staged_fills.max_bytes")
	var w *BackgroundWait
	if res := refused(boundFetcher(e, "c", true), fill); !errors.As(res.own, &w) || w.Reason != WaitSpoolBusy || w.After != spoolBusyWait || res.err != nil {
		t.Fatalf("a mirror's pass on a full bound: %+v", res)
	}
	if ee, ok := errs.As(refused(c, 12<<20+1).err); !ok || ee.Code != errs.CodeUpstreamItemTooLarge || ee.RetryAfter != 0 {
		t.Fatalf("a fill above the share: %v", ee)
	}
	if res := hold(c, minPart).finish(stored); !res.stored {
		t.Fatalf("a fill of one part on a full bound: %+v", res)
	}

	if res := a1.finish(stored); !res.stored {
		t.Fatalf("a1: %+v", res)
	}
	reserved("user:a", 18<<20, 6<<20)
	failed := func() flightResult {
		return flightResult{err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "cut")}
	}
	if res := a2.finish(failed); res.err == nil {
		t.Fatalf("a2: %+v", res)
	}
	reserved("user:a", 12<<20, 0)
	if res := b1.finish(func() flightResult { panic("the store") }); res.err == nil || !strings.Contains(res.err.Error(), "panicked") {
		t.Fatalf("b1: %+v", res)
	}
	reserved("user:b", 6<<20, 6<<20)
	b2.finish(stored)
	reserved("user:b", 0, 0)

	u := hold(c, -1)
	reserved("user:c", 12<<20, 12<<20)
	u.finish(stored)
	reserved("user:c", 0, 0)

	for reason, want := range map[string]float64{stagedFullCaller: 1, stagedFullReplica: 2, stagedTooLarge: 1} {
		if got := metricOf(t, e.m.stagedRefuse.WithLabelValues(reason)); got != want {
			t.Errorf("quader_remote_staged_fill_refusals_total{reason=%q} = %v, want %v", reason, got, want)
		}
	}
}

// blockingStager stages through stage, which the test makes block, fail or panic.
type blockingStager struct {
	Stager
	stage func() (*uploads.Fill, error)
}

func (blockingStager) PartSize() int64 { return minPart }

func (s blockingStager) StageFill(context.Context, int64, io.Reader, uploads.FillOptions) (*uploads.Fill, error) {
	return s.stage()
}

// TestR_STOR_118_AStagedFillHoldsItsRoomFromBeforeItsFirstByteUntilItEnds: through the engine's artifact path, with a bound that holds
// one fill of 6 MiB, a fill whose staging blocks holds the room, so a fill another caller leads answers 503 before its stager is asked;
// the room comes back when the staging fails and when it panics. The upstream's body is 4 bytes under a declared 6 MiB.
func TestR_STOR_118_AStagedFillHoldsItsRoomFromBeforeItsFirstByteUntilItEnds(t *testing.T) {
	const declared = 6 << 20
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	var stage func() (*uploads.Fill, error)
	e := boundEngine(t, declared, 100, blockingStager{stage: func() (*uploads.Fill, error) { calls.Add(1); return stage() }})
	run := func(who string) flightResult {
		resp := &http.Response{StatusCode: http.StatusOK, ContentLength: declared, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("body"))}
		var idle atomic.Bool
		return boundFetcher(e, who, false).artifact(context.Background(), resp, &idle)
	}
	cut := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "the upstream cut the body")

	stage = func() (*uploads.Fill, error) { close(entered); <-release; return nil, cut }
	first := make(chan flightResult, 1)
	go func() { first <- run("a") }()
	<-entered
	if total, _ := e.staged.reserved("user:a"); total != declared {
		t.Fatalf("a fill in its staging holds %d bytes, want %d", total, declared)
	}
	if ee, ok := errs.As(run("b").err); !ok || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter == 0 {
		t.Fatalf("a second fill on a bound of one: %v", ee)
	}
	if calls.Load() != 1 {
		t.Fatalf("the stager was asked %d times, want once: the refused fill reached it", calls.Load())
	}
	close(release)
	if res := <-first; !errors.Is(res.err, cut) {
		t.Fatalf("the first fill: %+v", res)
	}
	if total, _ := e.staged.reserved("user:a"); total != 0 {
		t.Fatalf("a failed fill left %d bytes reserved", total)
	}

	stage = func() (*uploads.Fill, error) { panic("the object store") }
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the staging's panic did not reach the fetch")
			}
		}()
		run("b")
	}()
	if total, _ := e.staged.reserved("user:b"); total != 0 {
		t.Fatalf("a fill that panicked left %d bytes reserved", total)
	}
	stage = func() (*uploads.Fill, error) { return nil, cut }
	if res := run("c"); !errors.Is(res.err, cut) {
		t.Fatalf("a fill after the panic found no room: %+v", res)
	}
}

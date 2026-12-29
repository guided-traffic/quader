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
	"github.com/guided-traffic/quader/internal/remotecuration"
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
	return &fetcher{e: e, rq: rq, st: &reqState{}, fl: &flight{}, charge: &limits.Charge{Subject: limits.Subject{Kind: limits.KindUser, Ref: who}}}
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
		h.done <- f.inStagedRoom(context.Background(), length, func() flightResult {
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
// unknown length holds nothing at its start. No body is read.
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
		ee, ok := errs.As(errors.Join(res.err, res.own))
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
	third := refused(a, fill)
	unavailable(third, "proxy.staged_fills.max_caller_percent")
	if third.usable() || a.st.share == nil || !ownShare(third.own) {
		t.Fatalf("the refusal for the caller's share answers whoever waited for the fetch: %+v", third)
	}
	b1, b2 := hold(b, fill), hold(b, fill)
	reserved("user:a", 24<<20, 12<<20)
	unavailable(refused(c, fill), "proxy.staged_fills.max_bytes")
	var w *BackgroundWait
	if res := refused(boundFetcher(e, "c", true), fill); !errors.As(res.own, &w) || w.Reason != WaitSpoolBusy || w.After != spoolBusyWait || res.err != nil {
		t.Fatalf("a mirror's pass on a full bound: %+v", res)
	}
	failures := &recordedFailures{}
	e.o.ClientFailures = failures
	if ee, ok := errs.As(refused(c, 12<<20+1).err); !ok || ee.Code != errs.CodeUpstreamItemTooLarge || ee.RetryAfter != 0 || len(failures.got) != 1 {
		t.Fatalf("a fill above the share: %v, %d failed downloads", ee, len(failures.got))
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
	reserved("user:c", 0, 0)
	u.finish(stored)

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

// TestR_STOR_118_TheRoomOfAFillGrowsWithinTheThreeBounds: a hold is raised to a total, checked as a fill's announced length is, stays as it
// is when it is refused, and gives back what it reached, once.
func TestR_STOR_118_TheRoomOfAFillGrowsWithinTheThreeBounds(t *testing.T) {
	b := newStagedBound(config.ProxyStagedFills{MaxBytes: 24, MaxCallerPercent: 50}, newMetrics(nil))
	a1, a2, b1, c1 := b.hold("a"), b.hold("a"), b.hold("b"), b.hold("c")
	for i, step := range []struct {
		h           *stagedHold
		to          int64
		want        string
		total, ofIt int64
	}{
		{a1, 8, "", 8, 8},
		{a1, 10, "", 10, 10},
		{a1, 4, "", 10, 10}, // what it has covers it
		{a1, 13, stagedTooLarge, 10, 10},
		{a2, 3, stagedFullCaller, 10, 10},
		{a2, 2, "", 12, 12},
		{a1, 11, stagedFullCaller, 12, 12},
		{b1, 11, "", 23, 11},
		{c1, 2, stagedFullReplica, 23, 0},
		{nil, 1 << 40, "", 23, 0},
	} {
		if got := step.h.raise(step.to); got != step.want {
			t.Fatalf("step %d: refused for %q, want %q", i, got, step.want)
		}
		who := ""
		if step.h != nil {
			who = step.h.caller
		}
		total, own := b.reserved(who)
		if total != step.total || own != step.ofIt || metricOf(t, b.m.stagedBytes) != float64(total) {
			t.Fatalf("step %d: %d reserved, %d of the caller; want %d, %d", i, total, own, step.total, step.ofIt)
		}
	}
	for _, h := range []*stagedHold{a1, a1, a2, b1, c1, nil} {
		h.release()
	}
	if total, _ := b.reserved("a"); total != 0 || len(b.byCaller) != 0 || metricOf(t, b.m.stagedBytes) != 0 {
		t.Fatalf("%d bytes are left, callers %v", total, b.byCaller)
	}
}

// askingStager stages as a test tells it, with the options the engine gave.
type askingStager struct {
	partStager
	stage func(uploads.FillOptions) error
}

func (askingStager) FindStages(context.Context, int64, string) ([]uploads.Stage, error) {
	return nil, nil
}

func (s askingStager) StageFill(_ context.Context, _ int64, _ io.Reader, o uploads.FillOptions) (*uploads.Fill, error) {
	return nil, s.stage(o)
}

// TestR_STOR_118_AFillOfUnknownLengthReservesWhatArrives: through the engine's artifact path, with parts of 5 MiB and a share of 12 MiB,
// one caller's fills of unknown length run beside each other whatever the remote's limit; each reserves what its stager asks for, at most
// that limit. One that finds no room ends whole and gives its room back: for the caller's share with the leader's own 503, for the replica's
// bound with the flight's, above the share for good, and a mirror's pass waits. The stager is told to ask, and whose the spooled part is,
// for an unknown length alone. The bodies are 4 bytes.
func TestR_STOR_118_AFillOfUnknownLengthReservesWhatArrives(t *testing.T) {
	const share = 12 << 20
	var stage func(uploads.FillOptions) error
	e := boundEngine(t, 2*share, 50, askingStager{partStager{part: minPart}, func(o uploads.FillOptions) error { return stage(o) }})
	run := func(f *fetcher, length int64) flightResult {
		resp := &http.Response{StatusCode: http.StatusOK, ContentLength: length, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("body"))}
		var idle atomic.Bool
		f.rq.Caller.SpoolKey = f.charge.Subject.Ref
		return f.artifact(context.Background(), resp, &idle)
	}
	cut := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "the upstream cut the body")
	holds := func(who string, want int64) {
		t.Helper()
		if _, own := e.staged.reserved("user:" + who); own != want {
			t.Fatalf("%s holds %d bytes, want %d", who, own, want)
		}
	}

	// Two of one caller at once: both reach the stager, with nothing reserved.
	entered, release := make(chan struct{}), make(chan struct{})
	stage = func(uploads.FillOptions) error { entered <- struct{}{}; <-release; return cut }
	ended := make(chan flightResult, 2)
	for range 2 {
		go func() { ended <- run(boundFetcher(e, "a", false), -1) }()
	}
	for i := range 2 {
		select {
		case <-entered:
		case res := <-ended:
			t.Fatalf("fill %d of the caller was refused before its first byte: %v", i+1, res.err)
		}
	}
	holds("a", 0)
	close(release)
	for range 2 {
		if res := <-ended; !errors.Is(res.err, cut) {
			t.Fatalf("a fill ended %+v", res)
		}
	}

	stage = func(o uploads.FillOptions) error {
		if o.Room != nil || o.Caller != "" {
			t.Errorf("the stager of an announced length is told to ask (%v) or whose its part is (%q)", o.Room != nil, o.Caller)
		}
		return cut
	}
	run(boundFetcher(e, "a", false), share)

	asks := func(sizes ...int64) func(uploads.FillOptions) error {
		return func(o uploads.FillOptions) error {
			for _, n := range sizes {
				if err := o.Room(n); err != nil {
					return err
				}
			}
			return cut
		}
	}
	// The next part ends with the remote's limit.
	limited := boundFetcher(e, "a", false)
	lim := int64(share)
	limited.rq.Remote.Settings.Limits.MaxArtifactBytes = &lim
	stage = func(o uploads.FillOptions) error {
		if o.Caller != "a" {
			t.Errorf("the spooled part of a fill of unknown length counts on %q", o.Caller)
		}
		err := asks(2*minPart, 3*minPart)(o)
		holds("a", share)
		return err
	}
	if res := run(limited, -1); !errors.Is(res.err, cut) {
		t.Fatalf("a fill within the remote's limit: %+v", res)
	}
	holds("a", 0)

	other := e.staged.hold("user:a")
	other.raise(1 << 20)
	stage = asks(2*minPart, 3*minPart)
	if ee, ok := errs.As(run(boundFetcher(e, "a", false), -1).err); !ok || ee.Code != errs.CodeUpstreamItemTooLarge || ee.Status() != http.StatusBadGateway ||
		ee.RetryAfter != 0 || !strings.Contains(ee.Detail, "did not announce") {
		t.Fatalf("a fill above the share: %v", ee)
	}
	holds("a", 1<<20)
	other.raise(3 << 20)
	f := boundFetcher(e, "a", false)
	res := run(f, -1)
	if ee, ok := errs.As(res.own); !ok || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter == 0 || res.usable() || f.st.share == nil {
		t.Fatalf("a fill beside the caller's others: %+v, want a 503 of the leader's own", res)
	}
	holds("a", 3<<20)
	for _, who := range []string{"b", "c"} {
		e.staged.hold("user:" + who).raise(8 << 20)
	}
	if ee, ok := errs.As(run(boundFetcher(e, "d", false), -1).err); !ok || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter == 0 {
		t.Fatalf("a fill on a full bound: %v", ee)
	}
	holds("d", 0)
	var w *BackgroundWait
	if res := run(boundFetcher(e, "d", true), -1); !errors.As(res.own, &w) || w.Reason != WaitSpoolBusy || res.err != nil {
		t.Fatalf("a mirror's pass on a full bound: %+v", res)
	}
	holds("d", 0)
}

// TestR_STOR_118_AFillOfUnknownLengthAboveTheShareIsRemembered: the upstream is asked once for a file no caller can stage, whatever the
// clients ask, and the refusal is one failed download.
func TestR_STOR_118_AFillOfUnknownLengthAboveTheShareIsRemembered(t *testing.T) {
	w := newRefusedWorld(t)
	w.length = false
	w.e.o.Stager = askingStager{partStager{part: minPart}, func(o uploads.FillOptions) error { return o.Room(2 * minPart) }}
	w.e.staged = newStagedBound(config.ProxyStagedFills{MaxBytes: minPart, MaxCallerPercent: 100}, w.e.m)
	for range 3 {
		if got, cut := w.ask(t, http.MethodGet, w.artifact("pkg/a.tgz")); cut || got == nil || got.Code != errs.CodeUpstreamItemTooLarge {
			t.Fatalf("the client reads %v, cut %v", got, cut)
		}
	}
	w.wantGets(t, 1, "three requests")
	if len(w.rec.got) != 1 || w.rec.got[0].Side != remotecuration.SideQuader {
		t.Fatalf("the failed downloads are %+v, want one of Quader's own", w.rec.got)
	}
}

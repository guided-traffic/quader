package ci

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
)

// panickingRead is a database whose reads panic; it counts the transactions, which record the failures.
type panickingRead struct {
	records atomic.Int32
	// inRecord makes the record of a failure panic as well.
	inRecord bool
}

func (d *panickingRead) Read(context.Context, func(q.DBTX) error) error {
	panic("a defect of the refresh")
}

func (d *panickingRead) InTx(context.Context, func(meta.Tx) error) error {
	d.records.Add(1)
	if d.inRecord {
		panic("a defect of the record")
	}
	return nil
}

// R-ARCH-028, R-CI-030: a panic in the refresh of one issuer's keys is a failed fetch of that issuer, recorded so that its next time moves,
// and its slot is given back: more issuers than slots are all worked off. When the record panics as well, no row says so, and the run fails.
// Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInAKeyRefreshIsThatIssuersFailure(t *testing.T) {
	for _, inRecord := range []bool{false, true} {
		db := &panickingRead{inRecord: inRecord}
		var cfg config.CI
		cfg.Mappings.CacheSafetyTTL, cfg.SigningKeys.CacheSafetyTTL = time.Minute, time.Minute
		s, err := New(Options{DB: db, Changes: &cluster.Changes{}, Config: cfg})
		if err != nil {
			t.Fatal(err)
		}
		due := make([]q.CiKeysDueRow, dueConcurrency+1)
		n, err := s.refreshAll(t.Context(), due)
		if n != 0 || int(db.records.Load()) != len(due) {
			t.Errorf("%d refreshed, %d failures recorded; want 0 and %d", n, db.records.Load(), len(due))
		}
		if p := (*panics.Error)(nil); errors.As(err, &p) != inRecord {
			t.Errorf("the record panics: %v; the run ended with %v", inRecord, err)
		}
	}
}

// R-ARCH-028, R-CI-003: the class of a refresh that panicked names Quader, not the issuer or the connection to it. Unit tier, no data.
func TestR_ARCH_028_APanicInAKeyRefreshIsNotTheIssuersFailure(t *testing.T) {
	if got := failureOf(panics.Try(nil, "the refresh", func() error { panic("a defect of the refresh") })); *got != (FetchError{Class: "internal_error"}) {
		t.Errorf("recorded as %q, want internal_error", got)
	}
	if got := failureOf(&FetchError{Class: classTimeout, Host: "gitlab.example.com"}); got.Class != classTimeout {
		t.Errorf("a timeout is recorded as %q", got)
	}
}

// panickingRecorder panics on the summary of one client address and keeps the others.
type panickingRecorder struct {
	recorder
	addr string
}

func (r *panickingRecorder) Record(ctx context.Context, ev audit.Event) {
	if ev.Source.ClientAddr == r.addr && strings.Contains(string(ev.Details), `"count"`) {
		panic("a defect of the record")
	}
	r.recorder.Record(ctx, ev)
}

// R-ARCH-028, R-CI-021: the summaries of refused exchanges are written by a timer, which no caller recovers: a panic in one costs that
// summary alone, and the others are written. Unit tier, about 0.05 s for the timer, no data.
func TestR_ARCH_028_APanicInASummaryOfDenialsCostsThatSummaryAlone(t *testing.T) {
	rec := &panickingRecorder{addr: "192.0.2.1"}
	clk := &clock{t: time.Date(2026, 11, 2, 12, 0, 59, int(950*time.Millisecond), time.UTC)}
	d := newDenials(rec, nil, clk.now)
	for _, addr := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		for range 2 {
			d.record(t.Context(), "", reason.SignatureInvalid, denial(addr, reason.SignatureInvalid))
		}
	}
	clk.set(clk.now().Add(time.Minute))
	for end := time.Now().Add(5 * time.Second); len(rec.of(audit.EventCIExchangeDenied)) != 5; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d events, want the three first denials and the two other summaries", len(rec.of(audit.EventCIExchangeDenied)))
		}
	}
}

// R-ARCH-028, R-CI-003: a caller that joined a shared call gets an error when the call panics, never an empty result without one. Unit
// tier, under 0.01 s.
func TestR_ARCH_028_ACallerThatJoinedAPanickingCallGetsAnError(t *testing.T) {
	var f flight[int]
	entered, let := make(chan struct{}), make(chan struct{})
	go func() {
		defer func() { _ = recover() }()
		_, _, _ = f.do("k", func() (int, error) { close(entered); <-let; panic("a defect of the call") })
	}()
	<-entered
	f.mu.Lock()
	c := f.calls["k"] // what a caller that joins waits on
	f.mu.Unlock()
	close(let)
	<-c.done
	if c.err == nil {
		t.Fatal("a caller that joined gets an empty result without an error")
	}
}

package proxy

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// probedAs is an adapter whose probe reads a document of its own (ADR-731) that decides nothing.
type probedAs struct{ sharingAdapter }

func (probedAs) ShadowProbe(string) (string, int64, bool)               { return "probe", 16, true }
func (probedAs) ReadShadowProbe(string, int, []byte, bool) ProbeOutcome { return Undetermined }

// unsendable is an adapter whose request the engine refuses to send.
type unsendable struct{ sharingAdapter }

func (unsendable) UpstreamRequest(context.Context, UpstreamBase, string, string) (*http.Request, error) {
	return nil, &errs.Error{Kind: errs.Unprocessable, Code: errs.CodeUpstreamError, Detail: "The address is not one of the upstream's."}
}

// R-REPO-048 (Q-REPO-153600): a probe that decides nothing says why, late where a later try may be answered and failed where it will
// not, and names a refusal of the upstream alone as refused. A stub on loopback, one request of a few bytes per row; milliseconds.
func TestR_REPO_048_AProbeThatDecidesNothingSaysWhy(t *testing.T) {
	status := func(code int, retryAfter string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(code)
		}
	}
	stalled := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}
	for _, tc := range []struct {
		name    string
		h       http.HandlerFunc
		a       Adapter
		arrange func(t *testing.T, w *queryWorld)
		want    ProbeResult
	}{
		{"served", status(http.StatusOK, ""), nil, nil, ProbeResult{Outcome: Served}},
		{"404", status(http.StatusNotFound, ""), nil, nil, ProbeResult{Outcome: NotServed}},
		{"an open circuit", nil, nil, func(_ *testing.T, w *queryWorld) {
			w.e.state.Set(w.rem.id, &repoState{gone: map[string]goneMark{}, hasOpen: true, openUntil: w.now.Add(time.Minute)})
		}, ProbeResult{Outcome: Undetermined, RetryAfter: time.Minute, Why: WhyLate}},
		{"no fetch slot in time", nil, nil, func(t *testing.T, w *queryWorld) {
			w.e.slots = newSlots(1, nil)
			hold, _, err := w.e.slots.acquireFor(context.Background(), slotAsk{repo: 8, budget: 64}, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(hold.release)
			w.e.o.Config.QueueTimeoutSeconds = 0
		}, ProbeResult{Outcome: Undetermined, RetryAfter: 5 * time.Second, Why: WhyLate}},
		{"no answer in time", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, nil, nil, ProbeResult{Outcome: Undetermined, Why: WhyLate}},
		{"429", status(http.StatusTooManyRequests, "30"), nil, nil, ProbeResult{Outcome: Undetermined, RetryAfter: 30 * time.Second, Why: WhyLate}},
		{"429 that names no time", status(http.StatusTooManyRequests, ""), nil, nil, ProbeResult{Outcome: Undetermined, RetryAfter: 5 * time.Minute, Why: WhyLate}}, // the circuit's
		{"503 with Retry-After", status(http.StatusServiceUnavailable, "30"), nil, nil, ProbeResult{Outcome: Undetermined, Why: WhyLate}},
		{"403 with Retry-After", status(http.StatusForbidden, "30"), nil, nil, ProbeResult{Outcome: Undetermined, Why: WhyLate}},
		{"403", status(http.StatusForbidden, ""), nil, nil, ProbeResult{Outcome: Undetermined, Why: WhyFailed, Refused: true}},
		{"401", status(http.StatusUnauthorized, ""), nil, nil, ProbeResult{Outcome: Undetermined, Why: WhyFailed}},
		{"500", status(http.StatusInternalServerError, ""), nil, nil, ProbeResult{Outcome: Undetermined, Why: WhyFailed}},
		{"no connection", nil, nil, func(t *testing.T, w *queryWorld) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			s := w.rem.Settings
			s.URL = "http://" + ln.Addr().String() + "/"
			_ = ln.Close()
			cl, err := w.clients.Ephemeral("search", s, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cl.Close)
			w.e.o.Clients = staticClients{cl}
		}, ProbeResult{Outcome: Undetermined, Why: WhyFailed}},
		{"a request the engine refuses", nil, unsendable{}, nil, ProbeResult{Outcome: Undetermined, Why: WhyFailed}},
		{"an answer the format decides nothing by", status(http.StatusOK, ""), probedAs{}, nil, ProbeResult{Outcome: Undetermined, Why: WhyFailed}},
		{"403 for the format's own document", status(http.StatusForbidden, ""), probedAs{}, nil, ProbeResult{Outcome: Undetermined, Why: WhyFailed, Refused: true}},
		{"a body that stops", stalled, probedAs{}, nil, ProbeResult{Outcome: Undetermined, Why: WhyLate}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, a := tc.h, tc.a
			if h == nil {
				h = func(http.ResponseWriter, *http.Request) { t.Error("the upstream was asked") }
			}
			if a == nil {
				a = sharingAdapter{}
			}
			w := newQueryWorld(t, h, func(s *repository.RemoteSettings) { s.ReadTimeoutMs = 100 })
			w.e.o.Runner = &unmappedRunner{countingRunner: w.run}
			if tc.arrange != nil {
				tc.arrange(t, w)
			}
			got, err := w.e.Probe(context.Background(), w.rem, "x", a)
			if err != nil || got != tc.want {
				t.Fatalf("%+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

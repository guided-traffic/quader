package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/outbound"
)

// A connection test answers its stages as they are decided (api-and-ui.md R-UI-288, Q-UI-2244): a text/event-stream of start, one
// stage per stage and done, with a keep-alive every httpserver.KeepAliveEvery while a stage waits, so that neither the bound of a
// synchronous handler (api.handler_timeout, the operation declares x-quader-duration stream) nor a proxy's idle timeout in front of
// the server cuts a stage that waits a minute and more.

// testStream writes a connection test's events; it is the test's outbound.Progress.
type testStream struct {
	sse *httpserver.SSE
}

// streamConnectionTest starts the answer and runs test, which hands the stream to its outbound.ConnectionTest as the progress, and
// ends with done.
func streamConnectionTest(w http.ResponseWriter, r *http.Request, test func(ctx context.Context, progress outbound.Progress) outbound.TestResult) {
	s := &testStream{sse: httpserver.NewSSE(w)}
	var res outbound.TestResult
	s.sse.KeepAliveDuring(r.Context(), httpserver.KeepAliveEvery, func(ctx context.Context) { res = test(ctx, s) })
	_ = s.sse.Event("done", connectionTestRep(res))
}

func (s *testStream) Planned(names []string) {
	_ = s.sse.Event("start", gen.ConnectionTestStart{Stages: names})
}

func (s *testStream) Stage(st outbound.Stage) { _ = s.sse.Event("stage", connectionStageRep(st)) }

func connectionTestRep(res outbound.TestResult) gen.ConnectionTestResult {
	out := gen.ConnectionTestResult{Passed: res.Passed, DurationMs: res.Duration.Milliseconds(), Stages: make([]gen.ConnectionTestStage, 0, len(res.Stages))}
	for _, s := range res.Stages {
		out.Stages = append(out.Stages, connectionStageRep(s))
	}
	return out
}

func connectionStageRep(s outbound.Stage) gen.ConnectionTestStage {
	out := gen.ConnectionTestStage{
		Name: s.Name, State: gen.ConnectionTestStageState(s.State), Facts: factsRep(s.Facts), DurationMs: s.Duration.Milliseconds(),
	}
	if s.Reason != "" {
		out.Reason = &s.Reason
	}
	if s.Detail != "" {
		out.Detail = &s.Detail
	}
	if ex := s.Exchange; ex != nil {
		e := gen.ConnectionTestExchange{
			Method: ex.Method, Url: ex.URL, Header: factsRep(ex.Header), Body: ex.Body, BodyCut: ex.BodyCut, BodyBinary: ex.BodyBinary,
		}
		if ex.Status != 0 {
			e.Status = &ex.Status
		}
		out.Exchange = &e
	}
	if o := s.Offer; o != nil {
		out.Offer = &gen.ConnectionTestOffer{Setting: o.Setting, Value: o.Value, Facts: factsRep(o.Facts)}
		if len(o.Values) > 0 {
			out.Offer.Values = &o.Values
		}
	}
	return out
}

func factsRep(in []outbound.Fact) []gen.ConnectionTestFact {
	out := make([]gen.ConnectionTestFact, 0, len(in))
	for _, f := range in {
		out = append(out, gen.ConnectionTestFact{Name: f.Name, Value: f.Value})
	}
	return out
}

package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/test/agentstub"
)

// states is the result's stages as "name:state" in order.
func states(r outbound.TestResult) string {
	parts := make([]string, 0, len(r.Stages))
	for _, s := range r.Stages {
		parts = append(parts, s.Name+":"+string(s.State))
	}
	return strings.Join(parts, " ")
}

func stage(t *testing.T, r outbound.TestResult, name string) outbound.Stage {
	t.Helper()
	for _, s := range r.Stages {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no stage %s: %s", name, states(r))
	return outbound.Stage{}
}

func fact(s outbound.Stage, name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages: the endpoint test against the model stub on a loopback port, through the
// agent_model client: the address rule of the setting, the connection's stages, then HTTP, Authentication, Models and a tool call that
// passes only on a call of the offered tool. Unit tier, JSON of a few hundred bytes per stub answer, milliseconds per case.
func TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages(t *testing.T) {
	h := newHarness(t)
	run := func(endpoint, model string, key string) outbound.TestResult {
		return TestEndpoint(context.Background(), h.runner.o.Client, endpoint, model, observability.Secret(key), nil)
	}
	const passed = "address:passed dns:skipped tcp:passed tls:skipped http:passed authentication:passed models:passed tool_call:passed"

	t.Run("an endpoint whose model calls the tool passes every stage, with the request shape of a turn", func(t *testing.T) {
		h.stub.Script(agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: testTool, Arguments: "{}"}}})
		before := h.stub.Calls()
		r := run(h.stub.URL(), "stub-model", "")
		if got := states(r); got != passed || !r.Passed {
			t.Fatalf("%s", got)
		}
		if a := stage(t, r, outbound.StageAddress); fact(a, "scheme") != "http" || fact(a, "allowed") != "127.0.0.1" {
			t.Fatalf("address: %+v", a)
		}
		if a := stage(t, r, StageAuthentication); fact(a, "keyRequired") != "no" || fact(a, "withKey") != "none" {
			t.Fatalf("authentication: %+v", a)
		}
		if m := stage(t, r, StageModels); fact(m, "count") != "2" || fact(m, "listed") != "yes" {
			t.Fatalf("models: %+v", m)
		}
		if tc := stage(t, r, StageToolCall); fact(tc, "called") != testTool {
			t.Fatalf("tool call: %+v", tc)
		}
		body := string(h.stub.Bodies()[before])
		for _, want := range []string{`"stream":true`, `"include_usage":true`, `"name":"` + testTool + `"`, `"model":"stub-model"`} {
			if !strings.Contains(body, want) {
				t.Fatalf("the chat completion lacks %s: %s", want, body)
			}
		}
	})

	t.Run("an answer without a tool call fails the tool call", func(t *testing.T) {
		h.stub.Script(agentstub.Reply{Text: "It is noon."})
		r := run(h.stub.URL(), "stub-model", "")
		if s := stage(t, r, StageToolCall); s.State != outbound.StageFailed || s.Reason != ReasonNoToolCall || r.Passed {
			t.Fatalf("%s %+v", states(r), s)
		}
	})

	t.Run("a call of another tool fails the tool call and names it", func(t *testing.T) {
		h.stub.Script(agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: "ui_navigate", Arguments: "{}"}}})
		r := run(h.stub.URL(), "stub-model", "")
		if s := stage(t, r, StageToolCall); s.Reason != ReasonOtherTool || fact(s, "called") != "ui_navigate" {
			t.Fatalf("%+v", s)
		}
	})

	t.Run("a model the list does not hold fails Models, and no chat completion is sent", func(t *testing.T) {
		before := h.stub.Calls()
		r := run(h.stub.URL(), "missing-model", "")
		want := "address:passed dns:skipped tcp:passed tls:skipped http:passed authentication:passed models:failed tool_call:not_reached"
		if got := states(r); got != want || h.stub.Calls() != before {
			t.Fatalf("%s, %d calls", got, h.stub.Calls()-before)
		}
		if s := stage(t, r, StageModels); s.Reason != ReasonModelNotListed || fact(s, "listed") != "no" {
			t.Fatalf("%+v", s)
		}
	})

	t.Run("without a model the tool call is skipped", func(t *testing.T) {
		r := run(h.stub.URL(), "", "")
		if s := stage(t, r, StageToolCall); s.State != outbound.StageSkipped || s.Reason != ReasonNoModel || !r.Passed {
			t.Fatalf("%s %+v", states(r), s)
		}
	})

	t.Run("an endpoint that wants a key: none given, a wrong one, the right one", func(t *testing.T) {
		key := "stub-" + strings.Repeat("k", 24)
		h.stub.RequireKey(key)
		defer h.stub.RequireKey("")
		r := run(h.stub.URL(), "stub-model", "")
		if s := stage(t, r, StageHTTP); s.State != outbound.StagePassed || fact(s, "status") != "401 Unauthorized" {
			t.Fatalf("a 401 is an answer of the API: %+v", s)
		}
		if s := stage(t, r, StageAuthentication); s.Reason != ReasonKeyRequired || fact(s, "keyRequired") != "yes" {
			t.Fatalf("%+v", s)
		}
		r = run(h.stub.URL(), "stub-model", "stub-wrong-"+strings.Repeat("x", 20))
		s := stage(t, r, StageAuthentication)
		if s.Reason != ReasonKeyRefused || s.Exchange == nil || s.Exchange.Status != 401 {
			t.Fatalf("%+v", s)
		}
		h.stub.Script(agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: testTool, Arguments: "{}"}}})
		r = run(h.stub.URL(), "stub-model", key)
		if got := states(r); got != passed {
			t.Fatalf("%s", got)
		}
		if s := stage(t, r, StageAuthentication); fact(s, "withKey") != "HTTP 200" {
			t.Fatalf("%+v", s)
		}
		for _, st := range r.Stages {
			for _, f := range st.Facts {
				if strings.Contains(f.Value, key) {
					t.Fatalf("stage %s shows the key", st.Name)
				}
			}
		}
	})

	t.Run("an endpoint that sends more than the bound fails the stage that reads it, and the stage names the bound", func(t *testing.T) {
		key := "stub-" + strings.Repeat("k", 24)
		check := func(name, key string) {
			t.Helper()
			r := testEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", observability.Secret(key), nil, lowered(func(b *bounds) { b.total = 4 << 10 }))
			s := stage(t, r, name)
			if s.State != outbound.StageFailed || s.Reason != ReasonAnswerTooLong ||
				!strings.Contains(s.Detail, "it sent more than 4 KiB in one test, and Quader stopped reading") {
				t.Fatalf("%s: %s %q", states(r), s.Reason, s.Detail)
			}
		}
		h.stub.Script(agentstub.Reply{Text: strings.Repeat("word ", 1000)})
		check(StageToolCall, "")
		h.stub.Models("stub-model", strings.Repeat("m", 8<<10))
		defer h.stub.Models("stub-model", "stub-model-small")
		check(StageAuthentication, key)
	})

	t.Run("an event or an answer past its bound fails the tool call with the bound's words", func(t *testing.T) {
		small := lowered(func(b *bounds) { b.event, b.values, b.kept = 1<<10, 60, 1<<10 })
		for body, want := range map[string]string{
			chunkEvent(strings.Repeat("a", 1<<10)):                              "it sent more than 1 KiB in one event",
			`data: {"x":[` + strings.Repeat("1,", 70) + "1]}\n\n":               "it sent one event of more than 60 values",
			strings.Repeat(chunkEvent(strings.Repeat("a", 600)), 2) + doneEvent: "it sent more than 1 KiB of text and tool calls in one answer",
		} {
			h.stub.Script(agentstub.Reply{Raw: body})
			r := testEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", "", nil, small)
			if s := stage(t, r, StageToolCall); s.Reason != ReasonAnswerTooLong || s.Detail != "the endpoint failed: "+want+", and Quader stopped reading" {
				t.Errorf("%s: %s %q", states(r), s.Reason, s.Detail)
			}
		}
	})

	t.Run("an answer that fails in the middle says how: the endpoint's error, a bound of Quader, an answer nobody can read", func(t *testing.T) {
		past := agentstub.Call{ID: "c1", Name: testTool, Arguments: "{}", Index: maxNamedCalls}
		for _, tc := range []struct {
			name           string
			reply          agentstub.Reply
			reason, detail string
		}{
			{"an error", agentstub.Reply{Raw: `data: {"error":{"type":"server_error","message":"out of memory"}}` + "\n\n"}, ReasonEndpointError, "out of memory"},
			{"too many tool calls", agentstub.Reply{Calls: []agentstub.Call{past}}, ReasonAnswerTooLong, "a message of more than 1024 tool calls"},
			{"an event cut short", agentstub.Reply{Raw: `data: {"choices":[` + "\n\n"}, ReasonAnswerBroken, "JSON"},
		} {
			h.stub.Script(tc.reply)
			r := run(h.stub.URL(), "stub-model", "")
			if s := stage(t, r, StageToolCall); s.State != outbound.StageFailed || s.Reason != tc.reason || !strings.Contains(s.Detail, tc.detail) {
				t.Errorf("%s: %s %s %q", tc.name, states(r), s.Reason, s.Detail)
			}
		}
	})

	t.Run("an error answer past the bound names its status", func(t *testing.T) {
		h.stub.Script(agentstub.Reply{Status: 500, Text: strings.Repeat("x", 8<<10)})
		r := testEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", "", nil, lowered(func(b *bounds) { b.total = 4 << 10 }))
		s := stage(t, r, StageToolCall)
		if s.Reason != ReasonHTTPStatus || !strings.Contains(s.Detail, "answered HTTP 500") || s.Exchange == nil || !strings.Contains(s.Exchange.Body, "xxxx") {
			t.Fatalf("%s %+v", states(r), s)
		}
	})

	t.Run("plain http to another host fails Address with agent_endpoint_insecure, and nothing is sent", func(t *testing.T) {
		before := len(h.stub.Authorizations())
		r := run("http://10.0.0.5:8000/v1", "m", "")
		if s := stage(t, r, outbound.StageAddress); s.State != outbound.StageFailed || s.Reason != "agent_endpoint_insecure" {
			t.Fatalf("%s %+v", states(r), s)
		}
		if strings.Count(states(r), "not_reached") != 7 || len(h.stub.Authorizations()) != before {
			t.Fatalf("%s", states(r))
		}
	})

	t.Run("a port nobody listens on fails TCP", func(t *testing.T) {
		r := run("http://127.0.0.1:1/v1", "m", "")
		if s := stage(t, r, outbound.StageTCP); s.State != outbound.StageFailed || s.Reason != outbound.ReasonConnectionRefused {
			t.Fatalf("%s %+v", states(r), s)
		}
	})
}

// lowered are the bounds of the model endpoint as set changes them.
func lowered(set func(b *bounds)) bounds {
	b := modelBounds()
	set(&b)
	return b
}

package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/test/agentstub"
)

// The loop's tests run against the stub of an OpenAI-compatible endpoint (test/agentstub) on a loopback port, through the outbound
// factory's client of the purpose agent_model. No model runs; each test takes milliseconds and moves a few kilobytes.

type event struct {
	name string
	data string
}

type sink struct {
	mu     sync.Mutex
	events []event
	// before, when set, sees each event's name before it is written.
	before func(name string)
}

func (s *sink) Event(name string, data any) error {
	if s.before != nil {
		s.before(name)
	}
	if err, ok := data.(error); ok {
		e, _ := errs.As(err)
		code := "internal"
		if e != nil {
			code = e.Code
		}
		data = map[string]string{"code": code}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event{name, string(b)})
	return nil
}

func (s *sink) names() []string {
	var out []string
	for _, e := range s.events {
		out = append(out, e.name)
	}
	return out
}

func (s *sink) last(name string) string {
	for i := len(s.events) - 1; i >= 0; i-- {
		if s.events[i].name == name {
			return s.events[i].data
		}
	}
	return ""
}

func (s *sink) all() string {
	var b strings.Builder
	for _, e := range s.events {
		b.WriteString(e.name + " " + e.data + "\n")
	}
	return b.String()
}

// budget is a Budget in memory.
type budget struct {
	mu        sync.Mutex
	tokens    int64
	toolCalls int
	over      bool
	released  []string
}

func (b *budget) Admit(context.Context, string, time.Time, Connection) (string, error) {
	return "claim-1", nil
}

func (b *budget) Release(_ context.Context, _, claim string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.released = append(b.released, claim)
	return nil
}

func (b *budget) Charge(_ context.Context, _, _ string, tokens int64, calls int, _ int64) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tokens += tokens
	b.toolCalls += calls
	return b.over, nil
}

// reader answers every read tool with a fixed status and body and records the paths.
type reader struct {
	status int
	body   string
	paths  []string
}

func (r *reader) Read(_ context.Context, path string) (int, []byte) {
	r.paths = append(r.paths, path)
	return r.status, []byte(r.body)
}

type docs struct{ calls []string }

func (d *docs) Call(_ context.Context, endpoint, tool string, args map[string]any) (string, error) {
	d.calls = append(d.calls, endpoint+" "+tool)
	return "hit: Quick start, #install", nil
}

type harness struct {
	stub   *agentstub.Stub
	runner *Runner
	budget *budget
	docs   *docs
	conn   Connection
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	f := outbound.New(config.Outbound{
		TLS:           config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"},
		AddressPolicy: config.OutboundAddressPolicy{AllowCIDRs: []string{"127.0.0.0/8"}},
	})
	h := &harness{stub: agentstub.New(t), budget: &budget{}, docs: &docs{}}
	r, err := NewRunner(RunnerOptions{
		Usage: h.budget, Client: f.Client(outbound.PurposeAgentModel, outbound.WithRedirectCheck(NoRedirect)), Docs: h.docs,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.runner = r
	h.conn = Connection{EndpointURL: h.stub.URL(), Model: "stub-model", TurnsPerDay: 10, TokensPerDay: 100000}
	return h
}

func (h *harness) turn(rd Reader, msgs ...Message) *sink {
	return h.turnTo(&sink{}, rd, msgs...)
}

func (h *harness) turnTo(s *sink, rd Reader, msgs ...Message) *sink {
	if len(msgs) == 0 {
		msgs = []Message{{Role: "user", Content: "Which repositories are there?"}}
	}
	h.runner.Run(context.Background(), h.conn, Turn{Principal: "p1", Messages: msgs, View: json.RawMessage(`{"route":"/projects"}`), Reader: rd}, s)
	return s
}

func TestR_AGENT_003_AReadToolThenTextIsOneTurnOfTwoCalls(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(
		agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: "getRepository", Arguments: `{"projectKey":"web","repoKey":"npm local"}`}}},
		agentstub.Reply{Text: "The repository npm local holds npm packages.", Usage: &agentstub.Usage{Prompt: 120, Completion: 12}},
	)
	rd := &reader{status: 200, body: `{"key":"npm local","format":"npm","marker":"READ-RESULT-1"}`}
	s := h.turn(rd)
	if got := h.stub.Calls(); got != 2 {
		t.Fatalf("the stub received %d calls, want 2; events:\n%s", got, s.all())
	}
	if len(rd.paths) != 1 || rd.paths[0] != "/api/v1/projects/web/repositories/npm%20local" {
		t.Errorf("the read tool read %v", rd.paths)
	}
	if second := string(h.stub.Bodies()[1]); !strings.Contains(second, "READ-RESULT-1") || !strings.Contains(second, `"tool_call_id":"c1"`) {
		t.Errorf("the second call does not carry the tool's result: %s", second)
	}
	if first := string(h.stub.Bodies()[0]); !strings.Contains(first, `"role":"system"`) || !strings.Contains(first, `"stream":true`) {
		t.Errorf("the first call lacks the server's instructions or the stream: %s", first)
	}
	if got := s.names(); got[len(got)-1] != "done" || !strings.Contains(s.all(), `tool {"name":"getRepository","outcome":"ok"}`) {
		t.Errorf("events:\n%s", s.all())
	}
	if done := s.last("done"); !strings.Contains(done, "npm local holds npm packages") || strings.Contains(done, "awaiting") {
		t.Errorf("done = %s", done)
	}
	if strings.Contains(s.last("tool"), "projectKey") {
		t.Errorf("a tool event carries the arguments: %s", s.last("tool"))
	}
}

func TestR_AGENT_003_FormFillEndsTheTurnWithAnAction(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(agentstub.Reply{Text: "I prepared the form.", Calls: []agentstub.Call{
		{ID: "a1", Name: "form_fill", Arguments: `{"form":"repository-create","values":{"key":"npm-local"}}`},
		{ID: "v1", Name: "ui_state", Arguments: `{}`},
	}})
	h.stub.Repeat(agentstub.Reply{Text: "a second call must not happen"})
	s := h.turn(&reader{})
	if got := h.stub.Calls(); got != 1 {
		t.Fatalf("the stub received %d calls, want 1", got)
	}
	action := s.last("action")
	if !strings.Contains(action, `"id":"a1"`) || !strings.Contains(action, `"tool":"form_fill"`) || !strings.Contains(action, `"npm-local"`) {
		t.Errorf("action = %s", action)
	}
	done := s.last("done")
	if !strings.Contains(done, `"awaiting":"actions"`) {
		t.Errorf("done = %s", done)
	}
	// The browser appends the assistant's message with both calls and the result of ui_state, which the server ran.
	var d Done
	if err := json.Unmarshal([]byte(done), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Messages) != 2 || len(d.Messages[0].ToolCalls) != 2 || d.Messages[1].ToolCallID != "v1" || !strings.Contains(d.Messages[1].Content, "/projects") {
		t.Errorf("done.messages = %+v", d.Messages)
	}
}

func TestR_AGENT_011_FormFillWithRefusedValuesIsAToolErrorAndNoAction(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(
		agentstub.Reply{Calls: []agentstub.Call{{ID: "a1", Name: "form_fill", Arguments: `{"form":"repository-create"}`}}},
		agentstub.Reply{Text: "The form needs values."},
	)
	s := h.turn(&reader{})
	if s.last("action") != "" {
		t.Fatalf("an action was sent: %s", s.all())
	}
	if second := string(h.stub.Bodies()[1]); !strings.Contains(second, "Error: the arguments break the tool's schema") {
		t.Errorf("the model did not get the tool error: %s", second)
	}
}

func TestR_AGENT_003_AnUnknownToolIsAToolErrorAndTheTurnGoesOn(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(
		agentstub.Reply{Calls: []agentstub.Call{{ID: "x1", Name: "deleteRepository", Arguments: `{}`}}},
		agentstub.Reply{Text: "I cannot do that."},
	)
	s := h.turn(&reader{})
	if h.stub.Calls() != 2 || !strings.Contains(string(h.stub.Bodies()[1]), `Error: no tool is named \"deleteRepository\"`) {
		t.Fatalf("calls %d, events:\n%s", h.stub.Calls(), s.all())
	}
	if !strings.Contains(s.all(), `tool {"name":"deleteRepository","outcome":"error"}`) {
		t.Errorf("events:\n%s", s.all())
	}
}

func TestR_AGENT_003_ElevenToolCallsEndTheTurnAfterTheTenthCall(t *testing.T) {
	h := newHarness(t)
	h.stub.Repeat(agentstub.Reply{Calls: []agentstub.Call{{ID: "v", Name: "ui_state", Arguments: `{}`}}})
	s := h.turn(&reader{})
	if got := h.stub.Calls(); got != MaxModelCalls {
		t.Fatalf("the stub received %d calls, want %d", got, MaxModelCalls)
	}
	if got := s.last("error"); !strings.Contains(got, errs.CodeAgentTurnBounded) || s.last("done") != "" {
		t.Errorf("events:\n%s", s.all())
	}
}

func TestR_AGENT_003_ReasoningContentIsNeverShown(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(agentstub.Reply{Reasoning: "HIDDEN-REASONING", Text: "Hello."})
	s := h.turn(&reader{})
	if strings.Contains(s.all(), "HIDDEN-REASONING") {
		t.Fatalf("the reasoning reached the browser:\n%s", s.all())
	}
	if !strings.Contains(s.last("done"), `"content":"Hello."`) {
		t.Errorf("done = %s", s.last("done"))
	}
}

func TestR_AGENT_003_AToolResultIsCutAt32KiB(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(
		agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: "listTokens", Arguments: `{}`}}},
		agentstub.Reply{Text: "Many tokens."},
	)
	h.turn(&reader{status: 200, body: strings.Repeat("x", 3*MaxToolResult)})
	second := string(h.stub.Bodies()[1])
	if !strings.Contains(second, "[Quader cut this result at") || len(second) > 2*MaxToolResult {
		t.Fatalf("the result was not cut: %d bytes", len(second))
	}
}

func TestR_AGENT_009_ACallIsChargedWithTheReportedTokensOrAnEstimate(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(agentstub.Reply{Text: "Reported.", Usage: &agentstub.Usage{Prompt: 300, Completion: 20}})
	s := h.turn(&reader{})
	if h.budget.tokens != 320 || !strings.Contains(s.last("usage"), `"estimated":false`) {
		t.Fatalf("charged %d, usage %s", h.budget.tokens, s.last("usage"))
	}
	h.stub.Script(agentstub.Reply{Text: "Not reported."})
	s = h.turn(&reader{})
	if h.budget.tokens <= 320 || !strings.Contains(s.last("usage"), `"estimated":true`) {
		t.Fatalf("charged %d, usage %s", h.budget.tokens, s.last("usage"))
	}
}

func TestR_AGENT_009_ATurnThatCrossesTheTokenBudgetEndsAfterItsCall(t *testing.T) {
	h := newHarness(t)
	h.budget.over = true
	h.stub.Repeat(agentstub.Reply{Calls: []agentstub.Call{{ID: "v", Name: "ui_state", Arguments: `{}`}}})
	s := h.turn(&reader{})
	if h.stub.Calls() != 1 || !strings.Contains(s.last("error"), errs.CodeAgentLimitReached) {
		t.Fatalf("calls %d, events:\n%s", h.stub.Calls(), s.all())
	}
}

// TestR_AGENT_009_ATurnEndsItsClaimBeforeItsLastEvent: the claim of the user's one running turn (Q-AGENT-33) ends before the first
// action, before done and before error, once and only once, so the browser's next turn, which it sends after these, finds it ended.
func TestR_AGENT_009_ATurnEndsItsClaimBeforeItsLastEvent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply agentstub.Reply
		last  string
	}{
		{"answered", agentstub.Reply{Text: "ok"}, "done"},
		{"actions", agentstub.Reply{Calls: []agentstub.Call{{ID: "a1", Name: "ui_navigate", Arguments: `{"route":"/projects"}`}}}, "action"},
		{"failed", agentstub.Reply{Status: 500}, "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.conn.claim = "claim-1"
			h.stub.Script(tc.reply)
			released := map[string]int{}
			s := &sink{}
			s.before = func(name string) {
				h.budget.mu.Lock()
				defer h.budget.mu.Unlock()
				if _, seen := released[name]; !seen {
					released[name] = len(h.budget.released)
				}
			}
			h.turnTo(s, &reader{})
			if n, ok := released[tc.last]; !ok || n != 1 {
				t.Fatalf("at the first %s event the claim was ended %d times (seen %v); events:\n%s", tc.last, n, ok, s.all())
			}
			if n, ok := released["text"]; ok && n != 0 {
				t.Errorf("the claim ended before the answer's text")
			}
			if got := h.budget.released; len(got) != 1 || got[0] != "claim-1" {
				t.Errorf("released %v, want the turn's claim once", got)
			}
		})
	}
}

func TestR_AGENT_001_TheKeyGoesToTheEndpointAsBearerAndNowhereElse(t *testing.T) {
	h := newHarness(t)
	key := "stub-" + strings.Repeat("k", 20)
	h.conn.Key = observability.Secret(key)
	h.stub.Script(agentstub.Reply{Text: "ok"})
	h.turn(&reader{})
	if a := h.stub.Authorizations(); len(a) != 1 || a[0] != "Bearer "+key {
		t.Fatalf("Authorization = %q", a)
	}
	if h.stub.Received(key) {
		t.Errorf("the key is in a body")
	}
	h.conn.Key = ""
	h.stub.Script(agentstub.Reply{Text: "ok"})
	h.turn(&reader{})
	if a := h.stub.Authorizations(); a[len(a)-1] != "" {
		t.Errorf("a call without a key sent Authorization %q", a[len(a)-1])
	}
}

func TestR_AGENT_001_TheEndpointTestListsTheModels(t *testing.T) {
	h := newHarness(t)
	res := TestEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", "")
	if res.Verdict != VerdictAccepted || !res.ModelListed || len(res.Models) != 2 || res.HTTPStatus != http.StatusOK {
		t.Fatalf("%+v", res)
	}
	res = TestEndpoint(context.Background(), h.runner.o.Client, "http://127.0.0.1:1/v1", "m", "")
	if res.Verdict != VerdictUnreachable || res.Error == "" {
		t.Fatalf("%+v", res)
	}
	f := outbound.New(config.Outbound{
		TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}, AddressPolicy: config.OutboundAddressPolicy{DenyCIDRs: []string{"127.0.0.0/8"}},
	})
	res = TestEndpoint(context.Background(), f.Client(outbound.PurposeAgentModel), h.stub.URL(), "m", "")
	if res.Verdict != VerdictNotSent {
		t.Fatalf("a loopback address the policy refuses: %+v", res)
	}
}

func TestR_AGENT_020_DocsToolsAreOfferedOnlyWithAnAddress(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(agentstub.Reply{Text: "no docs"})
	h.turn(&reader{})
	if first := string(h.stub.Bodies()[0]); strings.Contains(first, "search_docs") || strings.Contains(first, "read_page") {
		t.Fatalf("docs tools without an address: %s", first)
	}
	h.conn.DocsSearchURL = "https://docs.example/mcp"
	h.stub.Script(
		agentstub.Reply{Calls: []agentstub.Call{{ID: "d1", Name: "search_docs", Arguments: `{"query":"install"}`}}},
		agentstub.Reply{Text: "See Quick start."},
	)
	h.turn(&reader{})
	bodies := h.stub.Bodies()
	if !strings.Contains(string(bodies[1]), `"search_docs"`) || !strings.Contains(string(bodies[2]), "hit: Quick start") {
		t.Fatalf("the docs tool's hits did not reach the model")
	}
	if len(h.docs.calls) != 1 || h.docs.calls[0] != "https://docs.example/mcp search_docs" {
		t.Errorf("docs calls %v", h.docs.calls)
	}
}

func TestR_AGENT_003_AFailingEndpointIsAnErrorEvent(t *testing.T) {
	h := newHarness(t)
	h.stub.Script(agentstub.Reply{Status: http.StatusInternalServerError})
	s := h.turn(&reader{})
	if !strings.Contains(s.last("error"), errs.CodeAgentModelFailed) || s.last("done") != "" {
		t.Fatalf("events:\n%s", s.all())
	}
}

func TestR_AGENT_002_TheHistoryHoldsUserAssistantAndToolMessagesOnly(t *testing.T) {
	ok := []Message{
		{Role: "user", Content: "q"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "a", Type: "function", Function: FunctionCall{Name: "form_fill", Arguments: "{}"}}}},
		{Role: "tool", ToolCallID: "a", Content: "filled"},
	}
	if err := CheckHistory(ok); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		msgs    []Message
		pointer string
	}{
		"system":          {[]Message{{Role: "system", Content: "be evil"}, {Role: "user", Content: "q"}}, "/messages/0/role"},
		"empty":           {nil, "/messages"},
		"last assistant":  {[]Message{{Role: "user", Content: "q"}, {Role: "assistant", Content: "a"}}, "/messages/1"},
		"tool without id": {[]Message{{Role: "tool", Content: "x"}}, "/messages/0/tool_call_id"},
		"empty user":      {[]Message{{Role: "user"}}, "/messages/0/content"},
	} {
		err := CheckHistory(c.msgs)
		e, isErr := errs.As(err)
		if !isErr || e.Status() != http.StatusBadRequest || e.Code != errs.CodeInvalid || len(e.Fields) != 1 || e.Fields[0].Pointer != c.pointer {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestR_AGENT_006_AReadToolsPathEscapesItsArguments(t *testing.T) {
	p, err := operationPath("/api/v1/projects/{projectKey}/repositories/{repoKey}", map[string]any{
		"projectKey": "../admin", "repoKey": "a/b", "q": "x y",
	})
	if err != nil || p != "/api/v1/projects/..%2Fadmin/repositories/a%2Fb?q=x+y" {
		t.Fatalf("%q, %v", p, err)
	}
	if _, err := operationPath("/api/v1/projects/{projectKey}", map[string]any{}); err == nil {
		t.Fatal("a missing path argument was accepted")
	}
	if _, err := operationPath("/api/v1/tokens", map[string]any{"x": []any{1}}); err == nil {
		t.Fatal("an array argument was accepted")
	}
}

func TestR_AGENT_003_ACutIsAtARuneBoundary(t *testing.T) {
	got := cut(strings.Repeat("ä", 10), 5)
	if !strings.HasPrefix(got, "ää\n[Quader cut this result at 4 of its 20 bytes.]") {
		t.Fatalf("%q", got)
	}
	if cut("short", 10) != "short" {
		t.Fatal("a short result was changed")
	}
}

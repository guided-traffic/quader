//go:build integration

package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/agentstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The integration area agent (agent.md R-AGENT-001 to R-AGENT-009, R-AGENT-011, R-AGENT-020): one replica of the role web against the
// stub of an OpenAI-compatible endpoint on a loopback port (test/agentstub), turns of browser sessions. No model runs; the bodies are
// a few kilobytes.

// secretRepo is a repository of a project the user bob is no member of.
const secretRepo = "vault/npm-private"

type env struct {
	t     *testing.T
	st    *testenv.Stack
	r     *testenv.Replica
	stub  *agentstub.Stub
	admin string // the administrator's token
	ada   testenv.Person
	bob   testenv.Person
}

func newEnv(t *testing.T, extra ...string) *env {
	t.Helper()
	return newEnvOn(t, false, extra...)
}

// newEnvOn is newEnv with the stack's Valkey when valkey is true, for a test of what the cluster limiters count there; without it a
// replica runs degraded (R-HA-001) and its cluster limiters answer from the replica's share.
func newEnvOn(t *testing.T, valkey bool, extra ...string) *env {
	t.Helper()
	stub := agentstub.New(t)
	st := testenv.NewStack(t, testenv.StackOptions{Name: "agent", SignIn: true, Valkey: valkey, Env: append([]string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
	}, extra...)})
	e := &env{t: t, st: st, stub: stub}
	e.ada, e.bob = st.User("ada"), st.User("bob")
	st.Bind("admin", e.ada)
	e.admin = st.Token(e.ada, scope.Scope{Inherit: true, Admin: true})
	st.Repository(secretRepo, "local", "npm", `{}`)
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web"})
	return e
}

// at is the env as the subtest t sees it: its helpers and its stack report a failure against t and stop t's goroutine, which a
// FailNow on the parent's t from a subtest would not (it ends the subtest's goroutine and fails the parent instead).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

func (e *env) do(method, path, token string, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, path, token, body, hdr...)
}

func (e *env) want(a testenv.Answer, status int, code string) {
	e.t.Helper()
	if a.Status != status || (code != "" && a.Code(e.t) != code) {
		e.t.Fatalf("%d %s, want %d %s", a.Status, a.Body, status, code)
	}
}

// patch changes the setting with the administrator's token at its current revision.
func (e *env) patch(body any) testenv.Answer {
	e.t.Helper()
	cur := e.do("GET", "/api/v1/settings/agent", e.admin, nil)
	e.want(cur, 200, "")
	return e.do("PATCH", "/api/v1/settings/agent", e.admin, body, "Content-Type", "application/merge-patch+json", "If-Match", cur.Header.Get("ETag"))
}

// on points the setting at the stub.
func (e *env) on(more map[string]any) {
	e.t.Helper()
	body := map[string]any{"endpointUrl": e.stub.URL(), "model": "stub-model"}
	for k, v := range more {
		body[k] = v
	}
	e.want(e.patch(body), 200, "")
}

// sse is one event of a turn's answer.
type sse struct {
	Name string
	Data string
}

type turnAnswer struct {
	testenv.Answer
	Events []sse
}

func (a turnAnswer) last(name string) string {
	for i := len(a.Events) - 1; i >= 0; i-- {
		if a.Events[i].Name == name {
			return a.Events[i].Data
		}
	}
	return ""
}

func (a turnAnswer) all(name string) []string {
	var out []string
	for _, ev := range a.Events {
		if ev.Name == name {
			out = append(out, ev.Data)
		}
	}
	return out
}

// request is a turn of p's browser session as a request, for a goroutine that must not stop the test: the replica's default
// endpoint, the session's cookie and CSRF header.
func (e *env) request(p testenv.Person, body any) *http.Request {
	e.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.st.Origin(e.r.Addr("default"))+"/api/v1/agent/turns",
		bytes.NewReader(raw))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Content-Type", "application/json")
	hdr := e.st.BrowserSession(p).Headers()
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	return req
}

// turn takes a turn in a browser session of p.
func (e *env) turn(p testenv.Person, body any) turnAnswer {
	e.t.Helper()
	return e.stream(e.do("POST", "/api/v1/agent/turns", "", body, e.st.BrowserSession(p).Headers()...))
}

// endpointTest runs the endpoint test as the administrator (R-AGENT-001, R-UI-288).
func (e *env) endpointTest(body any) turnAnswer {
	e.t.Helper()
	return e.stream(e.do("POST", "/api/v1/settings/agent/test", e.admin, body))
}

// stream reads the events of an answer of 200; another answer has none.
func (e *env) stream(a testenv.Answer) turnAnswer {
	e.t.Helper()
	out := turnAnswer{Answer: a}
	if a.Status != 200 {
		return out
	}
	if ct := a.Header.Get("Content-Type"); ct != "text/event-stream" {
		e.t.Fatalf("Content-Type %q", ct)
	}
	sc := bufio.NewScanner(strings.NewReader(string(a.Body)))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var cur sse
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			cur.Name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			cur.Data = strings.TrimPrefix(line, "data: ")
		case line == "":
			if cur.Name != "" {
				out.Events = append(out.Events, cur)
			}
			cur = sse{}
		}
	}
	return out
}

func ask(text string) map[string]any {
	return map[string]any{"messages": []any{map[string]any{"role": "user", "content": text}}, "view": map[string]any{"route": "/projects"}}
}

// docsStub is an MCP server of the manual's search with search_docs and read_page, stateless as the docs-search pod is.
func docsStub(t *testing.T) string {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "docs-stub", Version: "1"}, nil)
	type query struct {
		Query string `json:"query"`
		Limit int    `json:"limit,omitempty"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "search_docs", Description: "search"},
		func(_ context.Context, _ *mcp.CallToolRequest, in query) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{
				Text: "1. Quick start - Install Quader (#install) for " + strconv.Quote(in.Query),
			}}}, nil, nil
		})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts.URL + "/mcp"
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("%v: %s", err, s)
	}
	return m
}

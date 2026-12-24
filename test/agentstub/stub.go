// Package agentstub is a stub of an OpenAI-compatible model endpoint for the assistant's tests (agent.md R-AGENT-003): GET /v1/models
// and a streamed POST /v1/chat/completions whose answers a test scripts, tool calls and a non-standard reasoning_content included. It
// keeps every request body and Authorization header it received, so a test can assert what reached the model. No model runs.
package agentstub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// Call is a tool call of a scripted reply.
type Call struct {
	ID        string
	Name      string
	Arguments string
	// Index is the call's index in the stream when not 0, its place in Calls otherwise.
	Index int
}

// Usage is the usage a reply reports in its last chunk.
type Usage struct{ Prompt, Completion int64 }

// Reply is one scripted answer of the chat completions.
type Reply struct {
	// Text is the answer's content, sent in pieces of at most 8 runes.
	Text string
	// Reasoning is sent as reasoning_content before the text, as some servers do.
	Reasoning string
	// Calls are the tool calls, each in two chunks (the name, then the arguments).
	Calls []Call
	// Usage, when set, is reported in a last chunk without choices.
	Usage *Usage
	// Raw, when set, is the answer's body as it is sent, in place of everything the fields above say: a stream, or with Status the body of
	// that answer.
	Raw string
	// Status, when not 0, answers the call with this status and an error body, with Text as its message, instead of a stream.
	Status int
	// Hold, when set, holds the answer until it is closed or the caller goes away; the call counts as received at once.
	Hold <-chan struct{}
}

// Stub is the endpoint. Its zero value is not usable; call New.
type Stub struct {
	srv *httptest.Server

	mu      sync.Mutex
	script  []Reply
	repeat  *Reply
	bodies  [][]byte
	auths   []string
	models  []string
	list    string
	listing int
	key     string
}

// New starts a stub on a loopback port and stops it at the test's end.
func New(t interface{ Cleanup(func()) }) *Stub {
	s := &Stub{models: []string{"stub-model", "stub-model-small"}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

// URL is the endpoint's base URL, as the setting takes it.
func (s *Stub) URL() string { return s.srv.URL + "/v1" }

// RequireKey makes the stub answer 401 to every request without Authorization: Bearer key; "" takes every request again.
func (s *Stub) RequireKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = key
}

// Models sets the names the models list holds.
func (s *Stub) Models(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models = append([]string(nil), names...)
}

// ModelsBody sets the models list's body as it is sent; "" sends the names of Models again.
func (s *Stub) ModelsBody(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = body
}

// Script sets the replies of the next calls, in order; a call after the last one answers Repeat, or a plain text.
func (s *Stub) Script(replies ...Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.script = append([]Reply(nil), replies...)
}

// Repeat answers every call after the script with r.
func (s *Stub) Repeat(r Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repeat = &r
}

// Bodies are the request bodies of the chat completions received so far.
func (s *Stub) Bodies() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]byte(nil), s.bodies...)
}

// Calls is the number of chat completions received.
func (s *Stub) Calls() int { return len(s.Bodies()) }

// Authorizations are the Authorization headers of every request, the model list's included.
func (s *Stub) Authorizations() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.auths...)
}

// Listings is the number of model lists received.
func (s *Stub) Listings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listing
}

// Received reports whether any request body received holds needle.
func (s *Stub) Received(needle string) bool {
	for _, b := range s.Bodies() {
		if strings.Contains(string(b), needle) {
			return true
		}
	}
	return false
}

func (s *Stub) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.auths = append(s.auths, r.Header.Get("Authorization"))
	key := s.key
	s.mu.Unlock()
	if key != "" && r.Header.Get("Authorization") != "Bearer "+key {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"invalid key","type":"auth"}}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
		s.mu.Lock()
		s.listing++
		s.mu.Unlock()
		s.listModels(w)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.bodies = append(s.bodies, body)
		reply := Reply{Text: "No script."}
		switch {
		case len(s.script) > 0:
			reply, s.script = s.script[0], s.script[1:]
		case s.repeat != nil:
			reply = *s.repeat
		}
		s.mu.Unlock()
		if reply.Hold != nil {
			select {
			case <-reply.Hold:
			case <-r.Context().Done():
				return
			}
		}
		s.stream(w, reply)
	default:
		http.NotFound(w, r)
	}
}

func (s *Stub) listModels(w http.ResponseWriter) {
	type model struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	}
	out := struct {
		Object string  `json:"object"`
		Data   []model `json:"data"`
	}{Object: "list"}
	s.mu.Lock()
	names, body := append([]string(nil), s.models...), s.list
	s.mu.Unlock()
	if body != "" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
		return
	}
	for _, m := range names {
		out.Data = append(out.Data, model{ID: m, Object: "model", Created: 1, OwnedBy: "stub"})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// stream writes a reply as chat completion chunks, each a server-sent event, then [DONE].
func (s *Stub) stream(w http.ResponseWriter, r Reply) {
	if r.Status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(r.Status)
		if r.Raw != "" {
			_, _ = io.WriteString(w, r.Raw)
			return
		}
		message := r.Text
		if message == "" {
			message = "scripted failure"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": message, "type": "stub"}})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flush := func() {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	if r.Raw != "" {
		_, _ = io.WriteString(w, r.Raw)
		flush()
		return
	}
	send := func(delta map[string]any, finish any) {
		chunk := map[string]any{
			"id": "chatcmpl-stub", "object": "chat.completion.chunk", "created": 1, "model": "stub-model",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
		}
		b, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		flush()
	}
	send(map[string]any{"role": "assistant", "content": ""}, nil)
	for _, piece := range pieces(r.Reasoning) {
		send(map[string]any{"reasoning_content": piece}, nil)
	}
	for _, piece := range pieces(r.Text) {
		send(map[string]any{"content": piece}, nil)
	}
	for i, c := range r.Calls {
		if c.Index != 0 {
			i = c.Index
		}
		send(map[string]any{"tool_calls": []any{map[string]any{
			"index": i, "id": c.ID, "type": "function", "function": map[string]any{"name": c.Name, "arguments": ""},
		}}}, nil)
		send(map[string]any{"tool_calls": []any{map[string]any{"index": i, "function": map[string]any{"arguments": c.Arguments}}}}, nil)
	}
	finish := "stop"
	if len(r.Calls) > 0 {
		finish = "tool_calls"
	}
	send(map[string]any{}, finish)
	if r.Usage != nil {
		b, _ := json.Marshal(map[string]any{
			"id": "chatcmpl-stub", "object": "chat.completion.chunk", "created": 1, "model": "stub-model", "choices": []any{},
			"usage": map[string]any{
				"prompt_tokens": r.Usage.Prompt, "completion_tokens": r.Usage.Completion, "total_tokens": r.Usage.Prompt + r.Usage.Completion,
			},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	flush()
}

// pieces cuts s into pieces of at most 8 runes.
func pieces(s string) []string {
	var out []string
	r := []rune(s)
	for len(r) > 8 {
		out = append(out, string(r[:8]))
		r = r[8:]
	}
	if len(r) > 0 {
		out = append(out, string(r))
	}
	return out
}

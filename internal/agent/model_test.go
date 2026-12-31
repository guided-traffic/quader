package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/openai/openai-go/v4"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/test/agentstub"
)

// The bounds of what the model endpoint sends (Q-AGENT-75, Q-AGENT-76), lowered to a few hundred bytes and a few dozen values: events and
// lists of at most 100 KB against the stub in process, milliseconds a case.

// chunkEvent is one event that streams content.
func chunkEvent(content string) string {
	b, _ := json.Marshal(content)
	return `data: {"choices":[{"index":0,"delta":{"content":` + string(b) + `}}]}` + "\n\n"
}

const doneEvent = "data: [DONE]\n\n"

// TestR_AGENT_003_AnEventIsReadUpToItsBounds: the reader before the library's decoder, with reads of one byte and of 4 KiB. An event is
// what stands between two empty lines, all its lines counted; a quote outside the event's JSON hides no value.
func TestR_AGENT_003_AnEventIsReadUpToItsBounds(t *testing.T) {
	const maxBytes, maxValues = 1 << 10, 40
	const passes, tooLarge, tooMany = "", "it sent more than 1 KiB in one event", "it sent one event of more than 40 values"
	list := func(n int) string { return "[" + strings.TrimSuffix(strings.Repeat("1,", n), ",") + "]" } // n values: a bracket, n-1 commas
	sized := func(n int) string { return `data: "` + strings.Repeat("x", n-9) + "\"\n\n" }             // an event of n bytes and the empty line
	honest := `data: {"choices":[{"index":0,"delta":{"content":"a,{[\\\" \\\\"}}]}`
	for _, tc := range []struct{ name, body, want string }{
		{"as many bytes as the bound", sized(maxBytes), passes},
		{"one byte more", sized(maxBytes + 1), tooLarge},
		{"bytes over many lines", strings.Repeat("data: 1\n", 200) + "\n", tooLarge},
		{"bytes of comments", strings.Repeat(": wait\n", 200) + "\n", tooLarge},
		{"bytes of a line that never ends", strings.Repeat("x", 2*maxBytes), tooLarge},
		{"as many values as the bound", "data: " + list(maxValues) + "\n\n", passes},
		{"one value more", "data: " + list(maxValues+1) + "\n\n", tooMany},
		{"values over many lines", strings.Repeat("data: 1,\n", maxValues+1) + "\n", tooMany},
		{"after a comment with a quote", ": \"\ndata: " + list(maxValues+1) + "\n\n", tooMany},
		{"after a comment with a quote, CRLF", ": \"\r\ndata: " + list(maxValues+1) + "\r\n\r\n", tooMany},
		{"after an event field with a quote", "event: \"\ndata: " + list(maxValues+1) + "\n\n", tooMany},
		{"after a string that ends in an escaped backslash", `data: ["\\",` + list(maxValues)[1:] + "\n\n", tooMany},
		{"commas and brackets inside a string", `data: "\"` + strings.Repeat(",{[", maxValues) + "\"\n\n", passes},
		{"many honest events, LF", strings.Repeat(honest+"\n\n", 200), passes},
		{"many honest events, CRLF", strings.Repeat(honest+"\r\n\r\n", 200), passes},
		{"two events with an empty line between them", "data: " + list(30) + "\n\ndata: " + list(30) + "\n\n", passes},
		{"the same lines with a comment between them", "data: " + list(30) + "\n: x\ndata: " + list(30) + "\n\n", tooMany},
	} {
		for step, r := range map[string]io.Reader{"1 byte": iotest.OneByteReader(strings.NewReader(tc.body)), "4 KiB": strings.NewReader(tc.body)} {
			b := &eventBody{ReadCloser: io.NopCloser(r), maxBytes: maxBytes, maxValues: maxValues}
			var got bytes.Buffer
			_, err := got.ReadFrom(b)
			switch {
			case tc.want == passes && (err != nil || got.String() != tc.body):
				t.Errorf("%s, reads of %s: %v after %d of %d bytes", tc.name, step, err, got.Len(), len(tc.body))
			case tc.want != passes && (err == nil || !strings.Contains(err.Error(), tc.want) || !strings.HasPrefix(tc.body, got.String()) || got.Len() > maxBytes):
				t.Errorf("%s, reads of %s: %v after %d bytes", tc.name, step, err, got.Len())
			}
			if err != nil {
				if n, again := b.Read(make([]byte, 8)); n != 0 || !errors.Is(again, err) {
					t.Errorf("%s: the read after the bound gave %d bytes, %v", tc.name, n, again)
				}
			}
		}
	}
}

// TestR_AGENT_003_ATurnNamesTheBoundItsEndpointCrossed: one event past its bytes or its values, and the text and tool calls of a turn past
// what it keeps, each end the turn with the bound's sentence; just below, and for 1,024 whole tool calls in one event, the turn answers.
func TestR_AGENT_003_ATurnNamesTheBoundItsEndpointCrossed(t *testing.T) {
	if b := modelBounds(); sizeText(b.event) != "2 MiB" || grouped(b.values) != "16,384" || sizeText(b.kept) != "2 MiB" || sizeText(b.list) != "8 MiB" {
		t.Errorf("the bounds are not those the documentation names: %+v", b)
	}
	const oneEvent, manyValues = "it sent more than 1 KiB in one event, and Quader stopped reading", "it sent one event of more than 60 values, and Quader stopped reading"
	const keptText = "it sent more than 2 KiB of text and tool calls in one turn, and Quader stopped reading"
	small := lowered(func(b *bounds) { b.event, b.values, b.kept = 1<<10, 60, 2<<10 })
	view := agentstub.Reply{Calls: []agentstub.Call{{ID: "v", Name: "ui_state", Arguments: `{"why":"` + strings.Repeat("x", 700) + `"}`}}}
	numbers := func(n int) string {
		return `data: {"choices":[],"x":[` + strings.TrimSuffix(strings.Repeat("1,", n), ",") + "]}\n\n"
	}
	calls := make([]string, maxNamedCalls)
	for i := range calls {
		n := strconv.Itoa(i)
		calls[i] = `{"index":` + n + `,"id":"c` + n + `","type":"function","function":{"name":"ui_state","arguments":"{}"}}`
	}
	for _, tc := range []struct {
		name    string
		bounds  bounds
		replies []agentstub.Reply
		want    string // "" for a turn that answers
		calls   int
	}{
		{"an event past the bytes", small, []agentstub.Reply{{Raw: chunkEvent(strings.Repeat("a", 1<<10)) + doneEvent}}, oneEvent, 1},
		{"an event of many lines", small, []agentstub.Reply{{Raw: strings.Repeat("data: "+strings.Repeat(" ", 90)+"\n", 12) + chunkEvent("a") + doneEvent}}, oneEvent, 1},
		{"an event past the values", small, []agentstub.Reply{{Raw: numbers(80) + doneEvent}}, manyValues, 1},
		{"text over several events", small, []agentstub.Reply{{Raw: strings.Repeat(chunkEvent(strings.Repeat("a", 800)), 3) + doneEvent}}, keptText, 1},
		{"tool calls over several calls of the model", small, []agentstub.Reply{view, view, view, view}, keptText, 3},
		{"below every bound", small, []agentstub.Reply{{Raw: numbers(50) + strings.Repeat(chunkEvent(strings.Repeat("a", 900)), 2) + doneEvent}}, "", 1},
		{"1,024 tool calls in one event", modelBounds(), []agentstub.Reply{
			{Raw: `data: {"choices":[{"index":0,"delta":{"tool_calls":[` + strings.Join(calls, ",") + "]}}]}\n\n" + doneEvent}, {Text: "ok"},
		}, "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.runner.bounds = tc.bounds
			h.stub.Script(tc.replies...)
			s := h.turn(&reader{})
			got := s.last("error")
			if tc.want == "" && (got != "" || s.last("done") == "") ||
				tc.want != "" && (!strings.Contains(got, errs.CodeAgentModelFailed) || !strings.Contains(got, "The model endpoint failed: "+tc.want+".") || s.last("done") != "") {
				t.Fatalf("error %s, done %.80s", got, s.last("done"))
			}
			if n := h.stub.Calls(); n != tc.calls {
				t.Errorf("the stub received %d calls, want %d", n, tc.calls)
			}
			if h.budget.completion == 0 {
				t.Error("what the endpoint sent was not charged")
			}
		})
	}
}

// TestR_AGENT_003_OnlyWhatQuaderReadsOfAChunkIsKept: another choice and the token probabilities, for which Quader does not ask, are left
// out of the assembled message; the text of the first choice is whole.
func TestR_AGENT_003_OnlyWhatQuaderReadsOfAChunkIsKept(t *testing.T) {
	var acc openai.ChatCompletionAccumulator
	k := kept{max: 100, in: "one turn"}
	for _, text := range []string{"Two ", "repositories."} {
		var chunk openai.ChatCompletionChunk
		if err := json.Unmarshal([]byte(`{"model":"m","choices":[{"index":1,"delta":{"content":"other"}},`+
			`{"index":0,"delta":{"content":"`+text+`"},"logprobs":{"content":[{"token":"t","logprob":-1,"top_logprobs":[]}]}}]}`), &chunk); err != nil {
			t.Fatal(err)
		}
		if err := assemble(&acc, &k, &chunk); err != nil {
			t.Fatal(err)
		}
	}
	if len(acc.Choices) != 1 || acc.Choices[0].Message.Content != "Two repositories." || len(acc.Choices[0].Logprobs.Content) != 0 || acc.Model != "" {
		t.Fatalf("%d choices, %q, %d probabilities, model %q", len(acc.Choices), acc.Choices[0].Message.Content, len(acc.Choices[0].Logprobs.Content), acc.Model)
	}
	if k.n != int64(len("Two repositories.")) {
		t.Errorf("counted %d bytes", k.n)
	}
}

// TestR_AGENT_003_AnErrorAnswerNamesItsStatus: whatever the body of an error answer is.
func TestR_AGENT_003_AnErrorAnswerNamesItsStatus(t *testing.T) {
	for name, r := range map[string]agentstub.Reply{
		"JSON":                       {Status: 503, Text: "busy"},
		"no JSON":                    {Status: 503, Raw: "<h1>Bad gateway</h1>"},
		"longer than Quader reads":   {Status: 503, Text: strings.Repeat("x", maxErrorBody+1)},
		"an error that is no object": {Status: 503, Raw: `{"error":["busy"]}`},
	} {
		h := newHarness(t)
		h.stub.Script(r)
		if got := h.turn(&reader{}).last("error"); !strings.Contains(got, `"The model endpoint answered 503."`) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// TestR_AGENT_003_AnEmptyErrorMemberIsNoError: chunks that carry "error": null beside what they say are read as any other, by a turn and
// by the endpoint test.
func TestR_AGENT_003_AnEmptyErrorMemberIsNoError(t *testing.T) {
	event := func(delta string) string {
		return `data: {"error":null,"choices":[{"index":0,"delta":` + delta + `}]}` + "\n\n"
	}
	h := newHarness(t)
	h.stub.Script(agentstub.Reply{Raw: event(`{"content":"Two "}`) + event(`{"content":"repositories."}`) + doneEvent})
	if s := h.turn(&reader{}); s.last("error") != "" || !strings.Contains(s.last("done"), `"content":"Two repositories."`) {
		t.Errorf("events:\n%s", s.all())
	}
	h.stub.Script(agentstub.Reply{Raw: event(`{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"`+testTool+`","arguments":"{}"}}]}`) + doneEvent})
	r := TestEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", "", nil)
	if st := stage(t, r, StageToolCall); !r.Passed || fact(st, "called") != testTool {
		t.Errorf("%s %+v", states(r), st)
	}
}

// TestR_AGENT_007_AStreamedErrorShowsItsTypeAndCodeOnly: the user and the log line get the type and the code of an error object inside a
// stream, each only when it can carry no content; the administrator who tests the endpoint reads its words, cut and without the key.
func TestR_AGENT_007_AStreamedErrorShowsItsTypeAndCodeOnly(t *testing.T) {
	const marker = "marker-of-the-message"
	stream := func(object string) agentstub.Reply {
		return agentstub.Reply{Raw: chunkEvent("One moment") + `data: {"error":` + object + "}\n\n"}
	}
	for _, tc := range []struct{ name, object, want string }{
		{"a type and a number", `{"message":"` + marker + `","type":"server_error","code":502,"param":"` + marker + `"}`, " (type server_error, code 502)"},
		{"a code alone", `{"message":"` + marker + `","code":"rate_limit.exceeded","type":null}`, " (code rate_limit.exceeded)"},
		{"a type that holds a sentence", `{"type":"` + marker + ` of a user","code":"` + strings.Repeat("c", 41) + `"}`, ""},
		{"a type that is an object", `{"type":{"a":"` + marker + `"},"message":1}`, ""},
		{"a string", `"` + marker + `"`, ""},
		{"an empty string", `""`, ""},
		{"no words", `false`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			var log bytes.Buffer
			h.runner.o.Log = slog.New(slog.NewTextHandler(&log, nil))
			h.stub.Script(stream(tc.object))
			s := h.turn(&reader{})
			if got, want := s.last("error"), `"The model endpoint failed: it reported an error in its stream`+tc.want+`."`; !strings.Contains(got, want) {
				t.Errorf("error %s, want %s", got, want)
			}
			if !strings.Contains(log.String(), "reported an error in its stream") || strings.Contains(log.String()+s.all(), marker) {
				t.Errorf("log %s\nevents %s", log.String(), s.all())
			}
			h.stub.Script(stream(tc.object))
			r := TestEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", "", nil)
			if st := stage(t, r, StageToolCall); st.Reason != ReasonEndpointError ||
				!strings.HasPrefix(st.Detail, "the endpoint failed: it reported an error in its stream"+tc.want+": ") || (tc.name != "a type that is an object" && strings.Contains(st.Detail, marker) != strings.Contains(tc.object, marker)) {
				t.Errorf("%s %+v", states(r), st)
			}
		})
	}

	t.Run("an error beside a chunk's text, in the stream's first event", func(t *testing.T) {
		h := newHarness(t)
		h.stub.Script(agentstub.Reply{Raw: `data: {"choices":[{"index":0,"delta":{"content":"` + marker + `"}}],"error":{"code":502}}` + "\n\n" + doneEvent})
		if s := h.turn(&reader{}); !strings.Contains(s.last("error"), "(code 502)") || strings.Contains(s.all(), marker) || h.budget.charges != 1 {
			t.Errorf("%d charges, events:\n%s", h.budget.charges, s.all())
		}
	})

	t.Run("the test cuts the words and leaves no part of the key", func(t *testing.T) {
		h := newHarness(t)
		key := "stub-" + strings.Repeat("k", 40)
		h.stub.Script(stream(`{"message":"` + strings.Repeat("w", maxShownWords-10) + key + strings.Repeat("z", 500) + `"}`))
		r := TestEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), "stub-model", observability.Secret(key), nil)
		if d := stage(t, r, StageToolCall).Detail; !strings.HasSuffix(d, "w"+outbound.Redacted[:10]+"…") || strings.Contains(d, "stub-k") {
			t.Errorf("%d bytes, …%s", len(d), d[max(0, len(d)-60):])
		}
	})
}

// TestR_AGENT_001_TheEndpointTestReadsAModelsListOfAnyLength: every entry is counted and compared; a list that was cut before it named the
// model leaves the question to the tool call; an answer that is no list lists none. With a key and without, as both stages read it.
func TestR_AGENT_001_TheEndpointTestReadsAModelsListOfAnyLength(t *testing.T) {
	names := make([]string, 1500)
	for i := range names {
		names[i] = fmt.Sprintf("vendor/chat-model-%d", i)
	}
	h := newHarness(t)
	h.stub.Models(names...)
	short := func(b *bounds) { b.list = 1 << 10 }
	none := func(*bounds) {}
	for _, tc := range []struct {
		name, body, model string
		set               func(*bounds)
		state             outbound.StageState
		count, cut        string
		listed            string
	}{
		{"the last of 1,500 models", "", "vendor/chat-model-1499", none, outbound.StagePassed, "1500", "", "yes"},
		{"a list that lacks the model", "", "vendor/chat-model-1500", none, outbound.StageFailed, "1500", "", "no"},
		{"a list past the bound", "", "vendor/chat-model-1499", short, outbound.StagePassed, "13", "too_long", ""},
		{"a list past the bound that named the model", "", "vendor/chat-model-3", short, outbound.StagePassed, "13", "too_long", "yes"},
		{"a list that breaks off", `{"object":"list","data":[{"id":"a"},{"id":`, "b", none, outbound.StagePassed, "1", "broken_off", ""},
		{"entries without a name", `{"data":[{"id":"a"},{},7,{"id":5}]}`, "b", none, outbound.StageFailed, "4", "", "no"},
		{"no list", `<html></html>`, "b", none, outbound.StagePassed, "0", "", ""},
		{"no entries", `{"object":"list"}`, "b", none, outbound.StagePassed, "0", "", ""},
	} {
		for _, key := range []string{"", "stub-" + strings.Repeat("k", 24)} {
			t.Run(tc.name+", key "+strconv.FormatBool(key != ""), func(t *testing.T) {
				h.stub.ModelsBody(tc.body)
				h.stub.Script(agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: testTool, Arguments: "{}"}}})
				r := testEndpoint(context.Background(), h.runner.o.Client, h.stub.URL(), tc.model, observability.Secret(key), nil, lowered(tc.set))
				m := stage(t, r, StageModels)
				if m.State != tc.state || fact(m, "count") != tc.count || fact(m, "countCut") != tc.cut || fact(m, "listed") != tc.listed || r.Passed != (tc.state == outbound.StagePassed) {
					t.Fatalf("%s: %+v", states(r), m)
				}
				if tc.count == "1500" && !strings.HasSuffix(fact(m, "models"), "vendor/chat-model-19, …") {
					t.Errorf("the names shown: %q", fact(m, "models"))
				}
				if tc.state == outbound.StageFailed && m.Reason != ReasonModelNotListed {
					t.Errorf("%s", m.Reason)
				}
			})
		}
	}
}

// TestR_AGENT_001_TheModelsListGetsTheKeyOnTheEndpointsOriginOnly: a redirect of the models list to another origin is an error status, and
// the other origin receives nothing.
func TestR_AGENT_001_TheModelsListGetsTheKeyOnTheEndpointsOriginOnly(t *testing.T) {
	h := newHarness(t)
	key := "stub-" + strings.Repeat("k", 24)
	var auths []string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { auths = append(auths, r.Header.Get("Authorization")) }))
	defer other.Close()
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			_, _ = io.WriteString(w, `{"data":[]}`)
			return
		}
		http.Redirect(w, r, other.URL+"/v1/models", http.StatusFound)
	}))
	defer endpoint.Close()
	r := TestEndpoint(context.Background(), h.runner.o.Client, endpoint.URL+"/v1", "m", observability.Secret(key), nil)
	if s := stage(t, r, StageAuthentication); s.Reason != ReasonHTTPStatus || !strings.Contains(s.Detail, "HTTP 302 with the key") || len(auths) != 0 {
		t.Fatalf("%s %+v, the other origin received %d requests", states(r), s, len(auths))
	}
}

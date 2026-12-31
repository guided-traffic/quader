package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/shared"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
)

// The endpoint test (R-AGENT-001, api-and-ui.md R-UI-288) shows the connection's stages (outbound.ConnectionTest) after the address
// rule of the setting (Q-AGENT-16), then four of its own (Q-AGENT-66): HTTP, any answer of the models list without the key (a 401 too:
// the server is there; a 5xx is a proxy or a server without the API behind it); Authentication, whether the endpoint wants a key and
// whether the key given is taken; Models, how many and whether the chosen model is among them; Tool call, a chat completion of the
// request shape a turn sends, streamed through the same library and client, that offers one harmless tool and passes only when the
// model calls it.

// The endpoint test's own stages.
const (
	StageHTTP           = "http"
	StageAuthentication = "authentication"
	StageModels         = "models"
	StageToolCall       = "tool_call"
)

// The bounds of the stages: the tool call waits as long as a turn, as a local model may load for a minute and more before its first
// word, and the agent_model client waits as long for an answer's head.
const (
	testHTTPBound  = 15 * time.Second
	testAuthBound  = 15 * time.Second
	testModelBound = time.Second
	testToolBound  = TurnTimeout
)

// testTool is the harmless tool the Tool call stage offers: it does nothing, and the model is asked to call it.
const testTool = "current_time"

// The reasons of the endpoint test's own stages, beside outbound's.
const (
	ReasonServerError    = "server_error"
	ReasonNotFound       = "not_found"
	ReasonHTTPStatus     = "http_status"
	ReasonKeyRequired    = "key_required"
	ReasonKeyRefused     = "key_refused"
	ReasonModelNotListed = "model_not_listed"
	ReasonNoModel        = "no_model"
	ReasonNoToolCall     = "no_tool_call"
	ReasonOtherTool      = "other_tool"
	// ReasonEndpointError is an error the endpoint reported inside its stream.
	ReasonEndpointError = "endpoint_error"
	// ReasonAnswerTooLong is a bound of Quader's own ([bounds]), not a fault of the endpoint.
	ReasonAnswerTooLong = "answer_too_long"
	// ReasonAnswerBroken is an answer that ended early or that nobody can read.
	ReasonAnswerBroken = "answer_broken"
)

// Why the fact count holds only a part of the models list, the values of the fact countCut.
const (
	cutTooLong   = "too_long"
	cutBrokenOff = "broken_off"
)

const (
	maxShownModels = 20
	// maxShownName and maxShownWords cut what a stage shows of a model's name and of the endpoint's words.
	maxShownName  = 200
	maxShownWords = 1 << 10
)

// TestEndpoint tests an endpoint that may not be saved yet with the key, on a fresh pool of base (the agent_model client), and hands
// each stage to progress as it is decided.
func TestEndpoint(ctx context.Context, base *http.Client, endpoint, model string, key observability.Secret, progress outbound.Progress) outbound.TestResult {
	return testEndpoint(ctx, base, endpoint, model, key, progress, modelBounds())
}

// testEndpoint is TestEndpoint with the bounds of what the endpoint sends, which a test lowers.
func testEndpoint(ctx context.Context, base *http.Client, endpoint, model string, key observability.Secret, progress outbound.Progress,
	b bounds,
) outbound.TestResult {
	stages := []string{StageHTTP, StageAuthentication, StageModels, StageToolCall}
	t := outbound.NewConnectionTest(base, stages, outbound.WithProgress(progress), outbound.WithSecrets(key.Reveal()))
	defer t.Close()
	u, err := url.Parse(endpoint)
	if err != nil {
		t.RefuseAddress(outbound.ReasonRequestFailed, "the address is not a URL")
		return t.Result()
	}
	t.AddressFacts(outbound.Fact{Name: "scheme", Value: u.Scheme})
	if secure := u.Scheme == "https" || (u.Scheme == "http" && Loopback(u.Hostname())); !secure {
		t.RefuseAddress(errs.CodeAgentEndpointInsecure,
			"plain http to "+u.Hostname()+", which is not a loopback address: use https, or http to a loopback address")
		return t.Result()
	}
	c := endpointCheck{t: t, endpoint: endpoint, origin: u, models: strings.TrimSuffix(endpoint, "/") + "/models", model: model, key: key, bounds: b}
	c.got.max, c.got.in = b.total, "one test"
	t.Run(ctx, StageHTTP, testHTTPBound, c.http)
	t.Run(ctx, StageAuthentication, testAuthBound, c.authentication)
	t.Run(ctx, StageModels, testModelBound, c.listed)
	if model == "" {
		t.Skip(StageToolCall, ReasonNoModel, "no model is chosen, and the tool call needs one")
	} else {
		t.Run(ctx, StageToolCall, testToolBound, c.toolCall)
	}
	return t.Result()
}

// endpointCheck carries what one stage learns to the next.
type endpointCheck struct {
	t        *outbound.ConnectionTest
	endpoint string
	origin   *url.URL
	models   string
	model    string
	key      observability.Secret

	openStatus int       // the HTTP stage's answer, without the key
	openList   modelList // its models, where it listed them
	list       modelList // the list the Models stage reads

	bounds bounds
	got    received // what the endpoint sent in the requests with the key and in the tool call
}

// http asks the models list without the key: any answer of the API passes.
func (c *endpointCheck) http(ctx context.Context, s *outbound.Step) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.models, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.t.Client().Do(req) //nolint:gosec // G704: the endpoint an administrator tests; the agent_model client checks every address against the egress policy (R-ARCH-022)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	c.openStatus = resp.StatusCode
	s.Fact("request", "GET "+c.models)
	s.Fact("status", resp.Status)
	s.Fact("protocol", resp.Proto)
	if v := resp.Header.Get("Server"); v != "" {
		s.Fact("server", v)
	}
	if resp.StatusCode/100 == 2 {
		c.openList, _ = readModels(resp.Body, c.bounds.list, c.model)
		return nil
	}
	skimBody(resp.Body)
	if resp.StatusCode >= http.StatusInternalServerError {
		return outbound.Failed(ReasonServerError, "GET "+c.models+" answered "+resp.Status+": the API does not answer there")
	}
	return nil
}

// modelList is what the test learns of a models list ({"data": [{"id": …}]}).
type modelList struct {
	count int      // every entry read
	first []string // the names of the first maxShownModels, each cut to maxShownName
	named bool     // the chosen model is among the entries read
	cut   string   // why the list was not read to its end (cutTooLong, cutBrokenOff); "" when it was
}

// readModels reads a models list entry by entry and keeps of each its id only: a real list has a megabyte and more. An answer that is no
// models list lists none. The error is that of the read or the decoder; the list then holds what came before it.
func readModels(body io.Reader, limit int64, model string) (modelList, error) {
	var l modelList
	left := &io.LimitedReader{R: body, N: limit}
	err := l.read(json.NewDecoder(left), model)
	switch {
	case err == nil:
	case left.N <= 0:
		l.cut = cutTooLong
	case l.count > 0:
		l.cut = cutBrokenOff
	}
	return l, err
}

var errNoModels = errors.New("the answer is not a models list")

func (l *modelList) read(dec *json.Decoder, model string) error {
	if err := open(dec, '{'); err != nil {
		return err
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return err
		}
		if name == "data" {
			return l.entries(dec, model)
		}
		var skipped json.RawMessage
		if err := dec.Decode(&skipped); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}

func (l *modelList) entries(dec *json.Decoder, model string) error {
	if err := open(dec, '['); err != nil {
		return err
	}
	for dec.More() {
		var m struct {
			ID string `json:"id"`
		}
		var other *json.UnmarshalTypeError // an entry without a name, which counts all the same
		if err := dec.Decode(&m); err != nil && !errors.As(err, &other) {
			return err
		}
		l.count++
		l.named = l.named || (model != "" && m.ID == model)
		if m.ID != "" && len(l.first) < maxShownModels {
			l.first = append(l.first, shorten(m.ID, maxShownName))
		}
	}
	_, err := dec.Token()
	return err
}

// open reads the bracket that opens an object or a list.
func open(dec *json.Decoder, want json.Delim) error {
	t, err := dec.Token()
	if err == nil && t != want {
		err = errNoModels
	}
	return err
}

// shorten cuts s to limit bytes at a rune boundary.
func shorten(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit] + "…"
}

// authentication says whether the endpoint wants a key, from the HTTP stage's answer, and lists the models with the key where one is
// given, through the doer a turn uses, which sends the key to the endpoint's origin only.
func (c *endpointCheck) authentication(ctx context.Context, s *outbound.Step) error {
	wants := c.openStatus == http.StatusUnauthorized || c.openStatus == http.StatusForbidden
	switch {
	case c.openStatus == http.StatusNotFound:
		return outbound.Failed(ReasonNotFound, "no models list at "+c.models+" (HTTP 404): check the endpoint's address, which ends before /models")
	case !wants && c.openStatus/100 != 2:
		return outbound.Failed(ReasonHTTPStatus, "GET "+c.models+" answered HTTP "+strconv.Itoa(c.openStatus)+" without the key")
	}
	s.Fact("keyRequired", yesNo(wants))
	s.Fact("withoutKey", "HTTP "+strconv.Itoa(c.openStatus))
	if c.key == "" {
		if wants {
			return outbound.Failed(ReasonKeyRequired, fmt.Sprintf("the endpoint wants a key (HTTP %d without one), and none is given", c.openStatus))
		}
		s.Fact("withKey", "none")
		c.list = c.openList
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.models, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := endpointDoer{base: c.t.Client(), origin: c.origin, key: c.key, got: &c.got}.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	s.Fact("withKey", "HTTP "+strconv.Itoa(resp.StatusCode))
	if resp.StatusCode/100 != 2 {
		skimBody(resp.Body)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return outbound.Failed(ReasonKeyRefused, fmt.Sprintf("the endpoint refused the key given (HTTP %d)", resp.StatusCode))
		}
		return outbound.Failed(ReasonHTTPStatus, fmt.Sprintf("the models list answered HTTP %d with the key", resp.StatusCode))
	}
	c.list, err = readModels(resp.Body, c.bounds.list, c.model)
	var slow net.Error
	if pastBound(err) || ctx.Err() != nil || (errors.As(err, &slow) && slow.Timeout()) {
		return readFailure(err)
	}
	return nil
}

// listed says how many models the endpoint lists and whether the chosen one is among them. A list read to its end that does not name the
// chosen model fails: a turn would ask for a model the endpoint does not offer. An endpoint that lists none, and a list that was cut
// before it named the model, leave the question to the tool call.
func (c *endpointCheck) listed(_ context.Context, s *outbound.Step) error {
	s.Fact("count", strconv.Itoa(c.list.count))
	if c.list.cut != "" {
		s.Fact("countCut", c.list.cut)
	}
	if len(c.list.first) > 0 {
		v := strings.Join(c.list.first, ", ")
		if c.list.count > len(c.list.first) {
			v += ", …" // the fact count says how many
		}
		s.Fact("models", v)
	}
	if c.model == "" {
		s.Fact("model", "none")
		return nil
	}
	s.Fact("model", c.model)
	if !c.list.named && (c.list.count == 0 || c.list.cut != "") {
		return nil
	}
	s.Fact("listed", yesNo(c.list.named))
	if !c.list.named {
		return outbound.Failed(ReasonModelNotListed, fmt.Sprintf("the endpoint lists %d models, and %q is not among them", c.list.count, c.model))
	}
	return nil
}

// toolCall sends a chat completion of the shape a turn sends (streamed, the usage asked for, the tool as a function definition) that
// offers testTool and asks for it; it passes only on a call of that tool.
func (c *endpointCheck) toolCall(ctx context.Context, s *outbound.Step) error {
	opts, err := requestOptions(endpointDoer{base: c.t.Client(), key: c.key, got: &c.got, bounds: c.bounds}, c.endpoint)
	if err != nil {
		return err
	}
	s.Fact("model", c.model)
	s.Fact("tool", testTool)
	body := openai.ChatCompletionNewParams{
		Model: c.model,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage("You are testing a connection. Call the tool " + testTool + "; do not answer in text."),
			openai.UserMessage("What time is it? Use the tool " + testTool + "."),
		},
		Tools: []openai.ChatCompletionToolUnionParam{openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name: testTool, Description: openai.String("Returns the current time."),
			Parameters: shared.FunctionParameters{"type": "object", "properties": map[string]any{}},
		})},
		StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
	}
	svc := openai.NewChatCompletionService(opts...)
	stream := svc.NewStreaming(ctx, body).WithEventsMode()
	defer func() { _ = stream.Close() }()
	acc := openai.ChatCompletionAccumulator{}
	answer := kept{max: c.bounds.kept, in: "one answer"}
	for stream.Next() {
		chunk := stream.Current()
		var reported *streamedError
		switch err := assemble(&acc, &answer, &chunk); {
		case errors.As(err, &reported):
			return outbound.Failed(ReasonEndpointError, "the endpoint failed: "+reported.Error()+": "+c.shown(reported.words))
		case pastBound(err):
			return readFailure(err)
		case errors.Is(err, errTooManyCalls):
			return outbound.Failed(ReasonAnswerTooLong, "the endpoint streamed "+err.Error())
		case err != nil:
			return outbound.Failed(ReasonAnswerBroken, "the endpoint streamed "+err.Error())
		}
	}
	var apiErr *openai.Error
	switch err := stream.Err(); {
	case errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound:
		return outbound.Failed(ReasonHTTPStatus, fmt.Sprintf("the chat completion answered HTTP 404: the endpoint has no chat completions "+
			"at this address, or does not know the model %q", c.model))
	case errors.As(err, &apiErr):
		return outbound.Failed(ReasonHTTPStatus, fmt.Sprintf("the chat completion answered HTTP %d", apiErr.StatusCode))
	case err != nil:
		return readFailure(err)
	}
	if len(acc.Choices) == 0 {
		return outbound.Failed(ReasonNoToolCall, "the endpoint answered without a message")
	}
	calls := acc.Choices[0].Message.ToolCalls
	for _, tc := range calls {
		if tc.Function.Name == testTool {
			s.Fact("called", testTool)
			return nil
		}
	}
	if len(calls) > 0 {
		s.Fact("called", calls[0].Function.Name)
		return outbound.Failed(ReasonOtherTool, fmt.Sprintf("the model called %q instead of %s", calls[0].Function.Name, testTool))
	}
	return outbound.Failed(ReasonNoToolCall, "the model answered without a tool call: tool calling may be off for this model or this server")
}

// shown is the endpoint's words as a stage shows them to the administrator who tests it: without the key, which an endpoint may repeat,
// then cut, so that the cut leaves no part of the key.
func (c *endpointCheck) shown(words string) string {
	if key := c.key.Reveal(); key != "" {
		words = strings.ReplaceAll(words, key, outbound.Redacted)
	}
	return shorten(words, maxShownWords)
}

// readFailure is a failed read of the endpoint's answer as its stage shows it: an answer past a bound names the bound, any other error is
// worded by the test, which calls it a broken answer where it finds nothing better.
func readFailure(err error) error {
	if pastBound(err) {
		return outbound.Failed(ReasonAnswerTooLong, "the endpoint failed: "+reason(err))
	}
	return outbound.FailedBy(ReasonAnswerBroken, err)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

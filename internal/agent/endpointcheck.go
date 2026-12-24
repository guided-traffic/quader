package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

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
)

const (
	maxListBody     = 1 << 20
	maxShownModels  = 20
	maxListedModels = 1000
)

// TestEndpoint tests an endpoint that may not be saved yet with the key, on a fresh pool of base (the agent_model client), and hands
// each stage to progress as it is decided.
func TestEndpoint(ctx context.Context, base *http.Client, endpoint, model string, key observability.Secret, progress outbound.Progress) outbound.TestResult {
	return testEndpoint(ctx, base, endpoint, model, key, progress, MaxModelBytes)
}

// testEndpoint is TestEndpoint with the bound of what the endpoint sends the library, which a test lowers.
func testEndpoint(ctx context.Context, base *http.Client, endpoint, model string, key observability.Secret, progress outbound.Progress,
	maxBytes int64,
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
	c := endpointCheck{t: t, endpoint: endpoint, models: strings.TrimSuffix(endpoint, "/") + "/models", model: model, key: key}
	c.got.max, c.got.in = maxBytes, "one test"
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
	models   string
	model    string
	key      observability.Secret

	openStatus int      // the HTTP stage's answer, without the key
	openList   []string // its models, where it listed them
	list       []string // the list the Models stage reads

	got received // what the endpoint sent the library in the whole test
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
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxListBody))
	c.openStatus = resp.StatusCode
	s.Fact("request", "GET "+c.models)
	s.Fact("status", resp.Status)
	s.Fact("protocol", resp.Proto)
	if v := resp.Header.Get("Server"); v != "" {
		s.Fact("server", v)
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		return outbound.Failed(ReasonServerError, "GET "+c.models+" answered "+resp.Status+": the API does not answer there")
	}
	if resp.StatusCode/100 == 2 {
		c.openList = modelIDs(body)
	}
	return nil
}

// modelIDs reads the ids of a models list ({"data": [{"id": …}]}); nil for a body that is not one.
func modelIDs(body []byte) []string {
	var page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &page) != nil {
		return nil
	}
	out := make([]string, 0, min(len(page.Data), maxListedModels))
	for _, m := range page.Data {
		if len(out) < maxListedModels {
			out = append(out, m.ID)
		}
	}
	return out
}

// authentication says whether the endpoint wants a key, from the HTTP stage's answer, and lists the models with the key where one is
// given, through the library a turn uses and the key on the endpoint's origin only.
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
	opts, err := requestOptions(endpointDoer{base: c.t.Client(), key: c.key, got: &c.got}, c.endpoint)
	if err != nil {
		return err
	}
	svc := openai.NewModelService(opts...)
	page, err := svc.List(ctx)
	var apiErr *openai.Error
	switch {
	case errors.As(err, &apiErr):
		s.Fact("withKey", "HTTP "+strconv.Itoa(apiErr.StatusCode))
		if apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden {
			return outbound.Failed(ReasonKeyRefused, fmt.Sprintf("the endpoint refused the key given (HTTP %d)", apiErr.StatusCode))
		}
		return outbound.Failed(ReasonHTTPStatus, fmt.Sprintf("the models list answered HTTP %d with the key", apiErr.StatusCode))
	case err != nil:
		return readFailure(err)
	}
	s.Fact("withKey", "HTTP 200")
	for _, m := range page.Data {
		if len(c.list) < maxListedModels {
			c.list = append(c.list, m.ID)
		}
	}
	return nil
}

// listed says how many models the endpoint lists and whether the chosen one is among them. A list that does not name the chosen
// model fails: a turn would ask for a model the endpoint does not offer. An endpoint that lists none leaves the question to the tool
// call.
func (c *endpointCheck) listed(_ context.Context, s *outbound.Step) error {
	s.Fact("count", strconv.Itoa(len(c.list)))
	if len(c.list) > 0 {
		shown := c.list[:min(len(c.list), maxShownModels)]
		v := strings.Join(shown, ", ")
		if n := len(c.list) - len(shown); n > 0 {
			v += fmt.Sprintf(" and %d more", n)
		}
		s.Fact("models", v)
	}
	if c.model == "" {
		s.Fact("model", "none")
		return nil
	}
	s.Fact("model", c.model)
	if len(c.list) == 0 {
		return nil
	}
	in := slices.Contains(c.list, c.model)
	s.Fact("listed", yesNo(in))
	if !in {
		return outbound.Failed(ReasonModelNotListed, fmt.Sprintf("the endpoint lists %d models, and %q is not among them", len(c.list), c.model))
	}
	return nil
}

// toolCall sends a chat completion of the shape a turn sends (streamed, the usage asked for, the tool as a function definition) that
// offers testTool and asks for it; it passes only on a call of that tool.
func (c *endpointCheck) toolCall(ctx context.Context, s *outbound.Step) error {
	opts, err := requestOptions(endpointDoer{base: c.t.Client(), key: c.key, got: &c.got}, c.endpoint)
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
	stream := svc.NewStreaming(ctx, body)
	defer func() { _ = stream.Close() }()
	acc := openai.ChatCompletionAccumulator{}
	for stream.Next() {
		if err := assemble(&acc, stream.Current()); err != nil {
			return outbound.Failed(ReasonHTTPStatus, "the endpoint streamed "+err.Error())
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

// readFailure is a failed request of the library as its stage shows it: an answer past the bound names the bound, any other error is
// worded by the test.
func readFailure(err error) error {
	var large *tooLargeError
	if errors.As(err, &large) {
		return outbound.Failed(outbound.ReasonRequestFailed, "the endpoint failed: "+large.Error())
	}
	return err
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

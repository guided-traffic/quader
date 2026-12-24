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
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/ssestream"

	"github.com/guided-traffic/quader/internal/observability"
)

// The model endpoint is reached with Quader's outbound client of the purpose agent_model (R-AGENT-001): the address policy, the trust
// store and the outbound metrics apply. openai-go is given that client behind a Doer and no key: the Doer adds the key on the
// endpoint's origin only, after the library's checks, so the library never switches to a transport of its own (its direct loopback
// transport for a credential over plain http) and never reads an OPENAI_* variable (the services are built without
// openai.NewClient, which reads them). The agent_model client follows no redirect (NoRedirect).

// NoRedirect refuses every redirect of the model endpoint: an endpoint has no reason to send a call elsewhere, and a redirect is the
// endpoint's error status. The composition root builds the agent_model client with it.
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// MaxModelBytes bounds what the model endpoint sends in one turn, and in one endpoint test, all its answers together
// (R-AGENT-003, Q-AGENT-73). It is an estimate: 100,000 streamed tokens at about 300 bytes a chunk are some 30 MiB.
const MaxModelBytes = 64 << 20

// bounds are what Quader takes of the model endpoint: each place where its bytes become memory has one (Q-AGENT-75). A test lowers them.
type bounds struct {
	total  int64 // bytes of one turn, or of one endpoint test
	event  int64 // bytes of one event of a stream
	values int   // values of one event: the commas and opening brackets outside strings
	kept   int64 // bytes of text and tool calls kept of the model's messages in one turn
	list   int64 // bytes of a models list
}

func modelBounds() bounds {
	return bounds{total: MaxModelBytes, event: 2 << 20, values: 16 << 10, kept: 2 << 20, list: 8 << 20}
}

// maxErrorBody is how much of an error answer is read. Only its status is used; the endpoint test shows the start of what was read.
const maxErrorBody = 64 << 10

// received counts the bytes another party sent, against their bound.
type received struct {
	n   atomic.Int64
	max int64
	// in is what the bound holds for, as the error names it: "one turn".
	in string
}

// tooLargeError is the read of a body past a bound of bytes: Quader stopped reading.
type tooLargeError struct {
	max int64
	of  string // what is counted, " of text and tool calls"; "" for every byte
	in  string
}

func (e *tooLargeError) Error() string {
	return "it sent more than " + sizeText(e.max) + e.of + " in " + e.in + ", and Quader stopped reading"
}

// tooManyError is an event past the bound of its values.
type tooManyError struct{ max int }

func (e *tooManyError) Error() string {
	return "it sent one event of more than " + grouped(e.max) + " values, and Quader stopped reading"
}

// pastBound reports whether err is a bound of Quader's.
func pastBound(err error) bool {
	var large *tooLargeError
	var many *tooManyError
	return errors.As(err, &large) || errors.As(err, &many)
}

func sizeText(n int64) string {
	if n < 1<<20 {
		return strconv.FormatInt(n>>10, 10) + " KiB"
	}
	return strconv.FormatInt(n>>20, 10) + " MiB"
}

// grouped writes n with a comma between each group of three digits: 16,384.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// endpointDoer sends the library's requests with the outbound client: the key as a Bearer credential to the endpoint's origin and to
// no other, the bytes of each call counted for an endpoint that reports no usage (R-AGENT-009), and those of the answers held to the
// bound of got. sent may be nil. For the library's own requests (library) each event of a stream is held to its bounds before the library
// decodes it, whatever content type the endpoint names, and the body of an error answer never reaches the library.
type endpointDoer struct {
	base   *http.Client
	origin *url.URL
	key    observability.Secret
	sent   *atomic.Int64
	got    *received
	bounds bounds

	library bool
}

func (d endpointDoer) Do(r *http.Request) (*http.Response, error) {
	if d.key != "" && strings.EqualFold(r.URL.Scheme, d.origin.Scheme) && strings.EqualFold(r.URL.Host, d.origin.Host) {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+d.key.Reveal())
	}
	if d.sent != nil && r.ContentLength > 0 {
		d.sent.Add(r.ContentLength)
	}
	resp, err := d.base.Do(r) //nolint:gosec // G704: the URL is the endpoint an administrator set or tests; the agent_model client checks every address against the egress policy (R-ARCH-022)
	if err != nil {
		return resp, err
	}
	resp.Body = &countedBody{ReadCloser: resp.Body, got: d.got}
	switch {
	case !d.library:
	case resp.StatusCode >= http.StatusBadRequest:
		skimBody(resp.Body)
		_ = resp.Body.Close()
		resp.Body = http.NoBody
	default:
		resp.Body = &eventBody{ReadCloser: resp.Body, maxBytes: d.bounds.event, maxValues: d.bounds.values}
	}
	return resp, nil
}

// skimBody reads the start of an answer nobody decodes, so that the endpoint test can show it; its status says what happened, whatever
// becomes of the read.
func skimBody(body io.Reader) { _, _ = io.CopyN(io.Discard, body, maxErrorBody) }

// countedBody counts a body's bytes as they are read and fails every read from the one that passes the bound on, so that no reader,
// one that drains the rest included, takes more.
type countedBody struct {
	io.ReadCloser
	got *received
}

func (b *countedBody) Read(p []byte) (int, error) {
	if b.got.n.Load() > b.got.max {
		return 0, &tooLargeError{max: b.got.max, in: b.got.in}
	}
	n, err := b.ReadCloser.Read(p)
	if b.got.n.Add(int64(n)) > b.got.max {
		return n, &tooLargeError{max: b.got.max, in: b.got.in}
	}
	return n, err
}

// eventBody fails the read of a stream at the byte that takes one event past a bound, so that the event's end never reaches the library
// and nothing of the event is decoded. An event is what stands between two empty lines, however many lines it has. The values are
// counted beside the bytes because the bytes alone do not bound what an event takes when it is decoded: they are the commas and opening
// brackets outside strings. A line end closes every string, as JSON has none inside one, so a quote in a comment or another field hides
// nothing.
type eventBody struct {
	io.ReadCloser
	maxBytes  int64
	maxValues int

	bytes   int64
	values  int
	line    int  // bytes of the line so far
	cr      bool // the line so far is one carriage return
	str     bool
	escaped bool
	err     error
}

func (b *eventBody) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	n, err := b.ReadCloser.Read(p)
	for i, c := range p[:n] {
		if b.err = b.take(c); b.err != nil {
			return i, b.err
		}
	}
	return n, err
}

// take counts one byte; its error is the bound the byte crosses.
func (b *eventBody) take(c byte) error {
	if c == '\n' {
		empty := b.line == 0 || (b.line == 1 && b.cr)
		b.line, b.cr, b.str, b.escaped = 0, false, false, false
		if empty {
			b.bytes, b.values = 0, 0
			return nil
		}
	} else {
		b.cr = b.line == 0 && c == '\r'
		b.line++
		b.scan(c)
	}
	b.bytes++
	switch {
	case b.bytes > b.maxBytes:
		return &tooLargeError{max: b.maxBytes, in: "one event"}
	case b.values > b.maxValues:
		return &tooManyError{max: b.maxValues}
	}
	return nil
}

func (b *eventBody) scan(c byte) {
	switch {
	case b.escaped:
		b.escaped = false
	case b.str:
		b.escaped, b.str = c == '\\', c != '"'
	case c == '"':
		b.str = true
	case c == ',' || c == '{' || c == '[':
		b.values++
	}
}

// maxNamedCalls bounds the tool calls one message of the model may name; a message past it ends the turn (Q-AGENT-73). The bytes alone
// do not bound what a turn keeps of tool calls: a call's number, not the count of calls sent, decides how much is kept.
const maxNamedCalls = 1024

// kept counts the bytes Quader keeps of the model's messages: of one turn together, or of the endpoint test's one answer.
type kept struct {
	n, max int64
	in     string
}

func (k *kept) add(parts ...string) error {
	for _, s := range parts {
		k.n += int64(len(s))
	}
	if k.n > k.max {
		return &tooLargeError{max: k.max, of: " of text and tool calls", in: k.in}
	}
	return nil
}

// assemble adds what Quader reads of a chunk of a streamed answer to acc and counts it in k; its error says what the endpoint streamed.
func assemble(acc *openai.ChatCompletionAccumulator, k *kept, chunk *openai.ChatCompletionChunk) error {
	onlyRead(chunk)
	for _, ch := range chunk.Choices {
		if err := k.add(ch.Delta.Content, ch.Delta.Refusal); err != nil {
			return err
		}
		for _, tc := range ch.Delta.ToolCalls {
			if tc.Index >= maxNamedCalls {
				return fmt.Errorf("a message of more than %d tool calls", maxNamedCalls)
			}
			if err := k.add(tc.ID, tc.Type, tc.Function.Name, tc.Function.Arguments); err != nil {
				return err
			}
		}
	}
	if !acc.AddChunk(*chunk) {
		return errors.New("an answer that could not be assembled")
	}
	return nil
}

// onlyRead leaves of a chunk what Quader reads: the text, the refusal and the tool calls of the choice 0, and the usage.
func onlyRead(chunk *openai.ChatCompletionChunk) {
	chunk.Model, chunk.SystemFingerprint, chunk.ServiceTier = "", "", "" //nolint:staticcheck // SA1019: a deprecated field an endpoint still fills
	chunk.Choices = slices.DeleteFunc(chunk.Choices, func(ch openai.ChatCompletionChunkChoice) bool { return ch.Index != 0 })
	for i := range chunk.Choices {
		ch := &chunk.Choices[i]
		ch.Logprobs, ch.FinishReason, ch.Delta.Role = openai.ChatCompletionChunkChoiceLogprobs{}, "", ""
	}
}

// streamedError is an error object the endpoint sent inside a stream. What it says is its type and its code: its message may repeat the
// conversation, so only the endpoint test shows words of it (R-AGENT-007, Q-AGENT-76).
type streamedError struct{ kind, code, words string }

// streamedErrorOf reads the error object of err; nil when err is none.
func streamedErrorOf(err error) *streamedError {
	var se *ssestream.StreamError
	if !errors.As(err, &se) {
		return nil
	}
	var event struct {
		Error json.RawMessage `json:"error"`
	}
	var object struct {
		Type    json.RawMessage `json:"type"`
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	_ = json.Unmarshal(se.Event.Data, &event)
	_ = json.Unmarshal(event.Error, &object) // an error that is no object has no type, no code and no message
	e := &streamedError{kind: identifier(object.Type), code: identifier(object.Code), words: object.Message}
	if e.words == "" {
		e.words = string(event.Error)
	}
	return e
}

func (e *streamedError) Error() string {
	var named []string
	if e.kind != "" {
		named = append(named, "type "+e.kind)
	}
	if e.code != "" {
		named = append(named, "code "+e.code)
	}
	if len(named) == 0 {
		return "it reported an error in its stream"
	}
	return "it reported an error in its stream (" + strings.Join(named, ", ") + ")"
}

// identifier is the string or number raw holds when it can carry no content: at most 40 bytes of letters, digits, "_", "-" and "."; else "".
func identifier(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var n json.Number
		if json.Unmarshal(raw, &n) != nil {
			return ""
		}
		s = n.String()
	}
	if len(s) > 40 || strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' && r != '.'
	}) {
		return ""
	}
	return s
}

func requestOptions(d endpointDoer, endpoint string) ([]option.RequestOption, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if d.base == nil {
		return nil, errors.New("agent: no outbound client of the purpose agent_model")
	}
	if d.got == nil {
		return nil, errors.New("agent: no bound of what the model endpoint sends")
	}
	if d.bounds == (bounds{}) {
		return nil, errors.New("agent: no bounds of what the model endpoint sends")
	}
	d.origin, d.library = u, true
	return []option.RequestOption{option.WithBaseURL(endpoint), option.WithHTTPClient(d), option.WithMaxRetries(0)}, nil
}

// reason is a request's failure without its URL, which the library's errors repeat.
func reason(err error) string {
	var ne net.Error
	var ue *url.Error
	var large *tooLargeError
	var many *tooManyError
	switch {
	case errors.As(err, &large):
		return large.Error()
	case errors.As(err, &many):
		return many.Error()
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "no answer in time"
	case errors.As(err, &ue):
		return ue.Err.Error()
	}
	return err.Error()
}

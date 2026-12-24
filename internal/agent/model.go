package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"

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

// MaxModelBytes bounds what the model endpoint sends in one turn, and in one endpoint test: streams, whole answers and error bodies
// together (R-AGENT-003, Q-AGENT-73). It is an estimate: 100,000 streamed tokens at about 300 bytes a chunk are some 30 MiB.
const MaxModelBytes = 64 << 20

// received counts the bytes another party sent, against their bound.
type received struct {
	n   atomic.Int64
	max int64
	// in is what the bound holds for, as the error names it: "one turn".
	in string
}

// tooLargeError is the read of a body past its bound: Quader stopped reading.
type tooLargeError struct {
	max int64
	in  string
}

func (e *tooLargeError) Error() string {
	size := fmt.Sprintf("%d MiB", e.max>>20)
	if e.max < 1<<20 {
		size = fmt.Sprintf("%d KiB", e.max>>10)
	}
	return "it sent more than " + size + " in " + e.in + ", and Quader stopped reading"
}

// endpointDoer sends the library's requests with the outbound client: the key as a Bearer credential to the endpoint's origin and to
// no other, the bytes of each call counted for an endpoint that reports no usage (R-AGENT-009), and those of the answers held to the
// bound of got. sent may be nil.
type endpointDoer struct {
	base   *http.Client
	origin *url.URL
	key    observability.Secret
	sent   *atomic.Int64
	got    *received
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
	if err == nil {
		resp.Body = &countedBody{ReadCloser: resp.Body, got: d.got}
	}
	return resp, err
}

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

// maxNamedCalls bounds the tool calls one message of the model may name; a message past it ends the turn (Q-AGENT-73). The bytes alone
// do not bound what a turn keeps of tool calls: a call's number, not the count of calls sent, decides how much is kept.
const maxNamedCalls = 1024

// assemble adds a chunk of a streamed answer to acc; its error says what the endpoint streamed.
func assemble(acc *openai.ChatCompletionAccumulator, chunk openai.ChatCompletionChunk) error {
	for _, ch := range chunk.Choices {
		for _, tc := range ch.Delta.ToolCalls {
			if tc.Index >= maxNamedCalls {
				return fmt.Errorf("a message of more than %d tool calls", maxNamedCalls)
			}
		}
	}
	if !acc.AddChunk(chunk) {
		return errors.New("an answer that could not be assembled")
	}
	return nil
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
	d.origin = u
	return []option.RequestOption{option.WithBaseURL(endpoint), option.WithHTTPClient(d), option.WithMaxRetries(0)}, nil
}

// reason is a request's failure without its URL, which the library's errors repeat.
func reason(err error) string {
	var ne net.Error
	var ue *url.Error
	var large *tooLargeError
	switch {
	case errors.As(err, &large):
		return large.Error()
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "no answer in time"
	case errors.As(err, &ue):
		return ue.Err.Error()
	}
	return err.Error()
}

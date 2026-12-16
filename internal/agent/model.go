package agent

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
)

// The model endpoint is reached with Quader's outbound client of the purpose agent_model (R-AGENT-001): the address policy, the trust
// store and the outbound metrics apply. openai-go is given that client behind a Doer and no key: the Doer adds the key on the
// endpoint's origin only, after the library's checks, so the library never switches to a transport of its own (its direct loopback
// transport for a credential over plain http) and never reads an OPENAI_* variable (the services are built without
// openai.NewClient, which reads them). The agent_model client follows no redirect (NoRedirect).

// NoRedirect refuses every redirect of the model endpoint: an endpoint has no reason to send a call elsewhere, and a redirect is the
// endpoint's error status. The composition root builds the agent_model client with it.
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// endpointDoer sends the library's requests with the outbound client: the key as a Bearer credential to the endpoint's origin and to
// no other, and the bytes of each call counted for an endpoint that reports no usage (R-AGENT-009).
type endpointDoer struct {
	base      *http.Client
	origin    *url.URL
	key       observability.Secret
	sent, got *atomic.Int64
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
	if err == nil && d.got != nil && resp.Body != nil {
		resp.Body = &countedBody{ReadCloser: resp.Body, n: d.got}
	}
	return resp, err
}

type countedBody struct {
	io.ReadCloser
	n *atomic.Int64
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n.Add(int64(n))
	return n, err
}

func requestOptions(d endpointDoer, endpoint string) ([]option.RequestOption, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if d.base == nil {
		return nil, errors.New("agent: no outbound client of the purpose agent_model")
	}
	d.origin = u
	return []option.RequestOption{option.WithBaseURL(endpoint), option.WithHTTPClient(d), option.WithMaxRetries(0)}, nil
}

// EndpointTest is the outcome of one request that lists the endpoint's models (R-AGENT-001): what it concluded, the status, the
// model names (at most 200), whether the model given is among them, and the time. Error says why a request was not answered, never
// with the key.
type EndpointTest struct {
	Verdict     string
	HTTPStatus  int
	Models      []string
	ModelListed bool
	Duration    time.Duration
	Error       string
}

// The verdicts of an endpoint test.
const (
	VerdictAccepted      = "accepted"
	VerdictRefused       = "refused"
	VerdictUpstreamError = "upstream_error"
	VerdictUnreachable   = "unreachable"
	VerdictNotSent       = "not_sent"
)

const maxListedModels = 200

// TestEndpoint lists the models of an endpoint that may not be saved yet, with base (the agent_model client) and the key.
func TestEndpoint(ctx context.Context, base *http.Client, endpoint, model string, key observability.Secret) EndpointTest {
	opts, err := requestOptions(endpointDoer{base: base, key: key}, endpoint)
	if err != nil {
		return EndpointTest{Verdict: VerdictNotSent, Error: "the endpoint cannot be called from this replica"}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	start := time.Now()
	svc := openai.NewModelService(opts...)
	page, err := svc.List(ctx)
	out := EndpointTest{Duration: time.Since(start)}
	var apiErr *openai.Error
	switch {
	case err == nil:
		out.Verdict, out.HTTPStatus = VerdictAccepted, http.StatusOK
		for _, m := range page.Data {
			if m.ID == model {
				out.ModelListed = true
			}
			if len(out.Models) < maxListedModels {
				out.Models = append(out.Models, m.ID)
			}
		}
	case errors.As(err, &apiErr):
		out.HTTPStatus = apiErr.StatusCode
		out.Verdict = VerdictUpstreamError
		if apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden {
			out.Verdict = VerdictRefused
		}
	case errors.Is(err, outbound.ErrEgressDenied):
		out.Verdict, out.Error = VerdictNotSent, "the egress address policy refuses the endpoint's address"
	default:
		out.Verdict, out.Error = VerdictUnreachable, reason(err)
	}
	if out.Models == nil {
		out.Models = []string{}
	}
	return out
}

// reason is a request's failure without its URL, which the library's errors repeat.
func reason(err error) string {
	var ne net.Error
	var ue *url.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "no answer in time"
	case errors.As(err, &ue):
		return ue.Err.Error()
	}
	return err.Error()
}

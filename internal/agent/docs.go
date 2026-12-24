package agent

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/guided-traffic/quader/internal/buildinfo"
)

// Docs calls a tool of the manual's search (R-AGENT-020): search_docs or read_page at the address the setting or the configuration
// names. The loop knows it only by this interface; tests stub it.
type Docs interface {
	Call(ctx context.Context, endpoint, tool string, args map[string]any) (string, error)
}

// MaxDocsAnswer bounds one answer of the docs search (R-AGENT-020, Q-AGENT-73). Its largest page is 64 KiB of text, which the answer
// carries twice.
const MaxDocsAnswer = 1 << 20

// MCPDocs is the MCP client of docs-search over streamable HTTP (Q-AGENT-18), on the outbound clients of the purpose docs_search: one
// session per call, no standalone stream, no retry. The endpoint is stateless, so a session holds nothing worth keeping.
type MCPDocs struct {
	// Client is the outbound client of the purpose docs_search on the factory's trust (the system roots and
	// proxy.outbound.tls.ca_files): every address but DeclaredURL, the administrator's docsSearchUrl among them.
	Client *http.Client
	// Declared is the client of agent.docs_search_url on agent.docs_search_ca_file alone (Q-AGENT-45), nil without the bundle. It
	// serves DeclaredURL and no other address.
	Declared    *http.Client
	DeclaredURL string
	// maxAnswer is the bound of one answer, MaxDocsAnswer when 0; a test lowers it.
	maxAnswer int64
}

// ClientFor is the client a call to endpoint goes out on: Declared for exactly DeclaredURL, Client for any other address.
func (d MCPDocs) ClientFor(endpoint string) *http.Client {
	if d.Declared != nil && endpoint == d.DeclaredURL {
		return d.Declared
	}
	return d.Client
}

// boundedAnswers is a client's transport that fails the read of an answer past max bytes, each answer on its own. large is set once one
// passed it: the MCP library keeps only the words of a read's error.
type boundedAnswers struct {
	next  http.RoundTripper
	max   int64
	large atomic.Pointer[tooLargeError]
}

func (t *boundedAnswers) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(r)
	if err == nil {
		resp.Body = &boundedAnswer{countedBody: countedBody{ReadCloser: resp.Body, got: &received{max: t.max, in: "one answer"}}, t: t}
	}
	return resp, err
}

type boundedAnswer struct {
	countedBody
	t *boundedAnswers
}

func (b *boundedAnswer) Read(p []byte) (int, error) {
	n, err := b.countedBody.Read(p)
	var large *tooLargeError
	if errors.As(err, &large) {
		b.t.large.Store(large)
	}
	return n, err
}

// failed is the error of a call the model reads: what, or the bound an answer passed.
func (t *boundedAnswers) failed(what string) error {
	if large := t.large.Load(); large != nil {
		return errors.New("the manual's search failed: " + large.Error())
	}
	return errors.New(what)
}

// bounded is the client of endpoint with every answer held to the bound, on the outbound client's own transport (R-ARCH-022).
func (d MCPDocs) bounded(endpoint string) (*http.Client, *boundedAnswers) {
	c := *d.ClientFor(endpoint)
	t := &boundedAnswers{next: c.Transport, max: d.maxAnswer}
	if t.max == 0 {
		t.max = MaxDocsAnswer
	}
	c.Transport = t
	return &c, t
}

// Call connects, calls the tool and closes. The result is the text of the tool's answer; a tool that reports an error is that error.
func (d MCPDocs) Call(ctx context.Context, endpoint, tool string, args map[string]any) (string, error) {
	client, answers := d.bounded(endpoint)
	c := mcp.NewClient(&mcp.Implementation{Name: "quader", Version: buildinfo.Get().Version}, nil)
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: client, MaxRetries: -1, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return "", answers.failed("the manual's search does not answer")
	}
	defer func() { _ = session.Close() }()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", answers.failed("the manual's search failed")
	}
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(t.Text)
		}
	}
	if res.IsError {
		return "", errors.New(b.String())
	}
	return b.String(), nil
}

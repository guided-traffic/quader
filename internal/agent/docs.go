package agent

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/guided-traffic/quader/internal/buildinfo"
)

// Docs calls a tool of the manual's search (R-AGENT-020): search_docs or read_page at the address the setting or the configuration
// names. The loop knows it only by this interface; tests stub it.
type Docs interface {
	Call(ctx context.Context, endpoint, tool string, args map[string]any) (string, error)
}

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
}

// ClientFor is the client a call to endpoint goes out on: Declared for exactly DeclaredURL, Client for any other address.
func (d MCPDocs) ClientFor(endpoint string) *http.Client {
	if d.Declared != nil && endpoint == d.DeclaredURL {
		return d.Declared
	}
	return d.Client
}

// Call connects, calls the tool and closes. The result is the text of the tool's answer; a tool that reports an error is that error.
func (d MCPDocs) Call(ctx context.Context, endpoint, tool string, args map[string]any) (string, error) {
	c := mcp.NewClient(&mcp.Implementation{Name: "quader", Version: buildinfo.Get().Version}, nil)
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: d.ClientFor(endpoint), MaxRetries: -1, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return "", errors.New("the manual's search does not answer")
	}
	defer func() { _ = session.Close() }()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", errors.New("the manual's search failed")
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

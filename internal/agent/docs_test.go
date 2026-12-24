package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestR_AGENT_020_AnOversizedDocsAnswerIsAToolErrorWithoutItsText: past the bound of one answer, lowered to 4 KiB, a tool's answer, as
// JSON or as an event stream, and an error status's body give an error that names the bound and nothing of the answer; an answer within
// it is the text, though the answers of the session together pass it. The address the configuration declares is bounded as any other.
func TestR_AGENT_020_AnOversizedDocsAnswerIsAToolErrorWithoutItsText(t *testing.T) {
	const bound = 4 << 10
	text := ""
	srv := mcp.NewServer(&mcp.Implementation{Name: "docs", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "search_docs"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
	handler := func(json bool) http.Handler {
		return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: json})
	}
	failing := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "MARKER"+strings.Repeat("x", 2*bound), http.StatusBadRequest)
	})
	for _, tc := range []struct {
		name string
		h    http.Handler
		size int
		ok   bool
	}{
		{"JSON within the bound", handler(true), bound * 3 / 4, true},
		{"JSON past the bound", handler(true), 2 * bound, false},
		{"an event stream past the bound", handler(false), 2 * bound, false},
		{"an error's body past the bound", failing, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(tc.h)
			defer s.Close()
			text = "MARKER" + strings.Repeat("x", tc.size)
			for _, d := range []MCPDocs{
				{Client: s.Client(), maxAnswer: bound},
				{Declared: s.Client(), DeclaredURL: s.URL, maxAnswer: bound},
			} {
				got, err := d.Call(t.Context(), s.URL, "search_docs", nil)
				if tc.ok {
					if err != nil || got != text {
						t.Fatalf("%d bytes, %v", len(got), err)
					}
					continue
				}
				if err == nil || got != "" || strings.Contains(err.Error(), "MARKER") ||
					!strings.Contains(err.Error(), "it sent more than 4 KiB in one answer, and Quader stopped reading") {
					t.Fatalf("%d bytes, %.200v", len(got), err)
				}
			}
		})
	}
}

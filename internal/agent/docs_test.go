package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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

// TestR_AGENT_020_ADocsAnswerOfTooManyValuesIsNotDecoded: past the values of one answer the read fails and the tool error holds nothing of
// it, as JSON or as an event stream, with empty lines, comments and quotes between the values or without; an honest search answer and the
// largest page pass.
func TestR_AGENT_020_ADocsAnswerOfTooManyValuesIsNotDecoded(t *testing.T) {
	const jsonType, events = "application/json", "text/event-stream"
	values := func(n int, between string) string {
		return strings.TrimSuffix(strings.Repeat("1,"+between, n), ","+between)
	}
	answer := func(content, structured string) string {
		return `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":` + content + `}],"structuredContent":` + structured + `}}`
	}
	quoted := func(s string) string {
		b, _ := json.Marshal(s)
		return string(b)
	}
	hits := `{"hits":[` + strings.TrimSuffix(strings.Repeat(`{"page":"use/npm","title":"npm","heading":"Set up","anchor":"set-up","snippet":"MARKER, [a] {b}","version":"1","url":"https://docs.example/use/npm"},`, 10), ",") + `]}`
	page := `{"page":"use/npm","title":"npm","markdown":` + quoted("MARKER"+strings.Repeat("| a, b | {c} |\n", 64<<10/15)) + `,"version":"1"}`
	const many = 20_000
	for _, tc := range []struct {
		name, contentType, body string
		ok                      bool
	}{
		{"an honest search answer", jsonType, answer(quoted(hits), hits), true},
		{"the largest page", jsonType, answer(quoted(page), page), true},
		{"the largest page as an event", events, "event: message\ndata: " + answer(quoted(page), page) + "\n\n", true},
		{"many values", jsonType, answer(`"MARKER"`, `{"x":[`+values(many, "")+`]}`), false},
		{"many values with empty lines between them", jsonType, answer(`"MARKER"`, `{"x":[`+values(many, "\n\n")+`]}`), false},
		{"many values in one event", events, "data: " + answer(`"MARKER"`, `{"x":[`+values(many, "")+`]}`) + "\n\n", false},
		{"many values after a comment with a quote", events, ": \"\ndata: " + answer(`"MARKER"`, `{"x":[`+values(many, "\n: \"\ndata: ")+`]}`) + "\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := mcp.NewServer(&mcp.Implementation{Name: "docs", Version: "1"}, nil)
			mcp.AddTool(srv, &mcp.Tool{Name: "search_docs"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
				return nil, nil, nil
			})
			session := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if !bytes.Contains(body, []byte(`"tools/call"`)) {
					r.Body = io.NopCloser(bytes.NewReader(body))
					session.ServeHTTP(w, r)
					return
				}
				w.Header().Set("Content-Type", tc.contentType)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer s.Close()
			got, err := MCPDocs{Client: s.Client()}.Call(t.Context(), s.URL, "search_docs", nil)
			switch {
			case tc.ok && (err != nil || !strings.Contains(got, "MARKER")):
				t.Fatalf("%d bytes, %v", len(got), err)
			case !tc.ok && (err == nil || got != "" || strings.Contains(err.Error(), "MARKER") ||
				!strings.Contains(err.Error(), "it sent one answer of more than 16,384 values, and Quader stopped reading")):
				t.Fatalf("%d bytes, %.200v", len(got), err)
			}
		})
	}
}

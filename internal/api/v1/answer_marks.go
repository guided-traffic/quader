package v1

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The marks of the document that decide how an answer leaves the replica (R-API-017):
//
//   - x-quader-secret: true on a property of a response schema says the property carries a secret (a token's value, a link, a
//     device code). An operation whose success answer can reach such a property answers a secret and is never compressed
//     (Q-API-560). The mark sits where the secret is, so an operation that answers an existing schema needs nothing of its own.
//   - x-quader-duration on an operation says its data decides its time: transfer (an export, a file's download or upload) or
//     stream (an event stream). Such an operation is exempt from the bound of a synchronous handler (Q-API-562), and a transfer
//     leaves as its handler wrote it, never compressed (Q-API-1160).

// Durations of x-quader-duration.
const (
	// DurationTransfer marks an operation whose time the length of what it sends or receives decides.
	DurationTransfer = "transfer"
	// DurationStream marks an event stream (R-API-051).
	DurationStream = "stream"
)

// parseDuration reads x-quader-duration of an operation: absent is "", else transfer, or stream on an operation that answers
// text/event-stream.
func parseDuration(op map[string]any) (string, error) {
	raw, has := op["x-quader-duration"]
	if !has {
		return "", nil
	}
	switch raw {
	case DurationTransfer:
		return DurationTransfer, nil
	case DurationStream:
		if !answersMedia(op, "text/event-stream") {
			return "", fmt.Errorf("stream belongs to an operation that answers text/event-stream")
		}
		return DurationStream, nil
	}
	return "", fmt.Errorf("must be %s or %s (leave it out on a synchronous operation), not %v", DurationTransfer, DurationStream, raw)
}

// answersMedia reports whether a success answer of the operation, written inline, has the media type.
func answersMedia(op map[string]any, media string) bool {
	responses, _ := op["responses"].(map[string]any)
	for code, v := range responses {
		if !strings.HasPrefix(code, "2") {
			continue
		}
		resp, _ := v.(map[string]any)
		content, _ := resp["content"].(map[string]any)
		if _, ok := content[media]; ok {
			return true
		}
	}
	return false
}

// secretFinder answers whether a schema of the document reaches a property marked x-quader-secret, each component once.
type secretFinder struct {
	components map[string]any
	memo       map[string]bool
	visiting   map[string]bool
	problems   []error
}

func newSecretFinder(tree map[string]any) *secretFinder {
	comps, _ := tree["components"].(map[string]any)
	return &secretFinder{components: comps, memo: map[string]bool{}, visiting: map[string]bool{}}
}

// component returns the schema, response or body a local reference names.
func (f *secretFinder) component(ref string) map[string]any {
	parts := strings.Split(strings.TrimPrefix(ref, "#/components/"), "/")
	if len(parts) != 2 {
		return nil
	}
	group, _ := f.components[parts[0]].(map[string]any)
	m, _ := group[parts[1]].(map[string]any)
	return m
}

// answersSecret reports whether a success answer of the operation can carry a property marked x-quader-secret.
func (f *secretFinder) answersSecret(op map[string]any) bool {
	responses, _ := op["responses"].(map[string]any)
	for code, v := range responses {
		if !strings.HasPrefix(code, "2") {
			continue
		}
		resp, _ := v.(map[string]any)
		if ref, ok := resp["$ref"].(string); ok {
			resp = f.component(ref)
		}
		content, _ := resp["content"].(map[string]any)
		for _, mv := range content {
			mt, _ := mv.(map[string]any)
			if s, _ := mt["schema"].(map[string]any); f.schema(s) {
				return true
			}
		}
	}
	return false
}

// schema reports whether s reaches a property marked x-quader-secret.
func (f *secretFinder) schema(s map[string]any) bool {
	found, _ := f.walk(s)
	return found
}

// walk is schema with whether the answer depended on a component still being walked (a schema that reaches itself): such a
// negative answer is not kept, because the component's own walk has not ended.
func (f *secretFinder) walk(s map[string]any) (found, open bool) {
	if s == nil {
		return false, false
	}
	if ref, ok := s["$ref"].(string); ok {
		if v, seen := f.memo[ref]; seen {
			return v, false
		}
		if f.visiting[ref] {
			return false, true
		}
		f.visiting[ref] = true
		found, open = f.walk(f.component(ref))
		delete(f.visiting, ref)
		if found || !open {
			f.memo[ref] = found
		}
		return found, open && !found
	}
	var subs []map[string]any
	if props, ok := s["properties"].(map[string]any); ok {
		for name, p := range props {
			ps, _ := p.(map[string]any)
			if raw, has := ps["x-quader-secret"]; has {
				if raw != true {
					f.problems = append(f.problems, fmt.Errorf("the property %s: x-quader-secret must be true (leave it out instead of %v)", name, raw))
				}
				found = true
			}
			subs = append(subs, ps)
		}
	}
	if extra, ok := s["additionalProperties"].(map[string]any); ok {
		subs = append(subs, extra)
	}
	if items, ok := s["items"].(map[string]any); ok {
		subs = append(subs, items)
	}
	for _, kw := range []string{"allOf", "oneOf", "anyOf"} {
		list, _ := s[kw].([]any)
		for _, v := range list {
			vs, _ := v.(map[string]any)
			subs = append(subs, vs)
		}
	}
	for _, sub := range subs {
		f2, o2 := f.walk(sub)
		found, open = found || f2, open || o2
	}
	return found, open && !found
}

// operationFor returns the operation a request was routed to, by the route label the chain gave it (r.Pattern); the content routes
// are found under the {path} of the document.
func (d *Document) operationFor(r *http.Request) (Operation, bool) {
	p := r.Pattern
	if isContentPattern(p) {
		o, ok := d.content[documentedFilesPattern(p)]
		return o, ok
	}
	o, ok := d.ops[p]
	return o, ok
}

// AnswerStage is the part of the chain's stage 7 that shapes how an answer of the management API leaves the replica (R-API-017):
// the bound of a synchronous handler (timeout, api.handler_timeout; the operations of x-quader-duration are exempt) around the
// compression of its JSON answer (never of an operation that answers a secret, a file or an export). It sits inside [EdgeStage], next to the router,
// and passes every request that is not one of the management API on as it is.
func AnswerStage(doc *Document, timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		compressed := httpserver.Compress(next, httpserver.CompressOptions{
			Plain: func(r *http.Request) bool {
				o, _ := doc.operationFor(r)
				// The content routes besides the mark: the HEAD of a file is bounded, and carries the headers of its GET.
				return o.SecretAnswer || o.Duration == DurationTransfer || isContentPattern(r.Pattern)
			},
			HoldsSecret:  func(b []byte) bool { return bytes.Contains(b, []byte("qdr_")) && holdsToken(string(b)) },
			SecretLength: token.Length,
			Undeclared: func(r *http.Request) {
				httpserver.Logger(r.Context()).Error("an answer holds a Quader token but its operation marks no property x-quader-secret; "+
					"it was sent uncompressed (R-API-017)", "route", r.Pattern)
			},
		})
		bounded := httpserver.Bound(compressed, timeout, func(r *http.Request) bool {
			o, _ := doc.operationFor(r)
			return o.Duration != ""
		})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !apiRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			bounded.ServeHTTP(w, r)
		})
	}
}

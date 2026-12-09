package v1

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_API_017_every_request_string_is_bounded walks every request body of the embedded document and fails on a string member
// without maxLength, enum, const, an anchored pattern of bounded length or a format of bounded length: the body reader enforces
// the bound of each, so a member without one would be bounded only by the size of the body.
func TestR_API_017_every_request_string_is_bounded(t *testing.T) {
	doc, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for ptr, reach := range doc.unbounded {
		lines = append(lines, ptr+"  (reached from "+reach+")")
	}
	sort.Strings(lines)
	if len(lines) > 0 {
		t.Fatalf("%d request string schemas carry no bound:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

// TestR_API_017_a_string_over_its_bound_answers_422_at_its_pointer: the body reader is the backstop of every member's bound, for each
// media type of the operation: a string beyond twice its bound (at least 256 characters) is refused at its pointer, naming the bound;
// up to that the handler decides, with its own code beside the request's other violations.
func TestR_API_017_a_string_over_its_bound_answers_422_at_its_pointer(t *testing.T) {
	doc := testDocument(t)
	read := func(pattern, media, body string) error {
		t.Helper()
		op, ok := doc.ops[pattern]
		if !ok || op.bodies[media] == nil {
			t.Fatalf("%s has no bounds for %s", pattern, media)
		}
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", media+"; charset=utf-8")
		_, err := readOptionalBody(httptest.NewRecorder(), withBodyBounds(r, op.bodies), 1<<20)
		return err
	}
	long := func(n int) string { return strings.Repeat("ä", n) } // characters, not bytes, are counted
	t.Run("a nested member and an array element, each at its pointer", func(t *testing.T) {
		body := `{"title":"t","kind":"ca","ca":{"certificates":"x","subject":{"CN":"` + long(513) + `","O":"` + long(512) +
			`"},"subjectAltNames":["a","` + long(1025) + `"]}}`
		e := asProblem(t, read("POST /api/v1/signatures/anchors", MediaJSON, body))
		if e.Status() != http.StatusUnprocessableEntity || e.Code != errs.CodeValidation {
			t.Fatalf("%d %s", e.Status(), e.Code)
		}
		var got []string
		for _, f := range e.Fields {
			got = append(got, f.Pointer+" "+f.Code+" "+f.Detail)
		}
		want := []string{"/ca/subject/CN too_long at most 256 characters", "/ca/subjectAltNames/1 too_long at most 512 characters"}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("fields %q, want %q", got, want)
		}
	})
	t.Run("a merge patch is held to the same bounds", func(t *testing.T) {
		e := asProblem(t, read("PATCH /api/v1/groups/{name}", MediaMergePatch, `{"description":"`+long(2049)+`"}`))
		if e.Status() != http.StatusUnprocessableEntity || len(e.Fields) != 1 || e.Fields[0].Pointer != "/description" {
			t.Fatalf("%d %+v", e.Status(), e.Fields)
		}
	})
	t.Run("a value up to twice its bound, null and a body that does not parse pass to the handler", func(t *testing.T) {
		for _, body := range []string{`{"description":"` + long(2048) + `"}`, `{"description":null}`, `{"description":`} {
			if err := read("PATCH /api/v1/groups/{name}", MediaMergePatch, body); err != nil {
				t.Fatalf("%.40s: %v", body, err)
			}
		}
	})
	t.Run("a short bound leaves a wrong value to its handler and refuses one beyond the floor", func(t *testing.T) {
		mapping := func(own string) string {
			return `{"name":"m","grants":{"inline":[{"repositories":["r"],"actions":["read"],"ownership":"` + own + `"}]}}`
		}
		if err := read("POST /api/v1/ci/issuers/{issuer}/mappings", MediaJSON, mapping("shared")); err != nil {
			t.Fatalf("an unknown value is its handler's: %v", err)
		}
		e := asProblem(t, read("POST /api/v1/ci/issuers/{issuer}/mappings", MediaJSON, mapping(long(backstopFloor+1))))
		if len(e.Fields) != 1 || e.Fields[0].Pointer != "/grants/inline/0/ownership" {
			t.Fatalf("%+v", e.Fields)
		}
	})
}

// TestR_API_017_the_shared_step_hands_the_operation_its_bounds: the router's authorization step puts the bounds of the matched
// operation on the request, so a handler's body read applies the backstop with no code of its own.
func TestR_API_017_the_shared_step_hands_the_operation_its_bounds(t *testing.T) {
	s := newSetup(t, func(o *Options) { o.API.Config.MaxRequestBodyBytes = config.MiB }, authed)
	body := `{"version":"` + strings.Repeat("1", 513) + `"}`
	req := httptest.NewRequest("PUT", "/api/v1/projects/web/repositories/npm-local/packages/left-pad/deprecation", strings.NewReader(body))
	req.Header.Set("Content-Type", MediaJSON)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"pointer":"/version"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// TestR_API_017_the_token_exchange_answers_a_long_parameter_in_its_own_shape: the exchange answers OAuth errors (R-API-009), so a
// parameter over its bound is malformed_request there, naming the parameter and never quoting its value.
func TestR_API_017_the_token_exchange_answers_a_long_parameter_in_its_own_shape(t *testing.T) {
	op := testDocument(t).ops["POST "+ExchangePath]
	for _, c := range []struct{ media, body string }{
		{"application/x-www-form-urlencoded", "grant_type=g&ci_issuer=" + strings.Repeat("x", 257)},
		{"application/json", `{"grant_type":"g","ci_issuer":"` + strings.Repeat("x", 257) + `"}`},
	} {
		r := httptest.NewRequest("POST", ExchangePath, strings.NewReader(c.body))
		r.Header.Set("Content-Type", c.media)
		_, ee := decodeExchange(httptest.NewRecorder(), withBodyBounds(r, op.bodies), 1<<16)
		if ee == nil || ee.Reason != reason.MalformedRequest || !strings.Contains(ee.Description, `"ci_issuer"`) ||
			strings.Contains(ee.Description, "xxx") {
			t.Fatalf("%s: %+v", c.media, ee)
		}
	}
}

// TestR_API_017_a_pattern_bounds_a_string_only_when_anchored_and_finite: the guard counts a pattern as a bound only where it is one.
func TestR_API_017_a_pattern_bounds_a_string_only_when_anchored_and_finite(t *testing.T) {
	for p, want := range map[string]int{
		"^[a-z][a-z0-9-]{0,19}$":                  20,
		"^(?:[a-z]{2}|[a-z]{3}_[A-Z]{2})$":        6,
		"^[0-9a-f]{64}$":                          64,
		"^[a-z]+$":                                0, // no upper bound
		"[a-z]{0,8}":                              0, // not anchored: it matches a part of a longer string
		"^https://":                               0,
		"^(?=lookahead)[a-z]{1,4}$":               0, // not a pattern Go parses
		"^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$": 0,
	} {
		if got := patternBound(p); got != want {
			t.Errorf("patternBound(%q) = %d, want %d", p, got, want)
		}
	}
}

// TestR_API_017_alternatives_and_compositions_merge_their_bounds: under allOf the lesser bound holds, under oneOf the greater, and
// an alternative without one leaves the place unbounded and reported.
func TestR_API_017_alternatives_and_compositions_merge_their_bounds(t *testing.T) {
	tree := map[string]any{"components": map[string]any{"schemas": map[string]any{
		"Short": map[string]any{"type": "string", "maxLength": 8},
		"Long":  map[string]any{"type": "string", "maxLength": 64},
		"Free":  map[string]any{"type": "string"},
	}}}
	ref := func(name string) any { return map[string]any{"$ref": "#/components/schemas/" + name} }
	b := newBoundsBuilder(tree)
	if n := b.schema(map[string]any{"allOf": []any{ref("Short"), ref("Long")}}, "/a"); n.max != 8 {
		t.Errorf("allOf: %d", n.max)
	}
	if n := b.schema(map[string]any{"oneOf": []any{ref("Short"), ref("Long"), map[string]any{"type": "integer"}}}, "/o"); n.max != 64 {
		t.Errorf("oneOf: %d", n.max)
	}
	if n := b.schema(map[string]any{"anyOf": []any{ref("Short"), ref("Free")}}, "/y"); n.max != 0 {
		t.Errorf("anyOf with an unbounded alternative: %d", n.max)
	}
	if _, reported := b.unbounded["/components/schemas/Free"]; !reported || len(b.unbounded) != 1 {
		t.Errorf("unbounded: %v", b.unbounded)
	}
}

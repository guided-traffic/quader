package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// bodyReader returns the body reader as the operation of pattern uses it, for JSON bodies up to 1 MiB.
func bodyReader(t *testing.T, pattern string) func(body string) error {
	t.Helper()
	op, ok := testDocument(t).ops[pattern]
	if !ok {
		t.Fatalf("the document has no operation %s", pattern)
	}
	return func(body string) error {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", MediaJSON)
		_, err := ReadBody(httptest.NewRecorder(), withBodyBounds(r, op), MediaJSON, 1<<20)
		return err
	}
}

// zeros is a list of n numbers.
func zeros(n int) string { return "[" + strings.Repeat("0,", n-1) + "0]" }

// TestR_API_017_ABodyOfManySmallValuesIsReadInTheMemoryOfItsBytes: what reading a body allocates follows its bytes, whatever they hold.
func TestR_API_017_ABodyOfManySmallValuesIsReadInTheMemoryOfItsBytes(t *testing.T) {
	read := bodyReader(t, "POST /api/v1/groups")
	body := `{"a":` + zeros(1<<19-8) + `}`
	n := allocated(func() { _ = read(body) })
	if limit := uint64(8 * len(body)); n > limit { // the growth of the buffer the bytes are read into is most of it
		t.Fatalf("reading a body of %d bytes allocated %d, more than %d", len(body), n, limit)
	}
}

// TestR_API_017_ABodyHoldsAtMostAHundredThousandValues: members and elements count together, at every depth; one more than the bound is
// 413 before the body is decoded, whatever follows it, and the operations with larger documents have bounds of their own.
func TestR_API_017_ABodyHoldsAtMostAHundredThousandValues(t *testing.T) {
	const groups, sets = "POST /api/v1/groups", "POST /api/v1/property-sets"
	for _, c := range []struct {
		name, pattern, body, says string
	}{
		{"as many as the bound", groups, `{"a":` + zeros(maxBodyValues-1) + `}`, ""},
		{"one more", groups, `{"a":` + zeros(maxBodyValues) + `}`, "The request body holds more than 100,000 values."},
		{
			"one more, spread over members", groups, `{"a":` + zeros(maxBodyValues/2) + `,"b":` + zeros(maxBodyValues/2-1) + `}`,
			"The request body holds more than 100,000 values.",
		},
		{
			"one more in a body whose end is missing", groups, `{"a":` + strings.TrimSuffix(zeros(maxBodyValues), "]"),
			"The request body holds more than 100,000 values.",
		},
		{"a property set takes more", sets, `{"a":` + zeros(maxBodyValues) + `}`, ""},
		{"up to its own bound", sets, `{"a":` + zeros(bodyValues(sets)) + `}`, "The request body holds more than 250,000 values."},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := bodyReader(t, c.pattern)(c.body)
			if c.says == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			e := asProblem(t, err)
			if e.Status() != http.StatusRequestEntityTooLarge || e.Code != errs.CodeTooLarge || e.Detail != c.says {
				t.Fatalf("%d %s %q", e.Status(), e.Code, e.Detail)
			}
		})
	}
	t.Run("the token exchange counts too, in its own shape", func(t *testing.T) {
		r := httptest.NewRequest("POST", ExchangePath, strings.NewReader(`{"a":`+zeros(maxBodyValues)+`}`))
		r.Header.Set("Content-Type", MediaJSON)
		_, ee := decodeExchange(httptest.NewRecorder(), withBodyBounds(r, testDocument(t).ops["POST "+ExchangePath]), 1<<20)
		if ee == nil || ee.Reason != reason.MalformedRequest || ee.Description != "The request body holds more than 100,000 values." {
			t.Fatalf("%+v", ee)
		}
	})
}

// TestR_API_017_NoOperationTakesALargerDocumentThanItsBound counts the largest document every JSON body of the API may be, its lists as
// long as maxItems lets them, and holds it against the operation's bound of values. A list without maxItems counts one element: its
// handler bounds it.
func TestR_API_017_NoOperationTakesALargerDocumentThanItsBound(t *testing.T) {
	var tree map[string]any
	decodeEmbedded(t, &tree)
	sizes := documentSizes{components: newBoundsBuilder(tree)}
	paths := tree["paths"].(map[string]any)
	counted := 0
	for pattern, op := range testDocument(t).ops {
		if op.bodies[MediaJSON] == nil && op.bodies[MediaMergePatch] == nil {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		body := paths[path].(map[string]any)[strings.ToLower(method)].(map[string]any)["requestBody"].(map[string]any)
		if ref, ok := body["$ref"].(string); ok {
			body = sizes.components.component(ref).(map[string]any)
		}
		most := bodyValues(pattern)
		for media, v := range body["content"].(map[string]any) {
			schema, _ := v.(map[string]any)["schema"].(map[string]any)
			if n := sizes.below(schema, nil); n > most {
				t.Errorf("%s takes a document of %d values in %s, its body is held to %d", pattern, n, media, most)
			}
			counted++
		}
	}
	if counted < 100 {
		t.Fatalf("%d bodies counted", counted)
	}
}

// TestR_API_017_AFullBatchOfRepositoriesFitsItsBound: a batch of as many entries as repositories.batch_limit has by default, each the
// largest document of its kind, is within its operation's bound, and one of many patterns is read.
func TestR_API_017_AFullBatchOfRepositoriesFitsItsBound(t *testing.T) {
	const create, update = "POST /api/v1/projects/{projectKey}/repositories/batch-create", "POST /api/v1/projects/{projectKey}/repositories/batch-update"
	var tree map[string]any
	decodeEmbedded(t, &tree)
	document := documentSizes{components: newBoundsBuilder(tree)}.below(map[string]any{"$ref": "#/components/schemas/Repository"}, nil)
	entry := document + 6 // itself, an update's key, ifMatch and patch, its confirmation and its terms
	for _, pattern := range []string{create, update} {
		if most := bodyValues(pattern); repository.DefaultBatchLimit*entry+3 > most {
			t.Errorf("%s: %d entries of %d values, its body is held to %d", pattern, repository.DefaultBatchLimit, entry, most)
		}
	}
	patterns := `{"key":"a","includesPatterns":[` + strings.Repeat(`"a",`, 1000) + `"a"]}`
	body := `{"repositories":[` + strings.Repeat(patterns+",", repository.DefaultBatchLimit-1) + patterns + `]}`
	if err := bodyReader(t, create)(body); err != nil {
		t.Error(err)
	}
}

// documentSizes counts the values the largest document of a schema holds.
type documentSizes struct{ components *boundsBuilder }

// below counts the values below one of schema s; within are the components s stands in, whose repetition ends the count.
func (d documentSizes) below(s map[string]any, within []string) int {
	if ref, ok := s["$ref"].(string); ok {
		for _, w := range within {
			if w == ref {
				return 0
			}
		}
		target, _ := d.components.component(ref).(map[string]any)
		return d.below(target, append(within[:len(within):len(within)], ref))
	}
	n := 0
	all, _ := s["allOf"].([]any)
	for _, v := range all {
		n += d.below(v.(map[string]any), within)
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		most := 0
		list, _ := s[key].([]any)
		for _, v := range list {
			most = max(most, d.below(v.(map[string]any), within))
		}
		n += most
	}
	props, _ := s["properties"].(map[string]any)
	for _, v := range props {
		n += 1 + d.below(v.(map[string]any), within)
	}
	times := func(key string) int {
		if m, ok := s[key].(int); ok {
			return m
		}
		return 1
	}
	if extra, ok := s["additionalProperties"].(map[string]any); ok {
		n += times("maxProperties") * (1 + d.below(extra, within))
	}
	if items, ok := s["items"].(map[string]any); ok {
		n += times("maxItems") * (1 + d.below(items, within))
	}
	return n
}

// TestR_API_017_ABastionsFullBatchFitsItsBound: the bound of a batch holds the most events, usage rows and rows of served downloads one
// may carry, each with all its members.
func TestR_API_017_ABastionsFullBatchFitsItsBound(t *testing.T) {
	figures := map[string]int64{}
	for _, f := range iface.FigureNames() {
		figures[f] = 1
	}
	now := time.Now()
	event := iface.DownloadEvent{ID: "i", TokenID: "t", PrincipalID: "p", UserAgent: "u", LinkID: "l", At: now}
	usage := iface.UsageRow{Rules: make([]string, iface.MaxSubjectRules), Limited: figures, WouldLimit: figures}
	n := 10_000*(1+valuesOf(t, event)) + iface.MaxUsageRows*(1+valuesOf(t, usage)) + iface.MaxServedRows*(1+valuesOf(t, iface.ServedRow{}))
	if rest := bodyValues("POST /api/v1/bastion/downloads") - n; rest < 10_000 {
		t.Fatalf("the rows of a full batch hold %d values, which leaves %d for the rest", n, rest)
	}
}

// valuesOf counts the values below v as a body holds them.
func valuesOf(t *testing.T, v any) int {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	w := bodyWalk{most: maxBodyValues}
	if err := scanBody(b, &w); err != nil {
		t.Fatal(err)
	}
	return w.values
}

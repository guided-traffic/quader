package v1

import (
	"bytes"
	"net/http/httptest"
	"testing"
)

// TestR_API_014_ARepeatedRequestHasTheSameQueryPreconditionAndBody: the hash one Idempotency-Key is held to covers the query in canonical
// form, If-Match and the canonical body, each apart from the others.
func TestR_API_014_ARepeatedRequestHasTheSameQueryPreconditionAndBody(t *testing.T) {
	hash := func(query, ifMatch, body string) []byte {
		r := httptest.NewRequest("POST", "/api/v1/things"+query, nil)
		if ifMatch != "" {
			r.Header.Set("If-Match", ifMatch)
		}
		return requestSHA256(r, []byte(body))
	}
	first := hash("?tier=system&detach=true", `"3"`, `{"a":1,"b":2}`)
	for name, c := range map[string]struct {
		got  []byte
		same bool
	}{
		"the same request":              {hash("?tier=system&detach=true", `"3"`, `{"a":1,"b":2}`), true},
		"the parameters in other order": {hash("?detach=true&tier=system", `"3"`, `{"a":1,"b":2}`), true},
		"the body in another layout":    {hash("?tier=system&detach=true", ` "3" `, `{ "b": 2, "a": 1 }`), true},
		"another query":                 {hash("?tier=project&detach=true", `"3"`, `{"a":1,"b":2}`), false},
		"no query":                      {hash("", `"3"`, `{"a":1,"b":2}`), false},
		"another precondition":          {hash("?tier=system&detach=true", `"4"`, `{"a":1,"b":2}`), false},
		"another body":                  {hash("?tier=system&detach=true", `"3"`, `{"a":1,"b":3}`), false},
	} {
		if bytes.Equal(first, c.got) != c.same {
			t.Errorf("%s: the same hash = %v, want %v", name, !c.same, c.same)
		}
	}
	if !bytes.Equal(hash("", "", ""), hash("", "", "")) || bytes.Equal(hash("?a=b", "", ""), hash("", "a=b", "")) {
		t.Error("the parts of a request run into each other")
	}
}

package audittest

import (
	"strings"
	"testing"
)

// TestR_OPS_014_DetailsAreHeldToTheirSchema: a member the schema does not name is refused by its name, at any depth, whether the schema
// closes its objects or says nothing; a schema that says it is open, and one that names no member, take it. Unit, microseconds, bytes.
func TestR_OPS_014_DetailsAreHeldToTheirSchema(t *testing.T) {
	const (
		silent = `{"type":"object","properties":{"a":{"type":"string"},"l":{"type":"array","maxItems":2,"items":{"type":"object","properties":{"b":{}}}},"m":{"type":"object","additionalProperties":{"$ref":"#/$defs/d"}}},"required":["a"],"oneOf":[{"properties":{"a":{"const":"x"}}},{"required":["l"]}],"$defs":{"d":{"type":"object","properties":{"c":{}}}}}`
		closed = `{"type":"object","properties":{"a":{}},"additionalProperties":false}`
		open   = `{"type":"object","properties":{"a":{}},"additionalProperties":true}`
		bare   = `{"type":"object"}`
	)
	var c Checker
	for _, tc := range []struct{ name, schema, details, refused string }{
		{"what the schema names", silent, `{"a":"x","m":{"any":{"c":1}}}`, ""},
		{"a member it does not name", silent, `{"a":"x","extra":1}`, "'extra'"},
		{"one in an item of a list", silent, `{"a":"y","l":[{"b":1},{"extra":1}]}`, "'extra'"},
		{"one behind a reference", silent, `{"a":"x","m":{"any":{"extra":1}}}`, "'extra'"},
		{"a missing member", silent, `{}`, "'a'"},
		{"a list above its bound", silent, `{"a":"y","l":[{},{},{}]}`, "maxItems"},
		{"a closed schema", closed, `{"extra":1}`, "'extra'"},
		{"an open schema", open, `{"extra":1}`, ""},
		{"a schema that names no member", bare, `{"extra":1}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := c.Check(tc.schema, []byte(tc.details))
			if (err == nil) != (tc.refused == "") || err != nil && !strings.Contains(err.Error(), tc.refused) {
				t.Errorf("Check(%s) = %v, want an error that names %q", tc.details, err, tc.refused)
			}
		})
	}
	if err := c.Check(`{"type":5}`, []byte(`{}`)); err == nil {
		t.Error("a schema that does not compile checks nothing and says nothing")
	}
}

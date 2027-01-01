// Package audittest holds the details of an audit event to the data schema its type publishes (R-OPS-014). Tests use it: the integration
// tier sets it as the check of every event a test writes ([github.com/guided-traffic/quader/internal/audit.SetDetailsCheck], in
// test/integration/testenv), and the unit tests of internal/audit call it. It takes the schema as text and does not import
// internal/audit, so that package's own tests can import it.
package audittest

import (
	"bytes"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// resource is the name a schema is compiled under.
const resource = "quader:audit/event"

// Checker compares details with schemas. Its zero value is ready; it compiles a schema once, at the first event it judges by it, and may
// be used by several goroutines.
type Checker struct {
	compiled sync.Map // the schema's text to func() (*jsonschema.Schema, error)
}

// Check reports how details, the JSON object of an event, differ from the data schema of its type. An object of the schema that names its
// properties and says nothing of others takes no others: a member the schema forgot is found, and a schema that means to be open says
// "additionalProperties": true.
func (c *Checker) Check(schema string, details []byte) error {
	compile, _ := c.compiled.LoadOrStore(schema, sync.OnceValues(func() (*jsonschema.Schema, error) { return compileClosed(schema) }))
	s, err := compile.(func() (*jsonschema.Schema, error))()
	if err != nil {
		return err
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(details))
	if err != nil {
		return err
	}
	return s.Validate(v)
}

func compileClosed(schema string) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		return nil, err
	}
	closeObjects(doc)
	c := jsonschema.NewCompiler()
	if err := c.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return c.Compile(resource)
}

// closeObjects writes "additionalProperties": false into every schema under n that names properties and says nothing of others. It
// follows the keywords that describe a value or a part of it. The branches of a combination (oneOf, allOf) stay as written: each sees
// the whole object and names a part of it.
func closeObjects(n any) {
	s, ok := n.(map[string]any)
	if !ok {
		return
	}
	if _, named := s["properties"]; named {
		if _, said := s["additionalProperties"]; !said {
			s["additionalProperties"] = false
		}
	}
	for _, keyword := range []string{"properties", "patternProperties", "$defs"} {
		if members, ok := s[keyword].(map[string]any); ok {
			for _, m := range members {
				closeObjects(m)
			}
		}
	}
	closeObjects(s["items"])
	closeObjects(s["additionalProperties"])
}

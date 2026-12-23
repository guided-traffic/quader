package npm

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// TestR_NPM_026_ManyRemovedVersionsAreOneEvent (Q-NPM-138): up to 100 versions a fill found removed are an event each, with version and
// integrity; one more makes a single event of their number and the first 100 in version order. Every event fits the registered schema.
// Unit, 201 short names, milliseconds.
func TestR_NPM_026_ManyRemovedVersionsAreOneEvent(t *testing.T) {
	removed := func(n int) []rows.RemoteVersion {
		out := make([]rows.RemoteVersion, n)
		for i := range out {
			out[i] = rows.RemoteVersion{Version: "1.0." + strconv.Itoa(n-1-i), Integrity: "sha512-x"}
		}
		out[0].Integrity = ""
		return out
	}
	fits := eventSchema(t, audit.EventNPMVersionRemoved)
	if got := removalDetails("p", nil); len(got) != 0 {
		t.Fatalf("no version: %v", got)
	}
	each := removalDetails("p", removed(100))
	if len(each) != 100 {
		t.Fatalf("100 versions: %d events", len(each))
	}
	for _, d := range each {
		fits(d)
	}
	if last := each[99]; last["version"] != "1.0.0" || last["integrity"] != "sha512-x" {
		t.Errorf("an event of one version: %v", last)
	}

	many := removed(101)
	many[7].Version = "9.0.0-" + strings.Repeat("a", 400) // an upstream's text, longer than a version can be
	one := removalDetails("p", many)
	if len(one) != 1 {
		t.Fatalf("101 versions: %d events", len(one))
	}
	fits(one[0])
	names, _ := one[0]["versions"].([]string)
	if one[0]["count"] != 101 || len(names) != 100 || !slices.Equal(names[:3], []string{"1.0.0", "1.0.1", "1.0.2"}) {
		t.Errorf("the summary: %v", one[0])
	}
}

// eventSchema returns a check of an event's details against the schema its type registered.
func eventSchema(t *testing.T, name string) func(details map[string]any) {
	t.Helper()
	et, ok := audit.Lookup(name)
	if !ok {
		t.Fatalf("%s is not registered", name)
	}
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(et.Schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("event", doc); err != nil {
		t.Fatal(err)
	}
	schema, err := c.Compile("event")
	if err != nil {
		t.Fatal(err)
	}
	return func(details map[string]any) {
		t.Helper()
		raw, err := json.Marshal(details)
		if err != nil {
			t.Fatal(err)
		}
		v, err := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(v); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

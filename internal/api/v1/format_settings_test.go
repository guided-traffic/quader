package v1

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose schemas are compared
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_ARCH_008_NpmSettingsSchemaEqualsTheOpenAPIMember: the npm member of the repository
// document is declared twice, as the JSON Schema the format registers (which the service
// validates against and the create form renders) and as the OpenAPI schema NpmSettings
// (which the generated clients are built from). Each property, its type, its values and its
// default must be the same in both; a setting added to one without the other fails here.
func TestR_ARCH_008_NpmSettingsSchemaEqualsTheOpenAPIMember(t *testing.T) {
	settingsSchemaEqualsOpenAPI(t, "npm", "NpmSettings")
}

// TestR_ARCH_008_NugetSettingsSchemaEqualsTheOpenAPIMember is the same comparison for the
// nuget member (R-NUGET-007, R-NUGET-016).
func TestR_ARCH_008_NugetSettingsSchemaEqualsTheOpenAPIMember(t *testing.T) {
	settingsSchemaEqualsOpenAPI(t, "nuget", "NugetSettings")
}

// TestR_ARCH_008_OciSettingsSchemaEqualsTheOpenAPIMember is the same comparison for the oci
// member (R-OCI-026).
func TestR_ARCH_008_OciSettingsSchemaEqualsTheOpenAPIMember(t *testing.T) {
	settingsSchemaEqualsOpenAPI(t, "oci", "OciSettings")
}

// TestR_ARCH_008_DebSettingsSchemaEqualsTheOpenAPIMember is the same comparison for the deb
// member (R-DEB-008, R-DEB-024). The read-only members of the OpenAPI schema (the fingerprints
// of the upstream keys) are answers and no settings, so the registered schema does not list them.
func TestR_ARCH_008_DebSettingsSchemaEqualsTheOpenAPIMember(t *testing.T) {
	settingsSchemaEqualsOpenAPI(t, "deb", "DebSettings")
}

// TestR_ARCH_008_AnsibleSettingsSchemaEqualsTheOpenAPIMember is the same comparison for the ansible member (R-ANS-019).
func TestR_ARCH_008_AnsibleSettingsSchemaEqualsTheOpenAPIMember(t *testing.T) {
	settingsSchemaEqualsOpenAPI(t, "ansible", "AnsibleSettings")
}

// TestR_ARCH_008_EveryFormatsSettingsSchemaHasItsOpenAPIMember: every registered format with settings has its member <Format>Settings
// in api/openapi.yaml, the same as its schema, so a new format's settings fail here before a test of its own names them.
func TestR_ARCH_008_EveryFormatsSettingsSchemaHasItsOpenAPIMember(t *testing.T) {
	for _, e := range catalog.Default().List() {
		if len(e.SettingsSchema) == 0 {
			continue
		}
		id := string(e.ID)
		t.Run(id, func(t *testing.T) { settingsSchemaEqualsOpenAPI(t, id, strings.ToUpper(id[:1])+id[1:]+"Settings") })
	}
}

// TestR_REPO_004_TheFormatListServesEveryFormatsSettingsSchema: GET /api/v1/formats serves the JSON Schema each format registers
// as settingsSchema, through the document's response validation, and null for a format without settings; npm's holds its members and
// refuses others. Milliseconds, no data.
func TestR_REPO_004_TheFormatListServesEveryFormatsSettingsSchema(t *testing.T) {
	served := map[string]json.RawMessage{}
	for _, f := range listedFormats(t) {
		served[f.Name] = f.SettingsSchema
	}
	compact := func(b []byte) string {
		var buf bytes.Buffer
		if err := json.Compact(&buf, b); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		return buf.String()
	}
	for _, e := range catalog.Default().List() {
		want := "null"
		if len(e.SettingsSchema) > 0 {
			want = compact(e.SettingsSchema)
		}
		got, ok := served[string(e.ID)]
		if !ok || compact(got) != want {
			t.Errorf("%s: settingsSchema of %d bytes is not the registered schema of %d bytes (or null)", e.ID, len(got), len(want))
		}
	}
	for _, member := range []string{`"latestGuard"`, `"serveRemovedVersions"`, `"latestStrategy"`, `"distTagStrategy"`, `"additionalProperties":false`} {
		if !strings.Contains(compact(served["npm"]), member) {
			t.Errorf("the npm schema lacks %s", member)
		}
	}
}

func settingsSchemaEqualsOpenAPI(t *testing.T, format, schema string) {
	t.Helper()
	type property struct {
		Type       any                 `json:"type" yaml:"type"`
		Enum       []string            `json:"enum" yaml:"enum"`
		Default    any                 `json:"default" yaml:"default"`
		Pattern    string              `json:"pattern" yaml:"pattern"`
		ReadOnly   bool                `json:"readOnly" yaml:"readOnly"`
		Properties map[string]property `json:"properties" yaml:"properties"`
	}
	type object struct {
		AdditionalProperties any                 `json:"additionalProperties" yaml:"additionalProperties"`
		Properties           map[string]property `json:"properties" yaml:"properties"`
	}
	var api struct {
		Components struct {
			Schemas map[string]yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	decodeEmbedded(t, &api)
	entry, ok := catalog.Default().Lookup(format)
	if !ok || len(entry.SettingsSchema) == 0 {
		t.Fatalf("the %s format registers no settings schema", format)
	}
	var registered object
	if err := json.Unmarshal(entry.SettingsSchema, &registered); err != nil {
		t.Fatal(err)
	}
	node, ok := api.Components.Schemas[schema]
	if !ok {
		t.Fatalf("api/openapi.yaml has no schema %s", schema)
	}
	var documented object
	if err := node.Decode(&documented); err != nil {
		t.Fatal(err)
	}
	for name, p := range documented.Properties {
		if p.ReadOnly {
			delete(documented.Properties, name)
		}
		// YAML decodes a whole number as an int, JSON as a float64: a default of 7 is the same number in both.
		if n, ok := p.Default.(int); ok {
			p.Default = float64(n)
			documented.Properties[name] = p
		}
	}
	if registered.AdditionalProperties != false || documented.AdditionalProperties != false {
		t.Errorf("additionalProperties: registered %v, documented %v, both must be false", registered.AdditionalProperties, documented.AdditionalProperties)
	}
	if !reflect.DeepEqual(registered.Properties, documented.Properties) {
		t.Fatalf("the registered schema and api/openapi.yaml differ:\n registered %+v\n documented %+v", registered.Properties, documented.Properties)
	}
}

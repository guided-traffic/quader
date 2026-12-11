package main

import (
	"context"
	"encoding/json"
	"testing"
)

// TestR_TFP_002_TheDocumentationsSchemaIsTerraformsForm: the schema tfdocs hands tfplugindocs is what `terraform providers schema
// -json` prints for the provider. The fragments below were printed by Terraform 1.17.3 for this provider on 2026-12-11, one per kind
// of member: a nested block, a write-only sensitive attribute, a nested attribute set and its element types, and a map; the whole
// document was equal member for member that day. Milliseconds, in memory.
func TestR_TFP_002_TheDocumentationsSchemaIsTerraformsForm(t *testing.T) {
	raw, err := providerSchemas(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		FormatVersion string `json:"format_version"`
		Schemas       map[string]struct {
			Resources map[string]struct {
				Block struct {
					Attributes map[string]json.RawMessage `json:"attributes"`
					BlockTypes map[string]json.RawMessage `json:"block_types"`
				} `json:"block"`
			} `json:"resource_schemas"`
			DataSources map[string]json.RawMessage `json:"data_source_schemas"`
		} `json:"provider_schemas"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	q, ok := doc.Schemas["quader"]
	if doc.FormatVersion != "1.0" || !ok {
		t.Fatalf("format %q, providers %v", doc.FormatVersion, len(doc.Schemas))
	}
	if len(q.Resources) != 6 || len(q.DataSources) != 6 {
		t.Errorf("%d resources and %d data sources, want 6 and 6", len(q.Resources), len(q.DataSources))
	}
	for _, c := range []struct {
		name string
		got  json.RawMessage
		want string
	}{
		{
			"the block timeouts", q.Resources["quader_repository"].Block.BlockTypes["timeouts"],
			`{"nesting_mode":"single","block":{"attributes":{"delete":{"type":"string","description":"The wait for the job of a destroy, a duration such as 30m. Default: 20m.","description_kind":"plain","optional":true}},"description":"How long a write that answers with a job waits for it (R-TFP-004).","description_kind":"plain"}}`,
		},
		{
			"a write-only attribute", q.Resources["quader_repository"].Block.Attributes["remote_password_wo"],
			`{"type":"string","description":"The value of /remote/password, write-only (Terraform and OpenTofu 1.11 and later): never in the plan or the state. Sent on create, when remote_password_wo_version changes and when the upstream that receives it changes; otherwise the stored value stays (R-TFP-008).","description_kind":"plain","optional":true,"sensitive":true,"write_only":true}`,
		},
		{
			"a map", q.Resources["quader_ci_mapping"].Block.Attributes["labels"],
			`{"type":["map","string"],"description":"The picker's display texts of the IDs the condition compares (an ID to its path), never evaluated.","description_kind":"plain","optional":true,"computed":true}`,
		},
	} {
		if !sameJSON(t, c.got, c.want) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, c.got, c.want)
		}
	}
	var entries struct {
		Nested struct {
			Mode  string                     `json:"nesting_mode"`
			Attrs map[string]json.RawMessage `json:"attributes"`
		} `json:"nested_type"`
	}
	if err := json.Unmarshal(q.Resources["quader_project_policy"].Block.Attributes["entries"], &entries); err != nil {
		t.Fatal(err)
	}
	actions := `{"type":["set","string"],"description":"Actions (annotate, delete, deploy, manage, overwrite, read) or presets (read, write, maintain, full).","description_kind":"plain","required":true}`
	if entries.Nested.Mode != "set" || !sameJSON(t, entries.Nested.Attrs["actions"], actions) {
		t.Errorf("a nested attribute set: %s %s", entries.Nested.Mode, entries.Nested.Attrs["actions"])
	}
}

func sameJSON(t *testing.T, got json.RawMessage, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

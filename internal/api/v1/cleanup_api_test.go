package v1

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/formats"
)

// visit validates v, marshalled, against a component schema of the API.
func visit(t *testing.T, schema string, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if err := specDocument(t).Components.Schemas[schema].Value.VisitJSON(doc); err != nil {
		t.Fatalf("%s does not validate: %v\n%s", schema, err, b)
	}
	return doc
}

// TestR_STOR_042_ARunsKeptItemsSayWhyAsTheAPIDeclares: a kept item of a run's items and of an unsaved rule's preview answers its
// reasons, kind and detail, as CleanupRunItem and CleanupDraftPreview declare them; every other item answers no reason; and the API's
// kinds of a reason are the core's and every protection a format may name (formats.Protection), so a format's new kind cannot reach a
// client the schema refuses. Microseconds on the shared parse.
func TestR_STOR_042_ARunsKeptItemsSayWhyAsTheAPIDeclares(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	vid := int64(7)
	kept := cleanup.RunItem{
		Seq: 2, Repository: "web/npm-internal", Package: "@acme/w", Version: "2.0.0-rc.1", VersionID: &vid, Size: 312, CreatedAt: &at,
		Status: cleanup.ItemKept, Reasons: []cleanup.Reason{{Kind: cleanup.ReasonLatest}, {Kind: formats.ProtectedDistTag, Detail: "next"}},
	}
	doc := visit(t, "CleanupRunItem", cleanupItemRep(kept))
	want := []any{map[string]any{"kind": "latest", "detail": ""}, map[string]any{"kind": "dist-tag", "detail": "next"}}
	if got, _ := doc["reasons"].([]any); !slices.EqualFunc(got, want, func(a, b any) bool { return jsonEq(t, a, b) }) {
		t.Fatalf("the reasons: %v", doc["reasons"])
	}
	removed := visit(t, "CleanupRunItem", cleanupItemRep(cleanup.RunItem{Seq: 1, Package: "@acme/w", Version: "1.0.0", Status: cleanup.ItemRemoved}))
	if r, ok := removed["reasons"].([]any); !ok || len(r) != 0 {
		t.Fatalf("a removed item's reasons: %v", removed["reasons"])
	}
	p := cleanup.DraftPreview{Status: cleanup.StatusCompleted, KeptItems: []cleanup.RunItem{kept}}
	p.Kept = 1
	draft := visit(t, "CleanupDraftPreview", cleanupDraftRep(p))
	if draft["kept"] != float64(1) || len(draft["keptItems"].([]any)) != 1 || len(draft["items"].([]any)) != 0 {
		t.Fatalf("the draft's kept: %v", draft)
	}

	var enum []string
	for _, v := range specDocument(t).Components.Schemas["CleanupKeptReason"].Value.Properties["kind"].Value.Enum {
		enum = append(enum, v.(string))
	}
	kinds := []string{
		cleanup.ReasonLatest, cleanup.ReasonException, cleanup.ReasonWithheld, formats.ProtectedDistTag,
		formats.ProtectedSuiteNewest, formats.ProtectedRef,
	}
	if !slices.Equal(enum, kinds) {
		t.Fatalf("the API's kinds of a reason are %v, the engine's and the formats' %v", enum, kinds)
	}
}

// R-STOR-037: an instance-wide rule in a repository's list names no other repository, no administrator and no run; its own read keeps
// them. Unit, microseconds.
func TestR_STOR_037_AnInstanceWideRuleListedAtARepositoryNamesNoOther(t *testing.T) {
	const by = "0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e11"
	every := cleanup.Patterns{Include: []string{}, Exclude: []string{}}
	r := cleanup.Rule{
		ID: "0193f2a0-7c1e-7b55-9a10-3f2c8d4e5a61", Key: "everywhere", Lifetime: cleanup.Permanent, Action: cleanup.ActionSchedule, Schedule: "30 2 * * *",
		CreatedBy: by, UpdatedBy: by, Execute: cleanup.Execute{Mode: cleanup.ExecuteButton},
		Spec: cleanup.Spec{
			Packages: every, Versions: every, Paths: every, Formats: []string{"npm"},
			Repositories: &cleanup.Repositories{Include: []string{"a/x", "b/secret"}, Exclude: []string{"b/other"}},
		},
	}
	listed, whole := visit(t, "CleanupRule", cleanupStoredRule(r, true, true)), visit(t, "CleanupRule", cleanupStoredRule(r, false, true))
	if b, _ := json.Marshal(listed); strings.Contains(string(b), "secret") || strings.Contains(string(b), "b/other") || strings.Contains(string(b), by) {
		t.Errorf("the listed form: %s", b)
	}
	if listed["readOnly"] != true || listed["lastRun"] != nil || listed["schedule"] != "30 2 * * *" || listed["key"] != "everywhere" {
		t.Errorf("the listed form: %v", listed)
	}
	if b, _ := json.Marshal(whole); !strings.Contains(string(b), "b/secret") || whole["createdBy"] != by || whole["updatedBy"] != by || whole["readOnly"] != false {
		t.Errorf("the rule's own form: %s", b)
	}
}

// R-STOR-042: a cell of the report a spreadsheet would read as a formula starts with an apostrophe. Unit, microseconds.
func TestR_STOR_042_ACellOfTheReportIsNoFormula(t *testing.T) {
	got := csvSafeRow([]string{"web/files", "=1+1", "1.0", "@x", "\tread"})
	if want := []string{"web/files", "'=1+1", "1.0", "'@x", "'\tread"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func jsonEq(t *testing.T, a, b any) bool {
	t.Helper()
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

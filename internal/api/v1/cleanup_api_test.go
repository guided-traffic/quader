package v1

import (
	"encoding/json"
	"slices"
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

func jsonEq(t *testing.T, a, b any) bool {
	t.Helper()
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

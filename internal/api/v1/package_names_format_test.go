package v1

import (
	"encoding/json"
	"testing"

	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose descriptors are served
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_GENERIC_001_TheDescriptorSaysWhetherTheFormatHasPackageNames: every descriptor of GET /api/v1/formats carries `packageNames`,
// the catalog fact Facts.PackageNames; the generic format has none (formats/generic.md R-GENERIC-001, R-GENERIC-031), so the screens of
// its remote know it from the descriptor (api-and-ui.md Q-UI-2015). The member's schema is held by TestR_UI_021_FormatDescriptorMirrorFact,
// which validates the whole answer against the document.
func TestR_GENERIC_001_TheDescriptorSaysWhetherTheFormatHasPackageNames(t *testing.T) {
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct{ Formats []map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Formats) == 0 {
		t.Fatalf("%v %s", err, w.Body)
	}
	seen := map[string]bool{}
	for _, f := range body.Formats {
		name, _ := f["name"].(string)
		got, isBool := f["packageNames"].(bool)
		e, _ := catalog.Default().Lookup(name)
		if !isBool || got != e.PackageNames {
			t.Errorf("%s: packageNames %v, the catalog says %v", name, f["packageNames"], e.PackageNames)
		}
		seen[name] = got
	}
	if names, ok := seen["generic"]; !ok || names {
		t.Errorf("generic: packageNames %v (served %v), want false", names, ok)
	}
	if names := seen["npm"]; !names {
		t.Error("npm: packageNames false, want true")
	}
}

package v1

import (
	"encoding/json"
	"slices"
	"testing"

	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose descriptors are served
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_REPO_002_TheDescriptorNamesTheKeysAFormatRefuses: every descriptor of GET /api/v1/formats carries `refusedKeys` and
// `refusedKeysReason`, the catalog facts of the same names (Q-REPO-650, Q-API-612): Conda's subdirs with its reason, an empty list and
// null for a format that refuses none, so the creation form refuses such a key before it is sent. The members' schema is held by
// TestR_UI_021_FormatDescriptorMirrorFact, which validates the whole answer against the document.
func TestR_REPO_002_TheDescriptorNamesTheKeysAFormatRefuses(t *testing.T) {
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct {
		Formats []struct {
			Name              string
			RefusedKeys       []string
			RefusedKeysReason *string
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Formats) == 0 {
		t.Fatalf("%v %s", err, w.Body)
	}
	for _, f := range body.Formats {
		e, _ := catalog.Default().Lookup(f.Name)
		if f.RefusedKeys == nil || !slices.Equal(f.RefusedKeys, e.RefusedKeys) {
			t.Errorf("%s: refusedKeys %v, the catalog says %v", f.Name, f.RefusedKeys, e.RefusedKeys)
		}
		switch reason := f.RefusedKeysReason; {
		case e.RefusedKeysReason == "" && reason != nil:
			t.Errorf("%s: refusedKeysReason %q, want null", f.Name, *reason)
		case e.RefusedKeysReason != "" && (reason == nil || *reason != e.RefusedKeysReason):
			t.Errorf("%s: refusedKeysReason %v, the catalog says %q", f.Name, reason, e.RefusedKeysReason)
		}
		if f.Name == "conda" && !slices.Contains(f.RefusedKeys, "noarch") {
			t.Errorf("conda: refusedKeys %v, want noarch among them (formats/conda.md Q-CONDA-18)", f.RefusedKeys)
		}
	}
}

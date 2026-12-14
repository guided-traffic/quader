package v1

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_UI_013_TheFormatListSaysWhichFormatsCopyAndRename: the members copies and renames of every format of the list are whether the
// format has an ItemsCopier and states Descriptor.CopyRenames (Q-STOR-771), so the copy dialog offers a format's repositories as targets
// of whole versions only where the server takes them, and another name and version under Advanced only where the server does not refuse
// them: OCI renames, PyPI names a closure and does not.
func TestR_UI_013_TheFormatListSaysWhichFormatsCopyAndRename(t *testing.T) {
	val := newValidator(t)
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	s.handler = val.Handler(t, s.handler)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct {
		Formats []struct {
			Name    string `json:"name"`
			Copies  *bool  `json:"copies"`
			Renames *bool  `json:"renames"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	copies, pinnedRenames := 0, map[string]bool{"oci": true, "pypi": false}
	for _, f := range body.Formats {
		format, ok := formats.Lookup(f.Name)
		if !ok {
			t.Errorf("%s is listed and not registered", f.Name)
			continue
		}
		caps := formats.CapabilitiesOf(format)
		if want := caps.ItemsCopier != nil; f.Copies == nil || *f.Copies != want {
			t.Errorf("%s: copies = %v, want %v", f.Name, f.Copies, want)
		}
		if want := format.Descriptor().CopyRenames; f.Renames == nil || *f.Renames != want {
			t.Errorf("%s: renames = %v, want %v", f.Name, f.Renames, want)
		}
		if f.Copies != nil && *f.Copies {
			copies++
		}
		if want, pinned := pinnedRenames[f.Name]; pinned {
			delete(pinnedRenames, f.Name)
			if f.Renames == nil || *f.Renames != want {
				t.Errorf("%s: renames = %v, want %v", f.Name, f.Renames, want)
			}
		}
	}
	if len(pinnedRenames) > 0 {
		t.Errorf("not listed: %v", pinnedRenames)
	}
	if copies == 0 {
		t.Error("no format copies: npm has an ItemsCopier")
	}
}

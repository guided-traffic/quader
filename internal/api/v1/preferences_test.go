package v1

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_API_021_PreferencesTimeFormat holds the member timeFormat of the preferences (R-UI-250) at the merge of a patch: a form is
// written, null resets it to the installation's default (empty), an absent member keeps it, an unknown form is refused at its pointer,
// and the representation answers null for the default.
func TestR_API_021_PreferencesTimeFormat(t *testing.T) {
	patch := func(body string) prefsPatchBody {
		var in prefsPatchBody
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	cur := prefs{locale: "de", keyboardShortcuts: true, revision: 3}
	next, err := patch(`{"timeFormat": "iso"}`).apply(cur)
	if err != nil || next.timeFormat != "iso" || next.locale != "de" {
		t.Fatalf("set: %+v, %v", next, err)
	}
	kept, err := patch(`{"scheme": "dark"}`).apply(next)
	if err != nil || kept.timeFormat != "iso" {
		t.Fatalf("absent member: %+v, %v", kept, err)
	}
	reset, err := patch(`{"timeFormat": null}`).apply(next)
	if err != nil || reset.timeFormat != "" {
		t.Fatalf("null: %+v, %v", reset, err)
	}
	if got := reset.representation().TimeFormat; got != nil {
		t.Errorf("the default answers %q, want null", *got)
	}
	if got := next.representation().TimeFormat; got == nil || *got != "iso" {
		t.Errorf("the representation lost the form: %v", got)
	}
	_, err = patch(`{"timeFormat": "yyyy-MM-dd"}`).apply(cur)
	e, ok := errs.As(err)
	if !ok || len(e.Fields) != 1 || e.Fields[0].Pointer != "/timeFormat" {
		t.Fatalf("unknown form: %v", err)
	}
}

// TestR_UI_293_PreferencesSchemeAndTheme holds the two choices of a reader's look apart (R-API-021): scheme is the mode, light or dark,
// theme the colours, cold or warm; null resets either to its default (the browser's mode, the installation's theme), an absent
// member keeps it, and a value of the other choice is refused at its pointer.
func TestR_UI_293_PreferencesSchemeAndTheme(t *testing.T) {
	patch := func(body string) prefsPatchBody {
		var in prefsPatchBody
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	cur := prefs{locale: "en", revision: 1}
	next, err := patch(`{"scheme": "dark", "theme": "cold"}`).apply(cur)
	if err != nil || next.scheme != "dark" || next.theme != "cold" {
		t.Fatalf("set: %+v, %v", next, err)
	}
	if r := next.representation(); r.Scheme == nil || *r.Scheme != "dark" || r.Theme == nil || *r.Theme != "cold" {
		t.Errorf("representation: %+v", r)
	}
	kept, err := patch(`{"locale": "de"}`).apply(next)
	if err != nil || kept.scheme != "dark" || kept.theme != "cold" {
		t.Fatalf("absent members: %+v, %v", kept, err)
	}
	reset, err := patch(`{"theme": null}`).apply(next)
	if err != nil || reset.theme != "" || reset.scheme != "dark" || reset.representation().Theme != nil {
		t.Fatalf("null: %+v, %v", reset, err)
	}
	for body, pointer := range map[string]string{`{"scheme": "warm"}`: "/scheme", `{"theme": "dark"}`: "/theme"} {
		_, err := patch(body).apply(cur)
		if e, ok := errs.As(err); !ok || len(e.Fields) != 1 || e.Fields[0].Pointer != pointer {
			t.Errorf("%s: %v", body, err)
		}
	}
}

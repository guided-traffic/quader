package repository

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_REPO_044_PassThroughIsRefusedUnderTheInstallationsSwitch: a write that turns pass-through on, a create or an update of a remote
// that kept copies, is refused while the installation lets only checked artifacts be downloaded; a write that keeps a stored
// pass-through and every write with the switch off are not (Q-REPO-598). Microseconds, documents of a few bytes.
func TestR_REPO_044_PassThroughIsRefusedUnderTheInstallationsSwitch(t *testing.T) {
	remote := func(store bool) *Document {
		raw, _ := json.Marshal(map[string]any{"url": "https://files.example/", "cache": map[string]any{"storeArtifacts": store}})
		return &Document{Class: Remote, Remote: raw}
	}
	local := &Document{Class: Local}
	cases := []struct {
		name    string
		cur, d  *Document
		turnsOn bool
	}{
		{"a create that passes through", nil, remote(false), true},
		{"an update from copies to pass-through", remote(true), remote(false), true},
		{"an update that keeps a stored pass-through", remote(false), remote(false), false},
		{"a create that keeps copies", nil, remote(true), false},
		{"an update back to copies", remote(false), remote(true), false},
		{"a local repository", nil, local, false},
	}
	for _, c := range cases {
		if got := turnsPassThroughOn(c.cur, c.d); got != c.turnsOn {
			t.Errorf("%s: turns pass-through on = %v, want %v", c.name, got, c.turnsOn)
		}
	}

	var v validation
	passThroughUnderSwitch(&v, false)
	if len(v.fields) != 0 {
		t.Fatalf("the switch off refuses: %v", v.fields)
	}
	passThroughUnderSwitch(&v, true)
	want := errs.FieldError{
		Pointer: "/remote/cache/storeArtifacts", Code: errs.CodeNotApplicable,
		Detail: "the installation lets only checked artifacts be downloaded, and an artifact that is passed through is never stored to be checked",
	}
	if len(v.fields) != 1 || !reflect.DeepEqual(v.fields[0], want) {
		t.Errorf("the refusal under the switch = %v, want %v", v.fields, want)
	}
}

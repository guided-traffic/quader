package bastionmain

import (
	"reflect"
	"testing"
)

// TestR_BAS_093_EveryMemberOfAPatchIsKnownToThePermission: each member of a patch set alone counts either as the limits or as something
// beyond them, so a member added later cannot be written with limits:write alone (Q-BAS-1480). Unit tier, microseconds.
func TestR_BAS_093_EveryMemberOfAPatchIsKnownToThePermission(t *testing.T) {
	limits := map[string]bool{"Preset": true, "Limits": true}
	for i := range reflect.TypeFor[Patch]().NumField() {
		name := reflect.TypeFor[Patch]().Field(i).Name
		if name == "ModeChange" { // a question asked before the limits are written, no member that is
			continue
		}
		var p Patch
		f := reflect.ValueOf(&p).Elem().Field(i)
		if f.Kind() == reflect.Func {
			f.Set(reflect.MakeFunc(f.Type(), func([]reflect.Value) []reflect.Value { return nil }))
		} else {
			f.Set(reflect.New(f.Type().Elem()))
		}
		if p.ChangesLimits() != limits[name] || p.ChangesBeyondLimits() == limits[name] {
			t.Errorf("%s: limits %v, beyond them %v", name, p.ChangesLimits(), p.ChangesBeyondLimits())
		}
	}
	if (Patch{}).ChangesLimits() || (Patch{}).ChangesBeyondLimits() {
		t.Error("an empty patch changes something")
	}
}

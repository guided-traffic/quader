package sysstate

import (
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_OPS_012_AnOverrideIsRefusedAtItsPointer holds the 400 of a log-level override: each broken rule is a field error at the
// member it is about, before anything is read or written (a store without a database refuses it). Unit tier, milliseconds, no data.
func TestR_OPS_012_AnOverrideIsRefusedAtItsPointer(t *testing.T) {
	s := &Store{o: Options{LogOverrideMax: time.Hour}}
	cases := []struct {
		name string
		in   LogLevelInput
		want []errs.FieldError
	}{
		{"an unknown component and a wrong level", LogLevelInput{Levels: map[string]string{"proxy": "loud", "prxy": "debug"}, Duration: "15m"}, []errs.FieldError{
			{Pointer: "/levels/proxy", Code: errs.FieldNotOneOf}, {Pointer: "/levels/prxy", Code: errs.FieldInvalid, Reason: errs.ReasonUnknown},
		}},
		{"no component", LogLevelInput{Levels: map[string]string{}, Duration: "15m"}, []errs.FieldError{{Pointer: "/levels", Code: errs.FieldRequired}}},
		{"no component and a duration out of range", LogLevelInput{Duration: "30s"}, []errs.FieldError{
			{Pointer: "/levels", Code: errs.FieldRequired}, {Pointer: "/duration", Code: errs.FieldOutOfRange},
		}},
		{"a duration past log.override_max_duration", LogLevelInput{Levels: map[string]string{"proxy": "debug"}, Duration: "2h"}, []errs.FieldError{
			{Pointer: "/duration", Code: errs.FieldOutOfRange},
		}},
		{"a duration that is no duration", LogLevelInput{Levels: map[string]string{"proxy": "debug"}, Duration: "15 minutes"}, []errs.FieldError{
			{Pointer: "/duration", Code: errs.FieldInvalid, Reason: errs.ReasonDuration},
		}},
		{"a component with a slash", LogLevelInput{Levels: map[string]string{"a/b": "debug"}, Duration: "1m"}, []errs.FieldError{
			{Pointer: "/levels/a~1b", Code: errs.FieldInvalid, Reason: errs.ReasonUnknown},
		}},
	}
	for _, c := range cases {
		_, err := s.SetLogLevelOverride(t.Context(), Caller{}, c.in)
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.Invalid || len(e.Fields) != len(c.want) {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		for i, w := range c.want {
			if e.Fields[i].Pointer != w.Pointer || e.Fields[i].Rule() != w.Rule() || e.Fields[i].Detail == "" {
				t.Errorf("%s: field %d = %+v, want %s %s", c.name, i, e.Fields[i], w.Pointer, w.Code)
			}
		}
	}
}

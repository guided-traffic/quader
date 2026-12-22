package sysstate

import (
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-ARCH-016, Q-HA-583: a number outside 1 to the workers' maximum, a queue that is not a long one and a queue no worker runs are
// refused, each at its pointer.
func TestR_ARCH_016_AChoiceOfSlotsIsRefusedAtItsPointer(t *testing.T) {
	most := map[string]int{"downloads": 4, "mirror": 2, "index": 2}
	for _, tc := range []struct {
		name    string
		in      map[string]int
		pointer string
		code    string
	}{
		{"every number within its maximum", map[string]int{"downloads": 1, "mirror": 2}, "", ""},
		{"no choice at all", nil, "", ""},
		{"nought", map[string]int{"downloads": 0}, "/slots/downloads", errs.FieldOutOfRange.String()},
		{"above the maximum", map[string]int{"mirror": 3}, "/slots/mirror", errs.FieldOutOfRange.String()},
		{"a queue no worker runs", map[string]int{"contents": 1}, "/slots/contents", errs.ReasonNoWorker.String()},
		{"a short queue", map[string]int{"default": 2}, "/slots/default", errs.FieldNotOneOf.String()},
	} {
		err := workerSlotFaults(tc.in, most)
		if tc.code == "" {
			if err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
			continue
		}
		var e *errs.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Pointer != tc.pointer || e.Fields[0].Rule() != tc.code {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

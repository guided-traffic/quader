package formattest

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_ARCH_033_TheKitReadsWhatIsInFlightOnceAsTheHostDoes: a format's tests see the reading cache a replica has. Microseconds, readings
// of a word.
func TestR_ARCH_033_TheKitReadsWhatIsInFlightOnceAsTheHostDoes(t *testing.T) {
	ReadingsInFlight(t, true, func(*testing.T) (formats.ReadingCache, func(formats.ReadingKey) int) {
		r := &Readings{}
		return r, r.Waiting
	})
}

//go:build !race

package remote

// Without the race detector a decoder is used again; see race_on_test.go.
const (
	raceEnabled     = false
	raceStringBytes = 0
	raceObjectBytes = 0
)

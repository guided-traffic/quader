//go:build race

package remote

// raceEnabled: under the race detector sync.Pool drops every fourth value it is given, so the decoder of encoding/json, which it keeps in
// a pool with a cache of 4 KiB for strings, is allocated anew for every fourth value decoded on its own. A production build drops one at
// a garbage collection alone.
const raceEnabled = true

// What that adds to a value decoded on its own, measured with Go 1.27.5 and rounded up: 1,288 bytes for a string, 171 for an empty object.
const (
	raceStringBytes = 1536
	raceObjectBytes = 256
)
